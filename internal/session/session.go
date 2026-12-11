package session

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/lllhr94/clio-go/internal/agent"
)

type Command struct{ SessionID, RequestID, Prompt string }

type Status string

const (
	Active      Status = "active"
	Completed   Status = "completed"
	Interrupted Status = "interrupted"
	Failed      Status = "failed"
	Busy        Status = "busy"
)

type Turn struct {
	RequestID string
	Prompt    string
	Reply     string
	Status    Status
	Detail    string `json:",omitempty"`
}

type Event struct {
	SessionID, RequestID string
	Seq                  int64
	Kind                 string
	Text                 string
}

type Snapshot struct {
	SessionID string
	LastSeq   int64
	Turns     []Turn
}

var ErrGap = errors.New("event gap: reload the session snapshot")

// Apply expects ordered deliveries for one session. Overlap is normal on reconnect.
func (s *Snapshot) Apply(e Event) error {
	if e.SessionID != s.SessionID || e.Seq < 1 {
		return ErrGap
	}
	if e.Seq <= s.LastSeq {
		return nil
	}
	if e.Seq != s.LastSeq+1 {
		return ErrGap
	}
	if e.Kind == "started" {
		s.Turns = append(s.Turns, Turn{RequestID: e.RequestID, Prompt: e.Text, Status: Active})
	} else {
		if len(s.Turns) == 0 {
			return ErrGap
		}
		t := &s.Turns[len(s.Turns)-1]
		if t.RequestID != e.RequestID || t.Status != Active {
			return ErrGap
		}
		switch e.Kind {
		case "delta":
			t.Reply += e.Text
		case string(Completed), string(Interrupted), string(Failed):
			t.Status, t.Detail = Status(e.Kind), e.Text
		default:
			return ErrGap
		}
	}
	s.LastSeq = e.Seq
	return nil
}

type Repository interface {
	// A newly accepted command owns the turn until release. Replays have no release function.
	Claim(context.Context, Command) (turn Turn, release func() error, err error)
	Delta(context.Context, Command, string) error
	Finish(context.Context, Command, Status, string) (Turn, error)
	Snapshot(context.Context, string) (Snapshot, error)
	EventsAfter(context.Context, string, int64) ([]Event, error)
}

// CatchUp applies the tail to a client snapshot, or replaces it if that tail was pruned.
func CatchUp(ctx context.Context, repo Repository, s *Snapshot) error {
	events, err := repo.EventsAfter(ctx, s.SessionID, s.LastSeq)
	if err == nil {
		for _, e := range events {
			if err = s.Apply(e); err != nil {
				break
			}
		}
	}
	if errors.Is(err, ErrGap) {
		fresh, readErr := repo.Snapshot(ctx, s.SessionID)
		if readErr == nil {
			*s = fresh
		}
		return readErr
	}
	return err
}

func Send(ctx context.Context, repo Repository, engine agent.Engine, cmd Command) (turn Turn, err error) {
	if strings.TrimSpace(cmd.SessionID) == "" || strings.TrimSpace(cmd.RequestID) == "" || strings.TrimSpace(cmd.Prompt) == "" {
		return Turn{}, errors.New("session, request ID and prompt are required")
	}
	turn, release, err := repo.Claim(ctx, cmd)
	if err != nil || release == nil {
		return turn, err
	}
	defer func() { err = errors.Join(err, release()) }()
	snapshot, err := repo.Snapshot(ctx, cmd.SessionID)
	if err == nil {
		var history []agent.Exchange
		for _, prev := range snapshot.Turns {
			switch prev.Status {
			case Completed:
				history = append(history, agent.Exchange{Prompt: prev.Prompt, Reply: prev.Reply})
			case Interrupted, Failed:
				if prev.Prompt != "" || prev.Reply != "" {
					history = append(history, agent.Exchange{Prompt: prev.Prompt, Reply: prev.Reply, Incomplete: true})
				}
			}
		}
		err = runBatched(ctx, engine, history, cmd.Prompt, func(text string) error {
			return repo.Delta(context.WithoutCancel(ctx), cmd, text)
		})
	} else {
		err = agent.ErrSave
	}
	status, detail := Completed, ""
	if err != nil {
		status, detail = Failed, agent.PublicDetail(err)
		if ctx.Err() != nil {
			status = Interrupted
		}
	}
	// Even a canceled caller leaves a durable terminal outcome. If storage is
	// unavailable, release ownership; recovery preserves the last committed text.
	return repo.Finish(context.WithoutCancel(ctx), cmd, status, detail)
}

// One writer owns the pending batch. A slow commit backpressures the
// producer. Even if the model pauses, the next tick publishes its text.
func runBatched(ctx context.Context, engine agent.Engine, history []agent.Exchange, prompt string, save func(string) error) error {
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	deltas := make(chan string)
	done := make(chan error, 1)
	go func() {
		done <- engine.Run(runCtx, history, prompt, func(text string) error {
			select {
			case deltas <- text:
				return nil
			case <-runCtx.Done():
				return runCtx.Err()
			}
		})
	}()
	ticks := time.NewTicker(100 * time.Millisecond)
	defer ticks.Stop()
	var batch strings.Builder
	flush := func() error {
		if batch.Len() == 0 {
			return nil
		}
		if err := save(batch.String()); err != nil {
			return agent.ErrSave
		}
		batch.Reset()
		return nil
	}
	for {
		select {
		case text := <-deltas:
			batch.WriteString(text)
		case <-ticks.C:
			if err := flush(); err != nil {
				cancel()
				<-done
				return err
			}
		case err := <-done:
			if writeErr := flush(); writeErr != nil {
				return writeErr
			}
			return err
		}
	}
}
