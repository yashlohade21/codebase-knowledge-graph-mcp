# Codebase Knowledge Graph MCP Server

An MCP server that indexes codebases into a queryable knowledge graph. AI agents (Claude Desktop, Cursor, VS Code) can query call graphs, blast radius, dead code, dependency cycles, and more.

## Architecture

```
Your Codebase ──→ Rust Indexer (tree-sitter) ──→ PostgreSQL
                                                      │
AI Agent (Claude, Cursor) ←── Go MCP Server ←─────────┘
```

- **Rust Indexer** — parses Python and TypeScript using tree-sitter, extracts functions, classes, methods, calls, imports, inheritance. Two-phase edge resolution for cross-file references.
- **Go MCP Server** — stdio-based MCP server with 7 tools. Recursive CTEs for graph traversal, Tarjan's SCC for cycle detection, PageRank for critical file ranking.
- **PostgreSQL** — stores nodes and edges with pg_trgm for fuzzy symbol search.

## MCP Tools

| Tool | Description |
|------|-------------|
| `get_call_graph` | Recursive call tree from a function (depth-limited) |
| `get_callers` | All functions that call a given function |
| `get_change_impact` | Blast radius analysis with severity scoring |
| `find_dead_code` | Functions with zero incoming calls |
| `get_dependency_cycles` | Circular dependencies (Tarjan's SCC) |
| `get_critical_files` | Files ranked by PageRank importance |
| `search_symbols` | Fuzzy symbol search (pg_trgm) |

## Quick Start

### Prerequisites
- Docker and Docker Compose
- Rust (for building the indexer)
- Go 1.23+ (for building the server)

### 1. Start PostgreSQL

```bash
docker compose -f docker/docker-compose.yml up -d postgres
```

### 2. Build and run the indexer

```bash
cd indexer
cargo build --release
./target/release/codegraph-indexer \
  --path /path/to/your/codebase \
  --db-url postgresql://codegraph:codegraph@localhost:5432/codegraph \
  --languages python,typescript
```

### 3. Build and run the MCP server

```bash
cd server
go build -o codegraph-server .
```

### 4. Configure Claude Desktop

Add to your `claude_desktop_config.json`:

```json
{
  "mcpServers": {
    "codebase-knowledge-graph": {
      "command": "/absolute/path/to/codegraph-server",
      "env": {
        "DATABASE_URL": "postgresql://codegraph:codegraph@localhost:5432/codegraph"
      }
    }
  }
}
```

### 5. Configure Cursor

Add to `.cursor/mcp.json`:

```json
{
  "mcpServers": {
    "codebase-knowledge-graph": {
      "command": "/absolute/path/to/codegraph-server",
      "env": {
        "DATABASE_URL": "postgresql://codegraph:codegraph@localhost:5432/codegraph"
      }
    }
  }
}
```

## Development

### Run tests

```bash
# Rust indexer tests
cd indexer && cargo test

# Go server build check
cd server && go build ./... && go vet ./...
```

### Project structure

```
├── migrations/          # PostgreSQL schema
├── indexer/             # Rust codebase indexer
│   └── src/
│       ├── main.rs      # CLI entrypoint
│       ├── parser.rs    # Parse dispatch
│       ├── graph.rs     # DB operations
│       ├── db.rs        # Connection + migrations
│       └── languages/
│           ├── python.rs    # Python tree-sitter extractor
│           └── typescript.rs # TypeScript tree-sitter extractor
├── server/              # Go MCP server
│   ├── main.go          # Stdio MCP protocol handler
│   ├── graph/
│   │   ├── store.go     # Store interface
│   │   ├── postgres.go  # PostgreSQL implementation
│   │   └── algorithms.go # Tarjan's SCC + PageRank
│   └── handlers/
│       └── register.go  # Tool definitions + dispatch
├── docker/
│   ├── docker-compose.yml
│   ├── Dockerfile.indexer
│   └── Dockerfile.server
└── tests/fixtures/      # Sample Python + TypeScript projects
```

## Languages Supported

- Python (.py)
- TypeScript (.ts, .tsx)

More languages can be added by implementing a new extractor in `indexer/src/languages/`.
