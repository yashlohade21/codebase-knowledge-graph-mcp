-- Codebase Knowledge Graph: Initial Schema
-- Requires PostgreSQL 16+ with pg_trgm extension

CREATE EXTENSION IF NOT EXISTS pg_trgm;

-- Nodes: functions, classes, methods, modules
CREATE TABLE IF NOT EXISTS nodes (
    id          BIGSERIAL PRIMARY KEY,
    kind        TEXT NOT NULL,  -- function, class, method, module, variable
    name        TEXT NOT NULL,
    qualified_name TEXT NOT NULL,
    file_path   TEXT NOT NULL,
    language    TEXT NOT NULL,  -- python, typescript
    line_start  INT NOT NULL,
    line_end    INT NOT NULL,
    params      TEXT,           -- JSON array of parameter names/types
    return_type TEXT,
    parent_id   BIGINT REFERENCES nodes(id) ON DELETE SET NULL
);

-- Edges: calls, imports, inherits, contains
CREATE TABLE IF NOT EXISTS edges (
    id          BIGSERIAL PRIMARY KEY,
    kind        TEXT NOT NULL,  -- calls, imports, inherits, contains
    source_id   BIGINT NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    target_id   BIGINT REFERENCES nodes(id) ON DELETE CASCADE,
    target_name TEXT,           -- for deferred resolution (NULL after resolved)
    file_path   TEXT NOT NULL,
    line        INT NOT NULL
);

-- Incremental indexing state
CREATE TABLE IF NOT EXISTS file_index_state (
    file_path   TEXT PRIMARY KEY,
    file_hash   TEXT NOT NULL,  -- SHA256
    indexed_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Indexes for fast graph traversal
CREATE INDEX IF NOT EXISTS idx_edges_source_kind ON edges(source_id, kind);
CREATE INDEX IF NOT EXISTS idx_edges_target_kind ON edges(target_id, kind);
CREATE INDEX IF NOT EXISTS idx_edges_target_name ON edges(target_name) WHERE target_name IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_nodes_name_trgm ON nodes USING GIN (name gin_trgm_ops);
CREATE INDEX IF NOT EXISTS idx_nodes_kind ON nodes(kind);
CREATE INDEX IF NOT EXISTS idx_nodes_file_path ON nodes(file_path);
CREATE INDEX IF NOT EXISTS idx_nodes_parent ON nodes(parent_id);
CREATE UNIQUE INDEX IF NOT EXISTS idx_nodes_qualified_path ON nodes(qualified_name, file_path);
