// Package store persists a node's sessions in SQLite.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"

	"github.com/lllhr94/clio-go/internal/session"
	_ "modernc.org/sqlite"
)

type Store struct {
	db      *sql.DB
	binding databaseBinding
	nodeID  string
}

// NodeID selects this database's device-local credentials. The identifier
// is public and stable across renames. A new database gets its own namespace.
func (s *Store) NodeID() string { return s.nodeID }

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
			if _, err := tx.ExecContext(ctx, `CREATE TABLE node_identity(singleton INTEGER PRIMARY KEY CHECK(singleton=1), id TEXT NOT NULL);
				INSERT INTO node_identity VALUES(1, lower(hex(randomblob(16))));
				PRAGMA user_version=2;`); err != nil {
				return fmt.Errorf("migrate to version 2: %w", err)
			}
		case 2:
		default:
			return fmt.Errorf("unsupported database version %d", version)
		}
		if err := tx.QueryRowContext(ctx, "SELECT id FROM node_identity").Scan(&s.nodeID); err != nil {
			return err
		}
		if err := s.recoverActive(ctx, tx); err != nil {
			return err
		}
		return binding.check()
	})
	if err != nil {
		return nil, errors.Join(err, s.Close())
	}
	return s, nil
}

func (s *Store) Close() error { return errors.Join(s.db.Close(), s.binding.lease.Close()) }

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

// appendEvent allocates the next session-local sequence inside the same write
// transaction as the turn projection. A rolled-back append consumes no cursor.
func appendEvent(ctx context.Context, tx *sql.Tx, c session.Command, kind, text string) error {
	_, err := tx.ExecContext(ctx, "UPDATE sessions SET last_seq=last_seq+1 WHERE id=?", c.SessionID)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO events(session,seq,request,kind,text)
		SELECT id,last_seq,?,?,? FROM sessions WHERE id=?`, c.RequestID, kind, text, c.SessionID)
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

func finish(ctx context.Context, tx *sql.Tx, c session.Command, status session.Status, detail string) (session.Turn, error) {
	var t session.Turn
	err := tx.QueryRowContext(ctx, `UPDATE turns SET status=?,detail=? WHERE session=? AND request=? AND status='active'
		RETURNING request,prompt,reply,status,detail`, status, detail, c.SessionID, c.RequestID).Scan(&t.RequestID, &t.Prompt, &t.Reply, &t.Status, &t.Detail)
	if err != nil {
		return t, err
	}
	return t, appendEvent(ctx, tx, c, string(status), detail)
}

func (s *Store) Finish(ctx context.Context, c session.Command, status session.Status, detail string) (session.Turn, error) {
	var t session.Turn
	err := s.write(ctx, func(tx *sql.Tx) error {
		var err error
		t, err = finish(ctx, tx, c, status, detail)
		return err
	})
	return t, err
}
