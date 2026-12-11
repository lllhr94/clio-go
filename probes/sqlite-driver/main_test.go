package main

import (
	"path/filepath"
	"testing"
)

func TestSQLite(t *testing.T) {
	if openDatabase == nil {
		t.Skip("baseline omits SQLite")
	}
	version, err := probe(t.Context(), filepath.Join(t.TempDir(), "probe.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%s SQLite %s: disk round trip and FTS5 MATCH %q passed", driverName, version, searchTerm)
}
