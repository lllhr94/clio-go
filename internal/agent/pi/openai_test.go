package pi

import (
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
	"github.com/lllhr94/clio-go/internal/session"
	"github.com/lllhr94/clio-go/internal/store"
)

type fixtureKey struct{ loads atomic.Int32 }

func (k *fixtureKey) Load() ([]byte, error) {
	k.loads.Add(1)
	return []byte("fixture-only"), nil
}
func (*fixtureKey) Save([]byte) error { panic("unexpected save") }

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
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil || !payload.Stream || payload.Model != "gpt-5.4-mini" {
			t.Errorf("invalid request: %v", err)
		}
		want := []struct {
			Role    string
			Content any
		}{
			{"user", "一"}, {"assistant", "二"},
			{"user", "没回完的问题"}, {"assistant", "[Incomplete assistant reply]\n半截"},
			{"user", "未收到回复的问题"},
			{"user", []any{map[string]any{"type": "text", "text": "三"}}},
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
	keys := new(fixtureKey)
	engine := openAI{keys: keys, baseURL: server.URL + "/v1"}
	var deltas []string
	history := []agent.Exchange{
		{Prompt: "一", Reply: "二"},
		{Prompt: "没回完的问题", Reply: "半截", Incomplete: true},
		{Prompt: "未收到回复的问题", Incomplete: true},
	}
	_, err := engine.Run(ctx, agent.RunInput{History: history, Prompt: "三"}, func(s string) error {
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
	}{
		{"unauthorized", 401, agent.ErrInvalidKey, "", false}, {"forbidden", 403, agent.ErrForbidden, "", false},
		{"limited", 429, agent.ErrRateLimit, "", false},
		{"offline", 0, agent.ErrNetwork, "", false}, {"truncated", 200, agent.ErrStream, "部分", false},
		{"html", 200, agent.ErrModel, "", true}, {"completed", 200, nil, "部分回复", false},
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
			keys := new(fixtureKey)
			engine := openAI{keys: keys, baseURL: server.URL}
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
			if err != nil || again != turn || keys.loads.Load() != 1 {
				t.Fatalf("replay: %+v %v", again, err)
			}
			want, err := reopened.Snapshot(ctx, "one")
			if err != nil || len(want.Turns) != 1 || want.Turns[0] != turn {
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
