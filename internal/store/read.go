package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/lllhr94/clio-go/internal/agent"
	"github.com/lllhr94/clio-go/internal/session"
)

type rowReader interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func result(ctx context.Context, db rowReader, id, request string) (session.Turn, error) {
	row := db.QueryRowContext(ctx, `SELECT `+turnFields+` FROM turns t `+joinApproval+` WHERE t.session=? AND t.request=?`, id, request)
	return scanTurn(row)
}

const turnFields = `t.request,t.prompt,t.reply,t.status,t.detail,t.crash_restarts,a.payload,t.started_at_ms,t.time_zone,t.utc_offset_seconds`
const joinApproval = `LEFT JOIN approvals a ON a.session=t.session AND a.request=t.request AND a.id=t.approval_id`

func scanTurn(row interface{ Scan(...any) error }, prefix ...any) (session.Turn, error) {
	var t session.Turn
	var payload sql.NullString
	if err := row.Scan(append(prefix, &t.RequestID, &t.Prompt, &t.Reply, &t.Status, &t.Detail, &t.CrashRestarts, &payload,
		&t.StartedAtMS, &t.TimeZone, &t.UTCOffsetSeconds)...); err != nil {
		return t, err
	}
	if payload.Valid {
		if err := json.Unmarshal([]byte(payload.String), &t.Approval); err != nil {
			return t, err
		}
	}
	return t, nil
}

// Result lets a caller resolve a timeout, including a command rejected as busy.
func (s *Store) Result(ctx context.Context, id, request string) (session.Turn, error) {
	return result(ctx, s.db, id, request)
}

type SessionSummary struct {
	ID, FirstPrompt string
	LastStartedAtMS *int64
}

// Sessions lists conversations by their latest message and keeps legacy
// messages without a timestamp at the end.
func (s *Store) Sessions(ctx context.Context) ([]SessionSummary, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT s.id,
			(SELECT prompt FROM turns WHERE session=s.id AND start_seq IS NOT NULL ORDER BY start_seq LIMIT 1),
			t.started_at_ms
		FROM sessions s JOIN turns t ON t.session=s.id AND t.start_seq=(
			SELECT MAX(start_seq) FROM turns WHERE session=s.id)
		ORDER BY t.started_at_ms DESC, s.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []SessionSummary
	for rows.Next() {
		var item SessionSummary
		if err := rows.Scan(&item.ID, &item.FirstPrompt, &item.LastStartedAtMS); err != nil {
			return nil, err
		}
		list = append(list, item)
	}
	return list, rows.Err()
}

// A single SELECT sees one SQLite snapshot, including its cursor. Busy command
// receipts never became turns and do not appear in conversation history.
func (s *Store) Snapshot(ctx context.Context, id string) (session.Snapshot, error) {
	snap := session.Snapshot{SessionID: id}
	rows, err := s.db.QueryContext(ctx, `SELECT s.last_seq,`+turnFields+`
		FROM sessions s JOIN turns t ON t.session=s.id AND t.start_seq IS NOT NULL `+joinApproval+`
		WHERE s.id=? ORDER BY t.start_seq`, id)
	if err != nil {
		return snap, err
	}
	defer rows.Close()
	for rows.Next() {
		t, err := scanTurn(rows, &snap.LastSeq)
		if err != nil {
			return snap, err
		}
		snap.Turns = append(snap.Turns, t)
	}
	return snap, rows.Err()
}

// History reads the model transcript. The visual reply aggregates all deltas;
// the checkpoint offset separates the final text from preceding tool batches.
func (s *Store) History(ctx context.Context, c session.Command) ([]agent.Exchange, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT prompt,reply,reply_checkpoint,status,tool_progress,started_at_ms,utc_offset_seconds
		FROM turns WHERE session=? AND request<>? AND status IN ('completed','interrupted','failed') ORDER BY start_seq`,
		c.SessionID, c.RequestID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var history []agent.Exchange
	for rows.Next() {
		var exchange agent.Exchange
		var reply string
		var checkpoint int
		var status session.Status
		var payload []byte
		if err := rows.Scan(&exchange.Prompt, &reply, &checkpoint, &status, &payload, &exchange.StartedAtMS, &exchange.UTCOffsetSeconds); err != nil {
			return nil, err
		}
		if checkpoint < 0 || checkpoint > len(reply) {
			return nil, errors.New("invalid reply checkpoint")
		}
		var progress session.ToolProgress
		if err := json.Unmarshal(payload, &progress); err != nil {
			return nil, err
		}
		exchange.Reply, exchange.Incomplete, exchange.Steps = reply[checkpoint:], status != session.Completed, progress.Steps
		if !exchange.Incomplete || exchange.Prompt != "" || exchange.Reply != "" || len(exchange.Steps) > 0 {
			history = append(history, exchange)
		}
	}
	return history, rows.Err()
}

func (s *Store) EventsAfter(ctx context.Context, id string, after int64) ([]session.Event, error) {
	if after < 0 {
		return nil, session.ErrGap
	}
	// The LEFT JOIN retains the high water mark even if the whole tail was
	// pruned. Reading it separately would race with both commits and pruning.
	rows, err := s.db.QueryContext(ctx, `SELECT s.last_seq,e.seq,e.request,e.kind,e.text,e.created_at_ms,COALESCE(t.time_zone,''),t.utc_offset_seconds
		FROM sessions s LEFT JOIN events e ON e.session=s.id AND e.seq>?
		LEFT JOIN turns t ON e.kind='started' AND t.session=e.session AND t.request=e.request
		WHERE s.id=? ORDER BY e.seq`, after, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var events []session.Event
	next, last := after, int64(0)
	for rows.Next() {
		var seq sql.NullInt64
		var request, kind, body sql.NullString
		e := session.Event{SessionID: id}
		if err := rows.Scan(&last, &seq, &request, &kind, &body, &e.CreatedAtMS, &e.TimeZone, &e.UTCOffsetSeconds); err != nil {
			return nil, err
		}
		if !seq.Valid {
			continue
		}
		next++
		if seq.Int64 != next {
			return nil, session.ErrGap
		}
		e.Seq, e.RequestID, e.Kind, e.Text = next, request.String, kind.String, body.String
		events = append(events, e)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if next != last {
		return nil, session.ErrGap
	}
	return events, nil
}
