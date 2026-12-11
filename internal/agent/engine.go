// Package agent defines the model-facing boundary of a node.
package agent

import (
	"context"
	"encoding/json"
)

// Exchange is a terminal turn in transcript order. An incomplete turn may
// contain only the user's prompt or a partial reply.
type Exchange struct {
	Prompt, Reply string
	Incomplete    bool
	Steps         []ToolStep
}

type ToolSpec struct {
	Name, Description string
	Parameters        json.RawMessage
}

type ToolCall struct {
	ID, Name  string
	Arguments json.RawMessage
}

// ToolBatch is the assistant message at a tool-call boundary, in model order.
type ToolBatch struct {
	Text    string
	Calls   []ToolCall
	Message json.RawMessage `json:",omitempty"` // adapter snapshot, including provider metadata
}

type ToolResult struct {
	CallID  string
	Text    string
	IsError bool
}

type ToolStep struct {
	Batch   ToolBatch
	Results []ToolResult
}

type RunInput struct {
	History []Exchange
	Prompt  string
	Steps   []ToolStep // answered batches in the current turn
	Tools   []ToolSpec
}

type RunResult struct {
	Paused *ToolBatch // the session must handle this batch before calling Run again
}

// Engine delivers text in order and returns after the last callback. The
// execution node handles every tool call before the model can continue.
type Engine interface {
	Run(ctx context.Context, input RunInput, emit func(string) error) (RunResult, error)
}
