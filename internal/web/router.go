package web

import (
	"crypto/subtle"
	"embed"
	"encoding/json"
	"html/template"
	"io/fs"
	"net/http"
	"strings"

	"partshelf/internal/config"
	"partshelf/internal/repository"
	"partshelf/internal/service"
	webassets "partshelf/web"
)

//go:embed templates/*.html templates/partials/*.html
var templatesFS embed.FS

type Server struct {
	cfg       config.Config
	items     *repository.ItemRepo
	locs      *repository.LocationRepo
	cats      *repository.CategoryRepo
	tags      *repository.TagRepo
	types     *repository.ItemTypeRepo
	instances *repository.InstanceRepo
	projects  *repository.ProjectRepo
	atts      *repository.AttachmentRepo
	invSvc    *service.InventoryService
	mediaSvc  *service.MediaService
	labelSvc  *service.LabelService
	oauthSvc  *service.OAuthService
	mcpHTTP   http.Handler

	pages    map[string]*template.Template
	partials *template.Template
}

func NewServer(
	cfg config.Config,
	items *repository.ItemRepo,
	locs *repository.LocationRepo,
	cats *repository.CategoryRepo,
	tags *repository.TagRepo,
	types *repository.ItemTypeRepo,
	instances *repository.InstanceRepo,
	projects *repository.ProjectRepo,
	atts *repository.AttachmentRepo,
	invSvc *service.InventoryService,
	mediaSvc *service.MediaService,
	labelSvc *service.LabelService,
	oauthSvc *service.OAuthService,
	mcpHTTP http.Handler,
) (*Server, error) {
	s := &Server{
		cfg:       cfg,
		items:     items,
		locs:      locs,
		cats:      cats,
		tags:      tags,
		types:     types,
		instances: instances,
		projects:  projects,
		atts:      atts,
		invSvc:    invSvc,
		mediaSvc:  mediaSvc,
		labelSvc:  labelSvc,
		oauthSvc:  oauthSvc,
		mcpHTTP:   mcpHTTP,
		pages:     make(map[string]*template.Template),
	}

	funcMap := template.FuncMap{
		"join": strings.Join,
		"prettyJSON": func(raw string) string {
			raw = strings.TrimSpace(raw)
			if raw == "" {
				return "{}"
			}
			var v any
			if err := json.Unmarshal([]byte(raw), &v); err != nil {
				return raw
			}
			b, err := json.MarshalIndent(v, "", "  ")
			if err != nil {
				return raw
			}
			return string(b)
		},
		"parseSpecs": func(raw string) map[string]any {
			out := map[string]any{}
			_ = json.Unmarshal([]byte(raw), &out)
			return out
		},
		"derefFloat": func(p *float64) string {
			if p == nil {
				return ""
			}
			return strings.TrimRight(strings.TrimRight(
				func() string { return jsonNumber(*p) }(), "0"), ".")
		},
		"derefInt64": func(p *int64) int64 {
			if p == nil {
				return 0
			}
			return *p
		},
		"isLowStock": func(qty, minQty float64) bool {
			return minQty > 0 && qty <= minQty
		},
		"seq": func(n int) []int {
			out := make([]int, n)
			for i := range out {
				out[i] = i
			}
			return out
		},
		"dict": func(values ...any) map[string]any {
			m := make(map[string]any, len(values)/2)
			for i := 0; i+1 < len(values); i += 2 {
				if k, ok := values[i].(string); ok {
					m[k] = values[i+1]
				}
			}
			return m
		},
		"renderMarkdown": service.RenderMarkdown,
		"truncateStr": func(s string, max int) string {
			r := []rune(strings.TrimSpace(s))
			if len(r) <= max || max <= 3 {
				return string(r)
			}
			return string(r[:max-1]) + "…"
		},
		"add": func(a, b int) int { return a + b },
		"sub": func(a, b int) int { return a - b },
	}

	base, err := template.New("layout.html").Funcs(funcMap).ParseFS(templatesFS, "templates/layout.html", "templates/partials/*.html")
	if err != nil {
		return nil, err
	}
	s.partials = base

	pageNames := []string{
		"items_list.html",
		"item_detail.html",
		"item_form.html",
		"locations.html",
		"location_detail.html",
		"projects.html",
		"project_detail.html",
	}
	for _, name := range pageNames {
		clone, err := base.Clone()
		if err != nil {
			return nil, err
		}
		if _, err := clone.ParseFS(templatesFS, "templates/"+name); err != nil {
			return nil, err
		}
		s.pages[name] = clone
	}

	return s, nil
}

func jsonNumber(f float64) string {
	b, _ := json.Marshal(f)
	return string(b)
}

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()

	// Static & media
	staticSub, _ := fs.Sub(webassets.StaticFS, "static")
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.FS(staticSub))))
	mux.Handle("GET /media/", http.StripPrefix("/media/", http.FileServer(http.Dir(s.cfg.MediaDir))))

	// Healthcheck
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	// OAuth 2.1 discovery & endpoints for MCP
	mux.HandleFunc("/.well-known/oauth-protected-resource", s.handleOAuthProtectedResource)
	mux.HandleFunc("/.well-known/oauth-protected-resource/mcp", s.handleOAuthProtectedResource)
	mux.HandleFunc("/.well-known/oauth-authorization-server", s.handleOAuthAuthorizationServer)
	mux.HandleFunc("/.well-known/openid-configuration", s.handleOAuthAuthorizationServer)
	mux.HandleFunc("/mcp/.well-known/oauth-protected-resource", s.handleOAuthProtectedResource)
	mux.HandleFunc("/mcp/.well-known/oauth-authorization-server", s.handleOAuthAuthorizationServer)
	mux.HandleFunc("/mcp/.well-known/openid-configuration", s.handleOAuthAuthorizationServer)
	mux.HandleFunc("POST /oauth/register", s.handleOAuthRegister)
	mux.HandleFunc("OPTIONS /oauth/register", s.handleOAuthRegister)
	mux.HandleFunc("GET /oauth/authorize", s.handleOAuthAuthorizeGet)
	mux.HandleFunc("POST /oauth/authorize", s.handleOAuthAuthorizePost)
	mux.HandleFunc("POST /oauth/token", s.handleOAuthToken)
	mux.HandleFunc("OPTIONS /oauth/token", s.handleOAuthToken)

	// MCP Streamable HTTP endpoint (token or OAuth protected)
	if s.mcpHTTP != nil {
		mux.Handle("/mcp", s.mcpAuthMiddleware(s.mcpHTTP))
	}

	// Scan & quick-jump
	mux.HandleFunc("GET /l/{code}", s.handleScanRedirect)
	mux.HandleFunc("GET /scan", s.handleScanQuery)

	// Items
	mux.HandleFunc("GET /{$}", s.handleItemsList)
	mux.HandleFunc("GET /items", s.handleItemsList)
	mux.HandleFunc("GET /items/new", s.handleItemNewForm)
	mux.HandleFunc("POST /items", s.handleItemCreate)
	mux.HandleFunc("GET /items/{id}", s.handleItemDetail)
	mux.HandleFunc("GET /items/{id}/edit", s.handleItemEditForm)
	mux.HandleFunc("POST /items/{id}", s.handleItemUpdate)
	mux.HandleFunc("POST /items/{id}/clone", s.handleItemClone)
	mux.HandleFunc("POST /items/{id}/delete", s.handleItemDelete)
	mux.HandleFunc("GET /export/items.csv", s.handleItemsExportCSV)
	mux.HandleFunc("POST /items/{id}/stock", s.handleItemStockAdjust)
	mux.HandleFunc("POST /items/{id}/pinout", s.handleItemPinoutUpdate)
	mux.HandleFunc("POST /items/{id}/create-project", s.handleItemCreateProject)
	mux.HandleFunc("POST /items/{id}/instances", s.handleInstanceCreate)
	mux.HandleFunc("POST /instances/{id}/status", s.handleInstanceUpdate)
	mux.HandleFunc("POST /instances/{id}/delete", s.handleInstanceDelete)
	mux.HandleFunc("POST /items/{id}/attachments", s.handleAttachmentUpload)
	mux.HandleFunc("POST /items/{id}/generate-image", s.handleItemGenerateImage)
	mux.HandleFunc("POST /items/generate-missing-images", s.handleGenerateMissingImages)
	mux.HandleFunc("POST /attachments/{id}/delete", s.handleAttachmentDelete)

	// Locations & Categories
	mux.HandleFunc("GET /locations", s.handleLocationsList)
	mux.HandleFunc("POST /locations", s.handleLocationCreate)
	mux.HandleFunc("GET /locations/{id}", s.handleLocationDetail)
	mux.HandleFunc("POST /locations/{id}/edit", s.handleLocationUpdate)
	mux.HandleFunc("POST /locations/{id}/delete", s.handleLocationDelete)
	mux.HandleFunc("POST /categories", s.handleCategoryCreate)
	mux.HandleFunc("POST /categories/{id}/delete", s.handleCategoryDelete)
	mux.HandleFunc("POST /types", s.handleItemTypeCreate)
	mux.HandleFunc("POST /types/{id}/delete", s.handleItemTypeDelete)

	// Projects
	mux.HandleFunc("GET /projects", s.handleProjectsList)
	mux.HandleFunc("POST /projects", s.handleProjectCreate)
	mux.HandleFunc("GET /projects/{id}", s.handleProjectDetail)
	mux.HandleFunc("POST /projects/{id}/status", s.handleProjectStatus)
	mux.HandleFunc("POST /projects/{id}/notes", s.handleProjectNotes)
	mux.HandleFunc("POST /projects/{id}/allocate", s.handleProjectAllocate)
	mux.HandleFunc("POST /projects/{id}/dismantle", s.handleProjectDismantle)
	mux.HandleFunc("POST /project-items/{id}/return", s.handleProjectItemReturn)
	mux.HandleFunc("POST /project-items/{id}/pinmap", s.handleProjectItemPinMap)

	// Markdown preview
	mux.HandleFunc("POST /api/markdown/preview", s.handleMarkdownPreview)

	// Labels
	mux.HandleFunc("GET /labels/{entity_type}/{id}", s.handleLabelSingle)
	mux.HandleFunc("POST /labels/batch", s.handleLabelBatch)

	return s.authMiddleware(mux)
}

func (s *Server) renderPage(w http.ResponseWriter, page string, data any) {
	tmpl, ok := s.pages[page]
	if !ok {
		http.Error(w, "template not found: "+page, http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := tmpl.ExecuteTemplate(w, "layout.html", data); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (s *Server) renderPartial(w http.ResponseWriter, name string, data any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := s.partials.ExecuteTemplate(w, name, data); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (s *Server) authMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" || r.URL.Path == "/mcp" ||
			strings.HasPrefix(r.URL.Path, "/static/") ||
			strings.HasPrefix(r.URL.Path, "/.well-known/") ||
			strings.HasPrefix(r.URL.Path, "/mcp/.well-known/") ||
			strings.HasPrefix(r.URL.Path, "/oauth/") {
			next.ServeHTTP(w, r)
			return
		}
		if s.cfg.TrustedProxyHeader != "" && strings.TrimSpace(r.Header.Get(s.cfg.TrustedProxyHeader)) != "" {
			next.ServeHTTP(w, r)
			return
		}
		if s.cfg.APIToken != "" && matchBearer(r, s.cfg.APIToken) {
			next.ServeHTTP(w, r)
			return
		}
		if s.cfg.AuthUser != "" && s.cfg.AuthPass != "" {
			u, p, ok := r.BasicAuth()
			if ok &&
				subtle.ConstantTimeCompare([]byte(u), []byte(s.cfg.AuthUser)) == 1 &&
				subtle.ConstantTimeCompare([]byte(p), []byte(s.cfg.AuthPass)) == 1 {
				next.ServeHTTP(w, r)
				return
			}
			w.Header().Set("WWW-Authenticate", `Basic realm="PartShelf"`)
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) mcpAuthMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodOptions {
			setOAuthCORSHeaders(w)
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if s.cfg.MCPToken != "" {
			authorized := matchBearer(r, s.cfg.MCPToken)
			if !authorized && s.oauthSvc != nil {
				if tok, ok := extractBearer(r); ok {
					authorized = s.oauthSvc.ValidateAccessToken(r.Context(), tok)
				}
			}
			if !authorized {
				setOAuthCORSHeaders(w)
				metaURL := s.externalBaseURL(r) + "/.well-known/oauth-protected-resource"
				w.Header().Set("WWW-Authenticate", `Bearer realm="PartShelf", resource_metadata="`+metaURL+`"`)
				http.Error(w, "Unauthorized", http.StatusUnauthorized)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func extractBearer(r *http.Request) (string, bool) {
	auth := r.Header.Get("Authorization")
	if !strings.HasPrefix(auth, "Bearer ") {
		return "", false
	}
	token := strings.TrimSpace(strings.TrimPrefix(auth, "Bearer "))
	return token, token != ""
}

func matchBearer(r *http.Request, expected string) bool {
	token, ok := extractBearer(r)
	if !ok {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(token), []byte(expected)) == 1
}
