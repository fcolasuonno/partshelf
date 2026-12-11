package importer

import (
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"partshelf/internal/domain"
	"partshelf/internal/repository"
	"partshelf/internal/service"
)

type Options struct {
	Source   string // "partdb" or "inventree"
	File     string
	MediaDir string
	DryRun   bool
}

type Result struct {
	ImportedItems    int `json:"imported_items"`
	CreatedLocations int `json:"created_locations"`
	CreatedCats      int `json:"created_categories"`
	ImportedMedia    int `json:"imported_media"`
	DryRun           bool `json:"dry_run"`
}

func Run(
	ctx context.Context,
	db *sql.DB,
	items *repository.ItemRepo,
	locs *repository.LocationRepo,
	cats *repository.CategoryRepo,
	mediaSvc *service.MediaService,
	opts Options,
) (*Result, error) {
	source := strings.ToLower(strings.TrimSpace(opts.Source))
	if source != "partdb" && source != "inventree" {
		return nil, fmt.Errorf("unsupported source %q (must be partdb or inventree)", opts.Source)
	}

	records, err := loadRecords(opts.File)
	if err != nil {
		return nil, err
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	res := &Result{DryRun: opts.DryRun}
	var mediaQueue []struct {
		itemID int64
		path   string
	}

	for _, rec := range records {
		var mapped mappedRecord
		if source == "partdb" {
			mapped = mapPartDB(rec)
		} else {
			mapped = mapInvenTree(rec)
		}
		if strings.TrimSpace(mapped.item.Name) == "" {
			continue
		}

		if mapped.categoryPath != "" {
			cat, err := cats.EnsurePath(ctx, tx, mapped.categoryPath)
			if err != nil {
				return nil, err
			}
			if cat != nil {
				mapped.item.CategoryID = &cat.ID
			}
		}
		if mapped.locationPath != "" {
			loc, err := locs.EnsurePath(ctx, tx, mapped.locationPath)
			if err != nil {
				return nil, err
			}
			if loc != nil {
				mapped.item.LocationID = &loc.ID
			}
		}

		if err := items.Create(ctx, tx, &mapped.item, mapped.tags); err != nil {
			return nil, fmt.Errorf("import %q: %w", mapped.item.Name, err)
		}
		res.ImportedItems++

		if mapped.imageRel != "" && opts.MediaDir != "" && !opts.DryRun {
			candidate := filepath.Join(opts.MediaDir, filepath.FromSlash(mapped.imageRel))
			if _, err := os.Stat(candidate); err == nil {
				mediaQueue = append(mediaQueue, struct {
					itemID int64
					path   string
				}{itemID: mapped.item.ID, path: candidate})
			}
		}
	}

	if opts.DryRun {
		_ = tx.Rollback()
		return res, nil
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	for _, mq := range mediaQueue {
		if _, err := mediaSvc.ImportLocalFile(ctx, "item", mq.itemID, mq.path, true); err == nil {
			res.ImportedMedia++
		}
	}

	return res, nil
}

type mappedRecord struct {
	item         domain.Item
	categoryPath string
	locationPath string
	tags         []string
	imageRel     string
}

func mapPartDB(m map[string]any) mappedRecord {
	name := strField(m, "name")
	mpn := firstNonEmpty(strField(m, "manufacturer_product_number"), strField(m, "ipn"), strField(m, "mpn"))
	catPath := firstNonEmpty(strField(m, "category.full_path"), strField(m, "category.name"), strField(m, "category"))
	locPath := firstNonEmpty(strField(m, "storelocation.full_path"), strField(m, "storelocation.name"), strField(m, "storelocation"))
	qty := floatField(m, "instock", "quantity")
	notes := firstNonEmpty(strField(m, "description"), strField(m, "comment"), strField(m, "notes"))

	var supplier, purchaseURL string
	var unitCost *float64
	if od, ok := m["orderdetails"].([]any); ok && len(od) > 0 {
		if first, ok := od[0].(map[string]any); ok {
			supplier = firstNonEmpty(strField(first, "supplier.name"), strField(first, "supplier"))
			purchaseURL = strField(first, "supplier_part_url")
			if p := floatPtrField(first, "price", "unit_price"); p != nil {
				unitCost = p
			}
		}
	}

	specs := map[string]any{}
	if params, ok := m["part_parameters"].([]any); ok {
		for _, p := range params {
			if pm, ok := p.(map[string]any); ok {
				k := strField(pm, "name")
				v := firstNonEmpty(strField(pm, "value_text"), strField(pm, "value"))
				if k != "" && v != "" {
					specs[k] = v
				}
			}
		}
	}
	specsBytes, _ := json.Marshal(specs)
	imgRel := firstNonEmpty(strField(m, "master_picture.filename"), strField(m, "image"))

	return mappedRecord{
		item: domain.Item{
			Name:        name,
			SKUOrMPN:    mpn,
			ItemType:    "electronic",
			Quantity:    qty,
			Unit:        "pcs",
			UnitCost:    unitCost,
			Currency:    "GBP",
			Supplier:    supplier,
			PurchaseURL: purchaseURL,
			Notes:       notes,
			SpecsJSON:   string(specsBytes),
		},
		categoryPath: catPath,
		locationPath: locPath,
		imageRel:     imgRel,
	}
}

func mapInvenTree(m map[string]any) mappedRecord {
	name := strField(m, "name")
	mpn := firstNonEmpty(strField(m, "IPN"), strField(m, "MPN"), strField(m, "ipn"))
	catPath := firstNonEmpty(strField(m, "category_detail.pathstring"), strField(m, "category_name"), strField(m, "category"))
	locPath := firstNonEmpty(strField(m, "default_location_detail.pathstring"), strField(m, "location_name"), strField(m, "default_location"))
	qty := floatField(m, "in_stock", "total_in_stock", "quantity")
	notes := firstNonEmpty(strField(m, "description"), strField(m, "notes"))
	unit := firstNonEmpty(strField(m, "units"), "pcs")

	var supplier, purchaseURL string
	unitCost := floatPtrField(m, "pricing_min")
	if sp, ok := m["supplier_parts"].([]any); ok && len(sp) > 0 {
		if first, ok := sp[0].(map[string]any); ok {
			supplier = firstNonEmpty(strField(first, "supplier_detail.name"), strField(first, "supplier_name"))
			purchaseURL = strField(first, "link")
			if unitCost == nil {
				unitCost = floatPtrField(first, "unit_price")
			}
		}
	}

	specs := map[string]any{}
	if params, ok := m["parameters"].([]any); ok {
		for _, p := range params {
			if pm, ok := p.(map[string]any); ok {
				k := firstNonEmpty(strField(pm, "template_detail.name"), strField(pm, "name"))
				v := strField(pm, "data")
				if k != "" && v != "" {
					specs[k] = v
				}
			}
		}
	}
	specsBytes, _ := json.Marshal(specs)
	imgRel := firstNonEmpty(strField(m, "image"), strField(m, "thumbnail"))

	return mappedRecord{
		item: domain.Item{
			Name:        name,
			SKUOrMPN:    mpn,
			ItemType:    "electronic",
			Quantity:    qty,
			Unit:        unit,
			UnitCost:    unitCost,
			Currency:    "GBP",
			Supplier:    supplier,
			PurchaseURL: purchaseURL,
			Notes:       notes,
			SpecsJSON:   string(specsBytes),
		},
		categoryPath: catPath,
		locationPath: locPath,
		imageRel:     imgRel,
	}
}

func loadRecords(path string) ([]map[string]any, error) {
	if strings.EqualFold(filepath.Ext(path), ".csv") {
		f, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		r := csv.NewReader(f)
		headers, err := r.Read()
		if err != nil {
			return nil, err
		}
		var out []map[string]any
		for {
			row, err := r.Read()
			if err == io.EOF {
				break
			}
			if err != nil {
				return nil, err
			}
			m := make(map[string]any, len(headers))
			for i, h := range headers {
				if i < len(row) {
					m[strings.TrimSpace(h)] = row[i]
				}
			}
			out = append(out, m)
		}
		return out, nil
	}

	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var arr []map[string]any
	if err := json.Unmarshal(b, &arr); err == nil {
		return arr, nil
	}
	var wrapper map[string]any
	if err := json.Unmarshal(b, &wrapper); err != nil {
		return nil, err
	}
	for _, key := range []string{"results", "parts", "items", "data"} {
		if raw, ok := wrapper[key].([]any); ok {
			var out []map[string]any
			for _, el := range raw {
				if m, ok := el.(map[string]any); ok {
					out = append(out, m)
				}
			}
			return out, nil
		}
	}
	return nil, fmt.Errorf("unrecognized JSON structure in %s", path)
}

func strField(m map[string]any, path string) string {
	parts := strings.Split(path, ".")
	var cur any = m
	for _, p := range parts {
		cm, ok := cur.(map[string]any)
		if !ok {
			return ""
		}
		cur, ok = cm[p]
		if !ok || cur == nil {
			return ""
		}
	}
	switch v := cur.(type) {
	case string:
		return strings.TrimSpace(v)
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	default:
		return ""
	}
}

func floatField(m map[string]any, keys ...string) float64 {
	for _, k := range keys {
		if p := floatPtrField(m, k); p != nil {
			return *p
		}
	}
	return 0
}

func floatPtrField(m map[string]any, keys ...string) *float64 {
	for _, k := range keys {
		v, ok := m[k]
		if !ok || v == nil {
			continue
		}
		switch t := v.(type) {
		case float64:
			return &t
		case string:
			if f, err := strconv.ParseFloat(strings.TrimSpace(t), 64); err == nil {
				return &f
			}
		}
	}
	return nil
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
