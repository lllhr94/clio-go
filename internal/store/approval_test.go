package store

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"github.com/lllhr94/clio-go/internal/agent"
	"github.com/lllhr94/clio-go/internal/session"
)

type batchEngine func(context.Context, agent.RunInput, func(string) error) (agent.RunResult, error)

func (e batchEngine) Run(ctx context.Context, input agent.RunInput, emit func(string) error) (agent.RunResult, error) {
	return e(ctx, input, emit)
}

var approvalCommand = session.Command{SessionID: "one", RequestID: "ask", Prompt: "记一条笔记"}

var sampleOperation = session.Operation{Target: "note:1@version:1", Parameters: `{"text":"a note"}`, Specialty: session.Ask, Ceiling: session.Allow}

func toolWithOperation(op session.Operation, effect func(context.Context) (string, error)) session.Tool {
	return session.Tool{
		Spec: agent.ToolSpec{Name: "record_note", Parameters: json.RawMessage(`{"type":"object","properties":{"text":{"type":"string"}}}`)},
		Prepare: func(_ context.Context, _ session.Command, raw json.RawMessage) (session.PreparedTool, error) {
			var args struct{ Text string }
			if err := json.Unmarshal(raw, &args); err != nil || args.Text != "a note" {
				return session.PreparedTool{}, errors.New("invalid fixture arguments")
			}
			return session.PreparedTool{Operation: op, Execute: effect}, nil
		},
	}
}

func fixtureBatch(t *testing.T, resumed func(agent.ToolStep)) batchEngine {
	t.Helper()
	return func(_ context.Context, input agent.RunInput, emit func(string) error) (agent.RunResult, error) {
		if input.Prompt != approvalCommand.Prompt || len(input.History) != 0 || len(input.Tools) != 1 {
			t.Errorf("unexpected model input: %+v", input)
		}
		if len(input.Steps) == 0 {
			return agent.RunResult{Paused: &agent.ToolBatch{Text: "我来记录。", Calls: []agent.ToolCall{
				{ID: "one", Name: "record_note", Arguments: json.RawMessage(`{"text":"a note"}`)},
				{ID: "two", Name: "record_note", Arguments: json.RawMessage(`{"text":"a note"}`)},
			}}}, emit("我来记录。")
		}
		if len(input.Steps) != 1 || len(input.Steps[0].Results) != 2 {
			t.Errorf("unpaired batch: %+v", input.Steps)
			return agent.RunResult{}, agent.ErrModel
		}
		resumed(input.Steps[0])
		return agent.RunResult{}, emit("已处理。")
	}
}

func startApproval(t *testing.T, db *Store, engine agent.Engine, tool session.Tool) session.Turn {
	t.Helper()
	waiting, err := session.Send(t.Context(), db, engine, approvalCommand, tool)
	if err != nil || waiting.Status != session.WaitingApproval || waiting.Reply != "我来记录。" ||
		waiting.Approval == nil || waiting.Approval.ID == "" || waiting.Approval.CallID != "one" || waiting.Approval.State != session.Pending {
		t.Fatalf("pending approval: %+v, %v", waiting, err)
	}
	return waiting
}

func decision(t session.Turn, answer session.ApprovalState) session.Decision {
	return session.Decision{SessionID: approvalCommand.SessionID, RequestID: approvalCommand.RequestID, ApprovalID: t.Approval.ID, Answer: answer}
}

func verifyTail(t *testing.T, db *Store, snap session.Snapshot) {
	t.Helper()
	if err := session.CatchUp(t.Context(), db, &snap); err != nil {
		t.Fatal(err)
	}
	fresh, err := db.Snapshot(t.Context(), snap.SessionID)
	if err != nil || !reflect.DeepEqual(snap, fresh) {
		t.Fatalf("tail: %+v, snapshot: %+v, error: %v", snap, fresh, err)
	}
}

func TestApprovalDecisionAndReplay(t *testing.T) {
	for _, answer := range []session.ApprovalState{session.Approved, session.Denied} {
		t.Run(string(answer), func(t *testing.T) {
			db := openDB(t, filepath.Join(t.TempDir(), "node.db"))
			var effects, continuations int
			tool := toolWithOperation(sampleOperation, func(ctx context.Context) (string, error) {
				effects++
				p, err := db.ReadTools(ctx, approvalCommand)
				if err != nil || !p.InFlight {
					t.Errorf("effect started before the marker was durable: %+v, %v", p, err)
				}
				return "recorded", nil
			})
			var step agent.ToolStep
			engine := fixtureBatch(t, func(s agent.ToolStep) { step = s; continuations++ })
			waiting := startApproval(t, db, engine, tool)
			if effects != 0 || continuations != 0 {
				t.Fatal("model continued or the tool ran while pending")
			}
			snap, err := db.Snapshot(t.Context(), approvalCommand.SessionID)
			if err != nil || snap.LastSeq != 3 {
				t.Fatalf("pause sequence: %+v, %v", snap, err)
			}
			replayed, err := session.Send(t.Context(), db, engine, approvalCommand, tool)
			if err != nil || !reflect.DeepEqual(replayed, waiting) {
				t.Fatalf("send replay: %+v, %v", replayed, err)
			}
			other := approvalCommand
			other.RequestID = "other"
			busy, err := session.Send(t.Context(), db, engine, other, tool)
			if err != nil || busy.Status != session.Busy {
				t.Fatalf("other command while waiting: %+v, %v", busy, err)
			}
			d := decision(waiting, answer)
			wrong := d
			wrong.RequestID = other.RequestID
			if _, err := session.Decide(t.Context(), db, engine, wrong, tool); !errors.Is(err, session.ErrApprovalNotFound) {
				t.Fatalf("cross-request answer: %v", err)
			}
			turn, err := session.Decide(t.Context(), db, engine, d, tool)
			if err != nil || turn.Status != session.Completed || turn.Approval != nil || turn.Reply != "我来记录。已处理。" || continuations != 1 {
				t.Fatalf("resumed outcome: %+v, %d continuations, %v", turn, continuations, err)
			}
			want := []agent.ToolResult{{CallID: "one", Text: "recorded"}, {CallID: "two", Text: "同批工具调用未执行。", IsError: true}}
			if answer == session.Denied {
				want[0] = agent.ToolResult{CallID: "one", Text: "用户拒绝了审批，工具未执行。", IsError: true}
			}
			if !reflect.DeepEqual(step.Results, want) || effects != map[session.ApprovalState]int{session.Approved: 1, session.Denied: 0}[answer] {
				t.Fatalf("tool effects: %d, results: %+v", effects, step.Results)
			}
			for _, again := range []session.ApprovalState{session.Approved, session.Denied} {
				d.Answer = again
				got, err := session.Decide(t.Context(), db, engine, d, tool)
				if err != nil || got != turn || continuations != 1 {
					t.Fatalf("approval replay: %+v, %d continuations, %v", got, continuations, err)
				}
			}
			verifyTail(t, db, snap)
			verifyTail(t, db, session.Snapshot{SessionID: approvalCommand.SessionID})
			history, err := db.History(t.Context(), other)
			if err != nil || !reflect.DeepEqual(history, []agent.Exchange{{Prompt: approvalCommand.Prompt, Reply: "已处理。", Steps: []agent.ToolStep{step}}}) {
				t.Fatalf("durable model history: %+v, %v", history, err)
			}
		})
	}
}

func TestApprovalRevalidatesAtExecutionNode(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*session.Operation)
		block  bool
	}{
		{name: "target", change: func(op *session.Operation) { op.Target = "note:1@version:2" }},
		{name: "parameters", change: func(op *session.Operation) { op.Parameters = `{"text":"new normalized text"}` }},
		{name: "specialty loosened", change: func(op *session.Operation) { op.Specialty = session.Allow }},
		{name: "node ceiling tightened", change: func(op *session.Operation) { op.Ceiling = session.Ask }},
		{name: "node ceiling denied", change: func(op *session.Operation) { op.Ceiling = session.Deny }, block: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := openDB(t, filepath.Join(t.TempDir(), "node.db"))
			var effects int
			effect := func(context.Context) (string, error) { effects++; return "recorded", nil }
			var step agent.ToolStep
			engine := fixtureBatch(t, func(s agent.ToolStep) { step = s })
			waiting := startApproval(t, db, engine, toolWithOperation(sampleOperation, effect))
			changed := sampleOperation
			tc.change(&changed)
			tool := toolWithOperation(changed, effect)
			d := decision(waiting, session.Approved)
			turn, err := session.Decide(t.Context(), db, engine, d, tool)
			if err != nil || effects != 0 {
				t.Fatalf("stale approval ran the tool: %+v, %d effects, %v", turn, effects, err)
			}
			if tc.block {
				if turn.Status != session.Completed || len(step.Results) != 2 || !step.Results[0].IsError || step.Results[0].Text != "当前档位不允许执行此工具。" {
					t.Fatalf("forbidden approval: %+v, %+v", turn, step)
				}
			} else {
				if turn.Status != session.WaitingApproval || turn.Approval == nil || turn.Approval.ID == d.ApprovalID || turn.Approval.Operation != changed {
					t.Fatalf("replacement approval: %+v", turn.Approval)
				}
				if got, err := session.Decide(t.Context(), db, engine, d, tool); err != nil || !reflect.DeepEqual(got, turn) || effects != 0 {
					t.Fatalf("old ID affected replacement: %+v, %v", got, err)
				}
				if got, err := session.Decide(t.Context(), db, engine, decision(turn, session.Approved), tool); err != nil || got.Status != session.Completed || effects != 1 {
					t.Fatalf("new approval: %+v, %d effects, %v", got, effects, err)
				}
			}
			events, err := db.EventsAfter(t.Context(), d.SessionID, 3)
			if err != nil || len(events) < 2 || events[1].Kind != session.ApprovalVoidedEvent {
				t.Fatalf("missing void event: %+v, %v", events, err)
			}
			verifyTail(t, db, session.Snapshot{SessionID: d.SessionID})
		})
	}
}

func TestConcurrentApprovalsUseFirstAnswer(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	path := filepath.Join(t.TempDir(), "node.db")
	db, other := openDB(t, path), openDB(t, path)
	started, allowFinish := make(chan struct{}), make(chan struct{})
	var effects atomic.Int32
	tool := toolWithOperation(sampleOperation, func(ctx context.Context) (string, error) {
		if effects.Add(1) == 1 {
			close(started)
		}
		select {
		case <-allowFinish:
			return "recorded", nil
		case <-ctx.Done():
			return "", ctx.Err()
		}
	})
	engine := fixtureBatch(t, func(agent.ToolStep) {})
	waiting := startApproval(t, db, engine, tool)
	type outcome struct {
		turn session.Turn
		err  error
	}
	answer := func(db *Store, a session.ApprovalState) <-chan outcome {
		out := make(chan outcome, 1)
		go func() {
			turn, err := session.Decide(ctx, db, engine, decision(waiting, a), tool)
			out <- outcome{turn, err}
		}()
		return out
	}
	first := answer(db, session.Approved)
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	second := answer(other, session.Denied)
	close(allowFinish)
	a, b := <-first, <-second
	if a.err != nil || b.err != nil || a.turn != b.turn || a.turn.Status != session.Completed || effects.Load() != 1 {
		t.Fatalf("answers replayed differently: %+v, %+v, %d effects", a, b, effects.Load())
	}
}

func TestApprovalEventFailureRollsBackApproval(t *testing.T) {
	db := openDB(t, filepath.Join(t.TempDir(), "node.db"))
	if _, err := db.db.Exec(`CREATE TRIGGER fail_pause BEFORE INSERT ON events WHEN NEW.kind='waiting_approval'
		BEGIN SELECT RAISE(ABORT,'cannot append approval event'); END`); err != nil {
		t.Fatal(err)
	}
	tool := toolWithOperation(sampleOperation, func(context.Context) (string, error) {
		t.Error("tool executed without a committed approval")
		return "", nil
	})
	engine := fixtureBatch(t, func(agent.ToolStep) { t.Error("model continued after persistence failure") })
	turn, err := session.Send(t.Context(), db, engine, approvalCommand, tool)
	if err != nil || turn.Status != session.Failed || turn.Approval != nil || turn.Detail != agent.ErrSave.Error() {
		t.Fatalf("failed pause: %+v, %v", turn, err)
	}
	var approvals int
	if err := db.db.QueryRow("SELECT count(*) FROM approvals").Scan(&approvals); err != nil || approvals != 0 {
		t.Fatalf("partial approval commit: %d, %v", approvals, err)
	}
	events, err := db.EventsAfter(t.Context(), approvalCommand.SessionID, 0)
	if err != nil || len(events) != 3 || events[2].Kind != string(session.Failed) {
		t.Fatalf("event sequence after rollback: %+v, %v", events, err)
	}
}

func TestKilledApprovalNode(t *testing.T) {
	if path := os.Getenv("CLIO_TEST_APPROVAL_DB"); path != "" {
		approvalChild(t, path, os.Getenv("CLIO_TEST_APPROVAL_MODE"))
		return
	}
	for _, mode := range []string{"waiting", "answered", "executing"} {
		t.Run(mode, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "node.db")
			startCrashChild(t, path, "waiting")()
			if mode != "waiting" {
				startCrashChild(t, path, mode)()
			} else {
				for i := 0; i < session.MaxCrashRestarts+1; i++ {
					startCrashChild(t, path, "reopen")()
				}
			}
			db := openDB(t, path)
			turn, err := db.Result(t.Context(), approvalCommand.SessionID, approvalCommand.RequestID)
			if err != nil {
				t.Fatal(err)
			}
			var effects int
			tool := toolWithOperation(sampleOperation, func(context.Context) (string, error) { effects++; return "recorded", nil })
			engine := fixtureBatch(t, func(agent.ToolStep) {})
			switch mode {
			case "waiting":
				if turn.Status != session.WaitingApproval || turn.Approval == nil || turn.Approval.State != session.Pending || turn.CrashRestarts != session.MaxCrashRestarts {
					t.Fatalf("pending after crash limit: %+v, approval: %+v", turn, turn.Approval)
				}
				verifyTail(t, db, session.Snapshot{SessionID: approvalCommand.SessionID})
				if err := db.Close(); err != nil {
					t.Fatal(err)
				}
				db = openDB(t, path)
				got, err := session.Decide(t.Context(), db, engine, decision(turn, session.Approved), tool)
				if err != nil || got.Status != session.Completed || effects != 1 || got.CrashRestarts != session.MaxCrashRestarts {
					t.Fatalf("explicit answer at crash limit: %+v, %d effects, %v", got, effects, err)
				}
			case "answered":
				if turn.Status != session.ApprovalAnswered || turn.Approval == nil || turn.Approval.State != session.Approved || turn.CrashRestarts != 2 {
					t.Fatalf("answer waiting for delivery: %+v, approval: %+v", turn, turn.Approval)
				}
				got, err := session.Decide(t.Context(), db, engine, decision(turn, session.Denied), tool)
				if err != nil || got.Status != session.Completed || effects != 1 {
					t.Fatalf("durable first answer: %+v, %d effects, %v", got, effects, err)
				}
			case "executing":
				if turn.Status != session.Interrupted || turn.Detail != session.UnknownToolOutcome || turn.CrashRestarts != 1 {
					t.Fatalf("executing turn recovery: %+v", turn)
				}
				p, err := db.ReadTools(t.Context(), approvalCommand)
				if err != nil || p.InFlight || len(p.Steps) != 1 || !reflect.DeepEqual(p.Steps[0].Results, []agent.ToolResult{
					{CallID: "one", Text: session.UnknownToolOutcome, IsError: true},
					{CallID: "two", Text: "同批工具调用未执行。", IsError: true},
				}) {
					t.Fatalf("unpaired interrupted calls: %+v, %v", p, err)
				}
				got, err := session.Send(t.Context(), db, engine, approvalCommand, tool)
				if err != nil || got != turn || effects != 0 {
					t.Fatalf("interrupted replay: %+v, %d effects, %v", got, effects, err)
				}
				verifyTail(t, db, session.Snapshot{SessionID: approvalCommand.SessionID})
			}
		})
	}
}

func approvalChild(t *testing.T, path, mode string) {
	db := openDB(t, path)
	ctx := t.Context()
	hold := func() {
		fmt.Fprintln(os.Stdout, mode)
		_, _ = io.Copy(io.Discard, os.Stdin)
	}
	engine := fixtureBatch(t, func(agent.ToolStep) { t.Error("unexpected continuation before kill") })
	tool := toolWithOperation(sampleOperation, func(context.Context) (string, error) { hold(); return "recorded", nil })
	switch mode {
	case "waiting":
		startApproval(t, db, engine, tool)
	case "reopen":
		waiting, err := db.Result(ctx, approvalCommand.SessionID, approvalCommand.RequestID)
		if err != nil || waiting.Status != session.WaitingApproval {
			t.Fatalf("approval lost on restart: %+v, %v", waiting, err)
		}
	case "answered", "executing":
		waiting, err := db.Result(ctx, approvalCommand.SessionID, approvalCommand.RequestID)
		if err != nil || waiting.Status != session.WaitingApproval || waiting.Approval == nil {
			t.Fatalf("approval lost on restart: %+v, %v", waiting, err)
		}
		d := decision(waiting, session.Approved)
		if mode == "executing" {
			_, err := session.Decide(ctx, db, engine, d, tool)
			t.Fatalf("execution returned before kill: %v", err)
		}
		answered, release, err := db.ClaimDecision(ctx, d)
		if err != nil || release == nil || answered.Status != session.ApprovalAnswered {
			t.Fatalf("answer was not durable: %+v, %v", answered, err)
		}
		defer release()
	default:
		t.Fatalf("unknown child mode %q", mode)
	}
	hold()
	t.Fatal("child returned before kill")
}

func startCrashChild(t *testing.T, path, mode string) func() {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	t.Cleanup(cancel)
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestKilledApprovalNode$")
	cmd.Env = append(os.Environ(), "CLIO_TEST_APPROVAL_DB="+path, "CLIO_TEST_APPROVAL_MODE="+mode)
	cmd.Stderr = os.Stderr
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = stdin.Close() })
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if cmd.ProcessState == nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	})
	line := bufio.NewScanner(stdout)
	if !line.Scan() || line.Text() != mode {
		t.Fatalf("child did not reach %q: %q, %v", mode, line.Text(), line.Err())
	}
	return func() {
		t.Helper()
		if err := cmd.Process.Kill(); err != nil {
			t.Fatal(err)
		}
		if err := cmd.Wait(); err == nil {
			t.Fatal("child exited normally")
		}
		cancel()
	}
}
