// Package store persists a node's sessions in SQLite.
package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/gofrs/flock"
	"github.com/lllhr94/clio-go/internal/agent"
	"github.com/lllhr94/clio-go/internal/session"
	_ "modernc.org/sqlite"
)

type Store struct {
	db      *sql.DB
	binding databaseBinding
	nodeID  string
	runtime *flock.Flock
	close   func() error
}

// NodeID selects this database's device-local credentials. The identifier
// is public and stable across renames. A new database gets its own namespace.
func (s *Store) NodeID() string { return s.nodeID }

func (s *Store) DataDir() string { return filepath.Dir(s.binding.path) }

const schema = `
CREATE TABLE sessions(id TEXT PRIMARY KEY, last_seq INTEGER NOT NULL DEFAULT 0);
CREATE TABLE turns(
	session TEXT NOT NULL REFERENCES sessions(id), request TEXT NOT NULL,
	prompt TEXT NOT NULL, reply TEXT NOT NULL DEFAULT '', detail TEXT NOT NULL DEFAULT '',
	status TEXT NOT NULL CHECK(status IN ('active','completed','failed','interrupted','busy')),
	start_seq INTEGER, PRIMARY KEY(session,request), UNIQUE(session,start_seq)
);
CREATE UNIQUE INDEX one_active ON turns(session) WHERE status='active';
CREATE TABLE events(
	session TEXT NOT NULL, seq INTEGER NOT NULL, request TEXT NOT NULL, kind TEXT NOT NULL, text TEXT NOT NULL,
	PRIMARY KEY(session,seq), FOREIGN KEY(session,request) REFERENCES turns(session,request)
);
PRAGMA user_version=1;`

const migrateV2 = `CREATE TABLE node_identity(singleton INTEGER PRIMARY KEY CHECK(singleton=1), id TEXT NOT NULL);
INSERT INTO node_identity VALUES(1, lower(hex(randomblob(16))));
PRAGMA user_version=2;`

// SQLite cannot change an existing CHECK constraint. Rename the old child
// table first, copy both tables, then drop the old child before its parent.
const migrateV3 = `
ALTER TABLE events RENAME TO events_v2;
ALTER TABLE turns RENAME TO turns_v2;
CREATE TABLE turns(
	session TEXT NOT NULL REFERENCES sessions(id), request TEXT NOT NULL,
	prompt TEXT NOT NULL, reply TEXT NOT NULL DEFAULT '', detail TEXT NOT NULL DEFAULT '',
	status TEXT NOT NULL CHECK(status IN ('active','waiting_approval','approval_answered','completed','failed','interrupted','busy')),
	start_seq INTEGER,
	tool_progress TEXT NOT NULL DEFAULT '{}', reply_checkpoint INTEGER NOT NULL DEFAULT 0,
	approval_id TEXT, crash_restarts INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY(session,request), UNIQUE(session,start_seq)
);
CREATE UNIQUE INDEX one_open_turn ON turns(session) WHERE status IN ('active','waiting_approval','approval_answered');
CREATE TABLE events(
	session TEXT NOT NULL, seq INTEGER NOT NULL, request TEXT NOT NULL, kind TEXT NOT NULL, text TEXT NOT NULL,
	PRIMARY KEY(session,seq), FOREIGN KEY(session,request) REFERENCES turns(session,request)
);
INSERT INTO turns(session,request,prompt,reply,detail,status,start_seq)
	SELECT session,request,prompt,reply,detail,status,start_seq FROM turns_v2;
INSERT INTO events SELECT session,seq,request,kind,text FROM events_v2;
DROP TABLE events_v2;
DROP TABLE turns_v2;
CREATE TABLE approvals(
	session TEXT NOT NULL, request TEXT NOT NULL, id TEXT NOT NULL, payload TEXT NOT NULL,
	PRIMARY KEY(session,request,id), FOREIGN KEY(session,request) REFERENCES turns(session,request)
);
ALTER TABLE node_identity ADD COLUMN running INTEGER NOT NULL DEFAULT 0 CHECK(running IN (0,1));
PRAGMA user_version=3;`

const migrateV4 = `
ALTER TABLE turns ADD COLUMN started_at_ms INTEGER;
ALTER TABLE turns ADD COLUMN time_zone TEXT NOT NULL DEFAULT '';
ALTER TABLE turns ADD COLUMN utc_offset_seconds INTEGER;
ALTER TABLE events ADD COLUMN created_at_ms INTEGER;
PRAGMA user_version=4;`

// Every saved tool batch in an old resumable turn came from one model call.
const migrateV5 = `
ALTER TABLE turns ADD COLUMN model_calls INTEGER NOT NULL DEFAULT 0 CHECK(model_calls>=0);
UPDATE turns SET model_calls=coalesce(json_array_length(tool_progress,'$.Steps'),0)
	WHERE status IN ('waiting_approval','approval_answered');
PRAGMA user_version=5;`

const migrateV6 = `
ALTER TABLE turns ADD COLUMN stop_requested INTEGER NOT NULL DEFAULT 0 CHECK(stop_requested IN (0,1));
PRAGMA user_version=6;`

func Open(ctx context.Context, path string) (*Store, error) {
	if path == "" || path == ":memory:" {
		return nil, errors.New("a database file is required")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		binding, err := bindDatabase(ctx, abs)
		if err == nil {
			var s *Store
			s, err = openDatabase(ctx, binding)
			if err == nil {
				return s, nil
			}
		}
		if !errors.Is(err, errFileChanged) {
			return nil, err
		}
		if err := waitForLock(ctx); err != nil {
			return nil, err
		}
	}
}

func openDatabase(ctx context.Context, binding databaseBinding) (*Store, error) {
	uriPath := filepath.ToSlash(binding.path)
	if !strings.HasPrefix(uriPath, "/") {
		uriPath = "/" + uriPath
	}
	u := url.URL{Scheme: "file", Path: uriPath}
	q := u.Query()
	q.Add("_pragma", "busy_timeout(1000)")
	q.Add("_pragma", "journal_mode(WAL)")
	q.Add("_pragma", "foreign_keys(ON)")
	q.Set("_txlock", "immediate")
	q.Set("mode", "rw")
	u.RawQuery = q.Encode()
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return nil, errors.Join(err, binding.lease.Close())
	}
	db.SetMaxOpenConns(1)
	s := &Store{db: db, binding: binding}
	s.close = sync.OnceValue(s.closeDatabase)
	runtimeDir := filepath.Join(binding.lockDir, "runtime")
	if err := os.MkdirAll(runtimeDir, 0o700); err != nil {
		return nil, errors.Join(err, s.Close())
	}
	lease := namespaceLock(runtimeDir)
	leads, err := tryStableLock(ctx, lease, lease.TryLock)
	if err != nil {
		return nil, errors.Join(err, lease.Close(), s.Close())
	}
	if !leads {
		if err := lease.Close(); err != nil {
			return nil, errors.Join(err, s.Close())
		}
	}
	err = s.write(ctx, func(tx *sql.Tx) error {
		if err := binding.check(); err != nil {
			return err
		}
		var version int
		if err := tx.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
			return err
		}
		switch version {
		case 0:
			if _, err := tx.ExecContext(ctx, schema); err != nil {
				return fmt.Errorf("migrate to version 1: %w", err)
			}
			fallthrough
		case 1:
			if _, err := tx.ExecContext(ctx, migrateV2); err != nil {
				return fmt.Errorf("migrate to version 2: %w", err)
			}
			fallthrough
		case 2:
			if _, err := tx.ExecContext(ctx, migrateV3); err != nil {
				return fmt.Errorf("migrate to version 3: %w", err)
			}
			fallthrough
		case 3:
			if _, err := tx.ExecContext(ctx, migrateV4); err != nil {
				return fmt.Errorf("migrate to version 4: %w", err)
			}
			fallthrough
		case 4:
			if _, err := tx.ExecContext(ctx, migrateV5); err != nil {
				return fmt.Errorf("migrate to version 5: %w", err)
			}
			fallthrough
		case 5:
			if _, err := tx.ExecContext(ctx, migrateV6); err != nil {
				return fmt.Errorf("migrate to version 6: %w", err)
			}
		case 6:
		default:
			return fmt.Errorf("unsupported database version %d", version)
		}
		if err := tx.QueryRowContext(ctx, "SELECT id FROM node_identity").Scan(&s.nodeID); err != nil {
			return err
		}
		if err := s.recoverUnowned(ctx, tx); err != nil {
			return err
		}
		if leads {
			if err := recoverWaiting(ctx, tx); err != nil {
				return err
			}
		}
		return binding.check()
	})
	if err != nil {
		return nil, errors.Join(err, lease.Close(), s.Close())
	}
	if leads {
		s.runtime = lease
	}
	return s, nil
}

func (s *Store) Close() error { return s.close() }

func (s *Store) closeDatabase() error {
	var err error
	if s.runtime != nil {
		_, err = s.db.Exec("UPDATE node_identity SET running=0")
		err = errors.Join(err, s.runtime.Close())
	}
	return errors.Join(err, s.db.Close(), s.binding.lease.Close())
}

func (s *Store) write(ctx context.Context, f func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := f(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func appendEvent(ctx context.Context, tx *sql.Tx, c session.Command, kind, text string) error {
	return appendEventAt(ctx, tx, c, kind, text, time.Now().UnixMilli())
}

// appendEventAt allocates the next session-local sequence inside the same write
// transaction as the turn projection. A rolled-back append consumes no cursor.
func appendEventAt(ctx context.Context, tx *sql.Tx, c session.Command, kind, text string, createdAtMS int64) error {
	_, err := tx.ExecContext(ctx, "UPDATE sessions SET last_seq=last_seq+1 WHERE id=?", c.SessionID)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO events(session,seq,request,kind,text,created_at_ms)
		SELECT id,last_seq,?,?,?,? FROM sessions WHERE id=?`, c.RequestID, kind, text, createdAtMS, c.SessionID)
	return err
}

func (s *Store) Delta(ctx context.Context, c session.Command, delta string) error {
	return s.write(ctx, func(tx *sql.Tx) error {
		var id string
		err := tx.QueryRowContext(ctx, `UPDATE turns SET reply=reply||?
			WHERE session=? AND request=? AND status='active' RETURNING request`, delta, c.SessionID, c.RequestID).Scan(&id)
		if err != nil {
			return err
		}
		return appendEvent(ctx, tx, c, "delta", delta)
	})
}

func (s *Store) ReserveModelCall(ctx context.Context, c session.Command) (bool, error) {
	result, err := s.db.ExecContext(ctx, `UPDATE turns SET model_calls=model_calls+1
		WHERE session=? AND request=? AND status='active' AND stop_requested=0 AND model_calls<?`,
		c.SessionID, c.RequestID, agent.DefaultTurnModelCalls)
	if err != nil {
		return false, err
	}
	updated, err := result.RowsAffected()
	return updated == 1, err
}

func finish(ctx context.Context, tx *sql.Tx, c session.Command, from, status session.Status, detail string) (session.Turn, error) {
	switch status {
	case session.Completed, session.Interrupted, session.Failed:
	default:
		return session.Turn{}, errors.New("invalid terminal turn status")
	}
	stopped, err := stopRequested(ctx, tx, c)
	if err != nil {
		return session.Turn{}, err
	}
	if stopped {
		status, detail = session.Interrupted, session.ErrStopped.Error()
	}
	progress, err := readTools(ctx, tx, c)
	if err != nil {
		return session.Turn{}, err
	}
	uncertain := progress.InFlight
	var toolProgress any
	if progress.CloseUnfinished() {
		if status == session.Completed {
			return session.Turn{}, errors.New("cannot complete a turn with unfinished tool calls")
		}
		payload, err := json.Marshal(progress)
		if err != nil {
			return session.Turn{}, err
		}
		toolProgress = string(payload)
	}
	if uncertain {
		detail = strings.TrimSpace(detail + " " + session.UnknownToolOutcome)
	}
	err = tx.QueryRowContext(ctx, `UPDATE turns SET status=?,approval_id=NULL,detail=coalesce(nullif(?,''),detail),
		tool_progress=coalesce(?,tool_progress) WHERE session=? AND request=? AND status=? RETURNING detail`,
		status, detail, toolProgress, c.SessionID, c.RequestID, from).Scan(&detail)
	if err != nil {
		return session.Turn{}, err
	}
	if err := appendEvent(ctx, tx, c, string(status), detail); err != nil {
		return session.Turn{}, err
	}
	return result(ctx, tx, c.SessionID, c.RequestID)
}

func (s *Store) Finish(ctx context.Context, c session.Command, status session.Status, detail string) (session.Turn, error) {
	var t session.Turn
	err := s.write(ctx, func(tx *sql.Tx) error {
		var from session.Status
		err := tx.QueryRowContext(ctx, `SELECT status FROM turns WHERE session=? AND request=?
			AND (status='active' OR (status='approval_answered' AND stop_requested=1))`,
			c.SessionID, c.RequestID).Scan(&from)
		if err != nil {
			return err
		}
		t, err = finish(ctx, tx, c, from, status, detail)
		return err
	})
	return t, err
}
