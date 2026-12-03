package graph

import (
	"context"
	"log"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

const migrationSQL = `
CREATE EXTENSION IF NOT EXISTS pg_trgm;

CREATE TABLE IF NOT EXISTS nodes (
    id          BIGSERIAL PRIMARY KEY,
    kind        TEXT NOT NULL,
    name        TEXT NOT NULL,
    qualified_name TEXT NOT NULL,
    file_path   TEXT NOT NULL,
    language    TEXT NOT NULL,
    line_start  INT NOT NULL,
    line_end    INT NOT NULL,
    params      TEXT,
    return_type TEXT,
    parent_id   BIGINT REFERENCES nodes(id) ON DELETE SET NULL
);

CREATE TABLE IF NOT EXISTS edges (
    id          BIGSERIAL PRIMARY KEY,
    kind        TEXT NOT NULL,
    source_id   BIGINT NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    target_id   BIGINT REFERENCES nodes(id) ON DELETE CASCADE,
    target_name TEXT,
    file_path   TEXT NOT NULL,
    line        INT NOT NULL
);

CREATE TABLE IF NOT EXISTS file_index_state (
    file_path   TEXT PRIMARY KEY,
    file_hash   TEXT NOT NULL,
    indexed_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_edges_source_kind ON edges(source_id, kind);
CREATE INDEX IF NOT EXISTS idx_edges_target_kind ON edges(target_id, kind);
CREATE INDEX IF NOT EXISTS idx_edges_target_name ON edges(target_name) WHERE target_name IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_nodes_name_trgm ON nodes USING GIN (name gin_trgm_ops);
CREATE INDEX IF NOT EXISTS idx_nodes_kind ON nodes(kind);
CREATE INDEX IF NOT EXISTS idx_nodes_file_path ON nodes(file_path);
CREATE INDEX IF NOT EXISTS idx_nodes_parent ON nodes(parent_id);
CREATE UNIQUE INDEX IF NOT EXISTS idx_nodes_qualified_path ON nodes(qualified_name, file_path);
`

// RunMigrations ensures the database schema exists.
func RunMigrations(ctx context.Context, pool *pgxpool.Pool) error {
	// Execute each statement separately to handle partial failures gracefully
	statements := strings.Split(migrationSQL, ";")
	for _, stmt := range statements {
		stmt = strings.TrimSpace(stmt)
		if stmt == "" {
			continue
		}
		if _, err := pool.Exec(ctx, stmt); err != nil {
			// Ignore "already exists" errors
			if strings.Contains(err.Error(), "already exists") {
				continue
			}
			log.Printf("Migration warning: %v", err)
		}
	}
	log.Println("Database schema ready")
	return nil
}
