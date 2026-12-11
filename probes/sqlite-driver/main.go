package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"
)

type database interface {
	Exec(context.Context, string, ...any) error
	Text(context.Context, string, ...any) (string, error)
	Close() error
}

func main() {
	if openDatabase == nil {
		fmt.Println("SQLite probe baseline")
		return
	}
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	dir, err := os.MkdirTemp("", "sqlite-driver-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	version, err := probe(ctx, filepath.Join(dir, "probe.db"))
	if err != nil {
		return err
	}
	fmt.Printf("%s SQLite %s: disk round trip and FTS5 MATCH %q passed\n", driverName, version, searchTerm)
	return nil
}

const searchTerm = "记忆库"

func probe(ctx context.Context, path string) (version string, err error) {
	const body = "小助手把会话写进记忆库。"
	if err := writeNotes(ctx, path, body); err != nil {
		return "", err
	}
	db, err := openDatabase(ctx, path)
	if err != nil {
		return "", fmt.Errorf("reopen database: %w", err)
	}
	defer func() { err = errors.Join(err, db.Close()) }()
	got, err := db.Text(ctx, "SELECT body FROM notes WHERE id = 1")
	if err != nil {
		return "", fmt.Errorf("read persisted note: %w", err)
	}
	if got != body {
		return "", fmt.Errorf("persisted note = %q, want %q", got, body)
	}
	if err := db.Exec(ctx, "CREATE VIRTUAL TABLE notes_fts USING fts5(body, tokenize='trigram')"); err != nil {
		return "", fmt.Errorf("create FTS5 trigram index: %w", err)
	}
	if err := db.Exec(ctx, "INSERT INTO notes_fts (rowid, body) SELECT id, body FROM notes"); err != nil {
		return "", fmt.Errorf("populate FTS5 index: %w", err)
	}
	got, err = db.Text(ctx, "SELECT body FROM notes_fts WHERE notes_fts MATCH ?", searchTerm)
	if err != nil {
		return "", fmt.Errorf("query FTS5: %w", err)
	}
	if got != body {
		return "", fmt.Errorf("FTS5 match = %q, want %q", got, body)
	}
	return db.Text(ctx, "SELECT sqlite_version()")
}

func writeNotes(ctx context.Context, path, body string) (err error) {
	db, err := openDatabase(ctx, path)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer func() { err = errors.Join(err, db.Close()) }()
	if err := db.Exec(ctx, "CREATE TABLE notes (id INTEGER PRIMARY KEY, body TEXT NOT NULL)"); err != nil {
		return fmt.Errorf("create notes: %w", err)
	}
	if err := db.Exec(ctx, "INSERT INTO notes (id, body) VALUES (1, ?), (2, ?)", body, "明天继续整理文档。"); err != nil {
		return fmt.Errorf("insert notes: %w", err)
	}
	return nil
}
