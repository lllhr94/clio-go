//go:build mygo && !baseline

package main

import (
	"context"
	"fmt"

	"github.com/egoist/mygo/plugins/sqlite"
)

const driverName = "mygo"

var openDatabase = func(ctx context.Context, path string) (database, error) {
	db, err := sqlite.Open(ctx, path, sqlite.OpenOptions{})
	if err != nil {
		return nil, err
	}
	return mygoDatabase{db}, nil
}

type mygoDatabase struct{ *sqlite.DB }

func (db mygoDatabase) Exec(ctx context.Context, query string, args ...any) error {
	_, err := db.Execute(ctx, query, args...)
	return err
}

func (db mygoDatabase) Text(ctx context.Context, query string, args ...any) (string, error) {
	rows, err := db.Query(ctx, query, args...)
	if err != nil {
		return "", err
	}
	if len(rows.Values) != 1 || len(rows.Values[0]) != 1 {
		return "", fmt.Errorf("expected one row with one column")
	}
	value, ok := rows.Values[0][0].(string)
	if !ok {
		return "", fmt.Errorf("expected a text result, got %T", rows.Values[0][0])
	}
	return value, nil
}
