package web

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"partshelf/internal/service"
)

func (s *Server) handleLabelSingle(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	entityType := r.PathValue("entity_type")
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	format := r.URL.Query().Get("format")
	if format == "" {
		format = "pdf"
	}
	size := r.URL.Query().Get("size")
	if size == "" {
		size = "50x30"
	}

	var data service.LabelData
	switch entityType {
	case "item":
		item, err := s.items.GetByID(ctx, id)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		data = service.LabelData{
			Code:     item.Code,
			Title:    item.Name,
			Location: item.LocationCode,
			Subtitle: item.CategoryPath,
		}
	case "location":
		loc, err := s.locs.GetByID(ctx, id)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		data = service.LabelData{
			Code:     loc.Code,
			Title:    loc.Name,
			Subtitle: loc.FullPath,
		}
	case "instance":
		inst, err := s.instances.GetByID(ctx, id)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		subtitle := inst.ItemName
		if inst.Label != "" {
			subtitle = inst.Label
		}
		data = service.LabelData{
			Code:     inst.InstanceCode,
			Title:    inst.ItemName,
			Location: inst.LocationCode,
			Subtitle: subtitle,
		}
	default:
		http.NotFound(w, r)
		return
	}

	bytes, contentType, err := s.labelSvc.RenderSingle(data, size, format)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	ext := "pdf"
	if strings.EqualFold(format, "png") {
		ext = "png"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`inline; filename="%s.%s"`, data.Code, ext))
	_, _ = w.Write(bytes)
}

func (s *Server) handleLabelBatch(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	_ = r.ParseForm()
	size := r.FormValue("size")
	if size == "" {
		size = "50x30"
	}

	var labels []service.LabelData
	for _, rawID := range r.Form["item_ids"] {
		id, err := strconv.ParseInt(rawID, 10, 64)
		if err != nil {
			continue
		}
		item, err := s.items.GetByID(ctx, id)
		if err != nil {
			continue
		}
		labels = append(labels, service.LabelData{
			Code:     item.Code,
			Title:    item.Name,
			Location: item.LocationCode,
			Subtitle: item.CategoryPath,
		})
	}
	for _, rawID := range r.Form["location_ids"] {
		id, err := strconv.ParseInt(rawID, 10, 64)
		if err != nil {
			continue
		}
		loc, err := s.locs.GetByID(ctx, id)
		if err != nil {
			continue
		}
		labels = append(labels, service.LabelData{
			Code:     loc.Code,
			Title:    loc.Name,
			Subtitle: loc.FullPath,
		})
	}

	if len(labels) == 0 {
		http.Error(w, "no items or locations selected", http.StatusBadRequest)
		return
	}

	pdfBytes, err := s.labelSvc.RenderBatchPDF(labels, size)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", `inline; filename="partshelf-labels-batch.pdf"`)
	_, _ = w.Write(pdfBytes)
}
