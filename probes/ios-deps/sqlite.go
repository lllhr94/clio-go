//go:build probe_sqlite

package main

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

func init() {
	dependencyChecks = append(dependencyChecks, checkSQLite)
}

func checkSQLite() string {
	if err := sqliteRoundTrip(); err != nil {
		return "SQLite 读写失败 · " + err.Error()
	}
	return "SQLite 读写 OK"
}

func sqliteRoundTrip() error {
	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("读取 App 主目录：%w", err)
	}
	dir := filepath.Join(home, "Library", "Application Support", "ClioDepsProbe")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("建立数据库目录：%w", err)
	}
	path := filepath.Join(dir, "probe.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return fmt.Errorf("打开数据库：%w", err)
	}
	value := time.Now().UnixNano()
	_, writeErr := db.Exec(`CREATE TABLE IF NOT EXISTS probe (id INTEGER PRIMARY KEY, value INTEGER NOT NULL);
		INSERT OR REPLACE INTO probe (id, value) VALUES (1, ?)`, value)
	if err := errors.Join(writeErr, db.Close()); err != nil {
		return fmt.Errorf("写入或关闭数据库：%w", err)
	}
	db, err = sql.Open("sqlite", path)
	if err != nil {
		return fmt.Errorf("重开数据库：%w", err)
	}
	defer db.Close()
	var got int64
	if err := db.QueryRow("SELECT value FROM probe WHERE id = 1").Scan(&got); err != nil {
		return fmt.Errorf("重开后读回：%w", err)
	}
	if got != value {
		return fmt.Errorf("读回值为 %d，写入值为 %d", got, value)
	}
	return nil
}
