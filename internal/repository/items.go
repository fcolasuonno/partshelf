package repository

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"partshelf/internal/domain"
)

type ItemRepo struct {
	db   *sql.DB
	tags *TagRepo
}

func NewItemRepo(db *sql.DB, tags *TagRepo) *ItemRepo {
	return &ItemRepo{db: db, tags: tags}
}

type DashboardStats struct {
	TotalItems     int `json:"total_items"`
	LowStockItems  int `json:"low_stock_items"`
	TotalLocations int `json:"total_locations"`
	ActiveProjects int `json:"active_projects"`
}

func (r *ItemRepo) Stats(ctx context.Context) (DashboardStats, error) {
	var s DashboardStats
	_ = r.db.QueryRowContext(ctx, `SELECT COUNT(1) FROM items`).Scan(&s.TotalItems)
	_ = r.db.QueryRowContext(ctx, `SELECT COUNT(1) FROM items WHERE min_quantity > 0 AND quantity <= min_quantity`).Scan(&s.LowStockItems)
	_ = r.db.QueryRowContext(ctx, `SELECT COUNT(1) FROM locations`).Scan(&s.TotalLocations)
	_ = r.db.QueryRowContext(ctx, `SELECT COUNT(1) FROM projects WHERE status IN ('active', 'deployed')`).Scan(&s.ActiveProjects)
	return s, nil
}

func (r *ItemRepo) List(ctx context.Context, f domain.ItemFilter) ([]domain.Item, error) {
	var joins []string
	var where []string
	var args []any

	if q := strings.TrimSpace(f.Query); q != "" {
		fts := buildFTSQuery(q)
		if fts != "" {
			where = append(where, `(i.id IN (SELECT rowid FROM items_fts WHERE items_fts MATCH ?) OR LOWER(i.code) LIKE LOWER(?) OR LOWER(i.sku_or_mpn) LIKE LOWER(?))`)
			like := "%" + q + "%"
			args = append(args, fts, like, like)
		}
	}
	if f.CategoryID != nil {
		where = append(where, `i.category_id = ?`)
		args = append(args, *f.CategoryID)
	}
	if strings.TrimSpace(f.Category) != "" {
		where = append(where, `LOWER(c.full_path) LIKE LOWER(?)`)
		args = append(args, "%"+strings.TrimSpace(f.Category)+"%")
	}
	if f.LocationID != nil {
		where = append(where, `i.location_id = ?`)
		args = append(args, *f.LocationID)
	}
	if strings.TrimSpace(f.LocationCode) != "" {
		where = append(where, `LOWER(l.code) = LOWER(?)`)
		args = append(args, strings.TrimSpace(f.LocationCode))
	}
	if strings.TrimSpace(f.ItemType) != "" {
		where = append(where, `i.item_type = ?`)
		args = append(args, strings.TrimSpace(f.ItemType))
	}
	if strings.TrimSpace(f.Tag) != "" {
		where = append(where, `EXISTS (SELECT 1 FROM item_tags it JOIN tags t ON t.id = it.tag_id WHERE it.item_id = i.id AND LOWER(t.name) = LOWER(?))`)
		args = append(args, strings.TrimSpace(f.Tag))
	}
	if f.LowStockOnly {
		where = append(where, `i.min_quantity > 0 AND i.quantity <= i.min_quantity`)
	}

	limit := f.Limit
	if limit <= 0 || limit > 10000 {
		limit = 100
	}

	whereSQL := ""
	if len(where) > 0 {
		whereSQL = "WHERE " + strings.Join(where, " AND ")
	}

	query := fmt.Sprintf(`
		SELECT i.id, i.code, i.sku_or_mpn, i.name, i.item_type, i.category_id, i.location_id,
		       i.quantity, i.unit, i.min_quantity, i.unit_cost, i.currency, i.purchase_url,
		       i.supplier, i.notes, i.specs_json, i.pinout_json, i.created_at, i.updated_at,
		       COALESCE(c.full_path, ''), COALESCE(l.code, ''), COALESCE(l.full_path, ''),
		       COALESCE((SELECT a.thumb_path FROM attachments a WHERE a.entity_type='item' AND a.entity_id=i.id AND a.kind='image' ORDER BY a.is_primary DESC, a.id ASC LIMIT 1), '')
		FROM items i
		LEFT JOIN categories c ON c.id = i.category_id
		LEFT JOIN locations l ON l.id = i.location_id
		%s
		%s
		ORDER BY i.updated_at DESC, i.id DESC
		LIMIT ? OFFSET ?
	`, strings.Join(joins, "\n"), whereSQL)

	args = append(args, limit, f.Offset)

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.Item
	for rows.Next() {
		item, err := scanItem(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	for idx := range out {
		tags, err := r.tags.GetItemTags(ctx, r.db, out[idx].ID)
		if err == nil {
			out[idx].Tags = tags
		}
	}
	return out, nil
}

func (r *ItemRepo) GetByID(ctx context.Context, id int64) (*domain.Item, error) {
	return r.getOne(ctx, `WHERE i.id = ?`, id)
}

func (r *ItemRepo) GetByCode(ctx context.Context, code string) (*domain.Item, error) {
	return r.getOne(ctx, `WHERE LOWER(i.code) = LOWER(?)`, strings.TrimSpace(code))
}

func (r *ItemRepo) getOne(ctx context.Context, where string, arg any) (*domain.Item, error) {
	q := fmt.Sprintf(`
		SELECT i.id, i.code, i.sku_or_mpn, i.name, i.item_type, i.category_id, i.location_id,
		       i.quantity, i.unit, i.min_quantity, i.unit_cost, i.currency, i.purchase_url,
		       i.supplier, i.notes, i.specs_json, i.pinout_json, i.created_at, i.updated_at,
		       COALESCE(c.full_path, ''), COALESCE(l.code, ''), COALESCE(l.full_path, ''),
		       COALESCE((SELECT a.thumb_path FROM attachments a WHERE a.entity_type='item' AND a.entity_id=i.id AND a.kind='image' ORDER BY a.is_primary DESC, a.id ASC LIMIT 1), '')
		FROM items i
		LEFT JOIN categories c ON c.id = i.category_id
		LEFT JOIN locations l ON l.id = i.location_id
		%s
	`, where)

	row := r.db.QueryRowContext(ctx, q, arg)
	item, err := scanItem(row)
	if err != nil {
		return nil, mapSQLiteErr(err)
	}
	tags, err := r.tags.GetItemTags(ctx, r.db, item.ID)
	if err == nil {
		item.Tags = tags
	}
	return &item, nil
}

func (r *ItemRepo) Create(ctx context.Context, tx DBTX, item *domain.Item, tags []string) error {
	if tx == nil {
		tx = r.db
	}
	if err := item.Validate(); err != nil {
		return fmt.Errorf("%w: %v", domain.ErrInvalid, err)
	}
	item.Code = strings.TrimSpace(item.Code)
	if item.Code == "" {
		code, err := nextCode(ctx, tx, "items", "code", "ITM", 5)
		if err != nil {
			return err
		}
		item.Code = code
	}

	_, _ = tx.ExecContext(ctx, `INSERT OR IGNORE INTO item_types (name) VALUES (?)`, item.ItemType)

	res, err := tx.ExecContext(ctx, `
		INSERT INTO items (
			code, sku_or_mpn, name, item_type, category_id, location_id,
			quantity, unit, min_quantity, unit_cost, currency, purchase_url,
			supplier, notes, specs_json, pinout_json
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, item.Code, item.SKUOrMPN, item.Name, item.ItemType, item.CategoryID, item.LocationID,
		item.Quantity, item.Unit, item.MinQuantity, item.UnitCost, item.Currency, item.PurchaseURL,
		item.Supplier, item.Notes, item.SpecsJSON, item.PinoutJSON)
	if err != nil {
		return mapSQLiteErr(err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return err
	}
	item.ID = id

	if len(tags) > 0 {
		if err := r.tags.SetItemTags(ctx, tx, item.ID, tags); err != nil {
			return err
		}
	}
	if item.Quantity != 0 {
		_, err := tx.ExecContext(ctx, `
			INSERT INTO stock_ledger (item_id, delta, reason) VALUES (?, ?, 'initial')
		`, item.ID, item.Quantity)
		if err != nil {
			return err
		}
	}
	return nil
}

func (r *ItemRepo) Update(ctx context.Context, tx DBTX, item *domain.Item, tags *[]string) error {
	if tx == nil {
		tx = r.db
	}
	if err := item.Validate(); err != nil {
		return fmt.Errorf("%w: %v", domain.ErrInvalid, err)
	}
	_, _ = tx.ExecContext(ctx, `INSERT OR IGNORE INTO item_types (name) VALUES (?)`, item.ItemType)
	res, err := tx.ExecContext(ctx, `
		UPDATE items SET
			code = ?, sku_or_mpn = ?, name = ?, item_type = ?, category_id = ?, location_id = ?,
			quantity = ?, unit = ?, min_quantity = ?, unit_cost = ?, currency = ?, purchase_url = ?,
			supplier = ?, notes = ?, specs_json = ?, pinout_json = ?, updated_at = CURRENT_TIMESTAMP
		WHERE id = ?
	`, item.Code, item.SKUOrMPN, item.Name, item.ItemType, item.CategoryID, item.LocationID,
		item.Quantity, item.Unit, item.MinQuantity, item.UnitCost, item.Currency, item.PurchaseURL,
		item.Supplier, item.Notes, item.SpecsJSON, item.PinoutJSON, item.ID)
	if err != nil {
		return mapSQLiteErr(err)
	}
	aff, _ := res.RowsAffected()
	if aff == 0 {
		return domain.ErrNotFound
	}
	if tags != nil {
		if err := r.tags.SetItemTags(ctx, tx, item.ID, *tags); err != nil {
			return err
		}
	}
	return nil
}

func (r *ItemRepo) Delete(ctx context.Context, tx DBTX, id int64) error {
	if tx == nil {
		tx = r.db
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM items WHERE id = ?`, id)
	if err != nil {
		return mapSQLiteErr(err)
	}
	aff, _ := res.RowsAffected()
	if aff == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *ItemRepo) AdjustQuantity(ctx context.Context, tx DBTX, itemID int64, delta float64, reason string, refID *int64, instanceID *int64) (float64, error) {
	if tx == nil {
		tx = r.db
	}
	res, err := tx.ExecContext(ctx, `
		UPDATE items
		SET quantity = MAX(0, quantity + ?), updated_at = CURRENT_TIMESTAMP
		WHERE id = ?
	`, delta, itemID)
	if err != nil {
		return 0, mapSQLiteErr(err)
	}
	aff, _ := res.RowsAffected()
	if aff == 0 {
		return 0, domain.ErrNotFound
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO stock_ledger (item_id, instance_id, delta, reason, ref_id)
		VALUES (?, ?, ?, ?, ?)
	`, itemID, instanceID, delta, reason, refID); err != nil {
		return 0, err
	}
	var newQty float64
	if err := tx.QueryRowContext(ctx, `SELECT quantity FROM items WHERE id = ?`, itemID).Scan(&newQty); err != nil {
		return 0, err
	}
	return newQty, nil
}

func (r *ItemRepo) ResolveScanCode(ctx context.Context, code string) (*domain.ScanTarget, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return nil, domain.ErrNotFound
	}
	var id int64
	if err := r.db.QueryRowContext(ctx, `SELECT id FROM locations WHERE LOWER(code) = LOWER(?)`, code).Scan(&id); err == nil {
		return &domain.ScanTarget{Kind: "location", LocationID: id}, nil
	}
	if err := r.db.QueryRowContext(ctx, `SELECT id FROM items WHERE LOWER(code) = LOWER(?)`, code).Scan(&id); err == nil {
		return &domain.ScanTarget{Kind: "item", ItemID: id}, nil
	}
	var itemID int64
	if err := r.db.QueryRowContext(ctx, `SELECT id, item_id FROM item_instances WHERE LOWER(instance_code) = LOWER(?)`, code).Scan(&id, &itemID); err == nil {
		return &domain.ScanTarget{Kind: "instance", InstanceID: id, ItemID: itemID}, nil
	}
	return nil, domain.ErrNotFound
}

func (r *ItemRepo) ListLedger(ctx context.Context, itemID int64, limit int) ([]domain.StockLedgerEntry, error) {
	if limit <= 0 {
		limit = 20
	}
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, item_id, instance_id, delta, reason, ref_id, created_at
		FROM stock_ledger
		WHERE item_id = ?
		ORDER BY id DESC
		LIMIT ?
	`, itemID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.StockLedgerEntry
	for rows.Next() {
		var e domain.StockLedgerEntry
		var instID, refID sql.NullInt64
		if err := rows.Scan(&e.ID, &e.ItemID, &instID, &e.Delta, &e.Reason, &refID, &e.CreatedAt); err != nil {
			return nil, err
		}
		if instID.Valid {
			v := instID.Int64
			e.InstanceID = &v
		}
		if refID.Valid {
			v := refID.Int64
			e.RefID = &v
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanItem(s rowScanner) (domain.Item, error) {
	var i domain.Item
	var catID, locID sql.NullInt64
	var unitCost sql.NullFloat64
	var pinout sql.NullString
	err := s.Scan(
		&i.ID, &i.Code, &i.SKUOrMPN, &i.Name, &i.ItemType, &catID, &locID,
		&i.Quantity, &i.Unit, &i.MinQuantity, &unitCost, &i.Currency, &i.PurchaseURL,
		&i.Supplier, &i.Notes, &i.SpecsJSON, &pinout, &i.CreatedAt, &i.UpdatedAt,
		&i.CategoryPath, &i.LocationCode, &i.LocationPath, &i.PrimaryThumb,
	)
	if err != nil {
		return i, err
	}
	if catID.Valid {
		v := catID.Int64
		i.CategoryID = &v
	}
	if locID.Valid {
		v := locID.Int64
		i.LocationID = &v
	}
	if unitCost.Valid {
		v := unitCost.Float64
		i.UnitCost = &v
	}
	if pinout.Valid {
		v := pinout.String
		i.PinoutJSON = &v
	}
	return i, nil
}

func buildFTSQuery(q string) string {
	fields := strings.Fields(q)
	var parts []string
	for _, f := range fields {
		clean := strings.ReplaceAll(f, `"`, "")
		clean = strings.TrimSpace(clean)
		if clean == "" {
			continue
		}
		parts = append(parts, fmt.Sprintf(`"%s"*`, clean))
	}
	return strings.Join(parts, " ")
}
