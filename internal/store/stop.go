package store

import (
	"context"
	"database/sql"
	"errors"

	"github.com/lllhr94/clio-go/internal/session"
)

func (s *Store) Stop(ctx context.Context, id, request string) (session.Turn, error) {
	c := session.Command{SessionID: id, RequestID: request}
	var t session.Turn
	err := s.write(ctx, func(tx *sql.Tx) error {
		var err error
		t, err = result(ctx, tx, id, request)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		switch t.Status {
		case session.Active, session.ApprovalAnswered:
			_, err = tx.ExecContext(ctx, "UPDATE turns SET stop_requested=1 WHERE session=? AND request=? AND stop_requested=0", id, request)
		case session.WaitingApproval:
			t, err = finish(ctx, tx, c, session.WaitingApproval, session.Interrupted, session.ErrStopped.Error())
		}
		return err
	})
	if err != nil {
		return session.Turn{}, err
	}
	return t, nil
}

func (s *Store) StopRequested(ctx context.Context, c session.Command) (bool, error) {
	return stopRequested(ctx, s.db, c)
}

func stopRequested(ctx context.Context, db rowReader, c session.Command) (bool, error) {
	var stopped bool
	err := db.QueryRowContext(ctx, "SELECT stop_requested FROM turns WHERE session=? AND request=?",
		c.SessionID, c.RequestID).Scan(&stopped)
	return stopped, err
}
