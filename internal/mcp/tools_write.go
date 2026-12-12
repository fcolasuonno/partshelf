package mcp

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"partshelf/internal/domain"
	"partshelf/internal/service"
)

func (s *Server) writeToolDefs() []toolDef {
	return []toolDef{
		{
			Name:        "propose_edit",
			Description: "Propose a single item edit or stock delta. Returns confirmation_token without modifying the DB.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"item_code":       map[string]any{"type": "string"},
					"item_id":         map[string]any{"type": "integer"},
					"stock_delta":     map[string]any{"type": "number"},
					"set_quantity":    map[string]any{"type": "number"},
					"location_code":   map[string]any{"type": "string"},
					"category_path":   map[string]any{"type": "string"},
					"item_type":       map[string]any{"type": "string"},
					"name":            map[string]any{"type": "string"},
					"notes":           map[string]any{"type": "string"},
					"specs_json":      map[string]any{"type": "string"},
					"pinout_template": map[string]any{"type": "string"},
					"add_tags":        map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
				},
			},
		},
		{
			Name:        "propose_bulk_edit",
			Description: "Propose a batch of item edits, location/category moves, type/spec updates, tag additions, or stock changes. Requires 1 confirmation for the whole batch.",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"edits"},
				"properties": map[string]any{
					"edits": map[string]any{
						"type": "array",
						"items": map[string]any{
							"type": "object",
							"properties": map[string]any{
								"item_code":       map[string]any{"type": "string"},
								"stock_delta":     map[string]any{"type": "number"},
								"set_quantity":    map[string]any{"type": "number"},
								"location_code":   map[string]any{"type": "string"},
								"category_path":   map[string]any{"type": "string"},
								"item_type":       map[string]any{"type": "string"},
								"specs_json":      map[string]any{"type": "string"},
								"pinout_template": map[string]any{"type": "string"},
								"add_tags":        map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
							},
						},
					},
				},
			},
		},
		{
			Name:        "propose_create_item",
			Description: "Propose creating a new inventory item. Returns confirmation_token.",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"name"},
				"properties": map[string]any{
					"name":          map[string]any{"type": "string"},
					"item_type":     map[string]any{"type": "string"},
					"sku_or_mpn":    map[string]any{"type": "string"},
					"category_path": map[string]any{"type": "string"},
					"location_code": map[string]any{"type": "string"},
					"quantity":      map[string]any{"type": "number"},
					"unit":          map[string]any{"type": "string"},
					"tags":          map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					"specs_json":    map[string]any{"type": "string"},
					"purchase_url":  map[string]any{"type": "string"},
					"supplier":      map[string]any{"type": "string"},
					"unit_cost":     map[string]any{"type": "number"},
				},
			},
		},
		{
			Name:        "propose_project_allocation",
			Description: "Propose allocating an item to a project. Returns confirmation_token.",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"project_code", "item_code"},
				"properties": map[string]any{
					"project_code": map[string]any{"type": "string"},
					"item_code":    map[string]any{"type": "string"},
					"quantity":     map[string]any{"type": "number"},
					"reusable":     map[string]any{"type": "boolean"},
					"pin_map_json": map[string]any{"type": "string"},
					"notes":        map[string]any{"type": "string"},
				},
			},
		},
		{
			Name:        "propose_delete",
			Description: "Propose deleting an item or empty location. Returns confirmation_token.",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"entity_type", "code"},
				"properties": map[string]any{
					"entity_type": map[string]any{"type": "string", "enum": []string{"item", "location"}},
					"code":        map[string]any{"type": "string"},
				},
			},
		},
		{
			Name:        "propose_create_location",
			Description: "Propose creating a new storage location. Returns confirmation_token.",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"name"},
				"properties": map[string]any{
					"name":        map[string]any{"type": "string"},
					"code":        map[string]any{"type": "string"},
					"parent_code": map[string]any{"type": "string"},
					"notes":       map[string]any{"type": "string"},
				},
			},
		},
		{
			Name:        "propose_create_project",
			Description: "Propose creating a new project. Returns confirmation_token.",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"name"},
				"properties": map[string]any{
					"name":   map[string]any{"type": "string"},
					"code":   map[string]any{"type": "string"},
					"status": map[string]any{"type": "string", "enum": []string{"idea", "active", "deployed", "archived"}},
					"notes":  map[string]any{"type": "string"},
				},
			},
		},
		{
			Name:        "propose_dismantle_project",
			Description: "Propose dismantling a project and returning all reusable allocated items/instances to stock.",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"project_code"},
				"properties": map[string]any{
					"project_code": map[string]any{"type": "string"},
				},
			},
		},
		{
			Name:        "propose_create_instance",
			Description: "Propose creating a tracked board/tool instance on an item. Returns confirmation_token.",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"item_code"},
				"properties": map[string]any{
					"item_code":       map[string]any{"type": "string"},
					"instance_code":   map[string]any{"type": "string"},
					"label":           map[string]any{"type": "string"},
					"status":          map[string]any{"type": "string", "enum": []string{"in_stock", "in_use", "faulty", "retired"}},
					"board_info_json": map[string]any{"type": "string"},
					"notes":           map[string]any{"type": "string"},
				},
			},
		},
		{
			Name:        "confirm_mutation",
			Description: "Execute a previously proposed mutation using its confirmation_token inside one atomic SQLite transaction.",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"confirmation_token"},
				"properties": map[string]any{
					"confirmation_token": map[string]any{"type": "string"},
				},
			},
		},
	}
}

type itemEditOp struct {
	ItemCode       string   `json:"item_code"`
	ItemID         int64    `json:"item_id"`
	StockDelta     *float64 `json:"stock_delta"`
	SetQuantity    *float64 `json:"set_quantity"`
	LocationCode   string   `json:"location_code"`
	CategoryPath   string   `json:"category_path"`
	ItemType       string   `json:"item_type"`
	Name           string   `json:"name"`
	Notes          *string  `json:"notes"`
	SpecsJSON      *string  `json:"specs_json"`
	PinoutTemplate string   `json:"pinout_template"`
	AddTags        []string `json:"add_tags"`
}

func (s *Server) callWriteTool(ctx context.Context, name string, raw json.RawMessage) (any, bool, error) {
	switch name {
	case "propose_edit":
		var op itemEditOp
		if err := json.Unmarshal(raw, &op); err != nil {
			return nil, true, err
		}
		return s.planEdits(ctx, []itemEditOp{op})

	case "propose_bulk_edit":
		var args struct {
			Edits []itemEditOp `json:"edits"`
		}
		if err := json.Unmarshal(raw, &args); err != nil {
			return nil, true, err
		}
		if len(args.Edits) == 0 {
			return nil, true, fmt.Errorf("edits array is empty")
		}
		return s.planEdits(ctx, args.Edits)

	case "propose_create_item":
		var args struct {
			Name         string   `json:"name"`
			ItemType     string   `json:"item_type"`
			SKUOrMPN     string   `json:"sku_or_mpn"`
			CategoryPath string   `json:"category_path"`
			LocationCode string   `json:"location_code"`
			Quantity     float64  `json:"quantity"`
			Unit         string   `json:"unit"`
			Tags         []string `json:"tags"`
			SpecsJSON    string   `json:"specs_json"`
			PurchaseURL  string   `json:"purchase_url"`
			Supplier     string   `json:"supplier"`
			UnitCost     *float64 `json:"unit_cost"`
		}
		if err := json.Unmarshal(raw, &args); err != nil {
			return nil, true, err
		}
		item := &domain.Item{
			Name:        args.Name,
			ItemType:    args.ItemType,
			SKUOrMPN:    args.SKUOrMPN,
			Quantity:    args.Quantity,
			Unit:        args.Unit,
			SpecsJSON:   args.SpecsJSON,
			PurchaseURL: args.PurchaseURL,
			Supplier:    args.Supplier,
			UnitCost:    args.UnitCost,
		}
		if err := item.Validate(); err != nil {
			return nil, true, err
		}
		var locID *int64
		if args.LocationCode != "" {
			loc, err := s.locs.GetByCode(ctx, args.LocationCode)
			if err != nil {
				return nil, true, fmt.Errorf("location %q: %w", args.LocationCode, err)
			}
			locID = &loc.ID
		}
		item.LocationID = locID

		summary := []string{fmt.Sprintf("Create item %q (type=%s, qty=%.2f %s)", item.Name, item.ItemType, item.Quantity, item.Unit)}
		return s.storePending(summary, func(ctx context.Context, tx *sql.Tx) (any, error) {
			if args.CategoryPath != "" {
				cat, err := s.cats.EnsurePath(ctx, tx, args.CategoryPath)
				if err != nil {
					return nil, err
				}
				if cat != nil {
					item.CategoryID = &cat.ID
				}
			}
			if err := s.items.Create(ctx, tx, item, args.Tags); err != nil {
				return nil, err
			}
			return map[string]any{"created_item": item}, nil
		}), true, nil

	case "propose_project_allocation":
		var args struct {
			ProjectCode string  `json:"project_code"`
			ItemCode    string  `json:"item_code"`
			Quantity    float64 `json:"quantity"`
			Reusable    *bool   `json:"reusable"`
			PinMapJSON  string  `json:"pin_map_json"`
			Notes       string  `json:"notes"`
		}
		if err := json.Unmarshal(raw, &args); err != nil {
			return nil, true, err
		}
		proj, err := s.projects.GetByCode(ctx, args.ProjectCode)
		if err != nil {
			return nil, true, fmt.Errorf("project %q: %w", args.ProjectCode, err)
		}
		item, err := s.items.GetByCode(ctx, args.ItemCode)
		if err != nil {
			return nil, true, fmt.Errorf("item %q: %w", args.ItemCode, err)
		}
		qty := args.Quantity
		if qty <= 0 {
			qty = 1
		}
		reusable := true
		if args.Reusable != nil {
			reusable = *args.Reusable
		}
		summary := []string{fmt.Sprintf("Allocate %.2f %s of [%s] %s to project [%s] %s", qty, item.Unit, item.Code, item.Name, proj.Code, proj.Name)}
		return s.storePending(summary, func(ctx context.Context, tx *sql.Tx) (any, error) {
			pi := &domain.ProjectItem{
				ProjectID:    proj.ID,
				ItemID:       item.ID,
				QuantityUsed: qty,
				Reusable:     reusable,
				Status:       "allocated",
				PinMapJSON:   args.PinMapJSON,
				Notes:        args.Notes,
			}
			if err := s.projects.AddProjectItem(ctx, tx, pi); err != nil {
				return nil, err
			}
			if _, err := s.items.AdjustQuantity(ctx, tx, item.ID, -qty, "project_allocate", &proj.ID, nil); err != nil {
				return nil, err
			}
			return map[string]any{"allocated": pi}, nil
		}), true, nil

	case "propose_delete":
		var args struct {
			EntityType string `json:"entity_type"`
			Code       string `json:"code"`
		}
		if err := json.Unmarshal(raw, &args); err != nil {
			return nil, true, err
		}
		switch args.EntityType {
		case "item":
			item, err := s.items.GetByCode(ctx, args.Code)
			if err != nil {
				return nil, true, err
			}
			summary := []string{fmt.Sprintf("DELETE item [%s] %s", item.Code, item.Name)}
			return s.storePending(summary, func(ctx context.Context, tx *sql.Tx) (any, error) {
				return map[string]any{"deleted_item": item.Code}, s.items.Delete(ctx, tx, item.ID)
			}), true, nil
		case "location":
			loc, err := s.locs.GetByCode(ctx, args.Code)
			if err != nil {
				return nil, true, err
			}
			summary := []string{fmt.Sprintf("DELETE location [%s] %s", loc.Code, loc.FullPath)}
			return s.storePending(summary, func(ctx context.Context, tx *sql.Tx) (any, error) {
				return map[string]any{"deleted_location": loc.Code}, s.locs.Delete(ctx, tx, loc.ID)
			}), true, nil
		default:
			return nil, true, fmt.Errorf("unsupported entity_type: %s", args.EntityType)
		}

	case "propose_create_location":
		var args struct {
			Name       string `json:"name"`
			Code       string `json:"code"`
			ParentCode string `json:"parent_code"`
			Notes      string `json:"notes"`
		}
		if err := json.Unmarshal(raw, &args); err != nil {
			return nil, true, err
		}
		if args.Name == "" {
			return nil, true, fmt.Errorf("name is required")
		}
		var parentID *int64
		if args.ParentCode != "" {
			p, err := s.locs.GetByCode(ctx, args.ParentCode)
			if err != nil {
				return nil, true, fmt.Errorf("parent_code %q: %w", args.ParentCode, err)
			}
			parentID = &p.ID
		}
		loc := &domain.Location{ParentID: parentID, Code: args.Code, Name: args.Name, Notes: args.Notes}
		summary := []string{fmt.Sprintf("Create location %q (code=%q)", args.Name, args.Code)}
		return s.storePending(summary, func(ctx context.Context, tx *sql.Tx) (any, error) {
			if err := s.locs.Create(ctx, tx, loc); err != nil {
				return nil, err
			}
			return map[string]any{"created_location": loc}, nil
		}), true, nil

	case "propose_create_project":
		var args struct {
			Name   string `json:"name"`
			Code   string `json:"code"`
			Status string `json:"status"`
			Notes  string `json:"notes"`
		}
		if err := json.Unmarshal(raw, &args); err != nil {
			return nil, true, err
		}
		if args.Name == "" {
			return nil, true, fmt.Errorf("name is required")
		}
		p := &domain.Project{Code: args.Code, Name: args.Name, Status: args.Status, Notes: args.Notes}
		summary := []string{fmt.Sprintf("Create project %q (status=%s)", args.Name, args.Status)}
		return s.storePending(summary, func(ctx context.Context, tx *sql.Tx) (any, error) {
			if err := s.projects.Create(ctx, tx, p); err != nil {
				return nil, err
			}
			return map[string]any{"created_project": p}, nil
		}), true, nil

	case "propose_dismantle_project":
		var args struct {
			ProjectCode string `json:"project_code"`
		}
		if err := json.Unmarshal(raw, &args); err != nil {
			return nil, true, err
		}
		proj, err := s.projects.GetByCode(ctx, args.ProjectCode)
		if err != nil {
			return nil, true, err
		}
		bom, err := s.projects.ListItems(ctx, proj.ID)
		if err != nil {
			return nil, true, err
		}
		summary := []string{fmt.Sprintf("Dismantle project [%s] %s (%d BOM entries)", proj.Code, proj.Name, len(bom))}
		return s.storePending(summary, func(ctx context.Context, tx *sql.Tx) (any, error) {
			returned := 0
			for _, pi := range bom {
				if pi.Status != "allocated" {
					continue
				}
				if pi.Reusable {
					if err := s.projects.UpdateProjectItemStatus(ctx, tx, pi.ID, "returned"); err != nil {
						return nil, err
					}
					if _, err := s.items.AdjustQuantity(ctx, tx, pi.ItemID, pi.QuantityUsed, "project_return", &proj.ID, pi.InstanceID); err != nil {
						return nil, err
					}
					if pi.InstanceID != nil {
						if _, err := tx.ExecContext(ctx, `UPDATE item_instances SET status = 'in_stock', project_id = NULL, updated_at = CURRENT_TIMESTAMP WHERE id = ?`, *pi.InstanceID); err != nil {
							return nil, err
						}
					}
					returned++
				} else {
					if err := s.projects.UpdateProjectItemStatus(ctx, tx, pi.ID, "consumed"); err != nil {
						return nil, err
					}
				}
			}
			if _, err := tx.ExecContext(ctx, `UPDATE projects SET status = 'dismantled', updated_at = CURRENT_TIMESTAMP WHERE id = ?`, proj.ID); err != nil {
				return nil, err
			}
			return map[string]any{"dismantled": proj.Code, "returned_items": returned}, nil
		}), true, nil

	case "propose_create_instance":
		var args struct {
			ItemCode      string `json:"item_code"`
			InstanceCode  string `json:"instance_code"`
			Label         string `json:"label"`
			Status        string `json:"status"`
			BoardInfoJSON string `json:"board_info_json"`
			Notes         string `json:"notes"`
		}
		if err := json.Unmarshal(raw, &args); err != nil {
			return nil, true, err
		}
		item, err := s.items.GetByCode(ctx, args.ItemCode)
		if err != nil {
			return nil, true, err
		}
		inst := &domain.ItemInstance{
			ItemID:        item.ID,
			InstanceCode:  args.InstanceCode,
			Label:         args.Label,
			Status:        args.Status,
			BoardInfoJSON: args.BoardInfoJSON,
			Notes:         args.Notes,
		}
		summary := []string{fmt.Sprintf("Create tracked instance on [%s] %s (label=%q)", item.Code, item.Name, args.Label)}
		return s.storePending(summary, func(ctx context.Context, tx *sql.Tx) (any, error) {
			if err := s.instances.Create(ctx, tx, inst); err != nil {
				return nil, err
			}
			return map[string]any{"created_instance": inst}, nil
		}), true, nil

	case "confirm_mutation":
		var args struct {
			Token string `json:"confirmation_token"`
		}
		if err := json.Unmarshal(raw, &args); err != nil {
			return nil, true, err
		}
		s.mu.Lock()
		plan, ok := s.pending[args.Token]
		if ok {
			delete(s.pending, args.Token)
		}
		s.mu.Unlock()
		if !ok {
			return nil, true, fmt.Errorf("invalid or already used confirmation_token")
		}
		if time.Now().After(plan.Expires) {
			return nil, true, fmt.Errorf("confirmation_token expired")
		}

		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return nil, true, err
		}
		defer func() { _ = tx.Rollback() }()

		res, err := plan.Exec(ctx, tx)
		if err != nil {
			return nil, true, err
		}
		if err := tx.Commit(); err != nil {
			return nil, true, err
		}
		return map[string]any{
			"status":  "committed",
			"summary": plan.Summary,
			"result":  res,
		}, true, nil

	default:
		return nil, false, nil
	}
}

func (s *Server) planEdits(ctx context.Context, ops []itemEditOp) (any, bool, error) {
	var summary []string
	type resolvedOp struct {
		item  *domain.Item
		op    itemEditOp
		locID *int64
	}
	var resolved []resolvedOp

	for _, op := range ops {
		var item *domain.Item
		var err error
		if op.ItemID > 0 {
			item, err = s.items.GetByID(ctx, op.ItemID)
		} else if op.ItemCode != "" {
			item, err = s.items.GetByCode(ctx, op.ItemCode)
		} else {
			return nil, true, fmt.Errorf("each edit requires item_code or item_id")
		}
		if err != nil {
			return nil, true, err
		}
		var newLocID *int64
		if op.LocationCode != "" {
			loc, err := s.locs.GetByCode(ctx, op.LocationCode)
			if err != nil {
				return nil, true, fmt.Errorf("location %q: %w", op.LocationCode, err)
			}
			newLocID = &loc.ID
		}
		desc := fmt.Sprintf("[%s] %s:", item.Code, item.Name)
		if op.StockDelta != nil {
			desc += fmt.Sprintf(" stock %+.2f (%.2f -> %.2f)", *op.StockDelta, item.Quantity, item.Quantity+*op.StockDelta)
		}
		if op.SetQuantity != nil {
			desc += fmt.Sprintf(" set qty %.2f -> %.2f", item.Quantity, *op.SetQuantity)
		}
		if newLocID != nil {
			desc += fmt.Sprintf(" move to %s", op.LocationCode)
		}
		if op.CategoryPath != "" {
			desc += fmt.Sprintf(" category=%q", op.CategoryPath)
		}
		if op.ItemType != "" {
			desc += fmt.Sprintf(" type=%s", op.ItemType)
		}
		if op.SpecsJSON != nil {
			desc += " update specs"
		}
		var pinoutJSON *string
		if op.PinoutTemplate != "" {
			pj, err := service.GetPinoutTemplateJSON(op.PinoutTemplate)
			if err != nil {
				return nil, true, err
			}
			pinoutJSON = &pj
			desc += fmt.Sprintf(" pinout=%s", op.PinoutTemplate)
		}
		if len(op.AddTags) > 0 {
			desc += fmt.Sprintf(" add tags %v", op.AddTags)
		}
		_ = pinoutJSON
		summary = append(summary, desc)
		resolved = append(resolved, resolvedOp{item: item, op: op, locID: newLocID})
	}

	return s.storePending(summary, func(ctx context.Context, tx *sql.Tx) (any, error) {
		for _, r := range resolved {
			if r.op.StockDelta != nil {
				if _, err := s.items.AdjustQuantity(ctx, tx, r.item.ID, *r.op.StockDelta, "mcp_edit", nil, nil); err != nil {
					return nil, err
				}
			}
			if r.op.SetQuantity != nil {
				delta := *r.op.SetQuantity - r.item.Quantity
				if _, err := s.items.AdjustQuantity(ctx, tx, r.item.ID, delta, "mcp_edit", nil, nil); err != nil {
					return nil, err
				}
			}
			if r.locID != nil || r.op.CategoryPath != "" || r.op.ItemType != "" || r.op.Name != "" || r.op.Notes != nil || r.op.SpecsJSON != nil || r.op.PinoutTemplate != "" {
				fresh, err := s.items.GetByID(ctx, r.item.ID)
				if err != nil {
					return nil, err
				}
				if r.locID != nil {
					fresh.LocationID = r.locID
				}
				if r.op.CategoryPath != "" {
					cat, err := s.cats.EnsurePath(ctx, tx, r.op.CategoryPath)
					if err != nil {
						return nil, err
					}
					if cat != nil {
						fresh.CategoryID = &cat.ID
					}
				}
				if r.op.ItemType != "" {
					fresh.ItemType = r.op.ItemType
				}
				if r.op.Name != "" {
					fresh.Name = r.op.Name
				}
				if r.op.Notes != nil {
					fresh.Notes = *r.op.Notes
				}
				if r.op.SpecsJSON != nil {
					fresh.SpecsJSON = *r.op.SpecsJSON
				}
				if r.op.PinoutTemplate != "" {
					pj, err := service.GetPinoutTemplateJSON(r.op.PinoutTemplate)
					if err != nil {
						return nil, err
					}
					fresh.PinoutJSON = &pj
				}
				if err := s.items.Update(ctx, tx, fresh, nil); err != nil {
					return nil, err
				}
			}
			if len(r.op.AddTags) > 0 {
				if err := s.tags.AddTagsToItem(ctx, tx, r.item.ID, r.op.AddTags); err != nil {
					return nil, err
				}
			}
		}
		return map[string]any{"updated_count": len(resolved)}, nil
	}), true, nil
}
