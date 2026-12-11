package main

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lllhr94/clio-go/cmd/clio/theme"
	"github.com/lllhr94/clio-go/internal/agent"
	"github.com/lllhr94/clio-go/internal/localnode"
	"github.com/lllhr94/clio-go/internal/session"
	"github.com/lllhr94/clio-go/internal/store"
)

type harness struct {
	*application
	*ui.Tester
	posted chan func()
}

func openHarness(t *testing.T, dir string, demo bool, engine agent.Engine, tools ...session.Tool) *harness {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	n, err := localnode.Open(ctx, dir, engine, tools...)
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	posted := make(chan func(), 16)
	a, err := newApplication(ctx, n, demo, func(f func()) {
		select {
		case posted <- f:
		case <-ctx.Done():
		}
	})
	if err != nil {
		cancel()
		n.Close()
		t.Fatal(err)
	}
	tester := ui.NewTester(a.view, theme.WindowWidth, theme.WindowHeight)
	t.Cleanup(func() {
		cancel()
		a.workers.Wait()
		tester.Close()
		if err := n.Close(); err != nil {
			t.Error(err)
		}
	})
	h := &harness{a, tester, posted}
	h.until(t, func() bool { return h.loaded.Peek() })
	return h
}

func (h *harness) until(t *testing.T, ready func() bool) {
	t.Helper()
	deadline := time.NewTimer(5 * time.Second)
	defer deadline.Stop()
	ticks := time.NewTicker(10 * time.Millisecond)
	defer ticks.Stop()
	for {
		h.Frame()
		if ready() {
			return
		}
		h.refresh()
		select {
		case f := <-h.posted:
			f()
		case <-ticks.C:
		case <-deadline.C:
			t.Fatalf("state did not arrive: turn=%+v, UI=%q", h.currentTurn(), h.Texts())
		}
	}
}

func (h *harness) click(t *testing.T, label string) {
	t.Helper()
	if err := h.Click(label); err != nil {
		t.Fatal(err)
	}
	h.Frame()
}

func (h *harness) typeIn(t *testing.T, label, text string) {
	t.Helper()
	if err := h.Click(label); err != nil {
		t.Fatal(err)
	}
	h.Type(text)
	h.Frame()
}

type hookedEngine func(context.Context, agent.RunInput, func(string) error) (agent.RunResult, error)

func (f hookedEngine) Run(ctx context.Context, in agent.RunInput, emit func(string) error) (agent.RunResult, error) {
	return f(ctx, in, emit)
}

func TestClientSendsStreamsStopsAndReopens(t *testing.T) {
	dir := t.TempDir()
	var id string
	t.Run("send and stop", func(t *testing.T) {
		input := make(chan agent.RunInput, 1)
		engine := hookedEngine(func(ctx context.Context, in agent.RunInput, emit func(string) error) (agent.RunResult, error) {
			input <- in
			if err := emit("流式第一段"); err != nil {
				return agent.RunResult{}, err
			}
			<-ctx.Done()
			return agent.RunResult{}, ctx.Err()
		})
		h := openHarness(t, dir, true, engine)
		h.zone = "Asia/Shanghai"
		id = h.selected.Peek()
		h.typeIn(t, "消息", "测试会话")
		h.click(t, "发送")
		h.until(t, func() bool { return h.currentTurn().Reply == "流式第一段" })
		got := <-input
		if got.TimeZone != "Asia/Shanghai" || got.Prompt != "测试会话" {
			t.Fatalf("engine input: %+v", got)
		}
		h.typeIn(t, "消息", "忙时保留的草稿")
		if _, ok := h.Find("发送"); ok {
			t.Fatal("send button available during an active turn")
		}
		h.click(t, "停止")
		h.until(t, func() bool { return h.currentTurn().Status == session.Interrupted })
		if turn := h.currentTurn(); turn.Detail != session.ErrStopped.Error() || turn.Reply != "流式第一段" {
			t.Fatalf("stopped turn: %+v", turn)
		}
		if h.draft.Peek() != "忙时保留的草稿" || len(h.snapshot.Peek().Turns) != 1 {
			t.Fatal("stop changed the draft or queued a second turn")
		}
	})
	t.Run("reopen", func(t *testing.T) {
		h := openHarness(t, dir, true, demoEngine{})
		if rows := h.sessions.Peek(); len(rows) != 1 || rows[0].id != id || rows[0].group != "today" || rows[0].stamp == "" {
			t.Fatalf("sidebar after reopen: %+v", rows)
		}
		if turn := h.currentTurn(); turn.Reply != "流式第一段" || turn.Status != session.Interrupted {
			t.Fatalf("turn after reopen: %+v", turn)
		}
	})
}

func TestClientApprovalAfterReopen(t *testing.T) {
	for _, test := range []struct{ button, reply string }{
		{"批准", "已批准，演示操作已完成。"},
		{"拒绝", "用户拒绝了审批，工具未执行。"},
	} {
		t.Run(test.button, func(t *testing.T) {
			dir := t.TempDir()
			t.Run("pause", func(t *testing.T) {
				h := openHarness(t, dir, true, demoEngine{}, demoApproval())
				h.typeIn(t, "消息", demoPrompt)
				h.click(t, "发送")
				h.until(t, func() bool {
					return h.currentTurn().Status == session.WaitingApproval && !h.jobs.Peek()[h.selected.Peek()]
				})
			})
			t.Run("answer", func(t *testing.T) {
				h := openHarness(t, dir, true, demoEngine{}, demoApproval())
				if _, ok := h.Find("显示一条演示消息"); !ok {
					t.Fatalf("approval target missing from UI: %q", h.Texts())
				}
				h.click(t, test.button)
				h.until(t, func() bool { return h.currentTurn().Status == session.Completed })
				if turn := h.currentTurn(); turn.Reply != test.reply || turn.Approval != nil {
					t.Fatalf("resolved turn: %+v", turn)
				}
			})
		})
	}
}

func TestSidebarLabelsAndDeviceZone(t *testing.T) {
	now := time.Date(2026, time.December, 11, 12, 30, 0, 0, time.FixedZone("Local", 8*60*60))
	today, yesterday := now.Add(-5*time.Minute).UnixMilli(), now.AddDate(0, 0, -1).UnixMilli()
	rows := sidebarRows([]store.SessionSummary{
		{ID: "a", FirstPrompt: " 第一行\n第二行", LastStartedAtMS: &today},
		{ID: "b", FirstPrompt: "昨天", LastStartedAtMS: &yesterday},
		{ID: "c", FirstPrompt: "旧会话"},
	}, now)
	want := []sidebarRow{{"a", "第一行", "5 分钟前", "today"}, {"b", "昨天", "昨天", "yesterday"}, {"c", "旧会话", "时间未知", "earlier"}}
	if !slices.Equal(rows, want) {
		t.Fatalf("sidebar rows: %+v", rows)
	}
	for _, test := range []struct{ env, local, want string }{
		{"Asia/Shanghai", "Local", "Asia/Shanghai"},
		{"", "America/New_York", "America/New_York"},
		{"invalid/zone", "China Standard Time", ""},
	} {
		if got := deviceZone(test.env, test.local); got != test.want {
			t.Errorf("deviceZone(%q, %q) = %q", test.env, test.local, got)
		}
	}
}

func visibleContains(h *harness, text string) bool {
	return slices.ContainsFunc(h.Texts(), func(item string) bool { return strings.Contains(item, text) })
}
