package session

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/lllhr94/clio-go/internal/agent"
)

type Command struct {
	SessionID, RequestID, Prompt string
	TimeZone                     string `json:",omitempty"` // optional IANA time zone
}

type Status string

const (
	Active           Status = "active"
	WaitingApproval  Status = "waiting_approval"
	ApprovalAnswered Status = "approval_answered"
	Completed        Status = "completed"
	Interrupted      Status = "interrupted"
	Failed           Status = "failed"
	Busy             Status = "busy"
)

type Turn struct {
	RequestID        string
	Prompt           string
	Reply            string
	Status           Status
	Detail           string    `json:",omitempty"`
	Approval         *Approval `json:",omitempty"`
	CrashRestarts    int       `json:",omitempty"`
	StartedAtMS      *int64    `json:",omitempty"`
	TimeZone         string    `json:",omitempty"`
	UTCOffsetSeconds *int      `json:"-"`
}

type Event struct {
	SessionID, RequestID string
	Seq                  int64
	Kind                 string
	Text                 string
	CreatedAtMS          *int64 `json:",omitempty"`
	TimeZone             string `json:",omitempty"` // set on started events
	UTCOffsetSeconds     *int   `json:"-"`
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
		if len(s.Turns) != 0 {
			switch s.Turns[len(s.Turns)-1].Status {
			case Active, WaitingApproval, ApprovalAnswered:
				return ErrGap
			}
		}
		s.Turns = append(s.Turns, Turn{RequestID: e.RequestID, Prompt: e.Text, Status: Active,
			StartedAtMS: e.CreatedAtMS, TimeZone: e.TimeZone, UTCOffsetSeconds: e.UTCOffsetSeconds})
	} else {
		if len(s.Turns) == 0 {
			return ErrGap
		}
		t := &s.Turns[len(s.Turns)-1]
		if t.RequestID != e.RequestID {
			return ErrGap
		}
		switch e.Kind {
		case "delta":
			if t.Status != Active {
				return ErrGap
			}
			t.Reply += e.Text
		case ToolFailedEvent:
			if t.Status != Active {
				return ErrGap
			}
			t.Detail = e.Text
		case string(Completed), string(Interrupted), string(Failed):
			switch {
			case t.Status == Active:
			case e.Kind == string(Interrupted) && (t.Status == WaitingApproval || t.Status == ApprovalAnswered):
			case e.Kind == string(Failed) && t.Status == ApprovalAnswered:
			default:
				return ErrGap
			}
			t.Status, t.Detail, t.Approval = Status(e.Kind), e.Text, nil
		default:
			if err := t.applyApproval(e); err != nil {
				return err
			}
		}
	}
	s.LastSeq = e.Seq
	return nil
}

const (
	ToolFailedEvent        = "tool_failed"
	ApprovalVoidedEvent    = "approval_voided"
	ApprovalResumedEvent   = "approval_resumed"
	ApprovalRecoveredEvent = "approval_recovered"
)

type ApprovalEvent struct {
	Approval
	ResetCrashRestarts bool `json:",omitempty"`
}

func (t *Turn) applyApproval(e Event) error {
	switch e.Kind {
	case string(WaitingApproval), string(ApprovalAnswered), ApprovalVoidedEvent:
		var a ApprovalEvent
		if err := json.Unmarshal([]byte(e.Text), &a); err != nil || a.ID == "" {
			return ErrGap
		}
		switch e.Kind {
		case string(WaitingApproval):
			if a.State != Pending || (t.Status != Active && (t.Status != ApprovalAnswered || t.Approval == nil || t.Approval.State != Voided)) {
				return ErrGap
			}
			t.Status = WaitingApproval
		case string(ApprovalAnswered):
			if t.Status != WaitingApproval || t.Approval == nil || t.Approval.ID != a.ID || (a.State != Approved && a.State != Denied) {
				return ErrGap
			}
			t.Status = ApprovalAnswered
		case ApprovalVoidedEvent:
			if t.Status != ApprovalAnswered || t.Approval == nil || t.Approval.ID != a.ID || t.Approval.State != Approved || a.State != Voided {
				return ErrGap
			}
		}
		t.Approval = &a.Approval
		if a.ResetCrashRestarts {
			t.CrashRestarts = 0
		}
	case ApprovalResumedEvent:
		if t.Status != ApprovalAnswered || t.Approval == nil || t.Approval.ID != e.Text {
			return ErrGap
		}
		t.Status, t.Approval = Active, nil
	case ApprovalRecoveredEvent:
		count, err := strconv.Atoi(e.Text)
		if err != nil || count != t.CrashRestarts+1 || count > MaxCrashRestarts || (t.Status != WaitingApproval && t.Status != ApprovalAnswered) {
			return ErrGap
		}
		t.CrashRestarts = count
	default:
		return ErrGap
	}
	return nil
}

type Repository interface {
	// A newly accepted command owns the turn until release. Replays have no release function.
	Claim(context.Context, Command) (turn Turn, release func() error, err error)
	Stop(context.Context, string, string) (Turn, error)
	StopRequested(context.Context, Command) (bool, error)
	Delta(context.Context, Command, string) error
	Finish(context.Context, Command, Status, string) (Turn, error)
	History(context.Context, Command) ([]agent.Exchange, error)
	// ReserveModelCall records a model call before dispatch. It returns false at the turn limit.
	ReserveModelCall(context.Context, Command) (bool, error)
	// A new checkpoint also records the boundary in the accumulated reply.
	SaveTools(ctx context.Context, command Command, progress ToolProgress, checkpoint bool) error
	// An uncertain effect commits a terminal turn along with the failure.
	RecordToolFailure(ctx context.Context, command Command, progress ToolProgress, detail string, uncertain bool) (Turn, error)
	ReadTools(context.Context, Command) (ToolProgress, error)
	Pause(context.Context, Command, Approval) (Turn, error)
	// ClaimDecision saves the first answer and owns continuation until release.
	// An undelivered answer can be claimed again with the same approval ID.
	ClaimDecision(context.Context, Decision) (turn Turn, release func() error, err error)
	AdvanceApproval(context.Context, Command, ApprovalAdvance) (Turn, error)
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

func Send(ctx context.Context, repo Repository, engine agent.Engine, cmd Command, tools ...Tool) (turn Turn, err error) {
	if strings.TrimSpace(cmd.SessionID) == "" || strings.TrimSpace(cmd.RequestID) == "" || strings.TrimSpace(cmd.Prompt) == "" {
		return Turn{}, errors.New("session, request ID and prompt are required")
	}
	turn, release, err := repo.Claim(ctx, cmd)
	if err != nil || release == nil {
		return turn, err
	}
	defer func() { err = errors.Join(err, release()) }()
	cmd.TimeZone = turn.TimeZone
	return (turnRunner{repo: repo, engine: engine, cmd: cmd, turn: turn, tools: tools}).run(ctx, ToolProgress{})
}

func (r turnRunner) finish(ctx context.Context, err error) (Turn, error) {
	status, detail := Completed, ""
	if err != nil {
		status, detail = Failed, agent.PublicDetail(err)
		if ctx.Err() != nil {
			status = Interrupted
		}
	}
	// Even a canceled caller leaves a durable terminal outcome. If storage is
	// unavailable, release ownership; recovery preserves the last committed text.
	return r.repo.Finish(context.WithoutCancel(ctx), r.cmd, status, detail)
}

var ErrStopped = errors.New("用户已停止这一轮。")

// Stop requests interruption of exactly the given turn. The returned turn
// can still be active while its owner stops the current operation.
func Stop(ctx context.Context, repo Repository, sessionID, requestID string) (Turn, error) {
	if strings.TrimSpace(sessionID) == "" || strings.TrimSpace(requestID) == "" {
		return Turn{}, errors.New("session and request ID are required")
	}
	return repo.Stop(ctx, sessionID, requestID)
}

func (r turnRunner) checkStop(ctx context.Context) error {
	if ctx.Err() != nil {
		return nil
	}
	stopped, err := r.repo.StopRequested(ctx, r.cmd)
	if stopped {
		return ErrStopped
	}
	if err != nil && ctx.Err() == nil {
		return agent.ErrSave
	}
	return nil
}

const turnPollInterval = 100 * time.Millisecond

// One writer owns the pending batch. A slow commit backpressures the
// producer. Even if the model pauses, the next tick publishes its text.
func runBatched(ctx context.Context, engine agent.Engine, input agent.RunInput, save func(string) error, checkStop func() error) (agent.RunResult, error) {
	runCtx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	deltas := make(chan string)
	type outcome struct {
		result agent.RunResult
		err    error
	}
	done := make(chan outcome, 1)
	go func() {
		result, err := engine.Run(runCtx, input, func(text string) error {
			select {
			case deltas <- text:
				return nil
			case <-runCtx.Done():
				return runCtx.Err()
			}
		})
		done <- outcome{result, err}
	}()
	ticks := time.NewTicker(turnPollInterval)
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
			err := flush()
			if err == nil && checkStop != nil {
				err = checkStop()
			}
			if err != nil {
				cancel(err)
				<-done
				return agent.RunResult{}, err
			}
		case out := <-done:
			if writeErr := flush(); writeErr != nil {
				return agent.RunResult{}, writeErr
			}
			return out.result, out.err
		}
	}
}
