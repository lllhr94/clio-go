package pi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/lllhr94/clio-go/internal/agent"
	"github.com/lllhr94/clio-go/internal/credentials"
	"github.com/lllhr94/clio-go/internal/session"
	"github.com/lllhr94/clio-go/internal/store"
	"github.com/sky-valley/pi/ai"
)

type timelineRequest struct {
	System   json.RawMessage
	Messages []json.RawMessage
}

// A real Anthropic adapter with an in-process transport so synctest can
// advance the node clock between HTTP requests.
type timelineModel struct{ requests []timelineRequest }

func (m *timelineModel) Run(ctx context.Context, input agent.RunInput, emit func(string) error) (agent.RunResult, error) {
	const url = "https://timeline.example"
	r := modelRequest{
		model:  &ai.Model{ID: "claude-sonnet-4-6", Api: ai.APIAnthropicMessages, Provider: "anthropic", MaxTokens: 4096, BaseURL: url},
		key:    credentials.ModelKey{Provider: "anthropic", Origin: "https://timeline.example:443", Key: []byte(testKey)},
		client: &http.Client{Transport: m},
	}
	return r.run(ctx, input, emit)
}

func (m *timelineModel) RoundTrip(r *http.Request) (*http.Response, error) {
	defer r.Body.Close()
	var request timelineRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		return nil, err
	}
	m.requests = append(m.requests, request)
	const reply = `event: message_start
data: {"type":"message_start","message":{"id":"msg_test","usage":{"input_tokens":2,"output_tokens":0}}}

event: content_block_start
data: {"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}

event: content_block_delta
data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"好"}}

event: content_block_stop
data: {"type":"content_block_stop","index":0}

event: message_delta
data: {"type":"message_delta","delta":{"stop_reason":"end_turn"}}

event: message_stop
data: {"type":"message_stop"}

`
	return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"text/event-stream"}},
		Body: io.NopCloser(strings.NewReader(reply))}, nil
}

func TestTimelineAnthropicHistoryStable(t *testing.T) {
	t.Setenv("PI_CACHE_RETENTION", "")
	synctest.Test(t, func(t *testing.T) {
		ctx := t.Context()
		db, err := store.Open(ctx, filepath.Join(t.TempDir(), "timeline.db"))
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		model := new(timelineModel)
		send := func(id, zone string) {
			t.Helper()
			now := time.Now().UnixMilli()
			turn, err := session.Send(ctx, db, model, session.Command{SessionID: "one", RequestID: id, Prompt: id, TimeZone: zone})
			if err != nil || turn.Status != session.Completed || turn.Prompt != id || turn.Reply != "好" ||
				turn.StartedAtMS == nil || *turn.StartedAtMS != now {
				t.Fatalf("send %q: %+v, %v", id, turn, err)
			}
		}
		const zone = "Asia/Shanghai"
		time.Sleep(321 * time.Millisecond)
		send("一", zone)
		time.Sleep(72 * time.Hour)
		send("二", zone)
		time.Sleep(72 * time.Hour)
		send("三", zone)
		time.Sleep(time.Minute)
		send("四", zone)
		time.Sleep(time.Minute)
		send("五", "Pacific/Honolulu")

		if len(model.requests) != 5 {
			t.Fatalf("got %d model requests; want 5", len(model.requests))
		}
		third, fourth, fifth := model.requests[2], model.requests[3], model.requests[4]
		if len(third.Messages) != 5 || len(fourth.Messages) != 7 || len(fifth.Messages) != 9 {
			t.Fatalf("unexpected message counts: %d, %d, %d", len(third.Messages), len(fourth.Messages), len(fifth.Messages))
		}
		clock := regexp.MustCompile(`\b\d{2}:\d{2}\b`)
		if !bytes.Equal(third.System, fourth.System) || !bytes.Contains(third.System, []byte("UTC+08:00")) ||
			bytes.Contains(third.System, []byte(zone)) || clock.Match(bytes.ReplaceAll(third.System, []byte("UTC+08:00"), nil)) {
			t.Fatalf("system prompt changed or included a clock: %s / %s", third.System, fourth.System)
		}
		for i, msg := range third.Messages[:4] {
			if !bytes.Equal(msg, fourth.Messages[i]) || !bytes.Equal(msg, fifth.Messages[i]) {
				t.Fatalf("history message %d changed: %s / %s / %s", i, msg, fourth.Messages[i], fifth.Messages[i])
			}
		}
		want := []string{
			"2000-01-01 周六 08:00] 一",
			"2000-01-04 周二 08:00 · 距上条已过 3 天] 二",
			"2000-01-07 周五 08:00 · 距上条已过 3 天] 三",
			"2000-01-07 周五 08:01] 四",
		}
		for i, text := range want {
			cache := ""
			if i == len(want)-1 {
				cache = `"cache_control":{"type":"ephemeral"},`
			}
			expected := `{"content":[{` + cache + `"text":"[` + text + `","type":"text"}],"role":"user"}`
			if got := string(fourth.Messages[2*i]); got != expected {
				t.Fatalf("user message %d = %s; want %s", i, got, expected)
			}
		}
		// The provider moves its breakpoint; the previously current user block
		// keeps the same serialization once that marker is removed.
		oldCurrent := bytes.ReplaceAll(third.Messages[4], []byte(`"cache_control":{"type":"ephemeral"},`), nil)
		if bytes.Equal(oldCurrent, third.Messages[4]) || !bytes.Equal(oldCurrent, fourth.Messages[4]) {
			t.Fatalf("current prompt changed when it became history: %s / %s", third.Messages[4], fourth.Messages[4])
		}
		if !bytes.Contains(fifth.System, []byte("UTC-10:00")) || bytes.Contains(fifth.System, []byte("Honolulu")) ||
			!bytes.Contains(fifth.Messages[8], []byte("[2000-01-06 周四 14:02] 五")) {
			t.Fatalf("new timezone did not apply to the new prompt: %s / %s", fifth.System, fifth.Messages[8])
		}

		events, err := db.EventsAfter(ctx, "one", 0)
		if err != nil || len(events) != 15 {
			t.Fatalf("events: %d, %v", len(events), err)
		}
		for _, event := range events {
			if event.CreatedAtMS == nil {
				t.Fatalf("missing creation time for event %+v", event)
			}
		}
		first := time.Date(2000, 1, 1, 0, 0, 0, 321_000_000, time.UTC).UnixMilli()
		if *events[0].CreatedAtMS != first || events[0].Text != "一" {
			t.Fatalf("stored start event: %+v", events[0])
		}
	})
}
