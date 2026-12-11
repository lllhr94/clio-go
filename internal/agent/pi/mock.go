package pi

import (
	"context"

	"github.com/lllhr94/clio-go/internal/agent"
	"github.com/sky-valley/pi/ai"
)

// Mock runs the upstream loop with a deterministic text-only model.
type Mock struct{}

func (Mock) Run(ctx context.Context, input agent.RunInput, emit func(string) error) (agent.RunResult, error) {
	model := &ai.Model{ID: "mock", Name: "Mock", Api: "mock", Provider: "mock"}
	stream := func(_ context.Context, model *ai.Model, req ai.TranscriptContext, _ *ai.SimpleStreamOptions) *ai.AssistantMessageEventStream {
		return mockStream(model, req, input.Prompt)
	}
	return runLoop(ctx, model, stream, input, emit)
}

func mockStream(model *ai.Model, req ai.TranscriptContext, prompt string) *ai.AssistantMessageEventStream {
	s := ai.NewAssistantMessageEventStream()
	if len(req.Messages) == 0 {
		return mockError(s, model)
	}
	user, ok := req.Messages[len(req.Messages)-1].(ai.UserMessage)
	if !ok || len(user.Content) != 1 {
		return mockError(s, model)
	}
	if _, ok := user.Content[0].(ai.TextContent); !ok {
		return mockError(s, model)
	}
	prefix := "收到："
	s.Push(ai.AssistantMessageEvent{Type: ai.EventStart, Partial: reply(model, "")})
	s.Push(ai.AssistantMessageEvent{Type: ai.EventTextDelta, Delta: prefix, Partial: reply(model, prefix)})
	full := reply(model, prefix+prompt)
	s.Push(ai.AssistantMessageEvent{Type: ai.EventTextDelta, Delta: prompt, Partial: full.Clone()})
	s.Push(ai.AssistantMessageEvent{Type: ai.EventDone, Reason: ai.StopStop, Message: full})
	s.End()
	return s
}

func mockError(s *ai.AssistantMessageEventStream, model *ai.Model) *ai.AssistantMessageEventStream {
	msg := reply(model, "")
	msg.StopReason, msg.ErrorMessage = ai.StopError, "mock expects a text prompt"
	s.Push(ai.AssistantMessageEvent{Type: ai.EventError, Reason: ai.StopError, Error: msg})
	s.End()
	return s
}
