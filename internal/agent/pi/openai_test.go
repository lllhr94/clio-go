package pi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/lllhr94/clio-go/internal/agent"
	"github.com/lllhr94/clio-go/internal/credentials"
	"github.com/lllhr94/clio-go/internal/session"
	"github.com/lllhr94/clio-go/internal/store"
)

const testKey = "fixture-only"

type fixtureKey struct {
	loads atomic.Int32
	data  []byte
}

func (k *fixtureKey) Load() ([]byte, error) {
	k.loads.Add(1)
	if len(k.data) == 0 {
		return nil, credentials.ErrMissing
	}
	return bytes.Clone(k.data), nil
}

func (k *fixtureKey) Save(data []byte) error { k.data = bytes.Clone(data); return nil }

func compatibleEngine(t *testing.T, baseURL string) (agent.Engine, *fixtureKey) {
	t.Helper()
	key, err := Configure(Compatible, baseURL)
	if err != nil {
		t.Fatal(err)
	}
	key.Key = []byte(testKey)
	keys := new(fixtureKey)
	if err := key.Save(keys); err != nil {
		t.Fatal(err)
	}
	return New("local", "selected-model", keys), keys
}

func streamText(w http.ResponseWriter, text, reason string) {
	chunk, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{
		"index": 0, "delta": map[string]string{"content": text}, "finish_reason": reason,
	}}})
	fmt.Fprintf(w, "data: %s\n\n", chunk)
	w.(http.Flusher).Flush()
}

func TestOpenAIStreamHistory(t *testing.T) {
	t.Setenv("OPENAI_CUSTOM_HEADERS", "Authorization: Bearer ignored-fixture")
	t.Setenv("OPENAI_ORG_ID", "")
	t.Setenv("OPENAI_PROJECT_ID", "")
	release := make(chan struct{})
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" || r.Method != http.MethodPost || r.Header.Get("Authorization") != "Bearer fixture-only" {
			t.Error("unexpected request endpoint, method or credential")
		}
		var payload struct {
			Model    string
			Stream   bool
			Messages []struct {
				Role    string
				Content any
			}
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil || !payload.Stream || payload.Model != "selected-model" {
			t.Errorf("invalid request: %v", err)
		}
		want := []struct {
			Role    string
			Content any
		}{
			{"system", "每条用户消息标注发送时的本地时间，当前用户时区为 UTC+00:00，以最新一条的时间作为现在，回答涉及时间或经过多久时按时间和间隔标注计算，时间未知时如实说明。"},
			{"user", "[时间未知] 一"}, {"assistant", "二"},
			{"user", "[时间未知] 没回完的问题"}, {"assistant", "[Incomplete assistant reply]\n半截"},
			{"user", "[时间未知] 未收到回复的问题\n\n[时间未知] 三"},
		}
		if !reflect.DeepEqual(payload.Messages, want) {
			t.Errorf("history: %v", payload.Messages)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		streamText(w, "你", "")
		select {
		case <-release:
		case <-r.Context().Done():
			return
		}
		streamText(w, "好", "stop")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer server.Close()
	defer cancel()
	engine, _ := compatibleEngine(t, server.URL+"/v1")
	var deltas []string
	history := []agent.Exchange{
		{Prompt: "一", Reply: "二"},
		{Prompt: "没回完的问题", Reply: "半截", Incomplete: true},
		{Prompt: "未收到回复的问题", Incomplete: true},
	}
	_, err := engine.Run(ctx, agent.RunInput{History: history, Prompt: "三", TimeZone: "UTC"}, func(s string) error {
		if len(deltas) == 0 {
			close(release)
		}
		deltas = append(deltas, s)
		return nil
	})
	if err != nil || !reflect.DeepEqual(deltas, []string{"你", "好"}) {
		t.Fatalf("stream: %q %v", deltas, err)
	}
}

func TestOpenAIFailuresReopenAndReplay(t *testing.T) {
	t.Setenv("OPENAI_CUSTOM_HEADERS", "")
	t.Setenv("OPENAI_ORG_ID", "")
	t.Setenv("OPENAI_PROJECT_ID", "")
	for _, tc := range []struct {
		name   string
		status int
		detail error
		reply  string
		html   bool
		empty  bool
	}{
		{name: "unauthorized", status: 401, detail: agent.ErrInvalidKey}, {name: "forbidden", status: 403, detail: agent.ErrForbidden},
		{name: "limited", status: 429, detail: agent.ErrRateLimit},
		{name: "offline", status: 0, detail: agent.ErrNetwork}, {name: "truncated", status: 200, detail: agent.ErrStream, reply: "部分"},
		{name: "html", status: 200, detail: agent.ErrModel, html: true}, {name: "completed", status: 200, reply: "部分回复"},
		{name: "empty stream", status: 200, detail: agent.ErrModel, empty: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tc.status != 200 {
					w.WriteHeader(tc.status)
					io.WriteString(w, `{"error":{"message":"Authorization: Bearer fixture-only https://example.invalid/?token=fixture-query"}}`)
					return
				}
				if tc.html {
					w.Header().Set("Content-Type", "text/html")
					io.WriteString(w, "<html><body>fixture-proxy</body></html>")
					return
				}
				w.Header().Set("Content-Type", "text/event-stream")
				if tc.empty {
					streamText(w, "", "stop")
					fmt.Fprint(w, "data: [DONE]\n\n")
					return
				}
				streamText(w, "部分", "")
				if tc.detail == nil {
					streamText(w, "回复", "stop")
					fmt.Fprint(w, "data: [DONE]\n\n")
				}
			}))
			t.Cleanup(server.Close)
			if tc.status == 0 {
				server.Close()
			}
			path := filepath.Join(t.TempDir(), "test.db")
			ctx := t.Context()
			db, err := store.Open(ctx, path)
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			engine, keys := compatibleEngine(t, server.URL)
			cmd := session.Command{SessionID: "one", RequestID: "req", Prompt: "问题"}
			turn, err := session.Send(ctx, db, engine, cmd)
			status, detail := session.Completed, ""
			if tc.detail != nil {
				status, detail = session.Failed, tc.detail.Error()
			}
			if err != nil || turn.Status != status || turn.Detail != detail || turn.Reply != tc.reply {
				t.Fatalf("outcome: %+v %v", turn, err)
			}
			for _, file := range []string{path, path + "-wal"} {
				b, err := os.ReadFile(file)
				if err != nil {
					t.Fatal(err)
				}
				if strings.Contains(string(b), "fixture-") {
					t.Fatal("credential or provider body on disk")
				}
			}
			if err := db.Close(); err != nil {
				t.Fatal(err)
			}
			reopened, err := store.Open(ctx, path)
			if err != nil {
				t.Fatal(err)
			}
			defer reopened.Close()
			again, err := session.Send(ctx, reopened, engine, cmd)
			if err != nil || !reflect.DeepEqual(again, turn) || keys.loads.Load() != 1 {
				t.Fatalf("replay: %+v %v", again, err)
			}
			want, err := reopened.Snapshot(ctx, "one")
			if err != nil || len(want.Turns) != 1 || !reflect.DeepEqual(want.Turns[0], turn) {
				t.Fatalf("reopen: %+v %v", want, err)
			}
			snap := session.Snapshot{SessionID: "one"}
			if err := session.CatchUp(ctx, reopened, &snap); err != nil || !reflect.DeepEqual(snap, want) {
				t.Fatalf("catch up: %+v %v", snap, err)
			}
			events, err := reopened.EventsAfter(ctx, "one", 0)
			if err != nil || strings.Contains(fmt.Sprint(events), "fixture-") {
				t.Fatal("credential or raw provider error in events", err)
			}
		})
	}
}

func TestWrappedErrorDetailIsFixed(t *testing.T) {
	err := errors.Join(agent.ErrInvalidKey, errors.New("Authorization: Bearer fixture-only"))
	if agent.PublicDetail(err) != agent.ErrInvalidKey.Error() {
		t.Fatal("leaked wrapped error")
	}
}

func TestCompatibleToolsNeedCompleteCalls(t *testing.T) {
	for _, tc := range []struct {
		name, arguments string
		finished        bool
		wantPause       bool
	}{
		{"complete tool without text", `{"i":1}`, true, true},
		{"truncated arguments", `{"i":`, true, false},
		{"truncated stream", `{"i":1}`, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "text/event-stream")
				fmt.Fprintf(w, `data: {"choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"id":"call_one","type":"function","function":{"name":"read_note","arguments":%q}}]}}]}`+"\n\n", tc.arguments)
				if tc.finished {
					fmt.Fprint(w, `data: {"choices":[{"index":0,"delta":{},"finish_reason":"tool_calls"}]}`+"\n\ndata: [DONE]\n\n")
				}
			}))
			defer server.Close()
			model, _ := compatibleEngine(t, server.URL)
			input := agent.RunInput{Prompt: "Read a note", Tools: []agent.ToolSpec{
				{Name: "read_note", Parameters: json.RawMessage(`{"type":"object","properties":{"i":{"type":"number"}}}`)},
			}}
			result, err := model.Run(t.Context(), input, func(string) error { return nil })
			if tc.wantPause {
				if err != nil || result.Paused == nil || len(result.Paused.Calls) != 1 || result.Paused.Calls[0].ID != "call_one" {
					t.Fatal("complete tool call did not pause", err)
				}
			} else if !errors.Is(err, agent.ErrModel) || result.Paused != nil {
				t.Fatal("incomplete tool call would resume as a complete batch", err)
			}
		})
	}
}
