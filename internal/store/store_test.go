package store

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/lllhr94/clio-go/internal/session"
	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

func openDB(t *testing.T, path string) *Store {
	t.Helper()
	db, err := Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	return db
}

func claimTurn(t *testing.T, db *Store, c session.Command) func() error {
	t.Helper()
	turn, release, err := db.Claim(t.Context(), c)
	if err != nil || release == nil || turn.Status != session.Active {
		t.Fatalf("claim: %+v, %v", turn, err)
	}
	return release
}

func checkSQLiteCode(t *testing.T, err error, want int) {
	t.Helper()
	var e *sqlite.Error
	if !errors.As(err, &e) || e.Code()&0xff != want {
		t.Fatalf("got %v, want SQLite code %d", err, want)
	}
}

func TestSQLiteBusyAndRetry(t *testing.T) {
	path := filepath.Join(t.TempDir(), "session.db")
	db, other := openDB(t, path), openDB(t, path)
	cmd := session.Command{SessionID: "one", RequestID: "r", Prompt: "hello"}
	tx, err := other.db.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := db.db.Exec("PRAGMA busy_timeout=20"); err != nil {
		t.Fatal(err)
	}
	_, _, err = db.Claim(t.Context(), cmd)
	checkSQLiteCode(t, err, sqlite3.SQLITE_BUSY)
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	release := claimTurn(t, db, cmd)
	defer release()
	events, err := db.EventsAfter(t.Context(), "one", 0)
	if err != nil || len(events) != 1 || events[0].Seq != 1 {
		t.Fatalf("retry: %+v, %v", events, err)
	}
}

func TestSQLiteFullRollsBackPartialDelta(t *testing.T) {
	ctx := t.Context()
	db := openDB(t, filepath.Join(t.TempDir(), "session.db"))
	cmd := session.Command{SessionID: "one", RequestID: "r", Prompt: "hello"}
	release := claimTurn(t, db, cmd)
	defer release()
	if err := db.Delta(ctx, cmd, "saved"); err != nil {
		t.Fatal(err)
	}
	var pages int
	if err := db.db.QueryRow("PRAGMA page_count").Scan(&pages); err != nil {
		t.Fatal(err)
	}
	// Set a real SQLite page ceiling; no host volume needs to be filled.
	if _, err := db.db.Exec("PRAGMA max_page_count=1"); err != nil {
		t.Fatal(err)
	}
	checkSQLiteCode(t, db.Delta(ctx, cmd, strings.Repeat("x", pages*65536)), sqlite3.SQLITE_FULL)
	snap, err := db.Snapshot(ctx, "one")
	if err != nil || snap.LastSeq != 2 || len(snap.Turns) != 1 || snap.Turns[0].Reply != "saved" {
		t.Fatalf("after FULL: %+v %v", snap, err)
	}
	if _, err := db.db.Exec("PRAGMA max_page_count=10000"); err != nil {
		t.Fatal(err)
	}
	if err := db.Delta(ctx, cmd, " again"); err != nil {
		t.Fatal(err)
	}
	events, err := db.EventsAfter(ctx, "one", 2)
	if err != nil || len(events) != 1 || events[0].Text != " again" {
		t.Fatalf("retry: %+v %v", events, err)
	}
}

func TestMigrationFailureLeavesOriginalDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "migration.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec("CREATE TABLE turns(original TEXT); INSERT INTO turns VALUES('keep')"); err != nil {
		t.Fatal(err)
	}
	if s, err := Open(t.Context(), path); err == nil {
		s.Close()
		t.Fatal("migration over conflicting table succeeded")
	}
	var version, tables int
	var value string
	if err := db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT count(*) FROM sqlite_schema WHERE name='sessions'").Scan(&tables); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT original FROM turns").Scan(&value); err != nil {
		t.Fatal(err)
	}
	if version != 0 || tables != 0 || value != "keep" {
		t.Fatalf("partial migration: %d %d %q", version, tables, value)
	}
}

func TestCorruptDatabasePreserved(t *testing.T) {
	path := filepath.Join(t.TempDir(), "damaged.db")
	data := bytes.Repeat([]byte("broken header "), 400)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	_, err := Open(t.Context(), path)
	checkSQLiteCode(t, err, sqlite3.SQLITE_NOTADB)
	got, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(got, data) {
		t.Fatalf("damaged file changed: %v", err)
	}
}

func TestExistingNodeMigratesToWAL(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "previous.db")
	old, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer old.Close()
	if _, err := old.Exec(schema + `
		INSERT INTO sessions VALUES('one',2);
		INSERT INTO turns(session,request,prompt,status,start_seq) VALUES('one','r','old','completed',1);
		INSERT INTO events VALUES('one',1,'r','started','old'),('one',2,'r','completed','');`); err != nil {
		t.Fatal(err)
	}
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}
	db := openDB(t, path)
	var journal string
	if err := db.db.QueryRow("PRAGMA journal_mode").Scan(&journal); err != nil || journal != "wal" {
		t.Fatalf("journal = %q, %v", journal, err)
	}
	id := db.NodeID()
	again := openDB(t, path)
	if len(id) != 32 || again.NodeID() != id {
		t.Fatal("unstable node ID")
	}
	s := session.Snapshot{SessionID: "one"}
	if err := session.CatchUp(ctx, again, &s); err != nil || s.LastSeq != 2 || len(s.Turns) != 1 || s.Turns[0].Prompt != "old" {
		t.Fatalf("migration changed history: %+v %v", s, err)
	}
}

func TestVersionTwoApprovalMigration(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "version-2.db")
	old, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer old.Close()
	if _, err := old.Exec(schema + migrateV2 + `
		UPDATE node_identity SET id='fixture-node';
		INSERT INTO sessions VALUES('one',4);
		INSERT INTO turns(session,request,prompt,reply,status,start_seq) VALUES
			('one','done','first','answer','completed',1),('one','active','second','','active',4),('one','busy','third','','busy',NULL);
		INSERT INTO events VALUES('one',1,'done','started','first'),('one',2,'done','delta','answer'),
			('one',3,'done','completed',''),('one',4,'active','started','second');`); err != nil {
		t.Fatal(err)
	}
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		db := openDB(t, path)
		var version int
		if err := db.db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil || version != 6 || db.NodeID() != "fixture-node" {
			t.Fatalf("database version %d, node ID %q, error %v", version, db.NodeID(), err)
		}
		snap, err := db.Snapshot(ctx, "one")
		if err != nil || snap.LastSeq != 5 || !reflect.DeepEqual(snap.Turns, []session.Turn{
			{RequestID: "done", Prompt: "first", Reply: "answer", Status: session.Completed},
			{RequestID: "active", Prompt: "second", Status: session.Interrupted},
		}) {
			t.Fatalf("migrated snapshot: %+v, %v", snap, err)
		}
		verifyTail(t, db, session.Snapshot{SessionID: "one"})
		busy, err := db.Result(ctx, "one", "busy")
		if err != nil || busy.Status != session.Busy {
			t.Fatalf("lost busy receipt: %+v, %v", busy, err)
		}
		if err := db.db.QueryRowContext(ctx, "PRAGMA foreign_key_check").Scan(new(string)); !errors.Is(err, sql.ErrNoRows) {
			t.Fatalf("foreign key check: %v", err)
		}
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestVersionThreeMigrationRollsBack(t *testing.T) {
	path := filepath.Join(t.TempDir(), "migration.db")
	old, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer old.Close()
	if _, err := old.Exec(schema + migrateV2 + `
		CREATE INDEX one_open_turn ON turns(session);
		INSERT INTO sessions VALUES('one',1);
		INSERT INTO turns(session,request,prompt,status,start_seq) VALUES('one','r','keep','active',1);
		INSERT INTO events VALUES('one',1,'r','started','keep');`); err != nil {
		t.Fatal(err)
	}
	if db, err := Open(t.Context(), path); err == nil {
		db.Close()
		t.Fatal("migration over a conflicting index succeeded")
	}
	var version, renamed int
	var event string
	if err := old.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		t.Fatal(err)
	}
	if err := old.QueryRow("SELECT count(*) FROM sqlite_schema WHERE name IN ('turns_v2','events_v2')").Scan(&renamed); err != nil {
		t.Fatal(err)
	}
	if err := old.QueryRow("SELECT text FROM events").Scan(&event); err != nil || version != 2 || renamed != 0 || event != "keep" {
		t.Fatalf("migration partially committed: %d, %d, %q, %v", version, renamed, event, err)
	}
}

func TestVersionFourTimelineMigration(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "version-3.db")
	old, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer old.Close()
	if _, err := old.Exec(schema + migrateV2 + migrateV3 + `
		INSERT INTO sessions VALUES('one',2);
		INSERT INTO turns(session,request,prompt,status,start_seq) VALUES('one','r','old','completed',1);
		INSERT INTO events VALUES('one',1,'r','started','old'),('one',2,'r','completed','');`); err != nil {
		t.Fatal(err)
	}
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		db := openDB(t, path)
		var version int
		if err := db.db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil || version != 6 {
			t.Fatalf("open %d: version=%d, err=%v", i, version, err)
		}
		snap, err := db.Snapshot(ctx, "one")
		if err != nil || !reflect.DeepEqual(snap.Turns, []session.Turn{{RequestID: "r", Prompt: "old", Status: session.Completed}}) {
			t.Fatalf("migrated snapshot: %+v, %v", snap, err)
		}
		events, err := db.EventsAfter(ctx, "one", 0)
		if err != nil || len(events) != 2 || events[0].CreatedAtMS != nil || events[1].CreatedAtMS != nil {
			t.Fatalf("migrated events: %+v, %v", events, err)
		}
		verifyTail(t, db, session.Snapshot{SessionID: "one"})
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestVersionFiveBackfillsPausedModelCalls(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "version-4.db")
	old, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer old.Close()
	if _, err := old.Exec(schema + migrateV2 + migrateV3 + migrateV4 + `
		INSERT INTO sessions(id) VALUES('waiting'),('answered');
		INSERT INTO turns(session,request,prompt,status,tool_progress) VALUES
			('waiting','r','old','waiting_approval','{"Steps":[{},{}],"InFlight":false}'),
			('answered','r','old','approval_answered','{"Steps":[{}],"InFlight":false}');`); err != nil {
		t.Fatal(err)
	}
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		db := openDB(t, path)
		for id, want := range map[string]int{"waiting": 2, "answered": 1} {
			var calls int
			if err := db.db.QueryRowContext(ctx, "SELECT model_calls FROM turns WHERE session=?", id).Scan(&calls); err != nil || calls != want {
				t.Fatalf("open %d, session %s: got %d calls, want %d, error=%v", i, id, calls, want, err)
			}
		}
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestCorruptBtreePreserved(t *testing.T) {
	path := filepath.Join(t.TempDir(), "btree.db")
	db, err := Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	// Leave the SQLite file header intact; damage the b-tree page type of
	// sqlite_schema, which immediately follows the 100-byte file header.
	data[100] = 0xff
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	_, err = Open(t.Context(), path)
	checkSQLiteCode(t, err, sqlite3.SQLITE_CORRUPT)
	got, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(got, data) {
		t.Fatalf("damaged file changed: %v", err)
	}
}

func TestEventAppendFailureRollsBackStateAndSequence(t *testing.T) {
	db := openDB(t, filepath.Join(t.TempDir(), "atomic.db"))
	cmd := session.Command{SessionID: "one", RequestID: "r", Prompt: "hello"}
	release := claimTurn(t, db, cmd)
	defer release()
	_, err := db.db.Exec(`CREATE TRIGGER fail_append BEFORE INSERT ON events
		BEGIN SELECT RAISE(ABORT,'event insert failed'); END`)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Delta(t.Context(), cmd, "lost"); err == nil {
		t.Fatal("delta succeeded")
	}
	if _, err := db.Finish(t.Context(), cmd, session.Completed, ""); err == nil {
		t.Fatal("finish succeeded")
	}
	s, err := db.Snapshot(t.Context(), "one")
	if err != nil || s.LastSeq != 1 || len(s.Turns) != 1 || s.Turns[0].Reply != "" || s.Turns[0].Status != session.Active {
		t.Fatalf("partial commit: %+v %v", s, err)
	}
}

func TestCatchUpAfterCommitAndPruning(t *testing.T) {
	ctx := t.Context()
	db := openDB(t, filepath.Join(t.TempDir(), "catchup.db"))
	c := session.Command{SessionID: "one", RequestID: "r", Prompt: "hello"}
	release := claimTurn(t, db, c)
	defer release()
	client, err := db.Snapshot(ctx, c.SessionID)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Delta(ctx, c, "a"); err != nil {
		t.Fatal(err)
	}
	if err := session.CatchUp(ctx, db, &client); err != nil {
		t.Fatal(err)
	}
	old, err := db.EventsAfter(ctx, c.SessionID, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range old {
		if err := client.Apply(e); err != nil {
			t.Fatal(err)
		}
	}
	if client.LastSeq != 2 || client.Turns[0].Reply != "a" {
		t.Fatalf("duplicate delivery: %+v", client)
	}
	if err := db.Delta(ctx, c, "b"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Finish(ctx, c, session.Completed, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := db.db.Exec("DELETE FROM events WHERE seq<=3"); err != nil {
		t.Fatal(err)
	}
	assertRefresh := func(ctx context.Context) {
		t.Helper()
		if _, err := db.EventsAfter(ctx, c.SessionID, client.LastSeq); !errors.Is(err, session.ErrGap) {
			t.Fatalf("missing gap: %v", err)
		}
		if err := session.CatchUp(ctx, db, &client); err != nil {
			t.Fatal(err)
		}
		want, err := db.Snapshot(ctx, c.SessionID)
		if err != nil || !reflect.DeepEqual(client, want) || client.LastSeq != 4 || client.Turns[0].Reply != "ab" {
			t.Fatalf("refresh: %+v %v", client, err)
		}
	}
	assertRefresh(ctx)
	if _, err := db.db.Exec("DELETE FROM events"); err != nil {
		t.Fatal(err)
	}
	client = session.Snapshot{SessionID: c.SessionID}
	assertRefresh(ctx)
}
