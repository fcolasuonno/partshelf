package repository

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"partshelf/internal/domain"
)

type LocationRepo struct {
	db *sql.DB
}

func NewLocationRepo(db *sql.DB) *LocationRepo {
	return &LocationRepo{db: db}
}

func (r *LocationRepo) List(ctx context.Context) ([]domain.Location, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT l.id, l.parent_id, l.code, l.name, l.full_path, l.notes, l.created_at, l.updated_at,
		       COUNT(i.id) AS item_count
		FROM locations l
		LEFT JOIN items i ON i.location_id = l.id
		GROUP BY l.id
		ORDER BY l.full_path ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.Location
	for rows.Next() {
		var l domain.Location
		var parentID sql.NullInt64
		if err := rows.Scan(&l.ID, &parentID, &l.Code, &l.Name, &l.FullPath, &l.Notes, &l.CreatedAt, &l.UpdatedAt, &l.ItemCount); err != nil {
			return nil, err
		}
		if parentID.Valid {
			v := parentID.Int64
			l.ParentID = &v
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (r *LocationRepo) GetByID(ctx context.Context, id int64) (*domain.Location, error) {
	return r.getOne(ctx, r.db, `WHERE l.id = ?`, id)
}

func (r *LocationRepo) GetByCode(ctx context.Context, code string) (*domain.Location, error) {
	return r.getOne(ctx, r.db, `WHERE LOWER(l.code) = LOWER(?)`, strings.TrimSpace(code))
}

func (r *LocationRepo) getOne(ctx context.Context, db DBTX, where string, arg any) (*domain.Location, error) {
	var l domain.Location
	var parentID sql.NullInt64
	q := fmt.Sprintf(`
		SELECT l.id, l.parent_id, l.code, l.name, l.full_path, l.notes, l.created_at, l.updated_at,
		       (SELECT COUNT(1) FROM items WHERE location_id = l.id) AS item_count
		FROM locations l %s
	`, where)
	err := db.QueryRowContext(ctx, q, arg).Scan(&l.ID, &parentID, &l.Code, &l.Name, &l.FullPath, &l.Notes, &l.CreatedAt, &l.UpdatedAt, &l.ItemCount)
	if err != nil {
		return nil, mapSQLiteErr(err)
	}
	if parentID.Valid {
		v := parentID.Int64
		l.ParentID = &v
	}
	return &l, nil
}

func (r *LocationRepo) Create(ctx context.Context, tx DBTX, loc *domain.Location) error {
	if tx == nil {
		tx = r.db
	}
	loc.Name = strings.TrimSpace(loc.Name)
	loc.Code = strings.TrimSpace(loc.Code)
	if loc.Name == "" {
		return fmt.Errorf("%w: location name is required", domain.ErrInvalid)
	}
	if loc.Code == "" {
		code, err := nextCode(ctx, tx, "locations", "code", "LOC", 3)
		if err != nil {
			return err
		}
		loc.Code = code
	}

	fullPath, err := r.computeFullPath(ctx, tx, loc.ParentID, loc.Name)
	if err != nil {
		return err
	}
	loc.FullPath = fullPath

	res, err := tx.ExecContext(ctx, `
		INSERT INTO locations (parent_id, code, name, full_path, notes)
		VALUES (?, ?, ?, ?, ?)
	`, loc.ParentID, loc.Code, loc.Name, loc.FullPath, loc.Notes)
	if err != nil {
		return mapSQLiteErr(err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return err
	}
	loc.ID = id
	return nil
}

func (r *LocationRepo) Update(ctx context.Context, tx DBTX, loc *domain.Location) error {
	ownTx := false
	var sqlTx *sql.Tx
	if tx == nil {
		var err error
		sqlTx, err = r.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		tx = sqlTx
		ownTx = true
		defer func() {
			if ownTx {
				_ = sqlTx.Rollback()
			}
		}()
	}

	loc.Name = strings.TrimSpace(loc.Name)
	loc.Code = strings.TrimSpace(loc.Code)
	if loc.Name == "" || loc.Code == "" {
		return fmt.Errorf("%w: location name and code are required", domain.ErrInvalid)
	}
	if loc.ParentID != nil && *loc.ParentID == loc.ID {
		return fmt.Errorf("%w: location cannot be its own parent", domain.ErrInvalid)
	}

	fullPath, err := r.computeFullPath(ctx, tx, loc.ParentID, loc.Name)
	if err != nil {
		return err
	}
	loc.FullPath = fullPath

	res, err := tx.ExecContext(ctx, `
		UPDATE locations
		SET parent_id = ?, code = ?, name = ?, full_path = ?, notes = ?, updated_at = CURRENT_TIMESTAMP
		WHERE id = ?
	`, loc.ParentID, loc.Code, loc.Name, loc.FullPath, loc.Notes, loc.ID)
	if err != nil {
		return mapSQLiteErr(err)
	}
	aff, _ := res.RowsAffected()
	if aff == 0 {
		return domain.ErrNotFound
	}

	if err := r.recalcDescendants(ctx, tx, loc.ID, loc.FullPath); err != nil {
		return err
	}

	if ownTx {
		ownTx = false
		return sqlTx.Commit()
	}
	return nil
}

func (r *LocationRepo) Delete(ctx context.Context, tx DBTX, id int64) error {
	if tx == nil {
		tx = r.db
	}
	var itemCount int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(1) FROM items WHERE location_id = ?`, id).Scan(&itemCount); err != nil {
		return err
	}
	if itemCount > 0 {
		return fmt.Errorf("%w: location still contains %d item(s)", domain.ErrConflict, itemCount)
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM locations WHERE id = ?`, id)
	if err != nil {
		return mapSQLiteErr(err)
	}
	aff, _ := res.RowsAffected()
	if aff == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// EnsurePath finds or creates a slash-delimited location hierarchy (e.g. "Office / Shelf 2 / Bin 04").
func (r *LocationRepo) EnsurePath(ctx context.Context, tx DBTX, path string) (*domain.Location, error) {
	if tx == nil {
		tx = r.db
	}
	parts := splitPath(path)
	if len(parts) == 0 {
		return nil, nil
	}
	var parentID *int64
	var current *domain.Location
	for _, part := range parts {
		var id int64
		var code, fullPath string
		var err error
		if parentID == nil {
			err = tx.QueryRowContext(ctx, `SELECT id, code, full_path FROM locations WHERE parent_id IS NULL AND LOWER(name) = LOWER(?)`, part).Scan(&id, &code, &fullPath)
		} else {
			err = tx.QueryRowContext(ctx, `SELECT id, code, full_path FROM locations WHERE parent_id = ? AND LOWER(name) = LOWER(?)`, *parentID, part).Scan(&id, &code, &fullPath)
		}
		if err == nil {
			v := id
			parentID = &v
			current = &domain.Location{ID: id, ParentID: parentID, Code: code, Name: part, FullPath: fullPath}
			continue
		}
		if err != sql.ErrNoRows {
			return nil, err
		}
		loc := &domain.Location{ParentID: parentID, Name: part}
		if err := r.Create(ctx, tx, loc); err != nil {
			return nil, err
		}
		v := loc.ID
		parentID = &v
		current = loc
	}
	return current, nil
}

func (r *LocationRepo) computeFullPath(ctx context.Context, tx DBTX, parentID *int64, name string) (string, error) {
	if parentID == nil {
		return name, nil
	}
	var parentPath string
	if err := tx.QueryRowContext(ctx, `SELECT full_path FROM locations WHERE id = ?`, *parentID).Scan(&parentPath); err != nil {
		return "", mapSQLiteErr(err)
	}
	return parentPath + " / " + name, nil
}

func (r *LocationRepo) recalcDescendants(ctx context.Context, tx DBTX, parentID int64, parentPath string) error {
	rows, err := tx.QueryContext(ctx, `SELECT id, name FROM locations WHERE parent_id = ?`, parentID)
	if err != nil {
		return err
	}
	type child struct {
		id   int64
		name string
	}
	var children []child
	for rows.Next() {
		var c child
		if err := rows.Scan(&c.id, &c.name); err != nil {
			rows.Close()
			return err
		}
		children = append(children, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	for _, c := range children {
		newPath := parentPath + " / " + c.name
		if _, err := tx.ExecContext(ctx, `UPDATE locations SET full_path = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ?`, newPath, c.id); err != nil {
			return err
		}
		if err := r.recalcDescendants(ctx, tx, c.id, newPath); err != nil {
			return err
		}
	}
	return nil
}

func splitPath(p string) []string {
	raw := strings.Split(p, "/")
	var out []string
	for _, s := range raw {
		s = strings.TrimSpace(s)
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}
