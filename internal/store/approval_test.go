package store

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sync/atomic"
	"syscall"
	"testing"
	"testing/synctest"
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

func TestLegacyApprovalEventRetainsItsRestartCount(t *testing.T) {
	c := approvalCommand
	approval := session.Approval{ID: "old", CallID: "one", Tool: "record_note", State: session.Pending}
	snap := session.Snapshot{SessionID: c.SessionID, LastSeq: 3, Turns: []session.Turn{
		{RequestID: c.RequestID, Status: session.WaitingApproval, Approval: &approval, CrashRestarts: 1},
	}}
	answer := approval
	answer.State = session.Approved
	payload, err := json.Marshal(answer)
	if err != nil {
		t.Fatal(err)
	}
	if err := snap.Apply(session.Event{
		SessionID: c.SessionID, RequestID: c.RequestID, Seq: 4, Kind: string(session.ApprovalAnswered), Text: string(payload),
	}); err != nil || snap.Turns[0].CrashRestarts != 1 {
		t.Fatalf("legacy answer replay: %+v, %v", snap, err)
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
				if err != nil || !reflect.DeepEqual(got, turn) || continuations != 1 {
					t.Fatalf("approval replay: %+v, %d continuations, %v", got, continuations, err)
				}
			}
			verifyTail(t, db, snap)
			verifyTail(t, db, session.Snapshot{SessionID: approvalCommand.SessionID})
			history, err := db.History(t.Context(), other)
			if err != nil || !reflect.DeepEqual(history, []agent.Exchange{{Prompt: approvalCommand.Prompt, Reply: "已处理。",
				Steps: []agent.ToolStep{step}, StartedAtMS: waiting.StartedAtMS, UTCOffsetSeconds: waiting.UTCOffsetSeconds}}) {
				t.Fatalf("durable model history: %+v, %v", history, err)
			}
		})
	}
}

func TestToolFailureReportsSafeCause(t *testing.T) {
	for _, tc := range []struct {
		name   string
		level  session.Level
		cause  error
		detail string
	}{
		{"allowed", session.Allow, syscall.ENOSPC, "工具执行失败，存储空间不足。"},
		{"approved", session.Ask, fs.ErrPermission, "工具执行失败，权限不足。"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			db := openDB(t, filepath.Join(t.TempDir(), "node.db"))
			op := sampleOperation
			op.Specialty = tc.level
			var effects, modelRuns int
			tool := toolWithOperation(op, func(context.Context) (string, error) {
				effects++
				return "fixture-private-output", fmt.Errorf("fixture-private-context: %w", &os.PathError{
					Op: "write", Path: "fixture-private-path", Err: tc.cause,
				})
			})
			engine := batchEngine(func(ctx context.Context, input agent.RunInput, emit func(string) error) (agent.RunResult, error) {
				modelRuns++
				if len(input.Steps) == 0 {
					return agent.RunResult{Paused: &agent.ToolBatch{Text: "我来记录。", Calls: []agent.ToolCall{
						{ID: "one", Name: "record_note", Arguments: json.RawMessage(`{"text":"a note"}`)},
					}}}, emit("我来记录。")
				}
				want := []agent.ToolResult{{CallID: "one", Text: tc.detail, IsError: true}}
				if len(input.Steps) != 1 || !reflect.DeepEqual(input.Steps[0].Results, want) {
					t.Errorf("tool result sent to model: %+v", input.Steps)
				}
				live, err := db.Result(ctx, approvalCommand.SessionID, approvalCommand.RequestID)
				if err != nil || live.Status != session.Active || live.Detail != tc.detail {
					t.Errorf("tool failure visible before model resumes: %+v, %v", live, err)
				}
				return agent.RunResult{}, emit("已处理。")
			})
			resolve := func() (session.Turn, error) { return session.Send(ctx, db, engine, approvalCommand, tool) }
			if tc.level == session.Ask {
				waiting := startApproval(t, db, engine, tool)
				d := decision(waiting, session.Approved)
				resolve = func() (session.Turn, error) { return session.Decide(ctx, db, engine, d, tool) }
			}
			turn, err := resolve()
			if err != nil || turn.Status != session.Completed || turn.Detail != tc.detail || effects != 1 || modelRuns != 2 {
				t.Fatalf("normal tool failure: %+v, %d effects, %d model runs, %v", turn, effects, modelRuns, err)
			}
			if replayed, err := resolve(); err != nil || !reflect.DeepEqual(replayed, turn) || effects != 1 || modelRuns != 2 {
				t.Fatalf("replayed failure: %+v, %d effects, %d model runs, %v", replayed, effects, modelRuns, err)
			}
			events, err := db.EventsAfter(ctx, approvalCommand.SessionID, 0)
			failures := 0
			for _, e := range events {
				if e.Kind == session.ToolFailedEvent {
					failures++
					if e.Text != tc.detail {
						t.Errorf("tool failure event: %+v", e)
					}
				}
			}
			if err != nil || failures != 1 {
				t.Fatalf("tool failure events: %+v, %v", events, err)
			}
			verifyTail(t, db, session.Snapshot{SessionID: approvalCommand.SessionID})
		})
	}
}

func TestToolTimeoutContinuesTurn(t *testing.T) {
	const detail = "工具执行超时（10 分钟），已取消"
	for _, level := range []session.Level{session.Allow, session.Ask} {
		t.Run(string(level), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx := t.Context()
				db := openDB(t, filepath.Join(t.TempDir(), "node.db"))
				op := sampleOperation
				op.Specialty = level
				tool := toolWithOperation(op, func(toolCtx context.Context) (string, error) {
					start := time.Now()
					<-toolCtx.Done()
					if elapsed := time.Since(start); elapsed != 10*time.Minute || toolCtx.Err() != context.DeadlineExceeded {
						t.Errorf("tool canceled after %v with %v", elapsed, toolCtx.Err())
					}
					// Cancellation can be reported as a tool-specific error.
					return "partial output", errors.New("tool stopped")
				})
				modelResumed := false
				engine := fixtureBatch(t, func(step agent.ToolStep) {
					modelResumed = true
					want := agent.ToolResult{CallID: "one", Text: detail, IsError: true}
					if step.Results[0] != want {
						t.Errorf("model received %+v, want %+v", step.Results[0], want)
					}
					if level == session.Allow {
						want.CallID = "two"
						if step.Results[1] != want {
							t.Errorf("second model result %+v, want %+v", step.Results[1], want)
						}
					}
				})
				turn, err := session.Send(ctx, db, engine, approvalCommand, tool)
				if level == session.Ask {
					if err != nil || turn.Status != session.WaitingApproval || turn.Approval == nil {
						t.Fatalf("pending tool: %+v, %v", turn, err)
					}
					turn, err = session.Decide(ctx, db, engine, decision(turn, session.Approved), tool)
				}
				if err != nil || turn.Status != session.Completed || turn.Detail != detail || turn.Reply != "我来记录。已处理。" || !modelResumed {
					t.Fatalf("turn after tool timeout: %+v, model resumed=%v, error=%v", turn, modelResumed, err)
				}
				verifyTail(t, db, session.Snapshot{SessionID: approvalCommand.SessionID})
			})
		})
	}
}

func TestToolSuccessAtDeadlineKeepsOutput(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := t.Context()
		db := openDB(t, filepath.Join(t.TempDir(), "node.db"))
		op := sampleOperation
		op.Specialty = session.Allow
		tool := toolWithOperation(op, func(toolCtx context.Context) (string, error) {
			<-toolCtx.Done()
			return "已写入", nil
		})
		engine := fixtureBatch(t, func(step agent.ToolStep) {
			for i, id := range []string{"one", "two"} {
				want := agent.ToolResult{CallID: id, Text: "已写入"}
				if step.Results[i] != want {
					t.Errorf("model received %+v, want %+v", step.Results[i], want)
				}
			}
		})
		turn, err := session.Send(ctx, db, engine, approvalCommand, tool)
		if err != nil || turn.Status != session.Completed || turn.Detail != "" {
			t.Fatalf("turn after a tool finished at its deadline: %+v, %v", turn, err)
		}
	})
}

func TestUncertainEffectStopsTheTurn(t *testing.T) {
	for _, level := range []session.Level{session.Allow, session.Ask} {
		t.Run(string(level), func(t *testing.T) {
			ctx := t.Context()
			db := openDB(t, filepath.Join(t.TempDir(), "node.db"))
			op := sampleOperation
			op.Specialty = level
			effects := 0
			tool := toolWithOperation(op, func(context.Context) (string, error) {
				effects++
				return "", fmt.Errorf("fixture-private-context: %w", session.ErrUncertainToolEffect)
			})
			engine := fixtureBatch(t, func(agent.ToolStep) { t.Error("model continued after an uncertain effect") })
			resolve := func() (session.Turn, error) { return session.Send(ctx, db, engine, approvalCommand, tool) }
			if level == session.Ask {
				waiting := startApproval(t, db, engine, tool)
				d := decision(waiting, session.Approved)
				resolve = func() (session.Turn, error) { return session.Decide(ctx, db, engine, d, tool) }
			}
			turn, err := resolve()
			if err != nil || turn.Status != session.Failed || turn.Detail != session.ErrUncertainToolEffect.Error() || turn.Reply != "我来记录。" || effects != 1 {
				t.Fatalf("uncertain tool effect: %+v, %d effects, %v", turn, effects, err)
			}
			p, err := db.ReadTools(ctx, approvalCommand)
			if err != nil || p.InFlight || len(p.Steps) != 1 || !reflect.DeepEqual(p.Steps[0].Results, []agent.ToolResult{
				{CallID: "one", Text: turn.Detail, IsError: true},
				{CallID: "two", Text: "同批工具调用未执行。", IsError: true},
			}) {
				t.Fatalf("uncertain batch results: %+v, %v", p, err)
			}
			if replayed, err := resolve(); err != nil || !reflect.DeepEqual(replayed, turn) || effects != 1 {
				t.Fatalf("uncertain replay: %+v, %d effects, %v", replayed, effects, err)
			}
			verifyTail(t, db, session.Snapshot{SessionID: approvalCommand.SessionID})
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
	if a.err != nil || b.err != nil || !reflect.DeepEqual(a.turn, b.turn) || a.turn.Status != session.Completed || effects.Load() != 1 {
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
	for _, mode := range []string{"waiting", "answered", "answer-limit", "executing", "stopped-answered", "stopped-executing"} {
		t.Run(mode, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "node.db")
			startCrashChild(t, path, "waiting")()
			switch mode {
			case "waiting":
				for i := 0; i < session.MaxCrashRestarts+1; i++ {
					startCrashChild(t, path, "reopen")()
				}
			case "answer-limit":
				for i := 0; i < session.MaxCrashRestarts; i++ {
					startCrashChild(t, path, "answered")()
				}
			case "stopped-answered", "stopped-executing":
				childMode, expected := "answered", session.ApprovalAnswered
				if mode == "stopped-executing" {
					childMode, expected = "executing", session.Active
				}
				kill := startCrashChild(t, path, childMode)
				observer := openDB(t, path)
				stopped, err := session.Stop(t.Context(), observer, approvalCommand.SessionID, approvalCommand.RequestID)
				if err != nil || stopped.Status != expected {
					t.Fatalf("stop before kill: %+v, %v", stopped, err)
				}
				kill()
				if err := observer.Close(); err != nil {
					t.Fatal(err)
				}
			default:
				startCrashChild(t, path, mode)()
			}
			db := openDB(t, path)
			turn, err := db.Result(t.Context(), approvalCommand.SessionID, approvalCommand.RequestID)
			if err != nil {
				t.Fatal(err)
			}
			var effects int
			tool := toolWithOperation(sampleOperation, func(context.Context) (string, error) { effects++; return "recorded", nil })
			var modelRuns int
			base := fixtureBatch(t, func(agent.ToolStep) {})
			engine := batchEngine(func(ctx context.Context, input agent.RunInput, emit func(string) error) (agent.RunResult, error) {
				modelRuns++
				return base.Run(ctx, input, emit)
			})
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
				if err != nil || got.Status != session.Completed || effects != 1 || got.CrashRestarts != 0 {
					t.Fatalf("explicit answer at crash limit: %+v, %d effects, %v", got, effects, err)
				}
				verifyTail(t, db, session.Snapshot{SessionID: approvalCommand.SessionID})
			case "answered":
				if turn.Status != session.ApprovalAnswered || turn.Approval == nil || turn.Approval.State != session.Approved || turn.CrashRestarts != 1 {
					t.Fatalf("answer waiting for delivery: %+v, approval: %+v", turn, turn.Approval)
				}
				got, err := session.Decide(t.Context(), db, engine, decision(turn, session.Denied), tool)
				if err != nil || got.Status != session.Completed || effects != 1 {
					t.Fatalf("durable first answer: %+v, %d effects, %v", got, effects, err)
				}
			case "answer-limit":
				verifyAnswerLimit(t, db, turn)
			case "stopped-answered", "stopped-executing":
				detail := session.ErrStopped.Error()
				if mode == "stopped-executing" {
					detail += " " + session.UnknownToolOutcome
				}
				if turn.Status != session.Interrupted || turn.Detail != detail || turn.Approval != nil || turn.Reply != "我来记录。" {
					t.Fatalf("stopped turn after recovery: %+v", turn)
				}
				var approvalID string
				if err := db.db.QueryRow("SELECT id FROM approvals").Scan(&approvalID); err != nil {
					t.Fatal(err)
				}
				d := session.Decision{SessionID: approvalCommand.SessionID, RequestID: approvalCommand.RequestID,
					ApprovalID: approvalID, Answer: session.Approved}
				got, err := session.Decide(t.Context(), db, engine, d, tool)
				if err != nil || !reflect.DeepEqual(got, turn) || effects != 0 || modelRuns != 0 {
					t.Fatalf("stopped turn resumed: %+v, %d effects, %d model calls, %v", got, effects, modelRuns, err)
				}
			case "executing":
				if turn.Status != session.Interrupted || turn.Detail != session.UnknownToolOutcome {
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
				if err != nil || !reflect.DeepEqual(got, turn) || effects != 0 {
					t.Fatalf("interrupted replay: %+v, %d effects, %v", got, effects, err)
				}
				verifyTail(t, db, session.Snapshot{SessionID: approvalCommand.SessionID})
			}
		})
	}
}

func verifyAnswerLimit(t *testing.T, db *Store, answered session.Turn) {
	t.Helper()
	ctx := t.Context()
	if answered.Status != session.ApprovalAnswered || answered.Approval == nil || answered.Approval.State != session.Approved ||
		answered.CrashRestarts != session.MaxCrashRestarts {
		t.Fatalf("answered at crash limit: %+v, approval: %+v", answered, answered.Approval)
	}
	snap, err := db.Snapshot(ctx, approvalCommand.SessionID)
	if err != nil {
		t.Fatal(err)
	}
	var prepares, modelRuns int
	tool := session.Tool{Spec: agent.ToolSpec{Name: "record_note"}, Prepare: func(context.Context, session.Command, json.RawMessage) (session.PreparedTool, error) {
		prepares++
		return session.PreparedTool{}, errors.New("tool prepared after crash limit")
	}}
	engine := batchEngine(func(context.Context, agent.RunInput, func(string) error) (agent.RunResult, error) {
		modelRuns++
		return agent.RunResult{}, agent.ErrModel
	})
	d := decision(answered, session.Approved)
	turn, err := session.Decide(ctx, db, engine, d, tool)
	if err != nil || turn.Status != session.Failed || turn.Approval != nil || turn.Detail != "节点多次崩溃，已停止续跑" ||
		turn.CrashRestarts != session.MaxCrashRestarts || prepares != 0 || modelRuns != 0 {
		t.Fatalf("resume beyond crash limit: %+v, %d prepares, %d model runs, %v", turn, prepares, modelRuns, err)
	}
	p, err := db.ReadTools(ctx, approvalCommand)
	if err != nil || p.InFlight || len(p.Steps) != 1 || !reflect.DeepEqual(p.Steps[0].Results, []agent.ToolResult{
		{CallID: "one", Text: "同批工具调用未执行。", IsError: true},
		{CallID: "two", Text: "同批工具调用未执行。", IsError: true},
	}) {
		t.Fatalf("stopped batch results: %+v, %v", p, err)
	}
	if replayed, err := session.Decide(ctx, db, engine, d, tool); err != nil || !reflect.DeepEqual(replayed, turn) || prepares != 0 || modelRuns != 0 {
		t.Fatalf("replayed stopped outcome: %+v, %d prepares, %d model runs, %v", replayed, prepares, modelRuns, err)
	}
	events, err := db.EventsAfter(ctx, d.SessionID, snap.LastSeq)
	if err != nil || len(events) != 1 || events[0].Kind != string(session.Failed) || events[0].Text != turn.Detail {
		t.Fatalf("crash limit transition: %+v, %v", events, err)
	}
	verifyTail(t, db, snap)
	verifyTail(t, db, session.Snapshot{SessionID: d.SessionID})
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
		turn, err := db.Result(ctx, approvalCommand.SessionID, approvalCommand.RequestID)
		if err != nil || (turn.Status != session.WaitingApproval && turn.Status != session.ApprovalAnswered) || turn.Approval == nil {
			t.Fatalf("approval lost on restart: %+v, %v", turn, err)
		}
		d := decision(turn, session.Approved)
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
