package pi

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/lllhr94/clio-go/internal/agent"
	"github.com/lllhr94/clio-go/internal/session"
	"github.com/lllhr94/clio-go/internal/store"
	upstream "github.com/sky-valley/pi/agent"
	"github.com/sky-valley/pi/ai"
)

type scriptedPi struct{ stream upstream.StreamFn }

func (e scriptedPi) Run(ctx context.Context, input agent.RunInput, emit func(string) error) (agent.RunResult, error) {
	return runLoop(ctx, &ai.Model{ID: "mock", Name: "Mock", Api: "mock", Provider: "mock"}, e.stream, input, emit)
}

func TestPiContinuesFromDurableToolResults(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "node.db")
	db, err := store.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	requests := 0
	var firstPrompt []byte
	engine := scriptedPi{stream: func(_ context.Context, model *ai.Model, req ai.TranscriptContext, _ *ai.SimpleStreamOptions) *ai.AssistantMessageEventStream {
		requests++
		for _, message := range req.Messages {
			if user, ok := message.(ai.UserMessage); ok {
				prompt, err := json.Marshal(user)
				if err != nil || user.Timestamp == 0 {
					t.Errorf("invalid stored user prompt: %s, %v", prompt, err)
				}
				if requests == 1 {
					firstPrompt = prompt
				} else if !bytes.Equal(firstPrompt, prompt) {
					t.Errorf("user prompt changed on resume: %s / %s", firstPrompt, prompt)
				}
			}
		}
		text := "我来记录。"
		message := reply(model, text)
		if requests == 1 {
			message.StopReason = ai.StopToolUse
			message.Content = append(message.Content,
				ai.ToolCall{ID: "note", Name: "record_note", Arguments: map[string]any{"text": "example"}},
				ai.ToolCall{ID: "later", Name: "record_note", Arguments: map[string]any{"text": "example"}})
		} else {
			replyNumber := 0
			seenCalls := false
			for _, m := range req.Messages {
				switch m := m.(type) {
				case ai.AssistantMessage:
					seenCalls = len(m.Content) == 3
				case ai.ToolResultMessage:
					replyNumber++
					if !seenCalls || (replyNumber == 1 && (m.ToolCallID != "note" || m.IsError || m.Content[0] != (ai.TextContent{Text: "recorded"}))) ||
						(replyNumber == 2 && (m.ToolCallID != "later" || !m.IsError)) {
						t.Errorf("unexpected tool result %d: %+v", replyNumber, m)
					}
				}
			}
			if replyNumber != 2 {
				t.Errorf("resume sent %d tool results", replyNumber)
			}
			text = "已记录。"
			message = reply(model, text)
		}
		stream := ai.NewAssistantMessageEventStream()
		stream.Push(ai.AssistantMessageEvent{Type: ai.EventStart, Partial: reply(model, "")})
		stream.Push(ai.AssistantMessageEvent{Type: ai.EventTextDelta, Delta: text, Partial: message.Clone()})
		stream.Push(ai.AssistantMessageEvent{Type: ai.EventDone, Reason: message.StopReason, Message: message})
		stream.End()
		return stream
	}}
	var effects int
	tool := session.Tool{
		Spec: agent.ToolSpec{Name: "record_note", Parameters: json.RawMessage(`{"type":"object","properties":{"text":{"type":"string"}},"required":["text"]}`)},
		Prepare: func(context.Context, session.Command, json.RawMessage) (session.PreparedTool, error) {
			return session.PreparedTool{
				Operation: session.Operation{Target: "note", Parameters: `{"text":"example"}`, Specialty: session.Ask, Ceiling: session.Allow},
				Execute:   func(context.Context) (string, error) { effects++; return "recorded", nil },
			}, nil
		},
	}
	c := session.Command{SessionID: "one", RequestID: "request", Prompt: "记一条笔记", TimeZone: "Asia/Shanghai"}
	waiting, err := session.Send(ctx, db, engine, c, tool)
	if err != nil || waiting.Status != session.WaitingApproval || waiting.Reply != "我来记录。" || waiting.Approval == nil || requests != 1 || effects != 0 {
		t.Fatalf("pause: %+v, %d requests, %d effects, %v", waiting, requests, effects, err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := store.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	d := session.Decision{SessionID: c.SessionID, RequestID: c.RequestID, ApprovalID: waiting.Approval.ID, Answer: session.Approved}
	turn, err := session.Decide(ctx, reopened, engine, d, tool)
	if err != nil || turn.Status != session.Completed || turn.Reply != "我来记录。已记录。" || turn.CrashRestarts != 0 || requests != 2 || effects != 1 {
		t.Fatalf("resume: %+v, %d requests, %d effects, %v", turn, requests, effects, err)
	}
}
