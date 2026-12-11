package repository

import (
	"context"
	"database/sql"

	"partshelf/internal/domain"
)

type AttachmentRepo struct {
	db *sql.DB
}

func NewAttachmentRepo(db *sql.DB) *AttachmentRepo {
	return &AttachmentRepo{db: db}
}

func (r *AttachmentRepo) ListByEntity(ctx context.Context, entityType string, entityID int64) ([]domain.Attachment, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, entity_type, entity_id, kind, filename, rel_path, thumb_path, mime_type, is_primary, created_at
		FROM attachments
		WHERE entity_type = ? AND entity_id = ?
		ORDER BY is_primary DESC, id ASC
	`, entityType, entityID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.Attachment
	for rows.Next() {
		var a domain.Attachment
		var isPrimary int
		if err := rows.Scan(&a.ID, &a.EntityType, &a.EntityID, &a.Kind, &a.Filename, &a.RelPath, &a.ThumbPath, &a.MimeType, &isPrimary, &a.CreatedAt); err != nil {
			return nil, err
		}
		a.IsPrimary = isPrimary == 1
		out = append(out, a)
	}
	return out, rows.Err()
}

func (r *AttachmentRepo) GetByID(ctx context.Context, id int64) (*domain.Attachment, error) {
	var a domain.Attachment
	var isPrimary int
	err := r.db.QueryRowContext(ctx, `
		SELECT id, entity_type, entity_id, kind, filename, rel_path, thumb_path, mime_type, is_primary, created_at
		FROM attachments WHERE id = ?
	`, id).Scan(&a.ID, &a.EntityType, &a.EntityID, &a.Kind, &a.Filename, &a.RelPath, &a.ThumbPath, &a.MimeType, &isPrimary, &a.CreatedAt)
	if err != nil {
		return nil, mapSQLiteErr(err)
	}
	a.IsPrimary = isPrimary == 1
	return &a, nil
}

func (r *AttachmentRepo) Create(ctx context.Context, tx DBTX, a *domain.Attachment) error {
	if tx == nil {
		tx = r.db
	}
	isPrimary := 0
	if a.IsPrimary {
		isPrimary = 1
		_, _ = tx.ExecContext(ctx, `
			UPDATE attachments SET is_primary = 0 WHERE entity_type = ? AND entity_id = ?
		`, a.EntityType, a.EntityID)
	}
	res, err := tx.ExecContext(ctx, `
		INSERT INTO attachments (entity_type, entity_id, kind, filename, rel_path, thumb_path, mime_type, is_primary)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`, a.EntityType, a.EntityID, a.Kind, a.Filename, a.RelPath, a.ThumbPath, a.MimeType, isPrimary)
	if err != nil {
		return mapSQLiteErr(err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return err
	}
	a.ID = id
	return nil
}

func (r *AttachmentRepo) Delete(ctx context.Context, tx DBTX, id int64) error {
	if tx == nil {
		tx = r.db
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM attachments WHERE id = ?`, id)
	if err != nil {
		return mapSQLiteErr(err)
	}
	aff, _ := res.RowsAffected()
	if aff == 0 {
		return domain.ErrNotFound
	}
	return nil
}
