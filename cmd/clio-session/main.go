// clio-session runs text turns and reopens their durable results.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strconv"
	"strings"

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
	return runNode(ctx, args, out, credentials.Open, readKey)
}

func runNode(ctx context.Context, args []string, out io.Writer, vault func(dataDir, nodeID, instance string) credentials.Store, input func() ([]byte, error)) error {
	usage := errors.New("usage: clio-session providers [TYPE] | key-set [--no-key] DB SERVICE TYPE [BASE_URL] | send [--service SERVICE --model MODEL | --mock] [--timezone IANA] DB SESSION REQUEST TEXT | result DB SESSION REQUEST | stop DB SESSION REQUEST | show DB SESSION [SNAPSHOT.json] | events DB SESSION AFTER")
	if len(args) == 0 {
		return usage
	}
	command := args[0]
	args = args[1:]
	if command == "providers" {
		return listProviders(args, out, usage)
	}
	var mock, keyless bool
	var instance, modelID, timeZone string
	if command == "send" {
		flags := flag.NewFlagSet(command, flag.ContinueOnError)
		flags.SetOutput(io.Discard)
		flags.BoolVar(&mock, "mock", false, "")
		flags.StringVar(&instance, "service", "", "")
		flags.StringVar(&modelID, "model", "", "")
		flags.StringVar(&timeZone, "timezone", "", "")
		if err := flags.Parse(args); err != nil || mock && (instance != "" || modelID != "") {
			return usage
		}
		args = flags.Args()
	}
	if command == "key-set" {
		flags := flag.NewFlagSet(command, flag.ContinueOnError)
		flags.SetOutput(io.Discard)
		flags.BoolVar(&keyless, "no-key", false, "")
		if err := flags.Parse(args); err != nil {
			return usage
		}
		args = flags.Args()
	}
	if len(args) == 0 || args[0] == "" || len(args) > 1 && args[1] == "" {
		return usage
	}
	var record credentials.ModelKey
	var after int64
	switch command {
	case "key-set":
		if len(args) != 3 && len(args) != 4 {
			return usage
		}
		instance = args[1]
		if !credentials.ValidInstance(instance) {
			return errInstanceName
		}
		var baseURL string
		if len(args) == 4 {
			baseURL = args[3]
		}
		var err error
		record, err = pi.Configure(args[2], baseURL)
		if err != nil {
			return err
		}
		if keyless && record.Provider != pi.Compatible {
			return errors.New("只有 OpenAI 兼容模型服务可以选择无密钥（--no-key）。")
		}
		record.Keyless = keyless
	case "send":
		if len(args) != 4 {
			return usage
		}
		if !mock {
			switch {
			case instance == "":
				return agent.ErrNoService
			case !credentials.ValidInstance(instance):
				return errInstanceName
			case strings.TrimSpace(modelID) == "":
				return agent.ErrNoModel
			}
		}
	case "show":
		if len(args) != 2 && len(args) != 3 {
			return usage
		}
	case "result", "stop":
		if len(args) != 3 {
			return usage
		}
	case "events":
		if len(args) != 3 {
			return usage
		}
		var err error
		after, err = strconv.ParseInt(args[2], 10, 64)
		if err != nil || after < 0 {
			return usage
		}
	default:
		return usage
	}
	db, err := store.Open(ctx, args[0])
	if err != nil {
		return err
	}
	defer db.Close()
	enc := json.NewEncoder(out)
	switch command {
	case "key-set":
		if record.Keyless {
			return record.Save(vault(db.DataDir(), db.NodeID(), instance))
		}
		key, err := input()
		defer clear(key)
		if err != nil {
			return errors.New("读取密钥失败，请重新输入。")
		}
		record.Key = bytes.TrimSuffix(bytes.TrimSuffix(key, []byte("\n")), []byte("\r"))
		return record.Save(vault(db.DataDir(), db.NodeID(), instance))
	case "send":
		var engine agent.Engine = pi.Mock{}
		if !mock {
			engine = pi.New(instance, modelID, vault(db.DataDir(), db.NodeID(), instance))
		}
		t, err := session.Send(ctx, db, engine, session.Command{SessionID: args[1], RequestID: args[2], Prompt: args[3], TimeZone: timeZone})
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
		if len(args) == 3 {
			return catchUp(ctx, db, args[1], args[2], enc)
		}
		snap, err := db.Snapshot(ctx, args[1])
		if err != nil {
			return err
		}
		return enc.Encode(snap)
	case "result":
		t, err := db.Result(ctx, args[1], args[2])
		if err != nil {
			return err
		}
		return enc.Encode(t)
	case "stop":
		t, err := session.Stop(ctx, db, args[1], args[2])
		if err != nil {
			return err
		}
		return enc.Encode(t)
	case "events":
		events, err := db.EventsAfter(ctx, args[1], after)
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

var errInstanceName = errors.New("模型服务名称须以小写字母开头，最多 64 个字符，可用小写字母、数字和连字符。")

func listProviders(args []string, out io.Writer, usage error) error {
	var names []string
	switch len(args) {
	case 0:
		names = pi.Providers()
	case 1:
		if args[0] == pi.Compatible {
			_, err := fmt.Fprintln(out, "请在发送时填写兼容服务提供的模型 ID。")
			return err
		}
		names = pi.Models(args[0])
		if len(names) == 0 {
			return agent.ErrUnknownService
		}
	default:
		return usage
	}
	_, err := fmt.Fprintln(out, strings.Join(names, "\n"))
	return err
}

func readKey() ([]byte, error) {
	fd := int(os.Stdin.Fd())
	if term.IsTerminal(fd) {
		fmt.Fprint(os.Stderr, "输入这个节点的模型服务密钥（输入时不显示）：")
		defer fmt.Fprintln(os.Stderr)
		return term.ReadPassword(fd)
	}
	// Allow one extra byte beyond a valid key and its optional CRLF so
	// overlong input cannot be silently stored as a truncated key.
	return io.ReadAll(io.LimitReader(os.Stdin, credentials.MaxKeyBytes+3))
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
