package store

import (
	"context"
	"database/sql"
	"errors"

	"github.com/lllhr94/clio-go/internal/session"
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
			_, err = finish(ctx, tx, c, session.Interrupted, "")
			if err := errors.Join(err, release()); err != nil {
				return err
			}
		}
	}
	return nil
}

var errWait = errors.New("waiting for the original command")

func (s *Store) Claim(ctx context.Context, c session.Command) (session.Turn, func() error, error) {
	for {
		var turn session.Turn
		var release func() error
		err := s.write(ctx, func(tx *sql.Tx) error {
			var err error
			turn, err = claim(ctx, tx, c, func() (bool, error) {
				var err error
				release, err = s.tryLock(ctx, c.SessionID)
				return release != nil, err
			})
			return err
		})
		if err == nil && turn.Status == session.Active {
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

	var active string
	err = tx.QueryRowContext(ctx, "SELECT request FROM turns WHERE session=? AND status='active'", c.SessionID).Scan(&active)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return t, err
	}
	owned, err := tryLock()
	if err != nil {
		return t, err
	}
	if !owned {
		if active == "" || active == c.RequestID {
			return t, errWait
		}
		// Remember the rejection too. Retrying after the active turn ends must
		// not silently turn the rejected command into a new model call.
		t = session.Turn{RequestID: c.RequestID, Prompt: c.Prompt, Status: session.Busy}
		_, err = tx.ExecContext(ctx, "INSERT INTO turns(session,request,prompt,status) VALUES(?,?,?,'busy')", c.SessionID, c.RequestID, c.Prompt)
		return t, err
	}
	if active != "" {
		stale := session.Command{SessionID: c.SessionID, RequestID: active}
		t, err = finish(ctx, tx, stale, session.Interrupted, "")
		if err != nil || active == c.RequestID {
			return t, err
		}
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO sessions(id) VALUES(?) ON CONFLICT DO NOTHING", c.SessionID); err != nil {
		return t, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO turns(session,request,prompt,status,start_seq)
		SELECT id,?,?,'active',last_seq+1 FROM sessions WHERE id=?`, c.RequestID, c.Prompt, c.SessionID)
	if err != nil {
		return t, err
	}
	t = session.Turn{RequestID: c.RequestID, Prompt: c.Prompt, Status: session.Active}
	return t, appendEvent(ctx, tx, c, "started", c.Prompt)
}
