-- Allow extensible item_types instead of a hardcoded CHECK constraint
CREATE TABLE IF NOT EXISTS item_types (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    name       TEXT NOT NULL UNIQUE COLLATE NOCASE,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

INSERT OR IGNORE INTO item_types (name) VALUES
    ('electronic'),
    ('tool'),
    ('consumable'),
    ('hardware'),
    ('other');

-- Rebuild items table without the hardcoded CHECK (item_type IN (...))
DROP TRIGGER IF EXISTS items_ai;
DROP TRIGGER IF EXISTS items_ad;
DROP TRIGGER IF EXISTS items_au;

CREATE TABLE items_new (
    id              INTEGER PRIMARY KEY AUTOINCREMENT,
    code            TEXT NOT NULL UNIQUE,
    sku_or_mpn      TEXT NOT NULL DEFAULT '',
    name            TEXT NOT NULL,
    item_type       TEXT NOT NULL DEFAULT 'electronic',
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

INSERT INTO items_new (
    id, code, sku_or_mpn, name, item_type, category_id, location_id,
    quantity, unit, min_quantity, unit_cost, currency, purchase_url,
    supplier, notes, specs_json, pinout_json, created_at, updated_at
)
SELECT
    id, code, sku_or_mpn, name, item_type, category_id, location_id,
    quantity, unit, min_quantity, unit_cost, currency, purchase_url,
    supplier, notes, specs_json, pinout_json, created_at, updated_at
FROM items;

DROP TABLE items;
ALTER TABLE items_new RENAME TO items;

CREATE INDEX IF NOT EXISTS idx_items_category ON items(category_id);
CREATE INDEX IF NOT EXISTS idx_items_location ON items(location_id);
CREATE INDEX IF NOT EXISTS idx_items_type ON items(item_type);

-- Ensure any existing distinct item_type values are registered
INSERT OR IGNORE INTO item_types (name)
SELECT DISTINCT item_type FROM items WHERE TRIM(item_type) != '';

-- Recreate FTS5 triggers and rebuild FTS index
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

INSERT INTO items_fts(items_fts) VALUES ('rebuild');
