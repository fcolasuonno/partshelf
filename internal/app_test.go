package internal_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"partshelf/internal/config"
	"partshelf/internal/db"
	"partshelf/internal/domain"
	"partshelf/internal/importer"
	"partshelf/internal/mcp"
	"partshelf/internal/repository"
	"partshelf/internal/service"
	"partshelf/internal/web"
)

func TestEndToEndInventoryFlow(t *testing.T) {
	ctx := context.Background()
	tmpDir := t.TempDir()
	cfg := config.Config{
		Port:     "8080",
		DataDir:  tmpDir,
		DBPath:   filepath.Join(tmpDir, "inventory.db"),
		MediaDir: filepath.Join(tmpDir, "media"),
		BaseURL:  "http://localhost:8080",
		MCPToken: "secret-mcp",
	}

	conn, err := db.Open(cfg.DBPath)
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer conn.Close()

	tags := repository.NewTagRepo(conn)
	types := repository.NewItemTypeRepo(conn)
	items := repository.NewItemRepo(conn, tags)
	locs := repository.NewLocationRepo(conn)
	cats := repository.NewCategoryRepo(conn)
	instances := repository.NewInstanceRepo(conn)
	projects := repository.NewProjectRepo(conn)
	atts := repository.NewAttachmentRepo(conn)

	invSvc := service.NewInventoryService(conn, items, instances, projects)
	mediaSvc := service.NewMediaService(cfg.MediaDir, atts)
	labelSvc := service.NewLabelService(cfg.BaseURL)
	oauthSvc := service.NewOAuthService(conn, cfg.OAuthClientID, cfg.OAuthClientSecret)
	mcpSrv := mcp.NewServer(conn, items, locs, cats, tags, types, instances, projects, atts, invSvc)

	// 1. Hierarchical locations & path recalculation
	rootLoc := &domain.Location{Code: "SH1", Name: "Shelf 1"}
	if err := locs.Create(ctx, nil, rootLoc); err != nil {
		t.Fatalf("create root loc: %v", err)
	}
	binLoc := &domain.Location{ParentID: &rootLoc.ID, Code: "B-04", Name: "Bin 04"}
	if err := locs.Create(ctx, nil, binLoc); err != nil {
		t.Fatalf("create bin loc: %v", err)
	}
	rootLoc.Name = "Workshop Shelf 1"
	if err := locs.Update(ctx, nil, rootLoc); err != nil {
		t.Fatalf("update root loc: %v", err)
	}
	updatedBin, err := locs.GetByID(ctx, binLoc.ID)
	if err != nil {
		t.Fatalf("get bin: %v", err)
	}
	if updatedBin.FullPath != "Workshop Shelf 1 / Bin 04" {
		t.Fatalf("expected recalculated full_path, got %q", updatedBin.FullPath)
	}

	// 2. Create item with pinout template + FTS search
	pinoutJSON, err := service.GetPinoutTemplateJSON("esp32-wroom-32")
	if err != nil {
		t.Fatalf("GetPinoutTemplateJSON: %v", err)
	}
	item := &domain.Item{
		Code:       "ITM-00001",
		Name:       "ESP32-WROOM-32 DevKit",
		SKUOrMPN:   "ESP32-DEVKITC",
		ItemType:   "electronic",
		LocationID: &binLoc.ID,
		Quantity:   5,
		Unit:       "pcs",
		SpecsJSON:  `{"chip_family":"ESP32","flash_size":"4MB"}`,
		PinoutJSON: &pinoutJSON,
	}
	if err := items.Create(ctx, nil, item, []string{"esp32", "wifi"}); err != nil {
		t.Fatalf("create item: %v", err)
	}
	found, err := items.List(ctx, domain.ItemFilter{Query: "ESP32-WROOM-32"})
	if err != nil || len(found) != 1 {
		t.Fatalf("expected 1 FTS search hit, got %d (err=%v)", len(found), err)
	}

	// 3. Instance + Project allocation + GPIO conflict check + Dismantle
	inst := &domain.ItemInstance{ItemID: item.ID, InstanceCode: "BRD-001", Label: "Test Board 1"}
	if err := instances.Create(ctx, nil, inst); err != nil {
		t.Fatalf("create instance: %v", err)
	}
	proj := &domain.Project{Code: "PRJ-001", Name: "Weather Node", Status: "active"}
	if err := projects.Create(ctx, nil, proj); err != nil {
		t.Fatalf("create project: %v", err)
	}
	if _, err := invSvc.AllocateToProject(ctx, proj.ID, item.ID, &inst.ID, 1, true, `{"GPIO0":"Button","GPIO6":"Sensor"}`, ""); err != nil {
		t.Fatalf("allocate: %v", err)
	}
	bom, _ := projects.ListItems(ctx, proj.ID)
	conflicts := service.CheckProjectPinConflicts(bom)
	if len(conflicts) != 2 {
		t.Fatalf("expected 2 GPIO conflicts (strapping + reserved), got %d", len(conflicts))
	}
	returned, err := invSvc.DismantleProject(ctx, proj.ID)
	if err != nil || returned != 1 {
		t.Fatalf("dismantle: returned=%d err=%v", returned, err)
	}
	afterItem, _ := items.GetByID(ctx, item.ID)
	if afterItem.Quantity != 5 {
		t.Fatalf("expected quantity restored to 5 after dismantle, got %v", afterItem.Quantity)
	}

	// 4. Label rendering (PNG & PDF)
	for _, sz := range []string{"50x30", "40x20", "25x25"} {
		for _, fm := range []string{"png", "pdf"} {
			b, _, err := labelSvc.RenderSingle(service.LabelData{
				Code:     item.Code,
				Title:    item.Name,
				Location: binLoc.Code,
				Subtitle: "Electronics",
			}, sz, fm)
			if err != nil || len(b) == 0 {
				t.Fatalf("label %s/%s failed: %v", sz, fm, err)
			}
		}
	}

	// 5. Web router & scan redirect
	webSrv, err := web.NewServer(cfg, items, locs, cats, tags, types, instances, projects, atts, invSvc, mediaSvc, labelSvc, oauthSvc, mcpSrv)
	if err != nil {
		t.Fatalf("web.NewServer: %v", err)
	}
	ts := httptest.NewServer(webSrv.Routes())
	defer ts.Close()

	noRedirectClient := &http.Client{CheckRedirect: func(req *http.Request, via []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	resp, err := noRedirectClient.Get(ts.URL + "/l/B-04")
	if err != nil || resp.StatusCode != http.StatusFound {
		t.Fatalf("expected 302 for /l/B-04, got %d (err=%v)", resp.StatusCode, err)
	}

	// 6. MCP two-phase confirmation over HTTP
	proposeReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/mcp", bytes.NewBufferString(`{
		"jsonrpc":"2.0","id":1,"method":"tools/call",
		"params":{"name":"propose_edit","arguments":{"item_code":"ITM-00001","stock_delta":3,"name":"ESP32-S3-DevKitC-1 Updated","specs_json":"{\"flash_size\":\"8MB\"}"}}
	}`))
	proposeReq.Header.Set("Authorization", "Bearer secret-mcp")
	proposeResp, err := http.DefaultClient.Do(proposeReq)
	if err != nil || proposeResp.StatusCode != http.StatusOK {
		t.Fatalf("mcp propose_edit failed: %v", err)
	}
	var rpcOut struct {
		Result struct {
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
		} `json:"result"`
	}
	_ = json.NewDecoder(proposeResp.Body).Decode(&rpcOut)
	var proposed struct {
		Token string `json:"confirmation_token"`
	}
	_ = json.Unmarshal([]byte(rpcOut.Result.Content[0].Text), &proposed)
	if proposed.Token == "" {
		t.Fatalf("expected confirmation_token, got %q", rpcOut.Result.Content[0].Text)
	}

	confirmReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/mcp", bytes.NewBufferString(`{
		"jsonrpc":"2.0","id":2,"method":"tools/call",
		"params":{"name":"confirm_mutation","arguments":{"confirmation_token":"`+proposed.Token+`"}}
	}`))
	confirmReq.Header.Set("Authorization", "Bearer secret-mcp")
	confirmResp, err := http.DefaultClient.Do(confirmReq)
	if err != nil || confirmResp.StatusCode != http.StatusOK {
		t.Fatalf("mcp confirm_mutation failed: %v", err)
	}
	afterMCP, _ := items.GetByID(ctx, item.ID)
	if afterMCP.Quantity != 8 {
		t.Fatalf("expected quantity 8 after MCP commit, got %v", afterMCP.Quantity)
	}

	// 7. Importer dry-run & commit
	exportPath := filepath.Join(tmpDir, "partdb.json")
	_ = os.WriteFile(exportPath, []byte(`[
		{"name":"BME280 Sensor","ipn":"BME280","category":"Sensors / Env","storelocation":"Shelf 2 / Bin 1","instock":4}
	]`), 0o644)
	dryRes, err := importer.Run(ctx, conn, items, locs, cats, mediaSvc, importer.Options{
		Source: "partdb", File: exportPath, DryRun: true,
	})
	if err != nil || dryRes.ImportedItems != 1 {
		t.Fatalf("dry-run import failed: %+v err=%v", dryRes, err)
	}
	commitRes, err := importer.Run(ctx, conn, items, locs, cats, mediaSvc, importer.Options{
		Source: "partdb", File: exportPath, DryRun: false,
	})
	if err != nil || commitRes.ImportedItems != 1 {
		t.Fatalf("commit import failed: %+v err=%v", commitRes, err)
	}

	// 8. MCP OAuth 2.1 + PKCE + DCR flow (Gemini redirect URI)
	unauthMCP, err := http.Post(ts.URL+"/mcp", "application/json", bytes.NewBufferString(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	if err != nil || unauthMCP.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 on unauthenticated /mcp, got %d (err=%v)", unauthMCP.StatusCode, err)
	}
	if wwwAuth := unauthMCP.Header.Get("WWW-Authenticate"); !strings.Contains(wwwAuth, "resource_metadata=") {
		t.Fatalf("expected WWW-Authenticate resource_metadata header, got %q", wwwAuth)
	}

	prmResp, err := http.Get(ts.URL + "/.well-known/oauth-protected-resource")
	if err != nil || prmResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on protected resource metadata, got %v", err)
	}
	asmResp, err := http.Get(ts.URL + "/.well-known/oauth-authorization-server")
	if err != nil || asmResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on auth server metadata, got %v", err)
	}
	oidcMCPResp, err := http.Get(ts.URL + "/mcp/.well-known/openid-configuration")
	if err != nil || oidcMCPResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on /mcp/.well-known/openid-configuration, got %v", err)
	}

	geminiRedirect := "https://oauth-redirect.googleusercontent.com/r/user_bound_custom-mcp-cfaca50e5fa35dfa1b51117a"
	regBody, _ := json.Marshal(map[string]any{
		"client_name":                "Gemini Custom MCP",
		"redirect_uris":              []string{geminiRedirect},
		"token_endpoint_auth_method": "none",
	})
	regResp, err := http.Post(ts.URL+"/oauth/register", "application/json", bytes.NewReader(regBody))
	if err != nil || regResp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 on /oauth/register, got %d (err=%v)", regResp.StatusCode, err)
	}
	var regOut struct {
		ClientID string `json:"client_id"`
	}
	_ = json.NewDecoder(regResp.Body).Decode(&regOut)
	if regOut.ClientID == "" {
		t.Fatalf("expected non-empty client_id from DCR")
	}

	verifier := "test-pkce-verifier-string-with-enough-entropy-123456"
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])

	authForm := url.Values{
		"client_id":             {regOut.ClientID},
		"redirect_uri":          {geminiRedirect},
		"state":                 {"xyz123"},
		"code_challenge":        {challenge},
		"code_challenge_method": {"S256"},
		"scope":                 {"mcp:tools"},
		"token":                 {"secret-mcp"},
		"action":                {"approve"},
	}
	authResp, err := noRedirectClient.PostForm(ts.URL+"/oauth/authorize", authForm)
	if err != nil || authResp.StatusCode != http.StatusFound {
		t.Fatalf("expected 302 from /oauth/authorize, got %d (err=%v)", authResp.StatusCode, err)
	}
	locURL, err := url.Parse(authResp.Header.Get("Location"))
	if err != nil || !strings.HasPrefix(locURL.String(), geminiRedirect) {
		t.Fatalf("unexpected redirect location: %q (err=%v)", authResp.Header.Get("Location"), err)
	}
	authCode := locURL.Query().Get("code")
	if authCode == "" || locURL.Query().Get("state") != "xyz123" {
		t.Fatalf("missing code or state in redirect: %s", locURL.String())
	}

	tokResp, err := http.PostForm(ts.URL+"/oauth/token", url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {authCode},
		"redirect_uri":  {geminiRedirect},
		"client_id":     {regOut.ClientID},
		"code_verifier": {verifier},
	})
	if err != nil || tokResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 from /oauth/token, got %d (err=%v)", tokResp.StatusCode, err)
	}
	var tokOut struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		TokenType    string `json:"token_type"`
	}
	_ = json.NewDecoder(tokResp.Body).Decode(&tokOut)
	if tokOut.AccessToken == "" || tokOut.RefreshToken == "" || tokOut.TokenType != "Bearer" {
		t.Fatalf("unexpected token response: %+v", tokOut)
	}

	oauthMCPReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/mcp", bytes.NewBufferString(`{"jsonrpc":"2.0","id":99,"method":"tools/list"}`))
	oauthMCPReq.Header.Set("Authorization", "Bearer "+tokOut.AccessToken)
	oauthMCPResp, err := http.DefaultClient.Do(oauthMCPReq)
	if err != nil || oauthMCPResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on /mcp with OAuth token, got %d (err=%v)", oauthMCPResp.StatusCode, err)
	}

	refreshResp, err := http.PostForm(ts.URL+"/oauth/token", url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {tokOut.RefreshToken},
		"client_id":     {regOut.ClientID},
	})
	if err != nil || refreshResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on refresh_token grant, got %d (err=%v)", refreshResp.StatusCode, err)
	}
}
