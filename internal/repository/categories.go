package repository

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"partshelf/internal/domain"
)

type CategoryRepo struct {
	db *sql.DB
}

func NewCategoryRepo(db *sql.DB) *CategoryRepo {
	return &CategoryRepo{db: db}
}

func (r *CategoryRepo) List(ctx context.Context) ([]domain.Category, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT c.id, c.parent_id, c.name, c.full_path, c.created_at, COUNT(i.id) AS item_count
		FROM categories c
		LEFT JOIN items i ON i.category_id = c.id
		GROUP BY c.id
		ORDER BY c.full_path ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.Category
	for rows.Next() {
		var c domain.Category
		var parentID sql.NullInt64
		if err := rows.Scan(&c.ID, &parentID, &c.Name, &c.FullPath, &c.CreatedAt, &c.ItemCount); err != nil {
			return nil, err
		}
		if parentID.Valid {
			v := parentID.Int64
			c.ParentID = &v
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (r *CategoryRepo) GetByID(ctx context.Context, id int64) (*domain.Category, error) {
	var c domain.Category
	var parentID sql.NullInt64
	err := r.db.QueryRowContext(ctx, `
		SELECT id, parent_id, name, full_path, created_at FROM categories WHERE id = ?
	`, id).Scan(&c.ID, &parentID, &c.Name, &c.FullPath, &c.CreatedAt)
	if err != nil {
		return nil, mapSQLiteErr(err)
	}
	if parentID.Valid {
		v := parentID.Int64
		c.ParentID = &v
	}
	return &c, nil
}

func (r *CategoryRepo) Create(ctx context.Context, tx DBTX, cat *domain.Category) error {
	if tx == nil {
		tx = r.db
	}
	cat.Name = strings.TrimSpace(cat.Name)
	if cat.Name == "" {
		return fmt.Errorf("%w: category name is required", domain.ErrInvalid)
	}
	fullPath := cat.Name
	if cat.ParentID != nil {
		var parentPath string
		if err := tx.QueryRowContext(ctx, `SELECT full_path FROM categories WHERE id = ?`, *cat.ParentID).Scan(&parentPath); err != nil {
			return mapSQLiteErr(err)
		}
		fullPath = parentPath + " / " + cat.Name
	}
	cat.FullPath = fullPath

	res, err := tx.ExecContext(ctx, `
		INSERT INTO categories (parent_id, name, full_path) VALUES (?, ?, ?)
	`, cat.ParentID, cat.Name, cat.FullPath)
	if err != nil {
		return mapSQLiteErr(err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return err
	}
	cat.ID = id
	return nil
}

func (r *CategoryRepo) Delete(ctx context.Context, tx DBTX, id int64) error {
	if tx == nil {
		tx = r.db
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM categories WHERE id = ?`, id)
	if err != nil {
		return mapSQLiteErr(err)
	}
	aff, _ := res.RowsAffected()
	if aff == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *CategoryRepo) EnsurePath(ctx context.Context, tx DBTX, path string) (*domain.Category, error) {
	if tx == nil {
		tx = r.db
	}
	parts := splitPath(path)
	if len(parts) == 0 {
		return nil, nil
	}
	var parentID *int64
	var current *domain.Category
	for _, part := range parts {
		var id int64
		var fullPath string
		var err error
		if parentID == nil {
			err = tx.QueryRowContext(ctx, `SELECT id, full_path FROM categories WHERE parent_id IS NULL AND LOWER(name) = LOWER(?)`, part).Scan(&id, &fullPath)
		} else {
			err = tx.QueryRowContext(ctx, `SELECT id, full_path FROM categories WHERE parent_id = ? AND LOWER(name) = LOWER(?)`, *parentID, part).Scan(&id, &fullPath)
		}
		if err == nil {
			v := id
			parentID = &v
			current = &domain.Category{ID: id, ParentID: parentID, Name: part, FullPath: fullPath}
			continue
		}
		if err != sql.ErrNoRows {
			return nil, err
		}
		cat := &domain.Category{ParentID: parentID, Name: part}
		if err := r.Create(ctx, tx, cat); err != nil {
			return nil, err
		}
		v := cat.ID
		parentID = &v
		current = cat
	}
	return current, nil
}
