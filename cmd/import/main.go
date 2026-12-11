package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"

	"partshelf/internal/config"
	"partshelf/internal/db"
	"partshelf/internal/importer"
	"partshelf/internal/repository"
	"partshelf/internal/service"
)

func main() {
	source := flag.String("source", "partdb", "Import source: partdb or inventree")
	file := flag.String("file", "", "Path to JSON or CSV export file")
	mediaDir := flag.String("media-dir", "", "Optional directory containing exported images")
	dryRun := flag.Bool("dry-run", false, "Preview import counts without committing")
	flag.Parse()

	if *file == "" {
		fmt.Fprintln(os.Stderr, "usage: import --source partdb|inventree --file export.json [--media-dir ./images] [--dry-run]")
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
