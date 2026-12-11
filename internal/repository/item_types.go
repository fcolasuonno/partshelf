package repository

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"partshelf/internal/domain"
)

type ItemType struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	ItemCount int    `json:"item_count,omitempty"`
}

type ItemTypeRepo struct {
	db *sql.DB
}

func NewItemTypeRepo(db *sql.DB) *ItemTypeRepo {
	return &ItemTypeRepo{db: db}
}

func (r *ItemTypeRepo) List(ctx context.Context) ([]ItemType, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT it.id, it.name, COUNT(i.id) AS item_count
		FROM item_types it
		LEFT JOIN items i ON LOWER(i.item_type) = LOWER(it.name)
		GROUP BY it.id
		ORDER BY it.name ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []ItemType
	for rows.Next() {
		var t ItemType
		if err := rows.Scan(&t.ID, &t.Name, &t.ItemCount); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (r *ItemTypeRepo) Ensure(ctx context.Context, tx DBTX, name string) error {
	if tx == nil {
		tx = r.db
	}
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "" {
		return fmt.Errorf("%w: type name is required", domain.ErrInvalid)
	}
	_, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO item_types (name) VALUES (?)`, name)
	return mapSQLiteErr(err)
}

func (r *ItemTypeRepo) Delete(ctx context.Context, id int64) error {
	var name string
	if err := r.db.QueryRowContext(ctx, `SELECT name FROM item_types WHERE id = ?`, id).Scan(&name); err != nil {
		return mapSQLiteErr(err)
	}
	var cnt int
	if err := r.db.QueryRowContext(ctx, `SELECT COUNT(1) FROM items WHERE LOWER(item_type) = LOWER(?)`, name).Scan(&cnt); err != nil {
		return err
	}
	if cnt > 0 {
		return fmt.Errorf("%w: type %q is used by %d item(s)", domain.ErrConflict, name, cnt)
	}
	_, err := r.db.ExecContext(ctx, `DELETE FROM item_types WHERE id = ?`, id)
	return mapSQLiteErr(err)
}
