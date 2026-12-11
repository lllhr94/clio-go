package pi

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/lllhr94/clio-go/internal/agent"
	"github.com/lllhr94/clio-go/internal/session"
	"github.com/lllhr94/clio-go/internal/store"
	"github.com/sky-valley/pi/ai"
)

func TestTurnModelCallLimit(t *testing.T) {
	const limit = 100
	for _, tc := range []struct {
		name        string
		askAt       int
		finalAnswer bool
	}{
		{name: "repeated tool calls"},
		{name: "last allowed call completes", finalAnswer: true},
		{name: "approval survives restart", askAt: limit - 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			path := filepath.Join(t.TempDir(), "node.db")
			db, err := store.Open(ctx, path)
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()

			var requests, effects int
			engine := scriptedPi{stream: func(_ context.Context, model *ai.Model, _ ai.TranscriptContext, _ *ai.SimpleStreamOptions) *ai.AssistantMessageEventStream {
				requests++
				answer := tc.finalAnswer && requests == limit
				text := "记一条。"
				if answer {
					text = "已完成。"
				}
				message := reply(model, text)
				if !answer && requests <= limit {
					message.StopReason = ai.StopToolUse
					message.Content = append(message.Content, ai.ToolCall{ID: strconv.Itoa(requests), Name: "record_note", Arguments: map[string]any{}})
				}
				stream := ai.NewAssistantMessageEventStream()
				stream.Push(ai.AssistantMessageEvent{Type: ai.EventStart, Partial: reply(model, "")})
				stream.Push(ai.AssistantMessageEvent{Type: ai.EventTextDelta, Delta: text, Partial: message.Clone()})
				stream.Push(ai.AssistantMessageEvent{Type: ai.EventDone, Reason: message.StopReason, Message: message})
				stream.End()
				return stream
			}}
			tool := session.Tool{
				Spec: agent.ToolSpec{Name: "record_note", Parameters: json.RawMessage(`{"type":"object"}`)},
				Prepare: func(context.Context, session.Command, json.RawMessage) (session.PreparedTool, error) {
					level := session.Allow
					if requests == tc.askAt {
						level = session.Ask
					}
					return session.PreparedTool{
						Operation: session.Operation{Target: "note", Specialty: level, Ceiling: session.Allow},
						Execute:   func(context.Context) (string, error) { effects++; return "recorded", nil },
					}, nil
				},
			}
			cmd := session.Command{SessionID: "notes", RequestID: "one", Prompt: "请记笔记"}
			turn, err := session.Send(ctx, db, engine, cmd, tool)
			if tc.askAt != 0 {
				if err != nil || turn.Status != session.WaitingApproval || turn.Approval == nil ||
					requests != tc.askAt || effects != tc.askAt-1 {
					t.Fatalf("pause: %+v, %d requests, %d effects, %v", turn, requests, effects, err)
				}
				if err := db.Close(); err != nil {
					t.Fatal(err)
				}
				db, err = store.Open(ctx, path)
				if err != nil {
					t.Fatal(err)
				}
				defer db.Close()
				turn, err = session.Decide(ctx, db, engine, session.Decision{
					SessionID: cmd.SessionID, RequestID: cmd.RequestID, ApprovalID: turn.Approval.ID, Answer: session.Approved,
				}, tool)
			}
			wantStatus, wantDetail := session.Failed, "这一轮步数超过上限（100 步），已停止"
			wantResults, finalReply := limit, ""
			if tc.finalAnswer {
				wantStatus, wantDetail = session.Completed, ""
				wantResults, finalReply = limit-1, "已完成。"
			}
			if err != nil || turn.Status != wantStatus || turn.Detail != wantDetail || requests != limit || effects != wantResults ||
				turn.Reply != strings.Repeat("记一条。", wantResults)+finalReply {
				t.Fatalf("terminal turn: status=%s detail=%q reply=%q, %d requests, %d effects, error=%v",
					turn.Status, turn.Detail, turn.Reply, requests, effects, err)
			}
			history, err := db.History(ctx, session.Command{SessionID: cmd.SessionID, RequestID: "two"})
			if err != nil || len(history) != 1 || len(history[0].Steps) != wantResults || history[0].Reply != finalReply {
				t.Fatalf("history did not preserve %d tool steps and final reply %q (exchanges=%d, error=%v)", wantResults, finalReply, len(history), err)
			}
			for i, step := range history[0].Steps {
				want := agent.ToolResult{CallID: strconv.Itoa(i + 1), Text: "recorded"}
				if step.Batch.Text != "记一条。" || len(step.Results) != 1 || step.Results[0] != want {
					t.Fatalf("step %d: text=%q, results=%+v", i+1, step.Batch.Text, step.Results)
				}
			}
		})
	}
}
