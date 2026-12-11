package store

import (
	"context"
	"database/sql"

	"github.com/lllhr94/clio-go/internal/session"
)

type rowReader interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func result(ctx context.Context, db rowReader, id, request string) (session.Turn, error) {
	var t session.Turn
	err := db.QueryRowContext(ctx, `SELECT request,prompt,reply,status,detail FROM turns
		WHERE session=? AND request=?`, id, request).Scan(&t.RequestID, &t.Prompt, &t.Reply, &t.Status, &t.Detail)
	return t, err
}

// Result lets a caller resolve a timeout, including a command rejected as busy.
func (s *Store) Result(ctx context.Context, id, request string) (session.Turn, error) {
	return result(ctx, s.db, id, request)
}

// A single SELECT sees one SQLite snapshot, including its cursor. Busy command
// receipts never became turns and do not appear in conversation history.
func (s *Store) Snapshot(ctx context.Context, id string) (session.Snapshot, error) {
	snap := session.Snapshot{SessionID: id}
	rows, err := s.db.QueryContext(ctx, `SELECT s.last_seq,t.request,t.prompt,t.reply,t.status,t.detail
		FROM sessions s JOIN turns t ON t.session=s.id AND t.start_seq IS NOT NULL
		WHERE s.id=? ORDER BY t.start_seq`, id)
	if err != nil {
		return snap, err
	}
	defer rows.Close()
	for rows.Next() {
		var t session.Turn
		if err := rows.Scan(&snap.LastSeq, &t.RequestID, &t.Prompt, &t.Reply, &t.Status, &t.Detail); err != nil {
			return snap, err
		}
		snap.Turns = append(snap.Turns, t)
	}
	return snap, rows.Err()
}

func (s *Store) EventsAfter(ctx context.Context, id string, after int64) ([]session.Event, error) {
	if after < 0 {
		return nil, session.ErrGap
	}
	// The LEFT JOIN retains the high water mark even if the whole tail was
	// pruned. Reading it separately would race with both commits and pruning.
	rows, err := s.db.QueryContext(ctx, `SELECT s.last_seq,e.seq,e.request,e.kind,e.text FROM sessions s
		LEFT JOIN events e ON e.session=s.id AND e.seq>? WHERE s.id=? ORDER BY e.seq`, after, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var events []session.Event
	next, last := after, int64(0)
	for rows.Next() {
		var seq sql.NullInt64
		var request, kind, body sql.NullString
		if err := rows.Scan(&last, &seq, &request, &kind, &body); err != nil {
			return nil, err
		}
		if !seq.Valid {
			continue
		}
		next++
		if seq.Int64 != next {
			return nil, session.ErrGap
		}
		events = append(events, session.Event{SessionID: id, Seq: next, RequestID: request.String, Kind: kind.String, Text: body.String})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if next != last {
		return nil, session.ErrGap
	}
	return events, nil
}
