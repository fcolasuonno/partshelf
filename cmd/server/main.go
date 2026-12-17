package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"partshelf/internal/config"
	"partshelf/internal/db"
	"partshelf/internal/importer"
	"partshelf/internal/mcp"
	"partshelf/internal/repository"
	"partshelf/internal/service"
	"partshelf/internal/web"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "import" {
		runImportSubcommand(os.Args[2:])
		return
	}

	mcpStdio := flag.Bool("mcp-stdio", false, "Run MCP server over stdio instead of HTTP")
	flag.Parse()

	cfg := config.Load()
	if err := os.MkdirAll(cfg.MediaDir, 0o755); err != nil {
		log.Fatalf("create media dir: %v", err)
	}

	conn, err := db.Open(cfg.DBPath)
	if err != nil {
		log.Fatalf("open db: %v", err)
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

	if *mcpStdio {
		ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
		defer stop()
		if err := mcpSrv.ServeStdio(ctx, os.Stdin, os.Stdout); err != nil {
			log.Fatalf("mcp stdio: %v", err)
		}
		return
	}

	webSrv, err := web.NewServer(cfg, items, locs, cats, tags, types, instances, projects, atts, invSvc, mediaSvc, labelSvc, oauthSvc, mcpSrv)
	if err != nil {
		log.Fatalf("init web server: %v", err)
	}

	httpSrv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           webSrv.Routes(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("PartShelf listening on :%s (data: %s)", cfg.Port, cfg.DataDir)
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("listen: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpSrv.Shutdown(ctx)
}

func runImportSubcommand(args []string) {
	fs := flag.NewFlagSet("import", flag.ExitOnError)
	source := fs.String("source", "partdb", "Import source: partdb or inventree")
	file := fs.String("file", "", "Path to JSON or CSV export file")
	mediaDir := fs.String("media-dir", "", "Optional directory containing exported images")
	dryRun := fs.Bool("dry-run", false, "Preview import counts without committing")
	_ = fs.Parse(args)

	if *file == "" {
		fmt.Fprintln(os.Stderr, "usage: partshelf import --source partdb|inventree --file export.json [--media-dir ./images] [--dry-run]")
		os.Exit(2)
	}

	cfg := config.Load()
	conn, err := db.Open(cfg.DBPath)
	if err != nil {
		log.Fatalf("open db: %v", err)
	}
	defer conn.Close()

	tags := repository.NewTagRepo(conn)
	items := repository.NewItemRepo(conn, tags)
	locs := repository.NewLocationRepo(conn)
	cats := repository.NewCategoryRepo(conn)
	atts := repository.NewAttachmentRepo(conn)
	mediaSvc := service.NewMediaService(cfg.MediaDir, atts)

	res, err := importer.Run(context.Background(), conn, items, locs, cats, mediaSvc, importer.Options{
		Source:   *source,
		File:     *file,
		MediaDir: *mediaDir,
		DryRun:   *dryRun,
	})
	if err != nil {
		log.Fatalf("import failed: %v", err)
	}
	out, _ := json.MarshalIndent(res, "", "  ")
	fmt.Println(string(out))
}
