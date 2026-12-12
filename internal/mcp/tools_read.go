package mcp

import (
	"context"
	"encoding/json"
	"fmt"

	"partshelf/internal/domain"
	"partshelf/internal/service"
)

func (s *Server) readToolDefs() []toolDef {
	return []toolDef{
		{
			Name:        "search_inventory",
			Description: "Search inventory items using full-text search and structured filters.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"query":          map[string]any{"type": "string"},
					"category":       map[string]any{"type": "string"},
					"location_code":  map[string]any{"type": "string"},
					"item_type":      map[string]any{"type": "string", "enum": []string{"electronic", "tool", "consumable", "hardware", "other"}},
					"tag":            map[string]any{"type": "string"},
					"low_stock_only": map[string]any{"type": "boolean"},
					"limit":          map[string]any{"type": "integer"},
				},
			},
		},
		{
			Name:        "get_item",
			Description: "Fetch full item details by id or code, including instances, tags, attachments, pinout, and used_in projects.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"id":   map[string]any{"type": "integer"},
					"code": map[string]any{"type": "string"},
				},
			},
		},
		{
			Name:        "list_locations",
			Description: "Return hierarchical storage locations with item counts.",
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
		},
		{
			Name:        "get_location_contents",
			Description: "List all items stored in a location by location_code or location_id.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"location_id":   map[string]any{"type": "integer"},
					"location_code": map[string]any{"type": "string"},
				},
			},
		},
		{
			Name:        "list_projects",
			Description: "List all projects and their statuses.",
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
		},
		{
			Name:        "get_project",
			Description: "Inspect a project by id or code, including BOM, allocated instances, and GPIO pin mappings.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"id":   map[string]any{"type": "integer"},
					"code": map[string]any{"type": "string"},
				},
			},
		},
		{
			Name:        "list_categories",
			Description: "Return hierarchical categories with item counts.",
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
		},
		{
			Name:        "list_item_types",
			Description: "Return all registered item types with item counts.",
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
		},
		{
			Name:        "list_pinout_templates",
			Description: "List built-in MCU/board pinout templates available to assign to items.",
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
		},
		{
			Name:        "check_project_pin_conflicts",
			Description: "Check a project's GPIO pin mappings against board pinout definitions for strapping/reserved conflicts.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"id":   map[string]any{"type": "integer"},
					"code": map[string]any{"type": "string"},
				},
			},
		},
	}
}

func (s *Server) callReadTool(ctx context.Context, name string, raw json.RawMessage) (any, bool, error) {
	switch name {
	case "search_inventory":
		var f domain.ItemFilter
		if err := json.Unmarshal(raw, &f); err != nil {
			return nil, true, err
		}
		items, err := s.items.List(ctx, f)
		return map[string]any{"items": items, "count": len(items)}, true, err

	case "get_item":
		var args struct {
			ID   int64  `json:"id"`
			Code string `json:"code"`
		}
		if err := json.Unmarshal(raw, &args); err != nil {
			return nil, true, err
		}
		var item *domain.Item
		var err error
		if args.ID > 0 {
			item, err = s.items.GetByID(ctx, args.ID)
		} else if args.Code != "" {
			item, err = s.items.GetByCode(ctx, args.Code)
		} else {
			return nil, true, fmt.Errorf("id or code is required")
		}
		if err != nil {
			return nil, true, err
		}
		instances, _ := s.instances.ListByItem(ctx, item.ID)
		usedIn, _ := s.projects.ListByItem(ctx, item.ID)
		atts, _ := s.atts.ListByEntity(ctx, "item", item.ID)
		return map[string]any{
			"item":        item,
			"instances":   instances,
			"used_in":     usedIn,
			"attachments": atts,
		}, true, nil

	case "list_locations":
		locs, err := s.locs.List(ctx)
		return map[string]any{"locations": locs, "count": len(locs)}, true, err

	case "get_location_contents":
		var args struct {
			LocationID   int64  `json:"location_id"`
			LocationCode string `json:"location_code"`
		}
		if err := json.Unmarshal(raw, &args); err != nil {
			return nil, true, err
		}
		var loc *domain.Location
		var err error
		if args.LocationID > 0 {
			loc, err = s.locs.GetByID(ctx, args.LocationID)
		} else if args.LocationCode != "" {
			loc, err = s.locs.GetByCode(ctx, args.LocationCode)
		} else {
			return nil, true, fmt.Errorf("location_id or location_code is required")
		}
		if err != nil {
			return nil, true, err
		}
		items, err := s.items.List(ctx, domain.ItemFilter{LocationID: &loc.ID, Limit: 300})
		return map[string]any{"location": loc, "items": items, "count": len(items)}, true, err

	case "list_projects":
		projs, err := s.projects.List(ctx)
		return map[string]any{"projects": projs, "count": len(projs)}, true, err

	case "get_project":
		var args struct {
			ID   int64  `json:"id"`
			Code string `json:"code"`
		}
		if err := json.Unmarshal(raw, &args); err != nil {
			return nil, true, err
		}
		var proj *domain.Project
		var err error
		if args.ID > 0 {
			proj, err = s.projects.GetByID(ctx, args.ID)
		} else if args.Code != "" {
			proj, err = s.projects.GetByCode(ctx, args.Code)
		} else {
			return nil, true, fmt.Errorf("id or code is required")
		}
		if err != nil {
			return nil, true, err
		}
		bom, _ := s.projects.ListItems(ctx, proj.ID)
		return map[string]any{"project": proj, "bom": bom}, true, nil

	case "list_categories":
		cats, err := s.cats.List(ctx)
		return map[string]any{"categories": cats, "count": len(cats)}, true, err

	case "list_item_types":
		types, err := s.types.List(ctx)
		return map[string]any{"item_types": types, "count": len(types)}, true, err

	case "list_pinout_templates":
		tmpls := service.ListPinoutTemplates()
		return map[string]any{"templates": tmpls, "count": len(tmpls)}, true, nil

	case "check_project_pin_conflicts":
		var args struct {
			ID   int64  `json:"id"`
			Code string `json:"code"`
		}
		if err := json.Unmarshal(raw, &args); err != nil {
			return nil, true, err
		}
		var proj *domain.Project
		var err error
		if args.ID > 0 {
			proj, err = s.projects.GetByID(ctx, args.ID)
		} else if args.Code != "" {
			proj, err = s.projects.GetByCode(ctx, args.Code)
		} else {
			return nil, true, fmt.Errorf("id or code is required")
		}
		if err != nil {
			return nil, true, err
		}
		bom, err := s.projects.ListItems(ctx, proj.ID)
		if err != nil {
			return nil, true, err
		}
		conflicts := service.CheckProjectPinConflicts(bom)
		return map[string]any{"project_code": proj.Code, "conflicts": conflicts, "conflict_count": len(conflicts)}, true, nil

	default:
		return nil, false, nil
	}
}
