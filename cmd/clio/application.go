package main

import (
	"context"
	"crypto/rand"
	"maps"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lllhr94/clio-go/internal/localnode"
	"github.com/lllhr94/clio-go/internal/session"
	"github.com/lllhr94/clio-go/internal/store"
	"github.com/lllhr94/clio-go/internal/timeline"
)

const (
	streamPoll = 50 * time.Millisecond
	idlePoll   = time.Second
)

type application struct {
	ctx      context.Context
	node     *localnode.Node
	post     func(func())
	workers  sync.WaitGroup
	demo     bool
	zone     string
	prose    string
	drafts   map[string]string
	jobs     *ui.Signal[map[string]bool]
	stopping *ui.Signal[map[string]string]

	selected *ui.Signal[string]
	snapshot *ui.Signal[session.Snapshot]
	loaded   *ui.Signal[bool]
	sessions *ui.Signal[[]sidebarRow]
	draft    *ui.Signal[string]
	problem  *ui.Signal[string]
	settings *ui.Signal[bool]
	services *ui.Signal[[]localnode.ModelService]
	service  *ui.Signal[string]
	config   *serviceForm

	reading      bool
	nextRefresh  time.Time
	nextSessions time.Time
}

func newApplication(ctx context.Context, node *localnode.Node, demo bool, post func(func())) (*application, error) {
	list, err := node.Sessions(ctx)
	if err != nil {
		return nil, err
	}
	id := rand.Text()
	if len(list) != 0 {
		id = list[0].ID
	}
	a := &application{
		ctx: ctx, node: node, demo: demo, post: post, zone: deviceZone(os.Getenv("TZ"), time.Local.String()),
		drafts: make(map[string]string), jobs: ui.NewSignalFunc(make(map[string]bool), maps.Equal),
		stopping: ui.NewSignalFunc(make(map[string]string), maps.Equal),
		selected: ui.NewSignal(id), snapshot: ui.NewSignalFunc(session.Snapshot{SessionID: id},
			func(x, y session.Snapshot) bool { return x.SessionID == y.SessionID && x.LastSeq == y.LastSeq }),
		loaded: ui.NewSignal(false), draft: ui.NewSignal(""), problem: ui.NewSignal(""),
		sessions: ui.NewSignalFunc(sidebarRows(list, time.Now()), slices.Equal),
		settings: ui.NewSignal(false), services: ui.NewSignalFunc([]localnode.ModelService(nil), slices.Equal),
		service: ui.NewSignal(""), config: newServiceForm(),
	}
	a.reloadServices("")
	return a, nil
}

func deviceZone(env, local string) string {
	for _, name := range []string{env, local} {
		if name == "UTC" || strings.Contains(name, "/") {
			if _, err := time.LoadLocation(name); err == nil {
				return name
			}
		}
	}
	return ""
}

func (a *application) startPolling() {
	a.refresh()
	a.workers.Go(func() {
		ticks := time.NewTicker(streamPoll)
		defer ticks.Stop()
		for {
			select {
			case <-a.ctx.Done():
				return
			case <-ticks.C:
				pumped := make(chan struct{})
				a.post(func() {
					a.refresh()
					close(pumped)
				})
				select {
				case <-a.ctx.Done():
					return
				case <-pumped:
				}
			}
		}
	})
}

// Each fetch owns its copy of the cursor and turn slice until publication on
// the UI thread. A session switch discards results for the previous selection.
func (a *application) refresh() {
	now := time.Now()
	if a.reading || a.ctx.Err() != nil || now.Before(a.nextRefresh) {
		return
	}
	a.reading = true
	a.nextRefresh = now.Add(idlePoll)
	if turnBusy(a.currentTurn()) || a.jobs.Peek()[a.selected.Peek()] {
		a.nextRefresh = now.Add(streamPoll)
	}

	snap := a.snapshot.Peek()
	snap.Turns = slices.Clone(snap.Turns)
	cursor := snap.LastSeq
	readSessions := !now.Before(a.nextSessions)
	a.workers.Go(func() {
		err := a.node.CatchUp(a.ctx, &snap)
		var list []store.SessionSummary
		if err == nil && readSessions {
			list, err = a.node.Sessions(a.ctx)
		}
		a.post(func() {
			a.reading = false
			if err != nil {
				a.problem.Set("无法读取会话，请检查本机存储。")
				return
			}
			if readSessions {
				a.nextSessions = now.Add(idlePoll)
				a.sessions.Set(sidebarRows(list, now))
			}
			if a.selected.Peek() != snap.SessionID {
				a.refresh()
				return
			}
			if cursor != snap.LastSeq {
				a.snapshot.Set(snap)
			}
			a.loaded.Set(true)
			if request := a.stopping.Peek()[snap.SessionID]; request != "" {
				turn := lastTurn(snap)
				if turn.RequestID != request || !turnBusy(turn) {
					a.setStopping(snap.SessionID, "")
				}
			}
		})
	})
}

func (a *application) selectSession(id string) {
	a.settings.Set(false)
	a.config.reset()
	if id == a.selected.Peek() {
		return
	}
	a.drafts[a.selected.Peek()] = a.draft.Peek()
	a.selected.Set(id)
	a.draft.Set(a.drafts[id])
	a.problem.Set("")
	a.snapshot.Set(session.Snapshot{SessionID: id})
	a.loaded.Set(false)
	a.refreshNow()
}

func (a *application) refreshNow() {
	a.nextRefresh = time.Time{}
	a.nextSessions = time.Time{}
	a.refresh()
}

func lastTurn(snap session.Snapshot) session.Turn {
	if len(snap.Turns) == 0 {
		return session.Turn{}
	}
	return snap.Turns[len(snap.Turns)-1]
}

func turnBusy(turn session.Turn) bool {
	switch turn.Status {
	case session.Active, session.WaitingApproval, session.ApprovalAnswered:
		return true
	}
	return false
}

func (a *application) currentTurn() session.Turn { return lastTurn(a.snapshot.Get()) }

func (a *application) working() bool {
	return a.jobs.Get()[a.selected.Get()] || turnBusy(a.currentTurn())
}

func (a *application) canSend() bool {
	return a.loaded.Get() && !a.working() && strings.TrimSpace(a.draft.Get()) != ""
}

func (a *application) send() {
	if !a.canSend() {
		return
	}
	choice := a.modelChoice()
	if !a.demo && (choice.ID == "" || choice.Model == "") {
		a.problem.Set("请先到设置添加并选择一个模型服务。")
		return
	}
	cmd := session.Command{SessionID: a.selected.Peek(), RequestID: rand.Text(), Prompt: a.draft.Peek(), TimeZone: a.zone}
	a.draft.Set("")
	a.action(cmd.SessionID, func() (session.Turn, error) { return a.node.Send(a.ctx, cmd, choice) }, cmd.Prompt)
}

func (a *application) stop() {
	id, turn := a.selected.Peek(), a.currentTurn()
	if !turnBusy(turn) || a.stopping.Peek()[id] != "" {
		return
	}
	a.problem.Set("")
	a.setStopping(id, turn.RequestID)
	a.workers.Go(func() {
		_, err := a.node.Stop(a.ctx, id, turn.RequestID)
		a.post(func() {
			if err != nil {
				a.setStopping(id, "")
				if a.selected.Peek() == id {
					a.problem.Set("停止失败，请重试。")
				}
			}
			a.refreshNow()
		})
	})
}

func (a *application) decide(answer session.ApprovalState) {
	id, turn := a.selected.Peek(), a.currentTurn()
	if a.jobs.Peek()[id] || a.stopping.Peek()[id] != "" || turn.Approval == nil ||
		(turn.Status != session.WaitingApproval && turn.Status != session.ApprovalAnswered) {
		return
	}
	d := session.Decision{SessionID: id, RequestID: turn.RequestID, ApprovalID: turn.Approval.ID, Answer: answer}
	a.action(id, func() (session.Turn, error) { return a.node.Decide(a.ctx, d) }, "")
}

func (a *application) action(id string, run func() (session.Turn, error), prompt string) {
	a.problem.Set("")
	a.setJob(id, true)
	a.refreshNow()
	a.workers.Go(func() {
		turn, err := run()
		a.post(func() {
			a.setJob(id, false)
			if err != nil || turn.Status == session.Busy {
				if a.selected.Peek() == id {
					a.problem.Set("操作未完成，请稍后重试。")
					if turn.RequestID == "" || turn.Status == session.Busy {
						if a.draft.Peek() == "" {
							a.draft.Set(prompt)
						}
					}
				} else if (turn.RequestID == "" || turn.Status == session.Busy) && a.drafts[id] == "" {
					a.drafts[id] = prompt
				}
			}
			a.refreshNow()
		})
	})
}

func (a *application) setJob(id string, running bool) {
	jobs := maps.Clone(a.jobs.Peek())
	if running {
		jobs[id] = true
	} else {
		delete(jobs, id)
	}
	a.jobs.Set(jobs)
}

func (a *application) setStopping(id, request string) {
	stopping := maps.Clone(a.stopping.Peek())
	if request != "" {
		stopping[id] = request
	} else {
		delete(stopping, id)
	}
	a.stopping.Set(stopping)
}

type sidebarRow struct {
	id, title, stamp, group string
}

func sidebarRows(list []store.SessionSummary, now time.Time) []sidebarRow {
	rows := make([]sidebarRow, 0, len(list))
	for _, summary := range list {
		stamp, group := timeline.Relative(summary.LastStartedAtMS, now)
		title, _, _ := strings.Cut(strings.TrimSpace(summary.FirstPrompt), "\n")
		rows = append(rows, sidebarRow{id: summary.ID, title: strings.TrimSpace(title), stamp: stamp, group: group})
	}
	return rows
}
