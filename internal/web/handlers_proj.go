package web

import (
	"net/http"
	"strconv"
	"strings"

	"partshelf/internal/domain"
	"partshelf/internal/service"
)

func (s *Server) handleProjectsList(w http.ResponseWriter, r *http.Request) {
	projects, err := s.projects.List(r.Context())
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.renderPage(w, "projects.html", map[string]any{
		"Nav":      "projects",
		"Projects": projects,
	})
}

func (s *Server) handleProjectCreate(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	p := &domain.Project{
		Code:   strings.TrimSpace(r.FormValue("code")),
		Name:   strings.TrimSpace(r.FormValue("name")),
		Status: strings.TrimSpace(r.FormValue("status")),
		Notes:  strings.TrimSpace(r.FormValue("notes")),
	}
	if err := s.projects.Create(r.Context(), nil, p); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	http.Redirect(w, r, "/projects/"+strconv.FormatInt(p.ID, 10), http.StatusSeeOther)
}

func (s *Server) handleProjectDetail(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	proj, err := s.projects.GetByID(ctx, id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	bom, _ := s.projects.ListItems(ctx, id)
	allItems, _ := s.items.List(ctx, domain.ItemFilter{Limit: 300})
	conflicts := service.CheckProjectPinConflicts(bom)

	s.renderPage(w, "project_detail.html", map[string]any{
		"Nav":       "projects",
		"Project":   proj,
		"BOM":       bom,
		"AllItems":  allItems,
		"Conflicts": conflicts,
	})
}

func (s *Server) handleProjectStatus(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	proj, err := s.projects.GetByID(r.Context(), id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	_ = r.ParseForm()
	proj.Status = strings.TrimSpace(r.FormValue("status"))
	if err := s.projects.Update(r.Context(), nil, proj); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	http.Redirect(w, r, "/projects/"+strconv.FormatInt(id, 10), http.StatusSeeOther)
}

func (s *Server) handleProjectNotes(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	proj, err := s.projects.GetByID(r.Context(), id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	_ = r.ParseForm()
	proj.Notes = r.FormValue("notes")
	if err := s.projects.Update(r.Context(), nil, proj); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	http.Redirect(w, r, "/projects/"+strconv.FormatInt(id, 10), http.StatusSeeOther)
}

func (s *Server) handleMarkdownPreview(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	text := r.FormValue("text")
	if text == "" {
		text = r.FormValue("notes")
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(service.RenderMarkdown(text)))
}

func (s *Server) handleProjectAllocate(w http.ResponseWriter, r *http.Request) {
	projectID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	_ = r.ParseForm()
	itemID, err := strconv.ParseInt(r.FormValue("item_id"), 10, 64)
	if err != nil || itemID <= 0 {
		http.Error(w, "invalid item_id", http.StatusBadRequest)
		return
	}
	var instanceID *int64
	if rawInst := strings.TrimSpace(r.FormValue("instance_code")); rawInst != "" {
		if inst, err := s.instances.GetByCode(r.Context(), rawInst); err == nil {
			instanceID = &inst.ID
			itemID = inst.ItemID
		}
	}
	qty, _ := strconv.ParseFloat(r.FormValue("quantity"), 64)
	if qty <= 0 {
		qty = 1
	}
	reusable := r.FormValue("reusable") == "1" || r.FormValue("reusable") == "on"
	pinMap := strings.TrimSpace(r.FormValue("pin_map_json"))
	notes := strings.TrimSpace(r.FormValue("notes"))

	if _, err := s.invSvc.AllocateToProject(r.Context(), projectID, itemID, instanceID, qty, reusable, pinMap, notes); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	http.Redirect(w, r, "/projects/"+strconv.FormatInt(projectID, 10), http.StatusSeeOther)
}

func (s *Server) handleProjectDismantle(w http.ResponseWriter, r *http.Request) {
	projectID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if _, err := s.invSvc.DismantleProject(r.Context(), projectID); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/projects/"+strconv.FormatInt(projectID, 10), http.StatusSeeOther)
}

func (s *Server) handleProjectItemReturn(w http.ResponseWriter, r *http.Request) {
	piID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	pi, err := s.projects.GetProjectItem(r.Context(), piID)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if err := s.invSvc.ReturnProjectItem(r.Context(), piID); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	http.Redirect(w, r, "/projects/"+strconv.FormatInt(pi.ProjectID, 10), http.StatusSeeOther)
}

func (s *Server) handleProjectItemPinMap(w http.ResponseWriter, r *http.Request) {
	piID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	pi, err := s.projects.GetProjectItem(r.Context(), piID)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	_ = r.ParseForm()
	pinMap := strings.TrimSpace(r.FormValue("pin_map_json"))
	if err := s.projects.UpdateProjectItemPinMap(r.Context(), nil, piID, pinMap); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	http.Redirect(w, r, "/projects/"+strconv.FormatInt(pi.ProjectID, 10), http.StatusSeeOther)
}
