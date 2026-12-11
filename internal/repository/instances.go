package repository

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"partshelf/internal/domain"
)

type InstanceRepo struct {
	db *sql.DB
}

func NewInstanceRepo(db *sql.DB) *InstanceRepo {
	return &InstanceRepo{db: db}
}

func (r *InstanceRepo) ListByItem(ctx context.Context, itemID int64) ([]domain.ItemInstance, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT ii.id, ii.item_id, ii.instance_code, ii.label, ii.status, ii.location_id, ii.project_id,
		       ii.board_info_json, ii.notes, ii.created_at, ii.updated_at,
		       COALESCE(i.code, ''), COALESCE(i.name, ''), COALESCE(l.code, ''), COALESCE(p.code, ''), COALESCE(p.name, '')
		FROM item_instances ii
		JOIN items i ON i.id = ii.item_id
		LEFT JOIN locations l ON l.id = ii.location_id
		LEFT JOIN projects p ON p.id = ii.project_id
		WHERE ii.item_id = ?
		ORDER BY ii.id ASC
	`, itemID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.ItemInstance
	for rows.Next() {
		inst, err := scanInstance(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, inst)
	}
	return out, rows.Err()
}

func (r *InstanceRepo) GetByID(ctx context.Context, id int64) (*domain.ItemInstance, error) {
	return r.getOne(ctx, `WHERE ii.id = ?`, id)
}

func (r *InstanceRepo) GetByCode(ctx context.Context, code string) (*domain.ItemInstance, error) {
	return r.getOne(ctx, `WHERE LOWER(ii.instance_code) = LOWER(?)`, strings.TrimSpace(code))
}

func (r *InstanceRepo) getOne(ctx context.Context, where string, arg any) (*domain.ItemInstance, error) {
	q := fmt.Sprintf(`
		SELECT ii.id, ii.item_id, ii.instance_code, ii.label, ii.status, ii.location_id, ii.project_id,
		       ii.board_info_json, ii.notes, ii.created_at, ii.updated_at,
		       COALESCE(i.code, ''), COALESCE(i.name, ''), COALESCE(l.code, ''), COALESCE(p.code, ''), COALESCE(p.name, '')
		FROM item_instances ii
		JOIN items i ON i.id = ii.item_id
		LEFT JOIN locations l ON l.id = ii.location_id
		LEFT JOIN projects p ON p.id = ii.project_id
		%s
	`, where)
	inst, err := scanInstance(r.db.QueryRowContext(ctx, q, arg))
	if err != nil {
		return nil, mapSQLiteErr(err)
	}
	return &inst, nil
}

func (r *InstanceRepo) Create(ctx context.Context, tx DBTX, inst *domain.ItemInstance) error {
	if tx == nil {
		tx = r.db
	}
	if inst.Status == "" {
		inst.Status = "in_stock"
	}
	if !domain.ValidInstanceStatuses[inst.Status] {
		return fmt.Errorf("%w: invalid instance status", domain.ErrInvalid)
	}
	if strings.TrimSpace(inst.BoardInfoJSON) == "" {
		inst.BoardInfoJSON = "{}"
	}
	inst.InstanceCode = strings.TrimSpace(inst.InstanceCode)
	if inst.InstanceCode == "" {
		code, err := nextCode(ctx, tx, "item_instances", "instance_code", "BRD", 3)
		if err != nil {
			return err
		}
		inst.InstanceCode = code
	}

	res, err := tx.ExecContext(ctx, `
		INSERT INTO item_instances (item_id, instance_code, label, status, location_id, project_id, board_info_json, notes)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`, inst.ItemID, inst.InstanceCode, inst.Label, inst.Status, inst.LocationID, inst.ProjectID, inst.BoardInfoJSON, inst.Notes)
	if err != nil {
		return mapSQLiteErr(err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return err
	}
	inst.ID = id
	return nil
}

func (r *InstanceRepo) Update(ctx context.Context, tx DBTX, inst *domain.ItemInstance) error {
	if tx == nil {
		tx = r.db
	}
	if !domain.ValidInstanceStatuses[inst.Status] {
		return fmt.Errorf("%w: invalid instance status", domain.ErrInvalid)
	}
	if strings.TrimSpace(inst.BoardInfoJSON) == "" {
		inst.BoardInfoJSON = "{}"
	}
	res, err := tx.ExecContext(ctx, `
		UPDATE item_instances
		SET instance_code = ?, label = ?, status = ?, location_id = ?, project_id = ?,
		    board_info_json = ?, notes = ?, updated_at = CURRENT_TIMESTAMP
		WHERE id = ?
	`, inst.InstanceCode, inst.Label, inst.Status, inst.LocationID, inst.ProjectID, inst.BoardInfoJSON, inst.Notes, inst.ID)
	if err != nil {
		return mapSQLiteErr(err)
	}
	aff, _ := res.RowsAffected()
	if aff == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *InstanceRepo) Delete(ctx context.Context, tx DBTX, id int64) error {
	if tx == nil {
		tx = r.db
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM item_instances WHERE id = ?`, id)
	if err != nil {
		return mapSQLiteErr(err)
	}
	aff, _ := res.RowsAffected()
	if aff == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func scanInstance(s rowScanner) (domain.ItemInstance, error) {
	var ii domain.ItemInstance
	var locID, projID sql.NullInt64
	err := s.Scan(
		&ii.ID, &ii.ItemID, &ii.InstanceCode, &ii.Label, &ii.Status, &locID, &projID,
		&ii.BoardInfoJSON, &ii.Notes, &ii.CreatedAt, &ii.UpdatedAt,
		&ii.ItemCode, &ii.ItemName, &ii.LocationCode, &ii.ProjectCode, &ii.ProjectName,
	)
	if err != nil {
		return ii, err
	}
	if locID.Valid {
		v := locID.Int64
		ii.LocationID = &v
	}
	if projID.Valid {
		v := projID.Int64
		ii.ProjectID = &v
	}
	return ii, nil
}
