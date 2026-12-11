package web

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"partshelf/internal/domain"
)

func (s *Server) handleScanRedirect(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")
	s.redirectScanCode(w, r, code)
}

func (s *Server) handleScanQuery(w http.ResponseWriter, r *http.Request) {
	code := strings.TrimSpace(r.URL.Query().Get("q"))
	if code == "" {
		http.Redirect(w, r, "/items", http.StatusSeeOther)
		return
	}
	if _, err := s.items.ResolveScanCode(r.Context(), code); err == nil {
		s.redirectScanCode(w, r, code)
		return
	}
	http.Redirect(w, r, "/items?q="+code, http.StatusSeeOther)
}

func (s *Server) redirectScanCode(w http.ResponseWriter, r *http.Request, code string) {
	target, err := s.items.ResolveScanCode(r.Context(), code)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	switch target.Kind {
	case "location":
		http.Redirect(w, r, fmt.Sprintf("/locations/%d", target.LocationID), http.StatusFound)
	case "item":
		http.Redirect(w, r, fmt.Sprintf("/items/%d", target.ItemID), http.StatusFound)
	case "instance":
		http.Redirect(w, r, fmt.Sprintf("/items/%d#instance-%d", target.ItemID, target.InstanceID), http.StatusFound)
	default:
		http.NotFound(w, r)
	}
}

func (s *Server) handleLocationsList(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	locs, _ := s.locs.List(ctx)
	cats, _ := s.cats.List(ctx)
	types, _ := s.types.List(ctx)
	s.renderPage(w, "locations.html", map[string]any{
		"Nav":        "locations",
		"Locations":  locs,
		"Categories": cats,
		"Types":      types,
	})
}

func (s *Server) handleLocationDetail(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	loc, err := s.locs.GetByID(ctx, id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	items, _ := s.items.List(ctx, domain.ItemFilter{LocationID: &id, Limit: 200})
	allLocs, _ := s.locs.List(ctx)
	s.renderPage(w, "location_detail.html", map[string]any{
		"Nav":       "locations",
		"Location":  loc,
		"Items":     items,
		"Locations": allLocs,
	})
}

func (s *Server) handleLocationCreate(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	var parentID *int64
	if v, err := strconv.ParseInt(r.FormValue("parent_id"), 10, 64); err == nil && v > 0 {
		parentID = &v
	}
	loc := &domain.Location{
		ParentID: parentID,
		Code:     strings.TrimSpace(r.FormValue("code")),
		Name:     strings.TrimSpace(r.FormValue("name")),
		Notes:    strings.TrimSpace(r.FormValue("notes")),
	}
	if err := s.locs.Create(r.Context(), nil, loc); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	http.Redirect(w, r, "/locations", http.StatusSeeOther)
}

func (s *Server) handleLocationUpdate(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	loc, err := s.locs.GetByID(r.Context(), id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	_ = r.ParseForm()
	loc.Name = strings.TrimSpace(r.FormValue("name"))
	loc.Code = strings.TrimSpace(r.FormValue("code"))
	loc.Notes = strings.TrimSpace(r.FormValue("notes"))
	if v, err := strconv.ParseInt(r.FormValue("parent_id"), 10, 64); err == nil && v > 0 {
		loc.ParentID = &v
	} else {
		loc.ParentID = nil
	}
	if err := s.locs.Update(r.Context(), nil, loc); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	http.Redirect(w, r, "/locations/"+strconv.FormatInt(id, 10), http.StatusSeeOther)
}

func (s *Server) handleLocationDelete(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if err := s.locs.Delete(r.Context(), nil, id); err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	http.Redirect(w, r, "/locations", http.StatusSeeOther)
}

func (s *Server) handleCategoryCreate(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	var parentID *int64
	if v, err := strconv.ParseInt(r.FormValue("parent_id"), 10, 64); err == nil && v > 0 {
		parentID = &v
	}
	cat := &domain.Category{
		ParentID: parentID,
		Name:     strings.TrimSpace(r.FormValue("name")),
	}
	if err := s.cats.Create(r.Context(), nil, cat); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	http.Redirect(w, r, "/locations", http.StatusSeeOther)
}

func (s *Server) handleCategoryDelete(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if err := s.cats.Delete(r.Context(), nil, id); err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	http.Redirect(w, r, "/locations", http.StatusSeeOther)
}

func (s *Server) handleItemTypeCreate(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	name := strings.TrimSpace(r.FormValue("name"))
	if err := s.types.Ensure(r.Context(), nil, name); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	http.Redirect(w, r, "/locations", http.StatusSeeOther)
}

func (s *Server) handleItemTypeDelete(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if err := s.types.Delete(r.Context(), id); err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	http.Redirect(w, r, "/locations", http.StatusSeeOther)
}
