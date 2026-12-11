// clio-session runs a node's text-only mock assistant against a database file.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strconv"

	"github.com/lllhr94/clio-go/internal/agent/pi"
	"github.com/lllhr94/clio-go/internal/session"
	"github.com/lllhr94/clio-go/internal/store"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, out io.Writer) error {
	usage := errors.New("usage: clio-session send DB SESSION REQUEST TEXT | result DB SESSION REQUEST | show DB SESSION [SNAPSHOT.json] | events DB SESSION AFTER")
	if len(args) < 3 || args[2] == "" {
		return usage
	}
	var after int64
	switch args[0] {
	case "send":
		if len(args) != 5 {
			return usage
		}
	case "show":
		if len(args) != 3 && len(args) != 4 {
			return usage
		}
	case "result":
		if len(args) != 4 {
			return usage
		}
	case "events":
		if len(args) != 4 {
			return usage
		}
		var err error
		after, err = strconv.ParseInt(args[3], 10, 64)
		if err != nil || after < 0 {
			return usage
		}
	default:
		return usage
	}
	db, err := store.Open(ctx, args[1])
	if err != nil {
		return err
	}
	defer db.Close()
	enc := json.NewEncoder(out)
	switch args[0] {
	case "send":
		t, err := session.Send(ctx, db, pi.Mock{}, session.Command{SessionID: args[2], RequestID: args[3], Prompt: args[4]})
		if err != nil {
			return err
		}
		if err := enc.Encode(t); err != nil {
			return err
		}
		if t.Status != session.Completed {
			return fmt.Errorf("request %s: %s", t.RequestID, t.Status)
		}
	case "show":
		if len(args) == 4 {
			return catchUp(ctx, db, args[2], args[3], enc)
		}
		snap, err := db.Snapshot(ctx, args[2])
		if err != nil {
			return err
		}
		return enc.Encode(snap)
	case "result":
		t, err := db.Result(ctx, args[2], args[3])
		if err != nil {
			return err
		}
		return enc.Encode(t)
	case "events":
		events, err := db.EventsAfter(ctx, args[2], after)
		if err != nil {
			return err
		}
		for _, e := range events {
			if err := enc.Encode(e); err != nil {
				return err
			}
		}
	}
	return nil
}

func catchUp(ctx context.Context, db *store.Store, id, path string, enc *json.Encoder) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var saved session.Snapshot
	if err := json.Unmarshal(data, &saved); err != nil {
		return err
	}
	if saved.SessionID != id {
		return errors.New("snapshot belongs to another session")
	}
	if err := session.CatchUp(ctx, db, &saved); err != nil {
		return err
	}
	return enc.Encode(saved)
}
