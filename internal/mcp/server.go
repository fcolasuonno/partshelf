package mcp

import (
	"bufio"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"partshelf/internal/repository"
	"partshelf/internal/service"
)

type Server struct {
	db        *sql.DB
	items     *repository.ItemRepo
	locs      *repository.LocationRepo
	cats      *repository.CategoryRepo
	tags      *repository.TagRepo
	types     *repository.ItemTypeRepo
	instances *repository.InstanceRepo
	projects  *repository.ProjectRepo
	atts      *repository.AttachmentRepo
	invSvc    *service.InventoryService

	mu      sync.Mutex
	pending map[string]pendingMutation
}

type pendingMutation struct {
	Summary []string
	Exec    func(ctx context.Context, tx *sql.Tx) (any, error)
	Expires time.Time
}

func NewServer(
	db *sql.DB,
	items *repository.ItemRepo,
	locs *repository.LocationRepo,
	cats *repository.CategoryRepo,
	tags *repository.TagRepo,
	types *repository.ItemTypeRepo,
	instances *repository.InstanceRepo,
	projects *repository.ProjectRepo,
	atts *repository.AttachmentRepo,
	invSvc *service.InventoryService,
) *Server {
	return &Server{
		db:        db,
		items:     items,
		locs:      locs,
		cats:      cats,
		tags:      tags,
		types:     types,
		instances: instances,
		projects:  projects,
		atts:      atts,
		invSvc:    invSvc,
		pending:   make(map[string]pendingMutation),
	}
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type toolDef struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	resp := s.handleMessage(r.Context(), body)
	if resp == nil {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

func (s *Server) ServeStdio(ctx context.Context, in io.Reader, out io.Writer) error {
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
	enc := json.NewEncoder(out)
	for scanner.Scan() {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}
		if resp := s.handleMessage(ctx, line); resp != nil {
			if err := enc.Encode(resp); err != nil {
				return err
			}
		}
	}
	return scanner.Err()
}

func (s *Server) handleMessage(ctx context.Context, raw []byte) *rpcResponse {
	var req rpcRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		return &rpcResponse{JSONRPC: "2.0", Error: &rpcError{Code: -32700, Message: "parse error"}}
	}

	switch req.Method {
	case "initialize":
		return &rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"protocolVersion": "2024-11-05",
				"capabilities": map[string]any{
					"tools": map[string]any{},
				},
				"serverInfo": map[string]any{
					"name":    "partshelf-mcp",
					"version": "1.0.0",
				},
			},
		}
	case "notifications/initialized":
		return nil
	case "ping":
		return &rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{}}
	case "tools/list":
		return &rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"tools": s.allTools(),
			},
		}
	case "tools/call":
		var params struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &params); err != nil {
			return &rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{Code: -32602, Message: "invalid params"}}
		}
		res, err := s.dispatchTool(ctx, params.Name, params.Arguments)
		if err != nil {
			return &rpcResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Result: map[string]any{
					"isError": true,
					"content": []map[string]any{{"type": "text", "text": err.Error()}},
				},
			}
		}
		b, _ := json.MarshalIndent(res, "", "  ")
		return &rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"content": []map[string]any{{"type": "text", "text": string(b)}},
			},
		}
	default:
		if len(req.ID) == 0 {
			return nil
		}
		return &rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{Code: -32601, Message: "method not found: " + req.Method}}
	}
}

func (s *Server) allTools() []toolDef {
	tools := append([]toolDef{}, s.readToolDefs()...)
	tools = append(tools, s.writeToolDefs()...)
	return tools
}

func (s *Server) dispatchTool(ctx context.Context, name string, args json.RawMessage) (any, error) {
	if len(args) == 0 {
		args = json.RawMessage(`{}`)
	}
	if res, handled, err := s.callReadTool(ctx, name, args); handled {
		return res, err
	}
	if res, handled, err := s.callWriteTool(ctx, name, args); handled {
		return res, err
	}
	return nil, fmt.Errorf("unknown tool: %s", name)
}

func (s *Server) storePending(summary []string, exec func(ctx context.Context, tx *sql.Tx) (any, error)) map[string]any {
	buf := make([]byte, 12)
	_, _ = rand.Read(buf)
	token := "cfm_" + hex.EncodeToString(buf)

	s.mu.Lock()
	now := time.Now()
	for k, v := range s.pending {
		if now.After(v.Expires) {
			delete(s.pending, k)
		}
	}
	s.pending[token] = pendingMutation{
		Summary: summary,
		Exec:    exec,
		Expires: now.Add(10 * time.Minute),
	}
	s.mu.Unlock()

	return map[string]any{
		"status":             "confirmation_required",
		"confirmation_token": token,
		"summary":            summary,
		"affected_count":     len(summary),
		"expires_in_seconds": 600,
	}
}
