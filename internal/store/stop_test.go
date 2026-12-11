package store

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/lllhr94/clio-go/internal/agent"
	"github.com/lllhr94/clio-go/internal/session"
)

func TestStopStreamingTurn(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	path := filepath.Join(t.TempDir(), "turns.db")
	owner, observer := openDB(t, path), openDB(t, path)
	old := session.Command{SessionID: "one", RequestID: "old", Prompt: "first"}
	quick := engineFunc(func(_ context.Context, _ []agent.Exchange, _ string, emit func(string) error) error {
		return emit("done")
	})
	completed, err := session.Send(ctx, owner, quick, old)
	if err != nil || completed.Status != session.Completed {
		t.Fatalf("previous turn: %+v, %v", completed, err)
	}
	cmd := session.Command{SessionID: old.SessionID, RequestID: "new", Prompt: "second"}
	streaming := make(chan struct{})
	stream := engineFunc(func(ctx context.Context, _ []agent.Exchange, _ string, emit func(string) error) error {
		if err := emit("partial"); err != nil {
			return err
		}
		close(streaming)
		<-ctx.Done()
		if !errors.Is(context.Cause(ctx), session.ErrStopped) {
			t.Errorf("model canceled with %v", context.Cause(ctx))
		}
		return ctx.Err()
	})
	done := make(chan session.Turn, 1)
	go func() {
		turn, err := session.Send(ctx, owner, stream, cmd)
		if err != nil {
			t.Error(err)
		}
		done <- turn
	}()
	select {
	case <-streaming:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	for _, id := range []string{old.RequestID, old.RequestID, "missing"} {
		want := completed
		if id != old.RequestID {
			want = session.Turn{}
		}
		got, err := session.Stop(ctx, observer, cmd.SessionID, id)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("stop %q: %+v, %v", id, got, err)
		}
	}
	var snap session.Snapshot
	for {
		snap, err = observer.Snapshot(ctx, cmd.SessionID)
		if err != nil {
			t.Fatal(err)
		}
		if snap.Turns[1].Reply == "partial" {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if snap.Turns[1].Status != session.Active {
		t.Fatalf("a stale stop interrupted the current turn: %+v", snap)
	}
	for i := 0; i < 2; i++ {
		turn, err := session.Stop(ctx, observer, cmd.SessionID, cmd.RequestID)
		if err != nil || (turn.Status != session.Active && turn.Status != session.Interrupted) {
			t.Fatalf("stop: %+v, %v", turn, err)
		}
	}
	select {
	case turn := <-done:
		if turn.Status != session.Interrupted || turn.Detail != session.ErrStopped.Error() || turn.Reply != "partial" {
			t.Fatalf("interrupted turn: %+v", turn)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	verifyTail(t, observer, snap)
	history, err := observer.History(ctx, session.Command{SessionID: cmd.SessionID, RequestID: "next"})
	if err != nil || len(history) != 2 || !history[1].Incomplete || history[1].Reply != "partial" {
		t.Fatalf("interrupted history: %+v, %v", history, err)
	}
}

func TestStopExecutingTool(t *testing.T) {
	for _, completed := range []bool{false, true} {
		name := "unfinished"
		if completed {
			name = "completed"
		}
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			path := filepath.Join(t.TempDir(), "node.db")
			owner, observer := openDB(t, path), openDB(t, path)
			started, canceled, finish := make(chan struct{}), make(chan error, 1), make(chan struct{})
			op := sampleOperation
			op.Specialty = session.Allow
			tool := toolWithOperation(op, func(ctx context.Context) (string, error) {
				close(started)
				<-ctx.Done()
				canceled <- context.Cause(ctx)
				select {
				case <-finish:
				case <-t.Context().Done():
				}
				if completed {
					return "recorded", nil
				}
				return "", ctx.Err()
			})
			engine := fixtureBatch(t, func(agent.ToolStep) { t.Error("model continued after stop") })
			done := make(chan session.Turn, 1)
			go func() {
				turn, err := session.Send(ctx, owner, engine, approvalCommand, tool)
				if err != nil {
					t.Error(err)
				}
				done <- turn
			}()
			select {
			case <-started:
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			c := approvalCommand
			if turn, err := session.Stop(ctx, observer, c.SessionID, c.RequestID); err != nil || turn.Status != session.Active {
				t.Fatalf("stop: %+v, %v", turn, err)
			}
			select {
			case cause := <-canceled:
				if !errors.Is(cause, session.ErrStopped) {
					t.Fatalf("tool canceled with %v", cause)
				}
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			if turn, err := observer.Result(ctx, c.SessionID, c.RequestID); err != nil || turn.Status != session.Active {
				t.Fatalf("turn ended before tool returned: %+v, %v", turn, err)
			}
			close(finish)
			select {
			case turn := <-done:
				if turn.Status != session.Interrupted {
					t.Fatalf("interrupted turn: %+v", turn)
				}
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			first := agent.ToolResult{CallID: "one", Text: session.UnknownToolOutcome, IsError: true}
			if completed {
				first = agent.ToolResult{CallID: "one", Text: "recorded"}
			}
			want := []agent.ToolResult{first, {CallID: "two", Text: "同批工具调用未执行。", IsError: true}}
			p, err := observer.ReadTools(ctx, c)
			if err != nil || p.InFlight || len(p.Steps) != 1 || !reflect.DeepEqual(p.Steps[0].Results, want) {
				t.Fatalf("paired tool results: %+v, %v", p, err)
			}
		})
	}
}

func TestStopWaitingApproval(t *testing.T) {
	db := openDB(t, filepath.Join(t.TempDir(), "node.db"))
	ctx, c := t.Context(), approvalCommand
	tool := toolWithOperation(sampleOperation, func(context.Context) (string, error) {
		t.Error("tool ran after stop")
		return "", nil
	})
	engine := fixtureBatch(t, func(agent.ToolStep) { t.Error("model continued after stop") })
	waiting := startApproval(t, db, engine, tool)
	snap, err := db.Snapshot(ctx, c.SessionID)
	if err != nil {
		t.Fatal(err)
	}
	turn, err := session.Stop(ctx, db, c.SessionID, c.RequestID)
	if err != nil || turn.Status != session.Interrupted || turn.Approval != nil || turn.Detail != session.ErrStopped.Error() {
		t.Fatalf("stopped approval: %+v, %v", turn, err)
	}
	for _, answer := range []session.ApprovalState{session.Approved, session.Denied} {
		got, err := session.Decide(ctx, db, engine, decision(waiting, answer), tool)
		if err != nil || !reflect.DeepEqual(got, turn) {
			t.Fatalf("late %s: %+v, %v", answer, got, err)
		}
	}
	events, err := db.EventsAfter(ctx, c.SessionID, snap.LastSeq)
	if err != nil || len(events) != 1 {
		t.Fatalf("stop events: %+v, %v", events, err)
	}
	if err := snap.Apply(events[0]); err != nil || !reflect.DeepEqual(snap.Turns[0], turn) {
		t.Fatalf("approval card did not close on replay: %+v, %v", snap, err)
	}
}
