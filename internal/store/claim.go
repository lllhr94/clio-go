package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/lllhr94/clio-go/internal/session"
	"github.com/lllhr94/clio-go/internal/timeline"
)

// Kernel ownership spans model execution and drops even on a hard kill.
func (s *Store) tryLock(ctx context.Context, id string) (func() error, error) {
	release, err := trySessionLock(ctx, s.binding.lockDir, id)
	if err != nil || release == nil {
		return nil, err
	}
	if err := s.binding.check(); err != nil {
		return nil, errors.Join(err, release())
	}
	return release, nil
}

func (s *Store) recoverActive(ctx context.Context, tx *sql.Tx) error {
	rows, err := tx.QueryContext(ctx, "SELECT session,request FROM turns WHERE status='active'")
	if err != nil {
		return err
	}
	var active []session.Command
	for rows.Next() {
		var c session.Command
		if err := rows.Scan(&c.SessionID, &c.RequestID); err != nil {
			rows.Close()
			return err
		}
		active = append(active, c)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for _, c := range active {
		release, err := s.tryLock(ctx, c.SessionID)
		if err != nil {
			return err
		}
		if release != nil {
			_, err = finish(ctx, tx, c, session.Active, session.Interrupted, "")
			if err := errors.Join(err, release()); err != nil {
				return err
			}
		}
	}
	return nil
}

var errWait = errors.New("waiting for the original command")

func (s *Store) Claim(ctx context.Context, c session.Command) (session.Turn, func() error, error) {
	return s.claimOwned(ctx, c.SessionID, session.Active, func(tx *sql.Tx, tryLock func() (bool, error)) (session.Turn, error) {
		return claim(ctx, tx, c, tryLock)
	})
}

func (s *Store) claimOwned(ctx context.Context, id string, ownedStatus session.Status,
	claim func(*sql.Tx, func() (bool, error)) (session.Turn, error)) (session.Turn, func() error, error) {
	for {
		var turn session.Turn
		var release func() error
		err := s.write(ctx, func(tx *sql.Tx) error {
			var err error
			turn, err = claim(tx, func() (bool, error) {
				var err error
				release, err = s.tryLock(ctx, id)
				return release != nil, err
			})
			return err
		})
		if err == nil && turn.Status == ownedStatus {
			return turn, release, nil
		}
		if release != nil {
			if closeErr := release(); closeErr != nil {
				return session.Turn{}, nil, errors.Join(err, closeErr)
			}
		}
		if !errors.Is(err, errWait) {
			return turn, nil, err
		}
		// Recheck the request, not just the lock: a later turn may already own
		// this session when the original one finishes. Never sleep in a transaction.
		if err := waitForLock(ctx); err != nil {
			return session.Turn{}, nil, err
		}
	}
}

func claim(ctx context.Context, tx *sql.Tx, c session.Command, tryLock func() (bool, error)) (session.Turn, error) {
	t, err := result(ctx, tx, c.SessionID, c.RequestID)
	if err == nil {
		if t.Prompt != c.Prompt {
			return t, errors.New("request ID already used for a different prompt")
		}
		if t.Status != session.Active {
			return t, nil
		}
	} else if !errors.Is(err, sql.ErrNoRows) {
		return t, err
	}

	var open string
	var status session.Status
	err = tx.QueryRowContext(ctx, `SELECT request,status FROM turns
		WHERE session=? AND status IN ('active','waiting_approval','approval_answered')`, c.SessionID).Scan(&open, &status)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return t, err
	}
	if status == session.WaitingApproval || status == session.ApprovalAnswered {
		return rejectBusy(ctx, tx, c)
	}
	owned, err := tryLock()
	if err != nil {
		return t, err
	}
	if !owned {
		if open == "" || open == c.RequestID {
			return t, errWait
		}
		// Remember the rejection too. Retrying after the active turn ends must
		// not silently turn the rejected command into a new model call.
		return rejectBusy(ctx, tx, c)
	}
	if open != "" {
		stale := session.Command{SessionID: c.SessionID, RequestID: open}
		t, err = finish(ctx, tx, stale, session.Active, session.Interrupted, "")
		if err != nil || open == c.RequestID {
			return t, err
		}
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO sessions(id) VALUES(?) ON CONFLICT DO NOTHING", c.SessionID); err != nil {
		return t, err
	}
	now := time.Now()
	loc := timeline.Location(c.TimeZone)
	// Keep the original local time even if the node's zone or tzdata changes.
	_, offset := now.In(loc).Zone()
	startedAt, zone := now.UnixMilli(), loc.String()
	_, err = tx.ExecContext(ctx, `INSERT INTO turns(session,request,prompt,status,start_seq,started_at_ms,time_zone,utc_offset_seconds)
		SELECT id,?,?,'active',last_seq+1,?,?,? FROM sessions WHERE id=?`, c.RequestID, c.Prompt, startedAt, zone, offset, c.SessionID)
	if err != nil {
		return t, err
	}
	t = session.Turn{RequestID: c.RequestID, Prompt: c.Prompt, Status: session.Active,
		StartedAtMS: &startedAt, TimeZone: zone, UTCOffsetSeconds: &offset}
	return t, appendEventAt(ctx, tx, c, "started", c.Prompt, startedAt)
}

func rejectBusy(ctx context.Context, tx *sql.Tx, c session.Command) (session.Turn, error) {
	t := session.Turn{RequestID: c.RequestID, Prompt: c.Prompt, Status: session.Busy}
	_, err := tx.ExecContext(ctx, "INSERT INTO turns(session,request,prompt,status) VALUES(?,?,?,'busy')", c.SessionID, c.RequestID, c.Prompt)
	return t, err
}
