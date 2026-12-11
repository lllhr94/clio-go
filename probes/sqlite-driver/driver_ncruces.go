//go:build ncruces && !baseline && !mygo

package main

import (
	"context"

	"github.com/ncruces/go-sqlite3/driver"
	"github.com/ncruces/go-sqlite3/ext/fts5"
)

const driverName = "sqlite3"

var openDatabase = func(_ context.Context, path string) (database, error) {
	db, err := driver.Open(path, fts5.Register)
	if err != nil {
		return nil, err
	}
	return sqlDatabase{db}, nil
}
