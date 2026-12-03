package graph

import (
	"context"
	"database/sql"
	"log"
	"strings"
)

const migrationSQL = `
CREATE TABLE IF NOT EXISTS nodes (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    kind        TEXT NOT NULL,
    name        TEXT NOT NULL,
    qualified_name TEXT NOT NULL,
    file_path   TEXT NOT NULL,
    language    TEXT NOT NULL,
    line_start  INT NOT NULL,
    line_end    INT NOT NULL,
    params      TEXT,
    return_type TEXT,
    parent_id   INTEGER REFERENCES nodes(id) ON DELETE SET NULL
);

CREATE TABLE IF NOT EXISTS edges (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    kind        TEXT NOT NULL,
    source_id   INTEGER NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    target_id   INTEGER REFERENCES nodes(id) ON DELETE CASCADE,
    target_name TEXT,
    file_path   TEXT NOT NULL,
    line        INT NOT NULL
);

CREATE TABLE IF NOT EXISTS file_index_state (
    file_path   TEXT PRIMARY KEY,
    file_hash   TEXT NOT NULL,
    indexed_at  TEXT NOT NULL DEFAULT (datetime('now'))
);

CREATE INDEX IF NOT EXISTS idx_edges_source_kind ON edges(source_id, kind);
CREATE INDEX IF NOT EXISTS idx_edges_target_kind ON edges(target_id, kind);
CREATE INDEX IF NOT EXISTS idx_edges_target_name ON edges(target_name) WHERE target_name IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_nodes_name ON nodes(name);
CREATE INDEX IF NOT EXISTS idx_nodes_kind ON nodes(kind);
CREATE INDEX IF NOT EXISTS idx_nodes_file_path ON nodes(file_path);
CREATE INDEX IF NOT EXISTS idx_nodes_parent ON nodes(parent_id);
CREATE UNIQUE INDEX IF NOT EXISTS idx_nodes_qualified_path ON nodes(qualified_name, file_path);
`

const migrationV2SQL = `
ALTER TABLE nodes ADD COLUMN docstring TEXT;
`

const migrationV3SQL = `
ALTER TABLE edges ADD COLUMN confidence REAL DEFAULT 0.5;
`

// RunMigrations ensures the database schema exists.
func RunMigrations(ctx context.Context, db *sql.DB) error {
	statements := strings.Split(migrationSQL, ";")
	for _, stmt := range statements {
		stmt = strings.TrimSpace(stmt)
		if stmt == "" {
			continue
		}
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			if strings.Contains(err.Error(), "already exists") {
				continue
			}
			log.Printf("Migration warning: %v", err)
		}
	}
	// V2: add docstring column
	for _, stmt := range strings.Split(migrationV2SQL, ";") {
		stmt = strings.TrimSpace(stmt)
		if stmt == "" {
			continue
		}
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			if strings.Contains(err.Error(), "duplicate column") || strings.Contains(err.Error(), "already exists") {
				// Column already exists, skip
			} else {
				log.Printf("Migration V2 warning: %v", err)
			}
		}
	}
	// V3: add confidence column to edges
	for _, stmt := range strings.Split(migrationV3SQL, ";") {
		stmt = strings.TrimSpace(stmt)
		if stmt == "" {
			continue
		}
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			if strings.Contains(err.Error(), "duplicate column") || strings.Contains(err.Error(), "already exists") {
				// Column already exists, skip
			} else {
				log.Printf("Migration V3 warning: %v", err)
			}
		}
	}

	log.Println("Database schema ready")
	return nil
}
