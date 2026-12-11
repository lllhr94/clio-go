package pi

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/lllhr94/clio-go/internal/agent"
	"github.com/lllhr94/clio-go/internal/credentials"
	"github.com/sky-valley/pi/ai"
)

func TestProviderWireHistoryAndToolPairs(t *testing.T) {
	t.Setenv("ANTHROPIC_CUSTOM_HEADERS", "x-api-key: fixture-ambient\nAnthropic-Beta: fixture-ambient\nX-Extra: fixture-ambient")
	t.Setenv("OPENAI_CUSTOM_HEADERS", "Authorization: Bearer fixture-ambient\nX-Extra: fixture-ambient")
	calls := []agent.ToolCall{
		{ID: "call_one", Name: "read_note", Arguments: json.RawMessage(`{"i":1}`)},
		{ID: "call_two", Name: "read_note", Arguments: json.RawMessage(`{"i":2}`)},
	}
	checkpoint := ai.AssistantMessage{Model: "old-model", Api: ai.APIOpenAICompletions, Provider: "openai", StopReason: ai.StopToolUse,
		Content: ai.ContentList{
			ai.ToolCall{ID: calls[0].ID, Name: calls[0].Name, Arguments: map[string]any{"i": 1}},
			ai.ToolCall{ID: calls[1].ID, Name: calls[1].Name, Arguments: map[string]any{"i": 2}},
		}}
	saved, err := json.Marshal(checkpoint)
	if err != nil {
		t.Fatal(err)
	}
	input := agent.RunInput{Prompt: "Continue",
		History: []agent.Exchange{{Prompt: "Interrupted", Incomplete: true}, {
			Prompt: "Read a note", Incomplete: true, Steps: []agent.ToolStep{{
				Batch: agent.ToolBatch{Message: saved, Calls: calls}, Results: []agent.ToolResult{
					{CallID: calls[0].ID, Text: "Contains " + testKey},
					{CallID: calls[1].ID, Text: "Not found", IsError: true},
				},
			}},
		}},
	}
	for _, tc := range []struct {
		provider, model, path, auth string
		api                         ai.Api
		reply                       []string
	}{
		{"deepseek", "deepseek-v4-flash", "/chat/completions", "Authorization", ai.APIOpenAICompletions,
			[]string{`{"choices":[{"index":0,"delta":{"content":"ok"},"finish_reason":"stop"}]}`, `[DONE]`}},
		{"openai", "gpt-5.4-mini", "/responses", "Authorization", ai.APIOpenAIResponses,
			[]string{`{"type":"response.created","response":{"id":"resp_test"}}`,
				`{"type":"response.output_item.added","item":{"type":"message","id":"msg_test"}}`,
				`{"type":"response.content_part.added","part":{"type":"output_text","text":""}}`,
				`{"type":"response.output_text.delta","delta":"ok"}`,
				`{"type":"response.output_item.done","item":{"type":"message","id":"msg_test","content":[{"type":"output_text","text":"ok"}]}}`,
				`{"type":"response.completed","response":{"id":"resp_test","status":"completed"}}`}},
		{"anthropic", "claude-sonnet-4-6", "/v1/messages", "X-Api-Key", ai.APIAnthropicMessages,
			[]string{`{"type":"message_start","message":{"id":"msg_test","usage":{"input_tokens":2,"output_tokens":0}}}`,
				`{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`,
				`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"ok"}}`,
				`{"type":"content_block_stop","index":0}`,
				`{"type":"message_delta","delta":{"stop_reason":"end_turn"}}`, `{"type":"message_stop"}`}},
		{"google", "gemini-3.1-pro-preview", "/models/gemini-3.1-pro-preview:streamGenerateContent", "X-Goog-Api-Key", ai.APIGoogleGenerativeAI,
			[]string{`{"candidates":[{"content":{"parts":[{"text":"ok"}]},"finishReason":"STOP"}]}`}},
		{"radius", "auto", "/messages", "Authorization", ai.APIPiMessages,
			[]string{`{"type":"start"}`, `{"type":"text_start","contentIndex":0}`,
				`{"type":"text_delta","contentIndex":0,"delta":"ok"}`,
				`{"type":"text_end","contentIndex":0,"content":"ok"}`, `{"type":"done","reason":"stop"}`}},
	} {
		t.Run(tc.provider, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				auth := testKey
				if tc.auth == "Authorization" {
					auth = "Bearer " + testKey
				}
				if r.URL.Path != tc.path || r.Header.Get(tc.auth) != auth || r.Header.Get("X-Extra") != "" ||
					strings.Contains(r.Header.Get("Anthropic-Beta"), "fixture-ambient") {
					t.Error("wrong endpoint or request headers")
				}
				if tc.api == ai.APIAnthropicMessages && r.Header.Get("Anthropic-Version") != "2023-06-01" {
					t.Error("missing Anthropic API version")
				}
				body, err := io.ReadAll(r.Body)
				if err != nil || strings.Contains(string(body), testKey) || !strings.Contains(string(body), "[REDACTED]") {
					t.Error("tool output was not redacted", err)
				}
				checkWireOrder(t, tc.api, body)
				w.Header().Set("Content-Type", "text/event-stream")
				for _, frame := range tc.reply {
					if tc.api == ai.APIAnthropicMessages {
						var event struct{ Type string }
						if err := json.Unmarshal([]byte(frame), &event); err != nil {
							t.Error(err)
						}
						fmt.Fprintf(w, "event: %s\n", event.Type)
					}
					fmt.Fprintf(w, "data: %s\n\n", frame)
				}
			}))
			defer server.Close()
			// Exercise each real wire adapter with a local transport endpoint.
			model := &ai.Model{ID: tc.model, Api: tc.api, Provider: tc.provider, MaxTokens: 4096, BaseURL: server.URL}
			endpoint, err := parseEndpoint(server.URL)
			if err != nil {
				t.Fatal(err)
			}
			request := &modelRequest{model: model, key: credentials.ModelKey{Provider: tc.provider, Key: []byte(testKey), Origin: origin(endpoint)}, client: keyedHTTP}
			var reply strings.Builder
			if _, err := request.run(t.Context(), input, func(s string) error { reply.WriteString(s); return nil }); err != nil || reply.String() != "ok" {
				t.Fatal("wire response failed", err)
			}
		})
	}
	if input.History[0].Prompt != "Interrupted" || input.History[1].Steps[0].Results[0].Text != "Contains "+testKey {
		t.Fatal("request normalization changed stored history")
	}
}

type wireTurn struct {
	Role, Type, ToolCallID string
	ToolCallIDChat         string `json:"tool_call_id"`
	CallIDResponses        string `json:"call_id"`
	Content                json.RawMessage
	Parts                  []wireBlock
	ToolCalls              []wireBlock `json:"tool_calls"`
}

type wireBlock struct {
	ID, Type, Text                 string
	ToolUseID                      string `json:"tool_use_id"`
	FunctionCall, FunctionResponse *struct{ ID string }
}

func checkWireOrder(t *testing.T, api ai.Api, body []byte) {
	t.Helper()
	var raw struct {
		Messages, Input, Contents []wireTurn
		Context                   struct{ Messages []wireTurn }
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		t.Error("invalid wire body", err)
		return
	}
	var trace []string
	var want []string
	appendIDs := func(kind string, blocks []wireBlock) {
		for _, b := range blocks {
			trace = append(trace, kind+":"+b.ID)
		}
	}
	switch api {
	case ai.APIOpenAICompletions:
		for _, m := range raw.Messages {
			trace = append(trace, m.Role)
			appendIDs("call", m.ToolCalls)
			if m.Role == "tool" {
				trace = append(trace, "result:"+m.ToolCallIDChat)
			}
		}
		want = []string{"system", "user", "assistant", "call:call_one", "call:call_two", "tool", "result:call_one", "tool", "result:call_two", "user"}
	case ai.APIOpenAIResponses:
		for _, m := range raw.Input {
			if m.Role != "" {
				trace = append(trace, m.Role)
			} else {
				trace = append(trace, m.Type+":"+m.CallIDResponses)
			}
		}
		want = []string{"system", "user", "user", "function_call:call_one", "function_call:call_two", "function_call_output:call_one", "function_call_output:call_two", "user"}
	case ai.APIAnthropicMessages:
		for _, m := range raw.Messages {
			trace = append(trace, m.Role)
			var blocks []wireBlock
			if err := json.Unmarshal(m.Content, &blocks); err != nil {
				t.Error("Anthropic user messages were not combined", err)
				return
			}
			for _, b := range blocks {
				trace = append(trace, b.Type+":"+b.ID+b.ToolUseID+b.Text)
			}
		}
		want = []string{"user", "text:[时间未知] Interrupted", "text:[时间未知] Read a note", "assistant", "tool_use:call_one", "tool_use:call_two", "user", "tool_result:call_one", "tool_result:call_two", "text:[时间未知] Continue"}
	case ai.APIGoogleGenerativeAI:
		for _, m := range raw.Contents {
			trace = append(trace, m.Role)
			for _, b := range m.Parts {
				switch {
				case b.FunctionCall != nil:
					trace = append(trace, "call:"+b.FunctionCall.ID)
				case b.FunctionResponse != nil:
					trace = append(trace, "result:"+b.FunctionResponse.ID)
				default:
					trace = append(trace, "text:"+b.Text)
				}
			}
		}
		want = []string{"user", "text:[时间未知] Interrupted", "text:[时间未知] Read a note", "model", "call:call_one", "call:call_two", "user", "result:call_one", "result:call_two", "text:[时间未知] Continue"}
	case ai.APIPiMessages:
		for _, m := range raw.Context.Messages {
			trace = append(trace, m.Role)
			switch m.Role {
			case "assistant":
				var blocks []wireBlock
				if err := json.Unmarshal(m.Content, &blocks); err != nil {
					t.Error("invalid pi-messages tool calls", err)
					return
				}
				appendIDs("call", blocks)
			case "toolResult":
				trace = append(trace, "result:"+m.ToolCallID)
			}
		}
		want = []string{"system", "user", "assistant", "call:call_one", "call:call_two", "toolResult", "result:call_one", "toolResult", "result:call_two", "user"}
	}
	if !reflect.DeepEqual(trace, want) {
		t.Errorf("wire turn/call order = %v, want %v", trace, want)
	}
}
