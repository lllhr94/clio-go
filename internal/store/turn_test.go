package store

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/lllhr94/clio-go/internal/agent"
	"github.com/lllhr94/clio-go/internal/session"
)

type engineFunc func(context.Context, []agent.Exchange, string, func(string) error) error

func (f engineFunc) Run(ctx context.Context, input agent.RunInput, emit func(string) error) (agent.RunResult, error) {
	return agent.RunResult{}, f(ctx, input.History, input.Prompt, emit)
}

func waitForReply(t *testing.T, ctx context.Context, db *Store, want string) session.Snapshot {
	t.Helper()
	for {
		snap, err := db.Snapshot(ctx, "one")
		if err != nil {
			t.Fatal(err)
		}
		if len(snap.Turns) == 1 && snap.Turns[0].Reply == want {
			return snap
		}
		select {
		case <-time.After(5 * time.Millisecond):
		case <-ctx.Done():
			t.Fatalf("waiting for committed %q: %+v", want, snap)
		}
	}
}

func TestConcurrentCommandsAndReplay(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	path := filepath.Join(t.TempDir(), "turns.db")
	db := openDB(t, path)
	c := session.Command{SessionID: "one", RequestID: "first", Prompt: "question"}
	partial, resume := make(chan struct{}), make(chan struct{})
	engine := engineFunc(func(ctx context.Context, h []agent.Exchange, p string, emit func(string) error) error {
		if err := emit("part"); err != nil {
			return err
		}
		close(partial)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-resume:
		}
		return emit(" two")
	})
	type result struct {
		turn session.Turn
		err  error
	}
	send := func(db *Store, e agent.Engine, c session.Command) <-chan result {
		done := make(chan result, 1)
		go func() { turn, err := session.Send(ctx, db, e, c); done <- result{turn, err} }()
		return done
	}
	first := send(db, engine, c)
	select {
	case <-partial:
	case r := <-first:
		t.Fatalf("no partial reply: %+v", r)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	other := openDB(t, path)
	snap := waitForReply(t, ctx, other, "part")
	if snap.LastSeq != 2 || snap.Turns[0].Status != session.Active {
		t.Fatalf("stream snapshot: %+v", snap)
	}
	// Any extra model invocation on a rejected or duplicate command is a failure.
	unexpected := engineFunc(func(context.Context, []agent.Exchange, string, func(string) error) error {
		return fmt.Errorf("unexpected model invocation")
	})
	waitCtx, stop := context.WithTimeout(ctx, 100*time.Millisecond)
	_, err := session.Send(waitCtx, other, unexpected, c)
	stop()
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("in-flight retry did not wait for the original result: %v", err)
	}
	duplicate := send(other, unexpected, c)
	rejected := session.Command{SessionID: "one", RequestID: "second", Prompt: "later"}
	busy, err := session.Send(ctx, other, unexpected, rejected)
	if err != nil || busy.Status != session.Busy {
		t.Fatalf("active turn lost: %+v %v", busy, err)
	}
	quick := engineFunc(func(_ context.Context, _ []agent.Exchange, p string, emit func(string) error) error { return emit(p) })
	independent := session.Command{SessionID: "two", RequestID: "first", Prompt: "independent"}
	turn, err := session.Send(ctx, other, quick, independent)
	if err != nil || turn.Reply != independent.Prompt {
		t.Fatalf("second session blocked: %+v %v", turn, err)
	}
	close(resume)
	a, b := <-first, <-duplicate
	if a.err != nil || b.err != nil || !reflect.DeepEqual(a.turn, b.turn) || a.turn.Status != session.Completed || a.turn.Reply != "part two" {
		t.Fatalf("replay mismatch: %+v %+v", a, b)
	}
	if again, err := session.Send(ctx, other, unexpected, rejected); err != nil || again != busy {
		t.Fatalf("rejection changed: %+v %v", again, err)
	}
	if err := session.CatchUp(ctx, other, &snap); err != nil || snap.LastSeq != 4 || !reflect.DeepEqual(snap.Turns[0], a.turn) {
		t.Fatalf("tail: %+v %v", snap, err)
	}
	conflict := c
	conflict.Prompt = "different"
	if _, err := session.Send(ctx, other, unexpected, conflict); err == nil {
		t.Fatal("reused ID for different input")
	}
	var history []agent.Exchange
	next := engineFunc(func(_ context.Context, h []agent.Exchange, p string, emit func(string) error) error {
		history = h
		return emit(p)
	})
	c.RequestID = "third"
	_, err = session.Send(ctx, other, next, c)
	want := []agent.Exchange{{Prompt: "question", Reply: "part two", StartedAtMS: a.turn.StartedAtMS, UTCOffsetSeconds: a.turn.UTCOffsetSeconds}}
	if err != nil || !reflect.DeepEqual(history, want) {
		t.Fatalf("next turn history: %+v %v", history, err)
	}
}

func TestFailedRunReplaysPartialResult(t *testing.T) {
	ctx := t.Context()
	db := openDB(t, filepath.Join(t.TempDir(), "failed.db"))
	cmd := session.Command{SessionID: "one", RequestID: "r", Prompt: "hello"}
	calls := 0
	engine := engineFunc(func(_ context.Context, _ []agent.Exchange, _ string, emit func(string) error) error {
		calls++
		if err := emit("partial"); err != nil {
			return err
		}
		return errors.New("unstructured TEST-private-value Authorization: Bearer TEST-token https://example.invalid/?access_token=TEST-query")
	})
	first, err := session.Send(ctx, db, engine, cmd)
	if err != nil || first.Status != session.Failed || first.Reply != "partial" || first.Detail != agent.ErrModel.Error() {
		t.Fatalf("failed outcome: %+v %v", first, err)
	}
	events, err := db.EventsAfter(ctx, cmd.SessionID, 0)
	if err != nil || len(events) != 3 || events[2].Text != first.Detail || strings.Contains(fmt.Sprint(events), "TEST-") {
		t.Fatalf("error in event history: %+v %v", events, err)
	}
	again, err := session.Send(ctx, db, engine, cmd)
	if err != nil || !reflect.DeepEqual(again, first) || calls != 1 {
		t.Fatalf("failed replay: %+v %v (%d calls)", again, err, calls)
	}
	cmd.RequestID, cmd.Prompt = "no-reply", "second question"
	noReply := engineFunc(func(context.Context, []agent.Exchange, string, func(string) error) error {
		return agent.ErrModel
	})
	second, err := session.Send(ctx, db, noReply, cmd)
	if err != nil || second.Status != session.Failed {
		t.Fatalf("failed without a reply: %+v %v", second, err)
	}
	var history []agent.Exchange
	next := engineFunc(func(_ context.Context, h []agent.Exchange, p string, emit func(string) error) error {
		history = h
		return emit(p)
	})
	cmd.RequestID, cmd.Prompt = "follow-up", "continue"
	turn, err := session.Send(ctx, db, next, cmd)
	want := []agent.Exchange{
		{Prompt: "hello", Reply: "partial", Incomplete: true, StartedAtMS: first.StartedAtMS, UTCOffsetSeconds: first.UTCOffsetSeconds},
		{Prompt: "second question", Incomplete: true, StartedAtMS: second.StartedAtMS, UTCOffsetSeconds: second.UTCOffsetSeconds},
	}
	if err != nil || turn.Status != session.Completed || !reflect.DeepEqual(history, want) {
		t.Fatalf("history after failures: %+v, turn: %+v, error: %v", history, turn, err)
	}
}

func TestKilledOwnerKeepsPartialReply(t *testing.T) {
	c := session.Command{SessionID: "one", RequestID: "r", Prompt: "question"}
	if path := os.Getenv("CLIO_TEST_CHILD_DB"); path != "" {
		db := openDB(t, path)
		engine := engineFunc(func(_ context.Context, _ []agent.Exchange, _ string, emit func(string) error) error {
			if err := emit("saved"); err != nil {
				return err
			}
			fmt.Fprintln(os.Stdout, "emitted")
			if _, err := io.ReadFull(os.Stdin, make([]byte, 1)); err != nil {
				return err
			}
			if err := emit(" pending"); err != nil {
				return err
			}
			fmt.Fprintln(os.Stdout, "pending")
			_, err := io.Copy(io.Discard, os.Stdin)
			return err
		})
		_, err := session.Send(t.Context(), db, engine, c)
		t.Fatalf("child returned before kill: %v", err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	path := filepath.Join(t.TempDir(), "killed.db")
	child := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestKilledOwnerKeepsPartialReply$")
	child.Env = append(os.Environ(), "CLIO_TEST_CHILD_DB="+path)
	child.Stderr = os.Stderr
	in, err := child.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	out, err := child.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if child.ProcessState == nil {
			child.Process.Kill()
			child.Wait()
		}
	}()
	scanner := bufio.NewScanner(out)
	if !scanner.Scan() || scanner.Text() != "emitted" {
		t.Fatalf("child did not emit: %q %v", scanner.Text(), scanner.Err())
	}
	observer := openDB(t, path)
	waitForReply(t, ctx, observer, "saved")
	// Hold the next write out until the hard kill. Even on a slow runner
	// only the final, uncommitted batch can disappear.
	lock, err := observer.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Rollback()
	if _, err := in.Write([]byte{'!'}); err != nil || !scanner.Scan() || scanner.Text() != "pending" {
		t.Fatalf("child did not emit final batch: %v", err)
	}
	if err := child.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	if err := child.Wait(); err == nil {
		t.Fatal("child exited normally")
	}
	if err := lock.Rollback(); err != nil {
		t.Fatal(err)
	}
	if err := observer.Close(); err != nil {
		t.Fatal(err)
	}
	db := openDB(t, path)
	snap, err := db.Snapshot(ctx, c.SessionID)
	if err != nil || snap.LastSeq != 3 || len(snap.Turns) != 1 || snap.Turns[0].Status != session.Interrupted || snap.Turns[0].Reply != "saved" {
		t.Fatalf("recovery: %+v %v", snap, err)
	}
	turn, release, err := db.Claim(ctx, c)
	if err != nil || release != nil || !reflect.DeepEqual(turn, snap.Turns[0]) {
		t.Fatalf("interrupted replay: %+v %v", turn, err)
	}
	c.RequestID = "new"
	c.Prompt = "continue"
	var history []agent.Exchange
	next := engineFunc(func(_ context.Context, h []agent.Exchange, p string, emit func(string) error) error {
		history = h
		return emit(p)
	})
	turn, err = session.Send(ctx, db, next, c)
	want := []agent.Exchange{{Prompt: "question", Reply: "saved", Incomplete: true,
		StartedAtMS: snap.Turns[0].StartedAtMS, UTCOffsetSeconds: snap.Turns[0].UTCOffsetSeconds}}
	if err != nil || turn.Status != session.Completed || !reflect.DeepEqual(history, want) {
		t.Fatalf("history after crash: %+v, turn: %+v, error: %v", history, turn, err)
	}
}
