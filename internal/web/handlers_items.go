package web

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"partshelf/internal/domain"
	"partshelf/internal/service"
)

func (s *Server) handleItemsList(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := r.URL.Query()

	page := 1
	if p, err := strconv.Atoi(q.Get("page")); err == nil && p > 1 {
		page = p
	}
	const perPage = 100

	filter := domain.ItemFilter{
		Query:        q.Get("q"),
		ItemType:     q.Get("type"),
		Tag:          q.Get("tag"),
		LowStockOnly: q.Get("low_stock") == "1" || q.Get("low_stock") == "true",
		Limit:        perPage,
		Offset:       (page - 1) * perPage,
	}
	if cid, err := strconv.ParseInt(q.Get("category_id"), 10, 64); err == nil && cid > 0 {
		filter.CategoryID = &cid
	}
	if lid, err := strconv.ParseInt(q.Get("location_id"), 10, 64); err == nil && lid > 0 {
		filter.LocationID = &lid
	}

	items, err := s.items.List(ctx, filter)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	if r.Header.Get("HX-Request") == "true" && r.Header.Get("HX-Target") == "items-table-container" {
		s.renderPartial(w, "items_table.html", map[string]any{
			"Items":   items,
			"Page":    page,
			"HasNext": len(items) == perPage,
		})
		return
	}

	stats, _ := s.items.Stats(ctx)
	locs, _ := s.locs.List(ctx)
	cats, _ := s.cats.List(ctx)
	tags, _ := s.tags.List(ctx)
	types, _ := s.types.List(ctx)

	s.renderPage(w, "items_list.html", map[string]any{
		"Nav":        "items",
		"Stats":      stats,
		"Items":      items,
		"Locations":  locs,
		"Categories": cats,
		"Tags":       tags,
		"Types":      types,
		"Filter":     filter,
		"Page":       page,
		"HasNext":    len(items) == perPage,
	})
}

func (s *Server) handleItemNewForm(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	locs, _ := s.locs.List(ctx)
	cats, _ := s.cats.List(ctx)
	types, _ := s.types.List(ctx)
	s.renderPage(w, "item_form.html", map[string]any{
		"Nav":             "items",
		"IsNew":           true,
		"Item":            &domain.Item{ItemType: "electronic", Unit: "pcs", Currency: "GBP", SpecsJSON: "{}"},
		"Locations":       locs,
		"Categories":      cats,
		"Types":           types,
		"PinoutTemplates": service.ListPinoutTemplates(),
	})
}

func (s *Server) handleItemEditForm(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	item, err := s.items.GetByID(ctx, id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	locs, _ := s.locs.List(ctx)
	cats, _ := s.cats.List(ctx)
	types, _ := s.types.List(ctx)
	s.renderPage(w, "item_form.html", map[string]any{
		"Nav":             "items",
		"IsNew":           false,
		"Item":            item,
		"Locations":       locs,
		"Categories":      cats,
		"Types":           types,
		"PinoutTemplates": service.ListPinoutTemplates(),
	})
}

func (s *Server) handleItemCreate(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	item, tags := parseItemForm(r)
	if tmplKey := strings.TrimSpace(r.FormValue("pinout_template")); tmplKey != "" && item.PinoutJSON == nil {
		if pj, err := service.GetPinoutTemplateJSON(tmplKey); err == nil {
			item.PinoutJSON = &pj
		}
	}
	if err := s.items.Create(r.Context(), nil, item, tags); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	http.Redirect(w, r, "/items/"+strconv.FormatInt(item.ID, 10), http.StatusSeeOther)
}

func (s *Server) handleItemUpdate(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	existing, err := s.items.GetByID(r.Context(), id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	item, tags := parseItemForm(r)
	item.ID = existing.ID
	if item.Code == "" {
		item.Code = existing.Code
	}
	if item.PinoutJSON == nil {
		item.PinoutJSON = existing.PinoutJSON
	}
	if tmplKey := strings.TrimSpace(r.FormValue("pinout_template")); tmplKey != "" {
		if pj, err := service.GetPinoutTemplateJSON(tmplKey); err == nil {
			item.PinoutJSON = &pj
		}
	}
	if err := s.items.Update(r.Context(), nil, item, &tags); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	http.Redirect(w, r, "/items/"+strconv.FormatInt(id, 10), http.StatusSeeOther)
}

func (s *Server) handleItemClone(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	orig, err := s.items.GetByID(r.Context(), id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	clone := &domain.Item{
		SKUOrMPN:    orig.SKUOrMPN,
		Name:        orig.Name + " (Copy)",
		ItemType:    orig.ItemType,
		CategoryID:  orig.CategoryID,
		LocationID:  orig.LocationID,
		Quantity:    0,
		Unit:        orig.Unit,
		MinQuantity: orig.MinQuantity,
		UnitCost:    orig.UnitCost,
		Currency:    orig.Currency,
		PurchaseURL: orig.PurchaseURL,
		Supplier:    orig.Supplier,
		Notes:       orig.Notes,
		SpecsJSON:   orig.SpecsJSON,
		PinoutJSON:  orig.PinoutJSON,
	}
	if err := s.items.Create(r.Context(), nil, clone, orig.Tags); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/items/"+strconv.FormatInt(clone.ID, 10)+"/edit", http.StatusSeeOther)
}

func (s *Server) handleItemsExportCSV(w http.ResponseWriter, r *http.Request) {
	items, err := s.items.List(r.Context(), domain.ItemFilter{Limit: 5000})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="partshelf-inventory.csv"`)
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"code", "name", "sku_or_mpn", "type", "category", "location_code", "location_path", "quantity", "unit", "min_quantity", "unit_cost", "currency", "supplier", "purchase_url", "tags"})
	for _, it := range items {
		cost := ""
		if it.UnitCost != nil {
			cost = strconv.FormatFloat(*it.UnitCost, 'f', -1, 64)
		}
		_ = cw.Write([]string{
			it.Code, it.Name, it.SKUOrMPN, it.ItemType, it.CategoryPath,
			it.LocationCode, it.LocationPath,
			strconv.FormatFloat(it.Quantity, 'f', -1, 64), it.Unit,
			strconv.FormatFloat(it.MinQuantity, 'f', -1, 64),
			cost, it.Currency, it.Supplier, it.PurchaseURL, strings.Join(it.Tags, "; "),
		})
	}
	cw.Flush()
}

func (s *Server) handleItemDelete(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if err := s.items.Delete(r.Context(), nil, id); err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	http.Redirect(w, r, "/items", http.StatusSeeOther)
}

func (s *Server) handleItemDetail(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	item, err := s.items.GetByID(ctx, id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	instances, _ := s.instances.ListByItem(ctx, id)
	usedIn, _ := s.projects.ListByItem(ctx, id)
	atts, _ := s.atts.ListByEntity(ctx, "item", id)
	ledger, _ := s.items.ListLedger(ctx, id, 15)
	locs, _ := s.locs.List(ctx)
	allProjects, _ := s.projects.List(ctx)

	var pinoutDef *domain.PinoutDefinition
	if item.PinoutJSON != nil && strings.TrimSpace(*item.PinoutJSON) != "" {
		if def, err := service.ValidatePinoutJSON(*item.PinoutJSON); err == nil {
			pinoutDef = def
		}
	}

	s.renderPage(w, "item_detail.html", map[string]any{
		"Nav":             "items",
		"Item":            item,
		"Instances":       instances,
		"UsedIn":          usedIn,
		"Attachments":     atts,
		"Ledger":          ledger,
		"Locations":       locs,
		"Projects":        allProjects,
		"Pinout":          pinoutDef,
		"PinoutTemplates": service.ListPinoutTemplates(),
	})
}

func (s *Server) handleItemStockAdjust(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	_ = r.ParseForm()
	delta, err := strconv.ParseFloat(r.FormValue("delta"), 64)
	if err != nil {
		http.Error(w, "invalid delta", http.StatusBadRequest)
		return
	}
	reason := strings.TrimSpace(r.FormValue("reason"))
	if reason == "" {
		reason = "manual_adjust"
	}
	if _, err := s.invSvc.AdjustStock(r.Context(), id, delta, reason); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if r.Header.Get("HX-Request") == "true" {
		item, err := s.items.GetByID(r.Context(), id)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		s.renderPartial(w, "stock_badge.html", map[string]any{"Item": item})
		return
	}
	http.Redirect(w, r, "/items/"+strconv.FormatInt(id, 10), http.StatusSeeOther)
}

func (s *Server) handleItemPinoutUpdate(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	item, err := s.items.GetByID(r.Context(), id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	_ = r.ParseForm()
	if tmplKey := strings.TrimSpace(r.FormValue("template")); tmplKey != "" {
		pj, err := service.GetPinoutTemplateJSON(tmplKey)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		item.PinoutJSON = &pj
	} else {
		raw := strings.TrimSpace(r.FormValue("pinout_json"))
		if raw == "" {
			item.PinoutJSON = nil
		} else {
			if _, err := service.ValidatePinoutJSON(raw); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			item.PinoutJSON = &raw
		}
	}
	if err := s.items.Update(r.Context(), nil, item, nil); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	http.Redirect(w, r, "/items/"+strconv.FormatInt(id, 10), http.StatusSeeOther)
}

func (s *Server) handleItemCreateProject(w http.ResponseWriter, r *http.Request) {
	itemID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	_ = r.ParseForm()
	qty, _ := strconv.ParseFloat(r.FormValue("quantity"), 64)
	if qty <= 0 {
		qty = 1
	}
	reusable := r.FormValue("reusable") == "1" || r.FormValue("reusable") == "on"

	var projectID int64
	if existingID, err := strconv.ParseInt(r.FormValue("existing_project_id"), 10, 64); err == nil && existingID > 0 {
		projectID = existingID
	} else {
		p := &domain.Project{
			Name:   strings.TrimSpace(r.FormValue("project_name")),
			Status: strings.TrimSpace(r.FormValue("status")),
			Notes:  strings.TrimSpace(r.FormValue("notes")),
		}
		if p.Name == "" {
			http.Error(w, "project_name or existing_project_id is required", http.StatusBadRequest)
			return
		}
		if err := s.projects.Create(r.Context(), nil, p); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		projectID = p.ID
	}

	if _, err := s.invSvc.AllocateToProject(r.Context(), projectID, itemID, nil, qty, reusable, "{}", ""); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	http.Redirect(w, r, "/projects/"+strconv.FormatInt(projectID, 10), http.StatusSeeOther)
}

func (s *Server) handleInstanceCreate(w http.ResponseWriter, r *http.Request) {
	itemID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	_ = r.ParseForm()
	inst := &domain.ItemInstance{
		ItemID:        itemID,
		InstanceCode:  strings.TrimSpace(r.FormValue("instance_code")),
		Label:         strings.TrimSpace(r.FormValue("label")),
		Status:        strings.TrimSpace(r.FormValue("status")),
		BoardInfoJSON: strings.TrimSpace(r.FormValue("board_info_json")),
		Notes:         strings.TrimSpace(r.FormValue("notes")),
	}
	if lid, err := strconv.ParseInt(r.FormValue("location_id"), 10, 64); err == nil && lid > 0 {
		inst.LocationID = &lid
	}
	if inst.BoardInfoJSON != "" {
		var js any
		if err := json.Unmarshal([]byte(inst.BoardInfoJSON), &js); err != nil {
			b, _ := json.Marshal(map[string]string{"raw": inst.BoardInfoJSON})
			inst.BoardInfoJSON = string(b)
		}
	}
	if err := s.instances.Create(r.Context(), nil, inst); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	http.Redirect(w, r, "/items/"+strconv.FormatInt(itemID, 10)+"#instance-"+strconv.FormatInt(inst.ID, 10), http.StatusSeeOther)
}

func (s *Server) handleInstanceUpdate(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	inst, err := s.instances.GetByID(r.Context(), id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	_ = r.ParseForm()
	if st := strings.TrimSpace(r.FormValue("status")); st != "" {
		inst.Status = st
	}
	if lbl := strings.TrimSpace(r.FormValue("label")); lbl != "" {
		inst.Label = lbl
	}
	if err := s.instances.Update(r.Context(), nil, inst); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	http.Redirect(w, r, "/items/"+strconv.FormatInt(inst.ItemID, 10), http.StatusSeeOther)
}

func (s *Server) handleInstanceDelete(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	inst, err := s.instances.GetByID(r.Context(), id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	_ = s.instances.Delete(r.Context(), nil, id)
	http.Redirect(w, r, "/items/"+strconv.FormatInt(inst.ItemID, 10), http.StatusSeeOther)
}

func (s *Server) handleAttachmentUpload(w http.ResponseWriter, r *http.Request) {
	itemID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		http.Error(w, "missing file", http.StatusBadRequest)
		return
	}
	defer file.Close()

	kind := strings.TrimSpace(r.FormValue("kind"))
	isPrimary := r.FormValue("is_primary") == "1" || r.FormValue("is_primary") == "on"
	if _, err := s.mediaSvc.SaveUpload(r.Context(), "item", itemID, kind, header.Filename, header.Header.Get("Content-Type"), file, isPrimary); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/items/"+strconv.FormatInt(itemID, 10), http.StatusSeeOther)
}

func (s *Server) handleItemGenerateImage(w http.ResponseWriter, r *http.Request) {
	itemID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	item, err := s.items.GetByID(r.Context(), itemID)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	_ = r.ParseForm()
	kind := strings.TrimSpace(r.FormValue("kind"))
	if kind == "" {
		kind = service.DetectComponentKind(item.Name, item.CategoryPath)
	}
	pngBytes, err := service.GenerateComponentPNG(kind, item.Name, item.CategoryPath)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if _, err := s.mediaSvc.SaveUpload(r.Context(), "item", itemID, "image", item.Code+"_"+kind+".png", "image/png", bytes.NewReader(pngBytes), true); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/items/"+strconv.FormatInt(itemID, 10), http.StatusSeeOther)
}

func (s *Server) handleGenerateMissingImages(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	all, err := s.items.List(ctx, domain.ItemFilter{Limit: 500})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	for _, item := range all {
		if item.PrimaryThumb != "" {
			continue
		}
		kind := service.DetectComponentKind(item.Name, item.CategoryPath)
		pngBytes, err := service.GenerateComponentPNG(kind, item.Name, item.CategoryPath)
		if err != nil {
			continue
		}
		_, _ = s.mediaSvc.SaveUpload(ctx, "item", item.ID, "image", item.Code+"_"+kind+".png", "image/png", bytes.NewReader(pngBytes), true)
	}
	http.Redirect(w, r, "/items", http.StatusSeeOther)
}

func (s *Server) handleAttachmentDelete(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	att, err := s.atts.GetByID(r.Context(), id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	_ = s.mediaSvc.Delete(r.Context(), id)
	http.Redirect(w, r, "/items/"+strconv.FormatInt(att.EntityID, 10), http.StatusSeeOther)
}

func parseItemForm(r *http.Request) (*domain.Item, []string) {
	qty, _ := strconv.ParseFloat(r.FormValue("quantity"), 64)
	minQty, _ := strconv.ParseFloat(r.FormValue("min_quantity"), 64)
	var catID *int64
	if v, err := strconv.ParseInt(r.FormValue("category_id"), 10, 64); err == nil && v > 0 {
		catID = &v
	}
	var locID *int64
	if v, err := strconv.ParseInt(r.FormValue("location_id"), 10, 64); err == nil && v > 0 {
		locID = &v
	}
	var unitCost *float64
	if raw := strings.TrimSpace(r.FormValue("unit_cost")); raw != "" {
		if v, err := strconv.ParseFloat(raw, 64); err == nil {
			unitCost = &v
		}
	}
	specs := strings.TrimSpace(r.FormValue("specs_json"))
	if specs == "" {
		specs = "{}"
	}
	var pinout *string
	if rawPinout := strings.TrimSpace(r.FormValue("pinout_json")); rawPinout != "" {
		pinout = &rawPinout
	}

	var tags []string
	for _, t := range strings.Split(r.FormValue("tags"), ",") {
		t = strings.TrimSpace(t)
		if t != "" {
			tags = append(tags, t)
		}
	}

	return &domain.Item{
		Code:        strings.TrimSpace(r.FormValue("code")),
		SKUOrMPN:    strings.TrimSpace(r.FormValue("sku_or_mpn")),
		Name:        strings.TrimSpace(r.FormValue("name")),
		ItemType:    strings.TrimSpace(r.FormValue("item_type")),
		CategoryID:  catID,
		LocationID:  locID,
		Quantity:    qty,
		Unit:        strings.TrimSpace(r.FormValue("unit")),
		MinQuantity: minQty,
		UnitCost:    unitCost,
		Currency:    strings.TrimSpace(r.FormValue("currency")),
		PurchaseURL: strings.TrimSpace(r.FormValue("purchase_url")),
		Supplier:    strings.TrimSpace(r.FormValue("supplier")),
		Notes:       strings.TrimSpace(r.FormValue("notes")),
		SpecsJSON:   specs,
		PinoutJSON:  pinout,
	}, tags
}
