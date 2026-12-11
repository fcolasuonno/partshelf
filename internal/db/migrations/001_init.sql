-- 1. Hierarchical Storage Locations
CREATE TABLE IF NOT EXISTS locations (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    parent_id   INTEGER NULL REFERENCES locations(id) ON DELETE RESTRICT,
    code        TEXT NOT NULL UNIQUE,
    name        TEXT NOT NULL,
    full_path   TEXT NOT NULL,
    notes       TEXT NOT NULL DEFAULT '',
    created_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_locations_parent ON locations(parent_id);

-- 2. Hierarchical Categories
CREATE TABLE IF NOT EXISTS categories (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    parent_id   INTEGER NULL REFERENCES categories(id) ON DELETE RESTRICT,
    name        TEXT NOT NULL,
    full_path   TEXT NOT NULL,
    created_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_categories_parent ON categories(parent_id);

-- 3. Inventory Items (Unified Electronics & Non-Electronics)
CREATE TABLE IF NOT EXISTS items (
    id              INTEGER PRIMARY KEY AUTOINCREMENT,
    code            TEXT NOT NULL UNIQUE,
    sku_or_mpn      TEXT NOT NULL DEFAULT '',
    name            TEXT NOT NULL,
    item_type       TEXT NOT NULL DEFAULT 'electronic'
                    CHECK (item_type IN ('electronic', 'tool', 'consumable', 'hardware', 'other')),
    category_id     INTEGER NULL REFERENCES categories(id) ON DELETE SET NULL,
    location_id     INTEGER NULL REFERENCES locations(id) ON DELETE SET NULL,
    quantity        REAL NOT NULL DEFAULT 0,
    unit            TEXT NOT NULL DEFAULT 'pcs',
    min_quantity    REAL NOT NULL DEFAULT 0,
    unit_cost       REAL NULL,
    currency        TEXT NOT NULL DEFAULT 'GBP',
    purchase_url    TEXT NOT NULL DEFAULT '',
    supplier        TEXT NOT NULL DEFAULT '',
    notes           TEXT NOT NULL DEFAULT '',
    specs_json      TEXT NOT NULL DEFAULT '{}',
    pinout_json     TEXT NULL,
    created_at      DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at      DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_items_category ON items(category_id);
CREATE INDEX IF NOT EXISTS idx_items_location ON items(location_id);
CREATE INDEX IF NOT EXISTS idx_items_type ON items(item_type);

-- 4. Projects & "Used In" BOM Tracking
CREATE TABLE IF NOT EXISTS projects (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    code        TEXT NOT NULL UNIQUE,
    name        TEXT NOT NULL,
    status      TEXT NOT NULL DEFAULT 'active'
                CHECK (status IN ('idea', 'active', 'deployed', 'dismantled', 'archived')),
    notes       TEXT NOT NULL DEFAULT '',
    created_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 5. Individual Serialized / Tracked Instances
CREATE TABLE IF NOT EXISTS item_instances (
    id              INTEGER PRIMARY KEY AUTOINCREMENT,
    item_id         INTEGER NOT NULL REFERENCES items(id) ON DELETE CASCADE,
    instance_code   TEXT NOT NULL UNIQUE,
    label           TEXT NOT NULL DEFAULT '',
    status          TEXT NOT NULL DEFAULT 'in_stock'
                    CHECK (status IN ('in_stock', 'in_use', 'faulty', 'retired')),
    location_id     INTEGER NULL REFERENCES locations(id) ON DELETE SET NULL,
    project_id      INTEGER NULL REFERENCES projects(id) ON DELETE SET NULL,
    board_info_json TEXT NOT NULL DEFAULT '{}',
    notes           TEXT NOT NULL DEFAULT '',
    created_at      DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at      DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_instances_item ON item_instances(item_id);
CREATE INDEX IF NOT EXISTS idx_instances_project ON item_instances(project_id);

-- 6. Tags
CREATE TABLE IF NOT EXISTS tags (
    id   INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL UNIQUE COLLATE NOCASE
);

CREATE TABLE IF NOT EXISTS item_tags (
    item_id INTEGER NOT NULL REFERENCES items(id) ON DELETE CASCADE,
    tag_id  INTEGER NOT NULL REFERENCES tags(id) ON DELETE CASCADE,
    PRIMARY KEY (item_id, tag_id)
);

-- 7. Project BOM Items
CREATE TABLE IF NOT EXISTS project_items (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    project_id    INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    item_id       INTEGER NOT NULL REFERENCES items(id) ON DELETE RESTRICT,
    instance_id   INTEGER NULL REFERENCES item_instances(id) ON DELETE SET NULL,
    quantity_used REAL NOT NULL DEFAULT 1,
    reusable      INTEGER NOT NULL DEFAULT 1,
    status        TEXT NOT NULL DEFAULT 'allocated'
                  CHECK (status IN ('allocated', 'consumed', 'returned')),
    pin_map_json  TEXT NOT NULL DEFAULT '{}',
    notes         TEXT NOT NULL DEFAULT '',
    created_at    DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_project_items_project ON project_items(project_id);
CREATE INDEX IF NOT EXISTS idx_project_items_item ON project_items(item_id);

-- 8. Media & Attachments
CREATE TABLE IF NOT EXISTS attachments (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    entity_type TEXT NOT NULL CHECK (entity_type IN ('item', 'location', 'project')),
    entity_id   INTEGER NOT NULL,
    kind        TEXT NOT NULL CHECK (kind IN ('image', 'datasheet', 'document')),
    filename    TEXT NOT NULL,
    rel_path    TEXT NOT NULL,
    thumb_path  TEXT NOT NULL DEFAULT '',
    mime_type   TEXT NOT NULL,
    is_primary  INTEGER NOT NULL DEFAULT 0,
    created_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_attachments_entity ON attachments(entity_type, entity_id);

-- 9. Stock Audit Log
CREATE TABLE IF NOT EXISTS stock_ledger (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    item_id     INTEGER NOT NULL REFERENCES items(id) ON DELETE CASCADE,
    instance_id INTEGER NULL REFERENCES item_instances(id) ON DELETE SET NULL,
    delta       REAL NOT NULL,
    reason      TEXT NOT NULL,
    ref_id      INTEGER NULL,
    created_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_stock_ledger_item ON stock_ledger(item_id);

-- 10. Full-Text Search Index
CREATE VIRTUAL TABLE IF NOT EXISTS items_fts USING fts5(
    name, sku_or_mpn, notes, specs_json,
    content='items', content_rowid='id'
);

CREATE TRIGGER IF NOT EXISTS items_ai AFTER INSERT ON items BEGIN
    INSERT INTO items_fts(rowid, name, sku_or_mpn, notes, specs_json)
    VALUES (new.id, new.name, new.sku_or_mpn, new.notes, new.specs_json);
END;

CREATE TRIGGER IF NOT EXISTS items_ad AFTER DELETE ON items BEGIN
    INSERT INTO items_fts(items_fts, rowid, name, sku_or_mpn, notes, specs_json)
    VALUES ('delete', old.id, old.name, old.sku_or_mpn, old.notes, old.specs_json);
END;

CREATE TRIGGER IF NOT EXISTS items_au AFTER UPDATE ON items BEGIN
    INSERT INTO items_fts(items_fts, rowid, name, sku_or_mpn, notes, specs_json)
    VALUES ('delete', old.id, old.name, old.sku_or_mpn, old.notes, old.specs_json);
    INSERT INTO items_fts(rowid, name, sku_or_mpn, notes, specs_json)
    VALUES (new.id, new.name, new.sku_or_mpn, new.notes, new.specs_json);
END;
