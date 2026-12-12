package internal_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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
	webSrv, err := web.NewServer(cfg, items, locs, cats, tags, types, instances, projects, atts, invSvc, mediaSvc, labelSvc, mcpSrv)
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
		"params":{"name":"propose_edit","arguments":{"item_code":"ITM-00001","stock_delta":3}}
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
}
