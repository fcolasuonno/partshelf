# PartShelf

Lightweight, single-user, self-hosted inventory & hardware reference system written in **Go** and backed by **SQLite**.

Designed for both **electronics** (MCUs, sensors, passives, modules, displays) and **non-electronics** (tools, fasteners, filament, consumables), with built-in interactive MCU pinout exploration, QR label generation, project BOM tracking, an MCP server with confirmation guardrails, and PartDB/InvenTree migration support.

## Features

- **Single Binary + Embedded Assets:** Go `html/template` + HTMX + Alpine.js + CSS compiled into one binary with pure-Go SQLite (`modernc.org/sqlite`, WAL mode, FTS5 full-text search).
- **Hierarchical Locations & Categories:** Automatic `full_path` updates on rename/move, plus short scan codes (`B-04`, `ITM-00042`, `BRD-001`).
- **Quick Scan Routing (`/l/{code}`):** Single endpoint resolving locations, items, and tracked instances—works with phone QR scanners and USB/Bluetooth barcode scanners (`/` global shortcut).
- **Hardware & ESP32 Reference:**
  - Structured `specs_json` templates (MCU, Sensor, Display, Power) and external tool links (e.g. ESPConnect / ESPVault).
  - Serialized `item_instances` with `board_info_json` snapshots and status tracking (`in_stock`, `in_use`, `faulty`, `retired`).
  - Interactive **Pinout Explorer** with built-in templates (`ESP32-WROOM-32`, `ESP32-S3`, `ESP32-C3`, `ESP8266 NodeMCU`, `RP2040`) and function/strapping/reserved pin filters.
- **Projects & BOM Dismantle:** Allocate items/instances to projects, map GPIOs with automatic strapping/reserved pin conflict warnings, and dismantle projects to return reusable parts to stock.
- **Compact Label Printing:** Generate thermal-friendly QR labels (`50x30`, `40x20`, `25x25` mm) as PNG, single PDF, or A4 batch PDF.
- **MCP Server (`/mcp` & `--mcp-stdio`):** Read tools execute immediately; all state-changing tools (`propose_edit`, `propose_bulk_edit`, `propose_create_item`, `propose_project_allocation`, `propose_delete`) require a two-phase `confirm_mutation(confirmation_token)` step executed inside one atomic SQLite transaction.
- **One-Time Importer:** Import JSON/CSV exports from **PartDB** or **InvenTree** with `--dry-run` and local image ingestion.

## Docker Compose Quick Start

```yaml
services:
  partshelf:
    image: ghcr.io/fcolasuonno/partshelf:latest
    # build: .
    container_name: partshelf
    restart: unless-stopped
    ports:
      - "8080:8080"
    environment:
      PORT: "8080"
      DATA_DIR: "/data"
      BASE_URL: "https://parts.example.com" # Used in QR label URLs ({BASE_URL}/l/{code})
      # AUTH_USER: "admin"
      # AUTH_PASS: "changeme"
      # MCP_TOKEN: "replace-with-random-token"
      # TRUSTED_PROXY_HEADER: "Remote-User"
    volumes:
      - ./data:/data
```

Start the stack:

```bash
docker compose up -d
```

## Environment Variables

| Variable | Default | Description |
| --- | --- | --- |
| `PORT` | `8080` | HTTP listen port |
| `DATA_DIR` | `/data` | Directory for `inventory.db` and `media/` |
| `BASE_URL` | `http://localhost:8080` | Public base URL encoded into QR labels |
| `AUTH_USER` | *(empty)* | Optional HTTP Basic Auth username |
| `AUTH_PASS` | *(empty)* | Optional HTTP Basic Auth password |
| `API_TOKEN` | *(defaults to `MCP_TOKEN`)* | Optional Bearer token for API/Web access |
| `MCP_TOKEN` | *(defaults to `API_TOKEN`)* | Bearer token required on `POST /mcp` |
| `TRUSTED_PROXY_HEADER` | *(empty)* | Optional reverse-proxy header bypass (e.g. `Remote-User`) |

## MCP Server

- **Streamable HTTP:** `POST /mcp` with header `Authorization: Bearer <MCP_TOKEN>`
- **Stdio:** `partshelf --mcp-stdio`

## Importing from PartDB or InvenTree

Preview an import with `--dry-run` before committing:

```bash
docker compose exec partshelf partshelf import \
  --source partdb \
  --file /data/export.json \
  --media-dir /data/exported_images \
  --dry-run
```

Remove `--dry-run` to commit the import in a single transaction.

## Development & Tests

```bash
go test -v ./...
```
