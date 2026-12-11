package service

import (
	"context"
	"database/sql"
	"fmt"

	"partshelf/internal/domain"
	"partshelf/internal/repository"
)

type InventoryService struct {
	db        *sql.DB
	items     *repository.ItemRepo
	instances *repository.InstanceRepo
	projects  *repository.ProjectRepo
}

func NewInventoryService(
	db *sql.DB,
	items *repository.ItemRepo,
	instances *repository.InstanceRepo,
	projects *repository.ProjectRepo,
) *InventoryService {
	return &InventoryService{
		db:        db,
		items:     items,
		instances: instances,
		projects:  projects,
	}
}

func (s *InventoryService) AdjustStock(ctx context.Context, itemID int64, delta float64, reason string) (float64, error) {
	if reason == "" {
		reason = "manual_adjust"
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	qty, err := s.items.AdjustQuantity(ctx, tx, itemID, delta, reason, nil, nil)
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return qty, nil
}

func (s *InventoryService) AllocateToProject(
	ctx context.Context,
	projectID int64,
	itemID int64,
	instanceID *int64,
	qty float64,
	reusable bool,
	pinMapJSON string,
	notes string,
) (*domain.ProjectItem, error) {
	if qty <= 0 {
		qty = 1
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	pi := &domain.ProjectItem{
		ProjectID:    projectID,
		ItemID:       itemID,
		InstanceID:   instanceID,
		QuantityUsed: qty,
		Reusable:     reusable,
		Status:       "allocated",
		PinMapJSON:   pinMapJSON,
		Notes:        notes,
	}
	if err := s.projects.AddProjectItem(ctx, tx, pi); err != nil {
		return nil, err
	}

	if _, err := s.items.AdjustQuantity(ctx, tx, itemID, -qty, "project_allocate", &projectID, instanceID); err != nil {
		return nil, err
	}

	if instanceID != nil {
		if _, err := tx.ExecContext(ctx, `
			UPDATE item_instances
			SET status = 'in_use', project_id = ?, updated_at = CURRENT_TIMESTAMP
			WHERE id = ?
		`, projectID, *instanceID); err != nil {
			return nil, err
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return pi, nil
}

func (s *InventoryService) ReturnProjectItem(ctx context.Context, projectItemID int64) error {
	pi, err := s.projects.GetProjectItem(ctx, projectItemID)
	if err != nil {
		return err
	}
	if pi.Status == "returned" {
		return fmt.Errorf("%w: item already returned", domain.ErrConflict)
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if err := s.returnSingleTx(ctx, tx, pi); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *InventoryService) DismantleProject(ctx context.Context, projectID int64) (int, error) {
	items, err := s.projects.ListItems(ctx, projectID)
	if err != nil {
		return 0, err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	returnedCount := 0
	for _, pi := range items {
		if pi.Status != "allocated" {
			continue
		}
		if pi.Reusable {
			if err := s.returnSingleTx(ctx, tx, &pi); err != nil {
				return 0, err
			}
			returnedCount++
		} else {
			if err := s.projects.UpdateProjectItemStatus(ctx, tx, pi.ID, "consumed"); err != nil {
				return 0, err
			}
		}
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE projects SET status = 'dismantled', updated_at = CURRENT_TIMESTAMP WHERE id = ?
	`, projectID); err != nil {
		return 0, err
	}

	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return returnedCount, nil
}

func (s *InventoryService) returnSingleTx(ctx context.Context, tx *sql.Tx, pi *domain.ProjectItem) error {
	if err := s.projects.UpdateProjectItemStatus(ctx, tx, pi.ID, "returned"); err != nil {
		return err
	}
	if pi.Reusable {
		if _, err := s.items.AdjustQuantity(ctx, tx, pi.ItemID, pi.QuantityUsed, "project_return", &pi.ProjectID, pi.InstanceID); err != nil {
			return err
		}
	}
	if pi.InstanceID != nil {
		if _, err := tx.ExecContext(ctx, `
			UPDATE item_instances
			SET status = 'in_stock', project_id = NULL, updated_at = CURRENT_TIMESTAMP
			WHERE id = ?
		`, *pi.InstanceID); err != nil {
			return err
		}
	}
	return nil
}
