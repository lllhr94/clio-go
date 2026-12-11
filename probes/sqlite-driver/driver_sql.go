//go:build !baseline && !mygo

package main

import (
	"context"
	"database/sql"
	"fmt"
)

type sqlDatabase struct{ *sql.DB }

func (db sqlDatabase) Exec(ctx context.Context, query string, args ...any) error {
	_, err := db.ExecContext(ctx, query, args...)
	return err
}

func (db sqlDatabase) Text(ctx context.Context, query string, args ...any) (string, error) {
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return "", err
	}
	defer rows.Close()

	var value string
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return "", err
		}
		return "", sql.ErrNoRows
	}
	if err := rows.Scan(&value); err != nil {
		return "", err
	}
	if rows.Next() {
		return "", fmt.Errorf("expected one row, found more")
	}
	return value, rows.Err()
}
