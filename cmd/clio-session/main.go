// clio-session runs text turns and reopens their durable results.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strconv"

	"github.com/lllhr94/clio-go/internal/agent"
	"github.com/lllhr94/clio-go/internal/agent/pi"
	"github.com/lllhr94/clio-go/internal/credentials"
	"github.com/lllhr94/clio-go/internal/session"
	"github.com/lllhr94/clio-go/internal/store"
	"golang.org/x/term"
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
	return runNode(ctx, args, out, credentials.OpenAI, readKey)
}

func runNode(ctx context.Context, args []string, out io.Writer, vault func(string) credentials.Store, input func() ([]byte, error)) error {
	usage := errors.New("usage: clio-session key-set DB | send [--mock] DB SESSION REQUEST TEXT | result DB SESSION REQUEST | show DB SESSION [SNAPSHOT.json] | events DB SESSION AFTER")
	mock := len(args) >= 2 && args[0] == "send" && args[1] == "--mock"
	if mock {
		args = append([]string{"send"}, args[2:]...)
	}
	if len(args) < 2 || args[1] == "" || (len(args) > 2 && args[2] == "") {
		return usage
	}
	var after int64
	switch args[0] {
	case "key-set":
		if len(args) != 2 {
			return usage
		}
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
	case "key-set":
		key, err := input()
		defer clear(key)
		if err != nil {
			return errors.New("读取密钥失败，请重新输入。")
		}
		key = bytes.TrimSuffix(bytes.TrimSuffix(key, []byte("\n")), []byte("\r"))
		if len(key) == 0 || len(key) > 2560 || bytes.IndexFunc(key, func(r rune) bool { return r < '!' || r > '~' }) >= 0 {
			return errors.New("请输入单行有效密钥。")
		}
		return vault(db.NodeID()).Save(key)
	case "send":
		var engine agent.Engine = pi.Mock{}
		if !mock {
			engine = pi.OpenAI(vault(db.NodeID()))
		}
		t, err := session.Send(ctx, db, engine, session.Command{SessionID: args[2], RequestID: args[3], Prompt: args[4]})
		if err != nil {
			return err
		}
		if err := enc.Encode(t); err != nil {
			return err
		}
		switch t.Status {
		case session.Completed, session.WaitingApproval, session.ApprovalAnswered:
		default:
			if t.Detail != "" {
				return errors.New(t.Detail)
			}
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

func readKey() ([]byte, error) {
	fd := int(os.Stdin.Fd())
	if term.IsTerminal(fd) {
		fmt.Fprint(os.Stderr, "输入此节点的 OpenAI 密钥（输入时不显示）：")
		defer fmt.Fprintln(os.Stderr)
		return term.ReadPassword(fd)
	}
	// Windows generic credentials allow at most 2560 bytes, plus optional CRLF.
	return io.ReadAll(io.LimitReader(os.Stdin, 2563))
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
