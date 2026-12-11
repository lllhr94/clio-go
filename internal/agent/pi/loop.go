// Package pi adapts the upstream agent loop to the node's Engine interface.
package pi

import (
	"context"
	"errors"

	"github.com/lllhr94/clio-go/internal/agent"
	upstream "github.com/sky-valley/pi/agent"
	"github.com/sky-valley/pi/ai"
)

func runLoop(ctx context.Context, model *ai.Model, stream upstream.StreamFn, history []agent.Exchange, prompt string, emit func(string) error) error {
	var messages []upstream.AgentMessage
	for _, exchange := range history {
		if !exchange.Incomplete || exchange.Prompt != "" {
			messages = append(messages, ai.NewUserText(exchange.Prompt, 0))
		}
		if !exchange.Incomplete {
			messages = append(messages, reply(model, exchange.Reply))
		} else if exchange.Reply != "" {
			messages = append(messages, reply(model, "[Incomplete assistant reply]\n"+exchange.Reply))
		}
	}
	a := upstream.NewAgent(upstream.AgentOptions{
		InitialState: &upstream.AgentState{Model: model, Messages: messages}, StreamFn: stream,
	})
	var emitErr error
	a.Subscribe(func(_ context.Context, event upstream.AgentEvent) error {
		if e := event.AssistantMessageEvent; e != nil && e.Type == ai.EventTextDelta && emitErr == nil {
			emitErr = emit(e.Delta)
		}
		return emitErr
	})
	err := a.Prompt(ctx, prompt)
	if emitErr != nil {
		return emitErr
	}
	if err != nil {
		return err
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	state := a.State()
	if state.ErrorMessage != "" {
		return errors.New(state.ErrorMessage)
	}
	return nil
}

func reply(model *ai.Model, text string) *ai.AssistantMessage {
	return &ai.AssistantMessage{Model: model.ID, Api: model.Api, Provider: model.Provider,
		Content: ai.ContentList{ai.TextContent{Text: text}}, StopReason: ai.StopStop}
}
