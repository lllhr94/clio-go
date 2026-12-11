//go:build !ncruces && !baseline && !mygo

package main

import (
	"context"
	"database/sql"

	_ "modernc.org/sqlite"
)

const driverName = "sqlite"

var openDatabase = func(_ context.Context, path string) (database, error) {
	db, err := sql.Open(driverName, path)
	if err != nil {
		return nil, err
	}
	return sqlDatabase{db}, nil
}
