package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"partshelf/internal/domain"
)

// DBTX abstracts *sql.DB and *sql.Tx so repository methods can participate in transactions.
type DBTX interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func mapSQLiteErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, sql.ErrNoRows) {
		return domain.ErrNotFound
	}
	msg := err.Error()
	if strings.Contains(msg, "UNIQUE constraint failed") || strings.Contains(msg, "FOREIGN KEY constraint failed") {
		return fmt.Errorf("%w: %v", domain.ErrConflict, err)
	}
	return err
}

func nextCode(ctx context.Context, db DBTX, table, col, prefix string, width int) (string, error) {
	var maxID int64
	q := fmt.Sprintf("SELECT COALESCE(MAX(id), 0) FROM %s", table)
	if err := db.QueryRowContext(ctx, q).Scan(&maxID); err != nil {
		return "", err
	}
	for n := maxID + 1; ; n++ {
		candidate := fmt.Sprintf("%s-%0*d", prefix, width, n)
		var count int
		checkQ := fmt.Sprintf("SELECT COUNT(1) FROM %s WHERE %s = ?", table, col)
		if err := db.QueryRowContext(ctx, checkQ, candidate).Scan(&count); err != nil {
			return "", err
		}
		if count == 0 {
			return candidate, nil
		}
	}
}
