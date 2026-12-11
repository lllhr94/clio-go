package main

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/sky-valley/pi/agent"
	"github.com/sky-valley/pi/ai"
	_ "modernc.org/sqlite"
)

const (
	toolName = "record_note"
	callID   = "note-1"
	note     = "hello from the probe"
	denial   = "user denied approval"
)

func main() {
	if err := run(context.Background(), os.Args[1:], os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// Each database holds one demo conversation and one possible tool effect.
func run(ctx context.Context, args []string, input io.Reader, output io.Writer) error {
	if len(args) != 2 || (args[0] != "start" && args[0] != "resume") || args[1] == "" || args[1] == ":memory:" {
		return errors.New("usage: pi-approval <start|resume> <database-file>")
	}
	db, err := sql.Open("sqlite", args[1])
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	_, err = db.ExecContext(ctx, `
		PRAGMA busy_timeout = 5000;
		CREATE TABLE IF NOT EXISTS turn (
			id INTEGER PRIMARY KEY CHECK (id = 1),
			checkpoint TEXT NOT NULL,
			decision TEXT CHECK (decision IN ('approve', 'deny')),
			note TEXT,
			answer TEXT
		);`)
	if err != nil {
		return err
	}
	if args[0] == "start" {
		if err := start(ctx, db); err != nil {
			return err
		}
	}
	return resume(ctx, db, input, output)
}

func start(ctx context.Context, db *sql.DB) error {
	var saved bool
	var saveErr error
	a := newAgent(nil, noteTool(nil), func(ctx context.Context, c agent.BeforeToolCallContext) *agent.BeforeToolCallResult {
		// The checkpoint ends with the assistant's tool call. Pi's in-memory
		// termination result is discarded so the model never sees a pending
		// approval as a denial.
		var checkpoint []byte
		checkpoint, saveErr = json.Marshal(c.Context.Messages)
		if saveErr == nil {
			_, saveErr = db.ExecContext(ctx, "INSERT INTO turn (id, checkpoint) VALUES (1, ?)", string(checkpoint))
		}
		saved = saveErr == nil
		return &agent.BeforeToolCallResult{Block: true, Terminate: true}
	})
	if err := a.Prompt(ctx, "Record the demo note."); err != nil {
		return err
	}
	if saveErr != nil {
		return fmt.Errorf("save pending approval: %w", saveErr)
	}
	if !saved {
		return errors.New("model did not request approval")
	}
	return nil
}

func resume(ctx context.Context, db *sql.DB, input io.Reader, output io.Writer) error {
	var checkpoint string
	var answer sql.NullString
	err := db.QueryRowContext(ctx, "SELECT checkpoint, answer FROM turn WHERE id = 1").Scan(&checkpoint, &answer)
	if err != nil {
		return fmt.Errorf("load approval: %w", err)
	}
	if answer.Valid {
		_, err := fmt.Fprintln(output, answer.String)
		return err
	}
	messages, assistant, call, err := restore(checkpoint)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(output, "pending: %s %s text=%q (approve/deny)\n", call.ID, call.Name, call.Arguments["text"]); err != nil {
		return err
	}
	scanner := bufio.NewScanner(input)
	if !scanner.Scan() {
		return scanner.Err()
	}
	decision := strings.TrimSpace(scanner.Text())
	if decision != "approve" && decision != "deny" {
		return errors.New("enter approve or deny")
	}
	text, err := decide(ctx, db, decision, messages, assistant, call)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(output, text)
	return err
}

func restore(checkpoint string) ([]agent.AgentMessage, *ai.AssistantMessage, ai.ToolCall, error) {
	var encoded []json.RawMessage
	if err := json.Unmarshal([]byte(checkpoint), &encoded); err != nil {
		return nil, nil, ai.ToolCall{}, err
	}
	messages := make([]agent.AgentMessage, 0, len(encoded))
	for _, raw := range encoded {
		message, err := ai.UnmarshalMessage(raw)
		if err != nil {
			return nil, nil, ai.ToolCall{}, err
		}
		messages = append(messages, message)
	}
	if len(messages) > 0 {
		assistant, ok := messages[len(messages)-1].(ai.AssistantMessage)
		if ok && assistant.StopReason == ai.StopToolUse && len(assistant.Content) == 1 {
			call, ok := assistant.Content[0].(ai.ToolCall)
			if ok && call.ID == callID && call.Name == toolName {
				return messages, &assistant, call, nil
			}
		}
	}
	return nil, nil, ai.ToolCall{}, errors.New("checkpoint is missing the expected tool call")
}

func decide(ctx context.Context, db *sql.DB, decision string, messages []agent.AgentMessage, assistant *ai.AssistantMessage, call ai.ToolCall) (string, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	// The decision, demo tool effect and final reply commit together. A
	// competing decision can only claim the pending row once.
	claim, err := tx.ExecContext(ctx, "UPDATE turn SET decision = ? WHERE id = 1 AND decision IS NULL", decision)
	if err != nil {
		return "", err
	}
	count, err := claim.RowsAffected()
	if err != nil {
		return "", err
	}
	if count != 1 {
		return "", errors.New("approval already decided")
	}
	tool := noteTool(tx)
	aCtx := &agent.AgentContext{Messages: messages, Tools: []agent.AgentTool{tool}}
	gate := func(_ context.Context, _ agent.BeforeToolCallContext) *agent.BeforeToolCallResult {
		if decision == "deny" {
			return &agent.BeforeToolCallResult{Block: true, Reason: denial}
		}
		return nil
	}
	outcome := agent.RunToolCall(ctx, call, agent.RunToolCallOptions{
		Tools:            aCtx.Tools,
		AssistantMessage: assistant,
		Context:          aCtx,
		ToolCallHooks:    agent.ToolCallHooks{BeforeToolCall: gate},
	})
	result := ai.ToolResultMessage{
		ToolCallID: call.ID, ToolName: call.Name, Content: outcome.Result.Content,
		IsError: outcome.IsError, DurationMs: outcome.DurationMs, Timestamp: time.Now().UnixMilli(),
	}
	if outcome.IsError && (decision != "deny" || messageText(result.Content) != denial) {
		return "", fmt.Errorf("tool failed: %s", messageText(result.Content))
	}
	// This model emits a single tool call. Any subsequent call fails closed.
	a := newAgent(append(messages, result), tool, func(context.Context, agent.BeforeToolCallContext) *agent.BeforeToolCallResult {
		return &agent.BeforeToolCallResult{Block: true, Terminate: true}
	})
	if err := a.Continue(ctx); err != nil {
		return "", err
	}
	continued := a.State().Messages
	final, ok := continued[len(continued)-1].(*ai.AssistantMessage)
	if !ok || final.StopReason != ai.StopStop {
		return "", errors.New("model did not finish the turn")
	}
	answer := messageText(final.Content)
	if _, err := tx.ExecContext(ctx, "UPDATE turn SET answer = ? WHERE id = 1", answer); err != nil {
		return "", err
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	return answer, nil
}

func noteTool(tx *sql.Tx) agent.AgentTool {
	return agent.AgentTool{
		Name:        toolName,
		Description: "Save a demo note in SQLite",
		Parameters:  ai.Object(ai.Prop("text", ai.String())),
		Execute: func(ctx context.Context, _ string, args map[string]any, _ agent.ToolUpdateFunc) (agent.AgentToolResult, error) {
			if tx == nil {
				return agent.AgentToolResult{}, errors.New("tool requires a committed approval path")
			}
			text := args["text"].(string)
			_, err := tx.ExecContext(ctx, "UPDATE turn SET note = ? WHERE id = 1", text)
			return agent.AgentToolResult{Content: ai.ContentList{ai.TextContent{Text: text}}}, err
		},
	}
}

func newAgent(messages []agent.AgentMessage, tool agent.AgentTool, gate agent.BeforeToolCallFunc) *agent.Agent {
	return agent.NewAgent(agent.AgentOptions{
		InitialState: &agent.AgentState{
			Model:    &ai.Model{ID: "mock", Name: "Mock", Api: "mock", Provider: "mock"},
			Messages: messages,
			Tools:    []agent.AgentTool{tool},
		},
		StreamFn:       mockStream,
		BeforeToolCall: gate,
	})
}

func mockStream(_ context.Context, model *ai.Model, req ai.TranscriptContext, _ *ai.SimpleStreamOptions) *ai.AssistantMessageEventStream {
	msg := &ai.AssistantMessage{Model: model.ID, Api: model.Api, Provider: model.Provider, Timestamp: time.Now().UnixMilli()}
	last := req.Messages[len(req.Messages)-1]
	switch m := last.(type) {
	case ai.UserMessage:
		msg.StopReason = ai.StopToolUse
		msg.Content = ai.ContentList{ai.ToolCall{ID: callID, Name: toolName, Arguments: map[string]any{"text": note}}}
	case ai.ToolResultMessage:
		msg.StopReason = ai.StopStop
		reply := "recorded: " + messageText(m.Content)
		if m.IsError {
			reply = "denied: " + messageText(m.Content)
		}
		msg.Content = ai.ContentList{ai.TextContent{Text: reply}}
	default:
		msg.StopReason = ai.StopError
		msg.ErrorMessage = "unexpected mock transcript"
	}
	stream := ai.NewAssistantMessageEventStream()
	go func() {
		if msg.StopReason == ai.StopError {
			stream.Push(ai.AssistantMessageEvent{Type: ai.EventError, Reason: msg.StopReason, Error: msg})
		} else {
			stream.Push(ai.AssistantMessageEvent{Type: ai.EventDone, Reason: msg.StopReason, Message: msg})
		}
		stream.End()
	}()
	return stream
}

func messageText(content ai.ContentList) string {
	for _, block := range content {
		if text, ok := block.(ai.TextContent); ok {
			return text.Text
		}
	}
	return ""
}
