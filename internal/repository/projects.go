package repository

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"partshelf/internal/domain"
)

type ProjectRepo struct {
	db *sql.DB
}

func NewProjectRepo(db *sql.DB) *ProjectRepo {
	return &ProjectRepo{db: db}
}

func (r *ProjectRepo) List(ctx context.Context) ([]domain.Project, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT p.id, p.code, p.name, p.status, p.notes, p.created_at, p.updated_at,
		       COUNT(pi.id) AS item_count
		FROM projects p
		LEFT JOIN project_items pi ON pi.project_id = p.id AND pi.status != 'returned'
		GROUP BY p.id
		ORDER BY p.updated_at DESC, p.id DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.Project
	for rows.Next() {
		var p domain.Project
		if err := rows.Scan(&p.ID, &p.Code, &p.Name, &p.Status, &p.Notes, &p.CreatedAt, &p.UpdatedAt, &p.ItemCount); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (r *ProjectRepo) GetByID(ctx context.Context, id int64) (*domain.Project, error) {
	return r.getOne(ctx, `WHERE id = ?`, id)
}

func (r *ProjectRepo) GetByCode(ctx context.Context, code string) (*domain.Project, error) {
	return r.getOne(ctx, `WHERE LOWER(code) = LOWER(?)`, strings.TrimSpace(code))
}

func (r *ProjectRepo) getOne(ctx context.Context, where string, arg any) (*domain.Project, error) {
	var p domain.Project
	q := fmt.Sprintf(`
		SELECT id, code, name, status, notes, created_at, updated_at,
		       (SELECT COUNT(1) FROM project_items WHERE project_id = projects.id AND status != 'returned')
		FROM projects %s
	`, where)
	err := r.db.QueryRowContext(ctx, q, arg).Scan(&p.ID, &p.Code, &p.Name, &p.Status, &p.Notes, &p.CreatedAt, &p.UpdatedAt, &p.ItemCount)
	if err != nil {
		return nil, mapSQLiteErr(err)
	}
	return &p, nil
}

func (r *ProjectRepo) Create(ctx context.Context, tx DBTX, p *domain.Project) error {
	if tx == nil {
		tx = r.db
	}
	p.Name = strings.TrimSpace(p.Name)
	if p.Name == "" {
		return fmt.Errorf("%w: project name is required", domain.ErrInvalid)
	}
	if p.Status == "" {
		p.Status = "active"
	}
	if !domain.ValidProjectStatuses[p.Status] {
		return fmt.Errorf("%w: invalid project status", domain.ErrInvalid)
	}
	p.Code = strings.TrimSpace(p.Code)
	if p.Code == "" {
		code, err := nextCode(ctx, tx, "projects", "code", "PRJ", 3)
		if err != nil {
			return err
		}
		p.Code = code
	}

	res, err := tx.ExecContext(ctx, `
		INSERT INTO projects (code, name, status, notes) VALUES (?, ?, ?, ?)
	`, p.Code, p.Name, p.Status, p.Notes)
	if err != nil {
		return mapSQLiteErr(err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return err
	}
	p.ID = id
	return nil
}

func (r *ProjectRepo) Update(ctx context.Context, tx DBTX, p *domain.Project) error {
	if tx == nil {
		tx = r.db
	}
	if !domain.ValidProjectStatuses[p.Status] {
		return fmt.Errorf("%w: invalid project status", domain.ErrInvalid)
	}
	res, err := tx.ExecContext(ctx, `
		UPDATE projects SET code = ?, name = ?, status = ?, notes = ?, updated_at = CURRENT_TIMESTAMP
		WHERE id = ?
	`, p.Code, p.Name, p.Status, p.Notes, p.ID)
	if err != nil {
		return mapSQLiteErr(err)
	}
	aff, _ := res.RowsAffected()
	if aff == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *ProjectRepo) Delete(ctx context.Context, tx DBTX, id int64) error {
	if tx == nil {
		tx = r.db
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM projects WHERE id = ?`, id)
	if err != nil {
		return mapSQLiteErr(err)
	}
	aff, _ := res.RowsAffected()
	if aff == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *ProjectRepo) ListItems(ctx context.Context, projectID int64) ([]domain.ProjectItem, error) {
	return r.listProjectItems(ctx, `WHERE pi.project_id = ?`, projectID)
}

func (r *ProjectRepo) ListByItem(ctx context.Context, itemID int64) ([]domain.ProjectItem, error) {
	return r.listProjectItems(ctx, `WHERE pi.item_id = ?`, itemID)
}

func (r *ProjectRepo) listProjectItems(ctx context.Context, where string, arg any) ([]domain.ProjectItem, error) {
	q := fmt.Sprintf(`
		SELECT pi.id, pi.project_id, pi.item_id, pi.instance_id, pi.quantity_used, pi.reusable,
		       pi.status, pi.pin_map_json, pi.notes, pi.created_at,
		       p.code, p.name, i.code, i.name, i.unit, i.pinout_json, COALESCE(ii.instance_code, '')
		FROM project_items pi
		JOIN projects p ON p.id = pi.project_id
		JOIN items i ON i.id = pi.item_id
		LEFT JOIN item_instances ii ON ii.id = pi.instance_id
		%s
		ORDER BY pi.id ASC
	`, where)
	rows, err := r.db.QueryContext(ctx, q, arg)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.ProjectItem
	for rows.Next() {
		pi, err := scanProjectItem(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, pi)
	}
	return out, rows.Err()
}

func (r *ProjectRepo) GetProjectItem(ctx context.Context, id int64) (*domain.ProjectItem, error) {
	q := `
		SELECT pi.id, pi.project_id, pi.item_id, pi.instance_id, pi.quantity_used, pi.reusable,
		       pi.status, pi.pin_map_json, pi.notes, pi.created_at,
		       p.code, p.name, i.code, i.name, i.unit, i.pinout_json, COALESCE(ii.instance_code, '')
		FROM project_items pi
		JOIN projects p ON p.id = pi.project_id
		JOIN items i ON i.id = pi.item_id
		LEFT JOIN item_instances ii ON ii.id = pi.instance_id
		WHERE pi.id = ?
	`
	pi, err := scanProjectItem(r.db.QueryRowContext(ctx, q, id))
	if err != nil {
		return nil, mapSQLiteErr(err)
	}
	return &pi, nil
}

func (r *ProjectRepo) AddProjectItem(ctx context.Context, tx DBTX, pi *domain.ProjectItem) error {
	if tx == nil {
		tx = r.db
	}
	if strings.TrimSpace(pi.PinMapJSON) == "" {
		pi.PinMapJSON = "{}"
	}
	if pi.Status == "" {
		pi.Status = "allocated"
	}
	reusableInt := 0
	if pi.Reusable {
		reusableInt = 1
	}
	res, err := tx.ExecContext(ctx, `
		INSERT INTO project_items (project_id, item_id, instance_id, quantity_used, reusable, status, pin_map_json, notes)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`, pi.ProjectID, pi.ItemID, pi.InstanceID, pi.QuantityUsed, reusableInt, pi.Status, pi.PinMapJSON, pi.Notes)
	if err != nil {
		return mapSQLiteErr(err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return err
	}
	pi.ID = id
	return nil
}

func (r *ProjectRepo) UpdateProjectItemStatus(ctx context.Context, tx DBTX, id int64, status string) error {
	if tx == nil {
		tx = r.db
	}
	_, err := tx.ExecContext(ctx, `UPDATE project_items SET status = ? WHERE id = ?`, status, id)
	return mapSQLiteErr(err)
}

func (r *ProjectRepo) UpdateProjectItemPinMap(ctx context.Context, tx DBTX, id int64, pinMapJSON string) error {
	if tx == nil {
		tx = r.db
	}
	if strings.TrimSpace(pinMapJSON) == "" {
		pinMapJSON = "{}"
	}
	_, err := tx.ExecContext(ctx, `UPDATE project_items SET pin_map_json = ? WHERE id = ?`, pinMapJSON, id)
	return mapSQLiteErr(err)
}

func scanProjectItem(s rowScanner) (domain.ProjectItem, error) {
	var pi domain.ProjectItem
	var instID sql.NullInt64
	var reusableInt int
	var pinout sql.NullString
	err := s.Scan(
		&pi.ID, &pi.ProjectID, &pi.ItemID, &instID, &pi.QuantityUsed, &reusableInt,
		&pi.Status, &pi.PinMapJSON, &pi.Notes, &pi.CreatedAt,
		&pi.ProjectCode, &pi.ProjectName, &pi.ItemCode, &pi.ItemName, &pi.ItemUnit, &pinout, &pi.InstanceCode,
	)
	if err != nil {
		return pi, err
	}
	if instID.Valid {
		v := instID.Int64
		pi.InstanceID = &v
	}
	pi.Reusable = reusableInt == 1
	if pinout.Valid {
		v := pinout.String
		pi.PinoutJSON = &v
	}
	return pi, nil
}
