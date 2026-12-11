package pi

import (
	"slices"
	"strings"

	"github.com/sky-valley/pi/ai"
)

// Some Chat Completions relays reject adjacent user turns. Coalesce only
// text prompts, keeping tool results at their original positions.
func combineUserText(messages []ai.Message) []ai.Message {
	merged := make([]ai.Message, 0, len(messages))
	for _, m := range messages {
		if n := len(merged); n > 0 {
			a, aOK := userText(merged[n-1])
			b, bOK := userText(m)
			if aOK && bOK {
				merged[n-1] = ai.NewUserText(a+"\n\n"+b, m.(ai.UserMessage).Timestamp)
				continue
			}
		}
		merged = append(merged, m)
	}
	return merged
}

func userText(m ai.Message) (string, bool) {
	user, ok := m.(ai.UserMessage)
	if !ok || len(user.Content) != 1 {
		return "", false
	}
	text, ok := user.Content[0].(ai.TextContent)
	return text.Text, ok
}

func redactToolResults(messages []ai.Message, key string) []ai.Message {
	if key == "" {
		return messages
	}
	redacted := slices.Clone(messages)
	for i, m := range messages {
		if result, ok := m.(ai.ToolResultMessage); ok {
			result.Content = slices.Clone(result.Content)
			for j, block := range result.Content {
				if text, ok := block.(ai.TextContent); ok {
					text.Text = strings.ReplaceAll(text.Text, key, "[REDACTED]")
					result.Content[j] = text
				}
			}
			redacted[i] = result
		}
	}
	return redacted
}

func normalizePayload(custom bool) func(any, *ai.Model) (any, error) {
	return func(payload any, model *ai.Model) (any, error) {
		body, ok := payload.(map[string]any)
		if !ok {
			return payload, nil
		}
		switch model.Api {
		case ai.APIAnthropicMessages:
			// Claude combines consecutive roles server-side. Do this locally
			// for compatible services and keep tool_result blocks first.
			if messages, ok := body["messages"].([]map[string]any); ok {
				// Pi adds cache_control to the last user block. Keep older user
				// text in block form too so only the breakpoint moves.
				for _, message := range messages {
					if text, ok := message["content"].(string); ok && message["role"] == "user" {
						message["content"] = contentBlocks(text)
					}
				}
				body["messages"] = joinUserTurns(messages, "content")
			}
		case ai.APIGoogleGenerativeAI:
			// Gemini expects alternating user/model turns. A user turn can
			// start with function responses followed by the next prompt.
			if contents, ok := body["contents"].([]any); ok {
				messages := make([]map[string]any, 0, len(contents))
				for _, m := range contents {
					message, ok := m.(map[string]any)
					if !ok {
						return payload, nil
					}
					messages = append(messages, message)
				}
				body["contents"] = joinUserTurns(messages, "parts")
			}
		case ai.APIOpenAICompletions:
			if custom {
				// The context window and token limit are unknown. Let the
				// compatible service choose its own output limit.
				delete(body, "max_tokens")
				delete(body, "max_completion_tokens")
			}
		}
		return body, nil
	}
}

func joinUserTurns(messages []map[string]any, field string) []map[string]any {
	merged := make([]map[string]any, 0, len(messages))
	for _, message := range messages {
		if n := len(merged); n > 0 && message["role"] == "user" && merged[n-1]["role"] == "user" {
			previous := merged[n-1]
			left, right := contentBlocks(previous[field]), contentBlocks(message[field])
			if left != nil && right != nil {
				previous[field] = append(left, right...)
				continue
			}
		}
		merged = append(merged, message)
	}
	return merged
}

func contentBlocks(content any) []any {
	switch v := content.(type) {
	case []any:
		return v
	case string:
		return []any{map[string]any{"type": "text", "text": v}}
	default:
		return nil
	}
}
