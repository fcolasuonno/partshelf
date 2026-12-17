package web

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"html/template"
	"net/http"
	"net/url"
	"strings"

	"partshelf/internal/service"
)

var oauthAuthorizeTmpl = template.Must(template.New("oauth_authorize").Parse(`<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>Authorize MCP Client — PartShelf</title>
  <style>
    :root { color-scheme: light dark; }
    body {
      font-family: system-ui, -apple-system, Segoe UI, Roboto, sans-serif;
      margin: 0; padding: 24px;
      display: flex; align-items: center; justify-content: center; min-height: 100vh;
      background: #0f172a; color: #e2e8f0;
    }
    .card {
      width: 100%; max-width: 420px;
      background: #1e293b; border: 1px solid #334155; border-radius: 12px;
      padding: 24px; box-shadow: 0 10px 30px rgba(0,0,0,.35);
    }
    h1 { margin: 0 0 8px; font-size: 1.25rem; }
    p { margin: 0 0 16px; color: #94a3b8; font-size: 0.92rem; line-height: 1.45; }
    .meta {
      background: #0f172a; border: 1px solid #334155; border-radius: 8px;
      padding: 10px 12px; margin-bottom: 16px; font-size: 0.85rem; word-break: break-all;
    }
    .meta div { margin: 4px 0; }
    .err {
      background: rgba(239, 68, 68, 0.15); border: 1px solid #ef4444; color: #fca5a5;
      border-radius: 8px; padding: 10px 12px; margin-bottom: 16px; font-size: 0.9rem;
    }
    label { display: block; font-size: 0.85rem; margin-bottom: 6px; color: #cbd5e1; }
    input[type=text], input[type=password] {
      width: 100%; box-sizing: border-box; padding: 10px 12px; margin-bottom: 14px;
      border-radius: 8px; border: 1px solid #475569; background: #0f172a; color: #f8fafc;
      font-size: 0.95rem;
    }
    .actions { display: flex; gap: 10px; margin-top: 8px; }
    button {
      flex: 1; padding: 10px 14px; border-radius: 8px; border: 0;
      font-size: 0.95rem; font-weight: 600; cursor: pointer;
    }
    .primary { background: #3b82f6; color: #fff; }
    .primary:hover { background: #2563eb; }
    .secondary { background: #334155; color: #e2e8f0; }
    .secondary:hover { background: #475569; }
  </style>
</head>
<body>
  <div class="card">
    <h1>Authorize PartShelf MCP</h1>
    <p>An application is requesting access to your PartShelf inventory via MCP.</p>
    <div class="meta">
      <div><strong>Client:</strong> {{.ClientName}}</div>
      <div><strong>Scope:</strong> {{.Scope}}</div>
      <div><strong>Redirect:</strong> {{.RedirectHost}}</div>
    </div>
    {{if .Error}}<div class="err">{{.Error}}</div>{{end}}
    <form method="post" action="/oauth/authorize">
      <input type="hidden" name="client_id" value="{{.ClientID}}">
      <input type="hidden" name="redirect_uri" value="{{.RedirectURI}}">
      <input type="hidden" name="state" value="{{.State}}">
      <input type="hidden" name="code_challenge" value="{{.CodeChallenge}}">
      <input type="hidden" name="code_challenge_method" value="{{.CodeChallengeMethod}}">
      <input type="hidden" name="scope" value="{{.Scope}}">
      <input type="hidden" name="resource" value="{{.Resource}}">
      {{if .RequireToken}}
        <label for="token">MCP Token</label>
        <input id="token" name="token" type="password" autocomplete="current-password" {{if not .RequireBasic}}required autofocus{{end}} placeholder="Enter PARTSHELF_MCP_TOKEN">
      {{end}}
      {{if .RequireBasic}}
        {{if .RequireToken}}<p style="margin:4px 0 12px;font-size:0.8rem;">Or sign in with PartShelf credentials:</p>{{end}}
        <label for="username">Username</label>
        <input id="username" name="username" type="text" autocomplete="username" {{if not .RequireToken}}required autofocus{{end}}>
        <label for="password">Password</label>
        <input id="password" name="password" type="password" autocomplete="current-password" {{if not .RequireToken}}required{{end}}>
      {{end}}
      <div class="actions">
        <button class="secondary" type="submit" name="action" value="deny" formnovalidate>Cancel</button>
        <button class="primary" type="submit" name="action" value="approve">Authorize</button>
      </div>
    </form>
  </div>
</body>
</html>`))

func (s *Server) externalBaseURL(r *http.Request) string {
	cfgBase := strings.TrimRight(strings.TrimSpace(s.cfg.BaseURL), "/")
	host := strings.TrimSpace(r.Header.Get("X-Forwarded-Host"))
	if host != "" {
		host = strings.TrimSpace(strings.Split(host, ",")[0])
	} else {
		host = strings.TrimSpace(r.Host)
	}
	if host != "" && !strings.HasPrefix(host, "127.0.0.1") && !strings.HasPrefix(host, "localhost") && !strings.HasPrefix(host, "partshelf:") {
		scheme := "http"
		if r.TLS != nil || strings.HasPrefix(cfgBase, "https://") {
			scheme = "https"
		}
		if fwd := strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")); fwd != "" {
			scheme = strings.TrimSpace(strings.Split(fwd, ",")[0])
		}
		return scheme + "://" + host
	}
	if cfgBase != "" && cfgBase != "http://localhost:8080" {
		return cfgBase
	}
	if host != "" {
		scheme := "http"
		if r.TLS != nil {
			scheme = "https"
		}
		return scheme + "://" + host
	}
	return "http://localhost:8080"
}

func setOAuthCORSHeaders(w http.ResponseWriter) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, MCP-Protocol-Version")
}

func writeOAuthJSON(w http.ResponseWriter, status int, v any) {
	setOAuthCORSHeaders(w)
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeOAuthError(w http.ResponseWriter, status int, code, desc string) {
	writeOAuthJSON(w, status, map[string]string{
		"error":             code,
		"error_description": desc,
	})
}

func (s *Server) handleOAuthProtectedResource(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodOptions {
		setOAuthCORSHeaders(w)
		w.WriteHeader(http.StatusNoContent)
		return
	}
	base := s.externalBaseURL(r)
	writeOAuthJSON(w, http.StatusOK, map[string]any{
		"resource":                 base + "/mcp",
		"authorization_servers":    []string{base},
		"bearer_methods_supported": []string{"header"},
		"scopes_supported":         []string{service.DefaultMCPScope},
	})
}

func (s *Server) handleOAuthAuthorizationServer(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodOptions {
		setOAuthCORSHeaders(w)
		w.WriteHeader(http.StatusNoContent)
		return
	}
	base := s.externalBaseURL(r)
	writeOAuthJSON(w, http.StatusOK, map[string]any{
		"issuer":                                base,
		"authorization_endpoint":                base + "/oauth/authorize",
		"token_endpoint":                        base + "/oauth/token",
		"registration_endpoint":                 base + "/oauth/register",
		"response_types_supported":              []string{"code"},
		"grant_types_supported":                 []string{"authorization_code", "refresh_token"},
		"code_challenge_methods_supported":      []string{"S256"},
		"token_endpoint_auth_methods_supported": []string{"none", "client_secret_post", "client_secret_basic"},
		"scopes_supported":                      []string{service.DefaultMCPScope},
	})
}

func (s *Server) handleOAuthRegister(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodOptions {
		setOAuthCORSHeaders(w)
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if s.oauthSvc == nil {
		writeOAuthError(w, http.StatusServiceUnavailable, "server_error", "oauth is not configured")
		return
	}
	var req struct {
		ClientName              string   `json:"client_name"`
		RedirectURIs            []string `json:"redirect_uris"`
		TokenEndpointAuthMethod string   `json:"token_endpoint_auth_method"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
		writeOAuthError(w, http.StatusBadRequest, "invalid_client_metadata", "invalid JSON body")
		return
	}
	client, err := s.oauthSvc.RegisterClient(r.Context(), req.ClientName, req.RedirectURIs, req.TokenEndpointAuthMethod)
	if err != nil {
		writeOAuthError(w, http.StatusBadRequest, "invalid_client_metadata", err.Error())
		return
	}
	resp := map[string]any{
		"client_id":                  client.ClientID,
		"client_id_issued_at":        client.CreatedAt,
		"client_name":                client.ClientName,
		"redirect_uris":              client.RedirectURIs,
		"grant_types":                []string{"authorization_code", "refresh_token"},
		"response_types":             []string{"code"},
		"token_endpoint_auth_method": client.TokenEndpointAuthMethod,
	}
	if client.ClientSecret != "" {
		resp["client_secret"] = client.ClientSecret
		resp["client_secret_expires_at"] = 0
	}
	writeOAuthJSON(w, http.StatusCreated, resp)
}

func (s *Server) handleOAuthAuthorizeGet(w http.ResponseWriter, r *http.Request) {
	if s.oauthSvc == nil {
		http.Error(w, "oauth is not configured", http.StatusServiceUnavailable)
		return
	}
	q := r.URL.Query()
	client, redirectURI, errMsg := s.validateAuthorizeParams(
		r,
		q.Get("client_id"),
		q.Get("redirect_uri"),
		q.Get("response_type"),
		q.Get("code_challenge"),
		q.Get("code_challenge_method"),
	)
	if errMsg != "" {
		http.Error(w, errMsg, http.StatusBadRequest)
		return
	}
	scope := strings.TrimSpace(q.Get("scope"))
	if scope == "" {
		scope = service.DefaultMCPScope
	}
	s.renderAuthorizePage(w, client, redirectURI, q.Get("state"), q.Get("code_challenge"), q.Get("code_challenge_method"), scope, q.Get("resource"), "")
}

func (s *Server) handleOAuthAuthorizePost(w http.ResponseWriter, r *http.Request) {
	if s.oauthSvc == nil {
		http.Error(w, "oauth is not configured", http.StatusServiceUnavailable)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return
	}
	clientID := r.FormValue("client_id")
	redirectURI := r.FormValue("redirect_uri")
	state := r.FormValue("state")
	challenge := r.FormValue("code_challenge")
	challengeMethod := r.FormValue("code_challenge_method")
	scope := strings.TrimSpace(r.FormValue("scope"))
	if scope == "" {
		scope = service.DefaultMCPScope
	}
	resource := r.FormValue("resource")

	client, cleanRedirect, errMsg := s.validateAuthorizeParams(r, clientID, redirectURI, "code", challenge, challengeMethod)
	if errMsg != "" {
		http.Error(w, errMsg, http.StatusBadRequest)
		return
	}

	if r.FormValue("action") == "deny" {
		redirectWithOAuthParams(w, r, cleanRedirect, map[string]string{
			"error": "access_denied",
			"state": state,
		})
		return
	}

	if !s.verifyAuthorizeCredentials(r.FormValue("token"), r.FormValue("username"), r.FormValue("password")) {
		s.renderAuthorizePage(w, client, cleanRedirect, state, challenge, challengeMethod, scope, resource, "Invalid token or credentials.")
		return
	}

	code, err := s.oauthSvc.CreateAuthCode(r.Context(), client.ClientID, cleanRedirect, challenge, challengeMethod, scope, resource)
	if err != nil {
		http.Error(w, "failed to create authorization code", http.StatusInternalServerError)
		return
	}

	redirectWithOAuthParams(w, r, cleanRedirect, map[string]string{
		"code":  code,
		"state": state,
	})
}

func (s *Server) validateAuthorizeParams(r *http.Request, clientID, redirectURI, responseType, challenge, challengeMethod string) (*service.OAuthClient, string, string) {
	if responseType != "code" {
		return nil, "", "unsupported response_type"
	}
	client, err := s.oauthSvc.GetClient(r.Context(), clientID)
	if err != nil {
		return nil, "", "unknown client_id"
	}
	if !s.oauthSvc.ValidateRedirectURI(client, redirectURI) {
		return nil, "", "invalid redirect_uri"
	}
	if challengeMethod != "" && challengeMethod != "S256" {
		return nil, "", "unsupported code_challenge_method"
	}
	if client.TokenEndpointAuthMethod == "none" && strings.TrimSpace(challenge) == "" {
		return nil, "", "code_challenge is required for public clients"
	}
	return client, strings.TrimSpace(redirectURI), ""
}

func (s *Server) verifyAuthorizeCredentials(token, username, password string) bool {
	hasToken := s.cfg.MCPToken != ""
	hasBasic := s.cfg.AuthUser != "" && s.cfg.AuthPass != ""
	if !hasToken && !hasBasic {
		return true
	}
	if hasToken && token != "" {
		if subtle.ConstantTimeCompare([]byte(strings.TrimSpace(token)), []byte(s.cfg.MCPToken)) == 1 {
			return true
		}
	}
	if hasBasic && username != "" {
		if subtle.ConstantTimeCompare([]byte(username), []byte(s.cfg.AuthUser)) == 1 &&
			subtle.ConstantTimeCompare([]byte(password), []byte(s.cfg.AuthPass)) == 1 {
			return true
		}
	}
	return false
}

func (s *Server) renderAuthorizePage(w http.ResponseWriter, client *service.OAuthClient, redirectURI, state, challenge, challengeMethod, scope, resource, errMsg string) {
	clientName := client.ClientName
	if clientName == "" {
		clientName = client.ClientID
	}
	redirectHost := redirectURI
	if u, err := url.Parse(redirectURI); err == nil && u.Host != "" {
		redirectHost = u.Host
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = oauthAuthorizeTmpl.Execute(w, map[string]any{
		"ClientName":          clientName,
		"ClientID":            client.ClientID,
		"RedirectURI":         redirectURI,
		"RedirectHost":        redirectHost,
		"State":               state,
		"CodeChallenge":       challenge,
		"CodeChallengeMethod": challengeMethod,
		"Scope":               scope,
		"Resource":            resource,
		"RequireToken":        s.cfg.MCPToken != "",
		"RequireBasic":        s.cfg.AuthUser != "" && s.cfg.AuthPass != "",
		"Error":               errMsg,
	})
}

func redirectWithOAuthParams(w http.ResponseWriter, r *http.Request, target string, params map[string]string) {
	u, err := url.Parse(target)
	if err != nil {
		http.Error(w, "invalid redirect_uri", http.StatusBadRequest)
		return
	}
	q := u.Query()
	for k, v := range params {
		if v != "" {
			q.Set(k, v)
		}
	}
	u.RawQuery = q.Encode()
	http.Redirect(w, r, u.String(), http.StatusFound)
}

func (s *Server) handleOAuthToken(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodOptions {
		setOAuthCORSHeaders(w)
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if s.oauthSvc == nil {
		writeOAuthError(w, http.StatusServiceUnavailable, "server_error", "oauth is not configured")
		return
	}
	if err := r.ParseForm(); err != nil {
		writeOAuthError(w, http.StatusBadRequest, "invalid_request", "invalid form body")
		return
	}

	clientID := r.FormValue("client_id")
	clientSecret := r.FormValue("client_secret")
	if basicUser, basicPass, ok := r.BasicAuth(); ok {
		if clientID == "" {
			clientID = basicUser
		}
		if clientSecret == "" {
			clientSecret = basicPass
		}
	}

	client, err := s.oauthSvc.GetClient(r.Context(), clientID)
	if err != nil || !s.oauthSvc.VerifyClientSecret(client, clientSecret) {
		writeOAuthError(w, http.StatusUnauthorized, "invalid_client", "invalid client credentials")
		return
	}

	var tokResp *service.OAuthTokenResponse
	switch r.FormValue("grant_type") {
	case "authorization_code":
		tokResp, err = s.oauthSvc.ExchangeAuthCode(
			r.Context(),
			client,
			r.FormValue("code"),
			r.FormValue("redirect_uri"),
			r.FormValue("code_verifier"),
		)
	case "refresh_token":
		tokResp, err = s.oauthSvc.RefreshAccessToken(
			r.Context(),
			client,
			r.FormValue("refresh_token"),
		)
	default:
		writeOAuthError(w, http.StatusBadRequest, "unsupported_grant_type", "unsupported grant_type")
		return
	}

	if err != nil {
		code := "invalid_grant"
		if errors.Is(err, service.ErrOAuthInvalidRequest) {
			code = "invalid_request"
		}
		writeOAuthError(w, http.StatusBadRequest, code, err.Error())
		return
	}

	writeOAuthJSON(w, http.StatusOK, tokResp)
}
