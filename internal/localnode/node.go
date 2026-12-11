// Package localnode connects a client to the execution code in its own process.
package localnode

import (
	"context"
	"path/filepath"

	"github.com/lllhr94/clio-go/internal/agent"
	"github.com/lllhr94/clio-go/internal/agent/pi"
	"github.com/lllhr94/clio-go/internal/session"
	"github.com/lllhr94/clio-go/internal/store"
)

type Node struct {
	db     *store.Store
	keys   vault
	engine agent.Engine
	tools  []session.Tool
}

// Open uses the real model services unless an in-process engine and its
// tools are supplied, as in the offline demo and integration tests.
func Open(ctx context.Context, dir string, engine agent.Engine, tools ...session.Tool) (*Node, error) {
	db, err := store.Open(ctx, filepath.Join(dir, "clio.db"))
	if err != nil {
		return nil, err
	}
	return &Node{db: db, engine: engine, tools: tools, keys: systemVault{db.DataDir(), db.NodeID()}}, nil
}

func (n *Node) Close() error { return n.db.Close() }

func (n *Node) Send(ctx context.Context, cmd session.Command, choice ModelService) (session.Turn, error) {
	engine := n.engine
	if engine == nil {
		engine = pi.New(choice.ID, choice.Model, n.keys.open(choice.ID))
	}
	return session.Send(ctx, n.db, engine, cmd, n.tools...)
}

func (n *Node) Decide(ctx context.Context, d session.Decision) (session.Turn, error) {
	engine := n.engine
	if engine == nil {
		// This client has no production tools. A previously stored procedure
		// cannot use the client's current model selection as its continuation.
		engine = pi.New("", "", nil)
	}
	return session.Decide(ctx, n.db, engine, d, n.tools...)
}

func (n *Node) Stop(ctx context.Context, id, request string) (session.Turn, error) {
	return session.Stop(ctx, n.db, id, request)
}

func (n *Node) CatchUp(ctx context.Context, snap *session.Snapshot) error {
	return session.CatchUp(ctx, n.db, snap)
}

func (n *Node) Sessions(ctx context.Context) ([]store.SessionSummary, error) {
	return n.db.Sessions(ctx)
}
