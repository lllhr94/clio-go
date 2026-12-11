// Package pi adapts the upstream agent loop to the node's Engine interface.
package pi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/lllhr94/clio-go/internal/agent"
	"github.com/lllhr94/clio-go/internal/timeline"
	upstream "github.com/sky-valley/pi/agent"
	"github.com/sky-valley/pi/ai"
)

func runLoop(ctx context.Context, model *ai.Model, stream upstream.StreamFn, input agent.RunInput, emit func(string) error) (agent.RunResult, error) {
	var result agent.RunResult
	var messages []upstream.AgentMessage
	loc := timeline.Location(input.TimeZone)
	var previous *int64
	for _, exchange := range input.History {
		if !exchange.Incomplete || exchange.Prompt != "" {
			messages = append(messages, userPrompt(exchange.Prompt, exchange.StartedAtMS, previous, loc, exchange.UTCOffsetSeconds))
			previous = exchange.StartedAtMS
		}
		var err error
		messages, err = appendSteps(messages, model, exchange.Steps)
		if err != nil {
			return result, err
		}
		if strings.TrimSpace(exchange.Reply) != "" {
			text := exchange.Reply
			if exchange.Incomplete {
				text = "[Incomplete assistant reply]\n" + text
			}
			messages = append(messages, reply(model, text))
		}
	}
	prompt := userPrompt(input.Prompt, input.StartedAtMS, previous, loc, input.UTCOffsetSeconds)
	if len(input.Steps) > 0 {
		var err error
		messages, err = appendSteps(append(messages, prompt), model, input.Steps)
		if err != nil {
			return result, err
		}
	}
	var definitions []upstream.AgentTool
	for _, spec := range input.Tools {
		var schema ai.Schema
		if err := json.Unmarshal(spec.Parameters, &schema); err != nil {
			return result, err
		}
		definitions = append(definitions, upstream.AgentTool{Name: spec.Name, Description: spec.Description, Parameters: &schema})
	}
	var checkpointErr error
	// Send only the UTC offset of the current turn, never the IANA zone name.
	_, offset := time.Now().In(loc).Zone()
	if input.UTCOffsetSeconds != nil {
		offset = *input.UTCOffsetSeconds
	}
	system := fmt.Sprintf("每条用户消息标注发送时的本地时间，当前用户时区为 %s，以最新一条的时间作为现在，回答涉及时间或经过多久时按时间和间隔标注计算，时间未知时如实说明。", timeline.OffsetName(offset))
	a := upstream.NewAgent(upstream.AgentOptions{
		InitialState: &upstream.AgentState{SystemPrompt: system, Model: model, Messages: messages, Tools: definitions}, StreamFn: stream,
		// Pi receives declarations only. Its temporary blocked results are
		// discarded and the node supplies the durable results on Continue.
		BeforeToolCall: func(context.Context, upstream.BeforeToolCallContext) *upstream.BeforeToolCallResult {
			return &upstream.BeforeToolCallResult{Block: true, Terminate: true}
		},
		FinishTurn: func(_ context.Context, turn upstream.AgentTurnContext) upstream.AgentTurnDecision {
			// End after one model response so the session can handle the tool batch.
			result.Paused, checkpointErr = toolBatch(turn.Message)
			return upstream.TurnEnd
		},
	})
	var emitErr error
	a.Subscribe(func(_ context.Context, event upstream.AgentEvent) error {
		if e := event.AssistantMessageEvent; e != nil && e.Type == ai.EventTextDelta && emitErr == nil {
			emitErr = emit(e.Delta)
		}
		return emitErr
	})
	var err error
	if len(input.Steps) == 0 {
		err = a.PromptMessages(ctx, []upstream.AgentMessage{prompt})
	} else {
		err = a.Continue(ctx)
	}
	if emitErr != nil {
		return agent.RunResult{}, emitErr
	}
	if err != nil {
		return agent.RunResult{}, err
	}
	if ctx.Err() != nil {
		return agent.RunResult{}, ctx.Err()
	}
	state := a.State()
	if state.ErrorMessage != "" {
		return agent.RunResult{}, errors.New(state.ErrorMessage)
	}
	return result, checkpointErr
}

func userPrompt(text string, at, previous *int64, loc *time.Location, offset *int) ai.UserMessage {
	var timestamp int64
	if at != nil {
		timestamp = *at
	}
	if offset != nil {
		loc = time.FixedZone("", *offset)
	}
	return ai.NewUserText(timeline.PromptPrefix(at, previous, loc)+text, timestamp)
}

func toolBatch(message *ai.AssistantMessage) (*agent.ToolBatch, error) {
	var batch agent.ToolBatch
	var content strings.Builder
	for _, block := range message.Content {
		switch b := block.(type) {
		case ai.TextContent:
			content.WriteString(b.Text)
		case ai.ToolCall:
			if b.ArgumentsError != "" || message.StopReason != ai.StopToolUse {
				return nil, agent.ErrModel
			}
			args, err := json.Marshal(b.Arguments)
			if err != nil {
				return nil, err
			}
			batch.Calls = append(batch.Calls, agent.ToolCall{ID: b.ID, Name: b.Name, Arguments: args})
		}
	}
	if len(batch.Calls) == 0 {
		return nil, nil
	}
	batch.Text = content.String()
	var err error
	batch.Message, err = json.Marshal(message)
	return &batch, err
}

func appendSteps(messages []upstream.AgentMessage, model *ai.Model, steps []agent.ToolStep) ([]upstream.AgentMessage, error) {
	for _, step := range steps {
		if len(step.Batch.Calls) == 0 || len(step.Results) != len(step.Batch.Calls) {
			return nil, agent.ErrSave
		}
		var message upstream.AgentMessage
		if len(step.Batch.Message) > 0 {
			var err error
			message, err = ai.UnmarshalMessage(step.Batch.Message)
			assistant, ok := message.(ai.AssistantMessage)
			if err != nil || !ok || !matchesCalls(assistant, step.Batch.Calls) {
				return nil, agent.ErrSave
			}
		} else {
			assistant := reply(model, step.Batch.Text)
			assistant.StopReason = ai.StopToolUse
			for _, call := range step.Batch.Calls {
				var args map[string]any
				if err := json.Unmarshal(call.Arguments, &args); err != nil {
					return nil, err
				}
				assistant.Content = append(assistant.Content, ai.ToolCall{ID: call.ID, Name: call.Name, Arguments: args})
			}
			message = assistant
		}
		messages = append(messages, message)
		for i, r := range step.Results {
			call := step.Batch.Calls[i]
			if call.ID != r.CallID {
				return nil, agent.ErrSave
			}
			messages = append(messages, ai.ToolResultMessage{ToolCallID: r.CallID, ToolName: call.Name,
				Content: ai.ContentList{ai.TextContent{Text: r.Text}}, IsError: r.IsError})
		}
	}
	return messages, nil
}

func matchesCalls(message ai.AssistantMessage, calls []agent.ToolCall) bool {
	if message.StopReason != ai.StopToolUse {
		return false
	}
	i := 0
	for _, block := range message.Content {
		if call, ok := block.(ai.ToolCall); ok {
			if i >= len(calls) || call.ID != calls[i].ID || call.Name != calls[i].Name || call.ArgumentsError != "" {
				return false
			}
			i++
		}
	}
	return i == len(calls)
}

func reply(model *ai.Model, text string) *ai.AssistantMessage {
	return &ai.AssistantMessage{Model: model.ID, Api: model.Api, Provider: model.Provider,
		Content: ai.ContentList{ai.TextContent{Text: text}}, StopReason: ai.StopStop}
}
