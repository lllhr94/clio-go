package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"

	"github.com/lllhr94/clio-go/internal/session"
)

func readTools(ctx context.Context, db rowReader, c session.Command) (session.ToolProgress, error) {
	var p session.ToolProgress
	var payload []byte
	if err := db.QueryRowContext(ctx, `SELECT tool_progress FROM turns WHERE session=? AND request=?`,
		c.SessionID, c.RequestID).Scan(&payload); err != nil {
		return p, err
	}
	err := json.Unmarshal(payload, &p)
	return p, err
}

func (s *Store) ReadTools(ctx context.Context, c session.Command) (session.ToolProgress, error) {
	return readTools(ctx, s.db, c)
}

func saveTools(ctx context.Context, tx *sql.Tx, c session.Command, p session.ToolProgress, checkpoint bool) error {
	payload, err := json.Marshal(p)
	if err != nil {
		return err
	}
	var id string
	return tx.QueryRowContext(ctx, `UPDATE turns SET tool_progress=?,
		reply_checkpoint=CASE WHEN ? THEN length(CAST(reply AS BLOB)) ELSE reply_checkpoint END
		WHERE session=? AND request=? AND status='active' RETURNING request`,
		string(payload), checkpoint, c.SessionID, c.RequestID).Scan(&id)
}

func (s *Store) SaveTools(ctx context.Context, c session.Command, p session.ToolProgress, checkpoint bool) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		if p.InFlight {
			stopped, err := stopRequested(ctx, tx, c)
			if err != nil {
				return err
			}
			if stopped {
				return session.ErrStopped
			}
		}
		return saveTools(ctx, tx, c, p, checkpoint)
	})
}

func (s *Store) RecordToolFailure(ctx context.Context, c session.Command, p session.ToolProgress, detail string, uncertain bool) (session.Turn, error) {
	var t session.Turn
	err := s.write(ctx, func(tx *sql.Tx) error {
		if err := saveTools(ctx, tx, c, p, false); err != nil {
			return err
		}
		if uncertain {
			var err error
			t, err = finish(ctx, tx, c, session.Active, session.Failed, detail)
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE turns SET detail=? WHERE session=? AND request=?`, detail, c.SessionID, c.RequestID); err != nil {
			return err
		}
		return appendEvent(ctx, tx, c, session.ToolFailedEvent, detail)
	})
	if err != nil {
		return session.Turn{}, err
	}
	return t, nil
}

func (s *Store) Pause(ctx context.Context, c session.Command, pending session.Approval) (session.Turn, error) {
	var t session.Turn
	err := s.write(ctx, func(tx *sql.Tx) error {
		p, err := readTools(ctx, tx, c)
		if err != nil {
			return err
		}
		call, ok := p.NextCall()
		if !ok || p.InFlight || call.ID != pending.CallID || call.Name != pending.Tool {
			return errors.New("approval does not match the pending tool call")
		}
		t, err = waitApproval(ctx, tx, c, pending, session.Active)
		return err
	})
	return t, err
}

func waitApproval(ctx context.Context, tx *sql.Tx, c session.Command, pending session.Approval, from session.Status) (session.Turn, error) {
	stopped, err := stopRequested(ctx, tx, c)
	if err != nil {
		return session.Turn{}, err
	}
	if stopped {
		return finish(ctx, tx, c, from, session.Interrupted, session.ErrStopped.Error())
	}
	pending.ID, pending.State = rand.Text(), session.Pending
	payload, err := json.Marshal(session.ApprovalEvent{Approval: pending, ResetCrashRestarts: true})
	if err != nil {
		return session.Turn{}, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO approvals(session,request,id,payload) VALUES(?,?,?,?)`, c.SessionID, c.RequestID, pending.ID, string(payload))
	if err != nil {
		return session.Turn{}, err
	}
	var id string
	err = tx.QueryRowContext(ctx, `UPDATE turns SET status='waiting_approval',approval_id=?,crash_restarts=0
		WHERE session=? AND request=? AND status=? RETURNING request`, pending.ID, c.SessionID, c.RequestID, from).Scan(&id)
	if err != nil {
		return session.Turn{}, err
	}
	if err := appendEvent(ctx, tx, c, string(session.WaitingApproval), string(payload)); err != nil {
		return session.Turn{}, err
	}
	return result(ctx, tx, c.SessionID, c.RequestID)
}

func (s *Store) ClaimDecision(ctx context.Context, d session.Decision) (session.Turn, func() error, error) {
	return s.claimOwned(ctx, d.SessionID, session.ApprovalAnswered, func(tx *sql.Tx, tryLock func() (bool, error)) (session.Turn, error) {
		return claimDecision(ctx, tx, d, tryLock)
	})
}

func claimDecision(ctx context.Context, tx *sql.Tx, d session.Decision, tryLock func() (bool, error)) (session.Turn, error) {
	c := session.Command{SessionID: d.SessionID, RequestID: d.RequestID}
	var id string
	err := tx.QueryRowContext(ctx, `SELECT id FROM approvals WHERE session=? AND request=? AND id=?`, c.SessionID, c.RequestID, d.ApprovalID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return session.Turn{}, session.ErrApprovalNotFound
	}
	if err != nil {
		return session.Turn{}, err
	}
	t, err := result(ctx, tx, c.SessionID, c.RequestID)
	if err != nil {
		return t, err
	}
	if t.Status != session.Active && (t.Approval == nil || t.Approval.ID != id) {
		return t, nil
	}
	owned, err := tryLock()
	if err != nil {
		return t, err
	}
	if !owned {
		return t, errWait
	}
	switch t.Status {
	case session.Active:
		return finish(ctx, tx, c, session.Active, session.Interrupted, "")
	case session.ApprovalAnswered:
		stopped, err := stopRequested(ctx, tx, c)
		if err != nil {
			return t, err
		}
		if stopped {
			return finish(ctx, tx, c, session.ApprovalAnswered, session.Interrupted, session.ErrStopped.Error())
		}
		if t.CrashRestarts >= session.MaxCrashRestarts {
			return finish(ctx, tx, c, session.ApprovalAnswered, session.Failed, "节点多次崩溃，已停止续跑")
		}
		return t, nil
	case session.WaitingApproval:
		if d.Answer != session.Approved && d.Answer != session.Denied {
			return t, errors.New("invalid approval answer")
		}
		answer := *t.Approval
		answer.State = d.Answer
		// Time spent waiting for an answer has its own restart count.
		_, err := tx.ExecContext(ctx, `UPDATE turns SET status='approval_answered',crash_restarts=0 WHERE session=? AND request=?`, c.SessionID, c.RequestID)
		if err != nil {
			return t, err
		}
		if err := recordApproval(ctx, tx, c, answer, string(session.ApprovalAnswered)); err != nil {
			return t, err
		}
		t.Approval, t.Status, t.CrashRestarts = &answer, session.ApprovalAnswered, 0
		return t, nil
	default:
		return t, errors.New("unexpected turn status for approval")
	}
}

func recordApproval(ctx context.Context, tx *sql.Tx, c session.Command, a session.Approval, kind string) error {
	payload, err := json.Marshal(session.ApprovalEvent{Approval: a, ResetCrashRestarts: kind == string(session.ApprovalAnswered)})
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE approvals SET payload=? WHERE session=? AND request=? AND id=?`, string(payload), c.SessionID, c.RequestID, a.ID)
	if err != nil {
		return err
	}
	return appendEvent(ctx, tx, c, kind, string(payload))
}

func (s *Store) AdvanceApproval(ctx context.Context, c session.Command, advance session.ApprovalAdvance) (session.Turn, error) {
	var t session.Turn
	err := s.write(ctx, func(tx *sql.Tx) error {
		answer, err := result(ctx, tx, c.SessionID, c.RequestID)
		if err != nil {
			return err
		}
		if answer.Status != session.ApprovalAnswered || answer.Approval == nil || answer.Approval.ID != advance.ID {
			return session.ErrApprovalNotFound
		}
		stopped, err := stopRequested(ctx, tx, c)
		if err != nil {
			return err
		}
		if stopped {
			t, err = finish(ctx, tx, c, session.ApprovalAnswered, session.Interrupted, session.ErrStopped.Error())
			return err
		}
		if (advance.Void || advance.Progress.InFlight) && answer.Approval.State != session.Approved {
			return errors.New("tool execution and replacement require the recorded approval")
		}
		if next := advance.Replacement; next != nil && (!advance.Void || next.CallID != answer.Approval.CallID || next.Tool != answer.Approval.Tool) {
			return errors.New("replacement does not match the answered tool call")
		}
		if advance.Void {
			voided := *answer.Approval
			voided.State = session.Voided
			if err := recordApproval(ctx, tx, c, voided, session.ApprovalVoidedEvent); err != nil {
				return err
			}
		}
		if advance.Replacement != nil {
			t, err = waitApproval(ctx, tx, c, *advance.Replacement, session.ApprovalAnswered)
			return err
		}
		payload, err := json.Marshal(advance.Progress)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE turns SET status='active',approval_id=NULL,tool_progress=?
			WHERE session=? AND request=?`, string(payload), c.SessionID, c.RequestID)
		if err != nil {
			return err
		}
		if err := appendEvent(ctx, tx, c, session.ApprovalResumedEvent, advance.ID); err != nil {
			return err
		}
		t, err = result(ctx, tx, c.SessionID, c.RequestID)
		return err
	})
	if err != nil {
		return session.Turn{}, err
	}
	return t, nil
}

// Only the holder of the node's runtime lease calls this. A reader joining
// a live node and a clean close/reopen leave the counters unchanged.
func recoverWaiting(ctx context.Context, tx *sql.Tx) error {
	var running bool
	if err := tx.QueryRowContext(ctx, `SELECT running FROM node_identity`).Scan(&running); err != nil {
		return err
	}
	if !running {
		_, err := tx.ExecContext(ctx, `UPDATE node_identity SET running=1`)
		return err
	}
	rows, err := tx.QueryContext(ctx, `UPDATE turns SET crash_restarts=crash_restarts+1
		WHERE status IN ('waiting_approval','approval_answered') AND crash_restarts<?
		RETURNING session,request,crash_restarts`, session.MaxCrashRestarts)
	if err != nil {
		return err
	}
	defer rows.Close()
	type recovery struct {
		command session.Command
		count   int
	}
	var recovered []recovery
	for rows.Next() {
		var r recovery
		if err := rows.Scan(&r.command.SessionID, &r.command.RequestID, &r.count); err != nil {
			return err
		}
		recovered = append(recovered, r)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for _, r := range recovered {
		if err := appendEvent(ctx, tx, r.command, session.ApprovalRecoveredEvent, strconv.Itoa(r.count)); err != nil {
			return err
		}
	}
	return nil
}
