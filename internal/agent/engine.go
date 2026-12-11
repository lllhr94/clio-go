// Package agent defines the model-facing boundary of a node.
package agent

import "context"

// Exchange is a terminal turn in transcript order. An incomplete turn may
// contain only the user's prompt or a partial reply.
type Exchange struct {
	Prompt, Reply string
	Incomplete    bool
}

// Engine delivers text in order, stopping when emit fails. Run returns only
// after the last callback. No storage transaction spans a Run.
// Future tools must validate argument types before execution. An external file
// or command effect cannot commit atomically with its SQLite approval (#22).
type Engine interface {
	Run(ctx context.Context, history []Exchange, prompt string, emit func(string) error) error
}
