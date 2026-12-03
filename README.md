# Codebase Knowledge Graph MCP Server

An MCP server that indexes codebases into a queryable knowledge graph. AI agents (Claude Desktop, Cursor, VS Code) can query call graphs, blast radius, dead code, dependency cycles, and more. Includes a web UI dashboard for visual exploration.

## Architecture

```
Your Codebase ──→ Rust Indexer (tree-sitter) ──→ PostgreSQL
                                                      │
                                        ┌─────────────┴─────────────┐
                                        ↓                           ↓
                                 MCP (stdio)                 HTTP REST API
                              For AI tools               For web browser
                        (Claude, Cursor)              (http://localhost:3000)
```

- **Rust Indexer** — parses Python and TypeScript using tree-sitter, extracts functions, classes, methods, calls, imports, inheritance. Two-phase edge resolution for cross-file references.
- **Go MCP Server** — stdio-based MCP server with 7 tools + HTTP REST API on port 8080. Recursive CTEs for graph traversal, Tarjan's SCC for cycle detection, PageRank for critical file ranking.
- **Web UI** — Next.js dashboard with interactive force-directed graph, search, and all 7 tools accessible from the browser. Includes onboarding setup page for indexing.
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

That's it. Everything runs in containers.

### 1. Start everything

```bash
CODEBASE_PATH=/path/to/your/codebase docker compose -f docker/docker-compose.yml up -d
```

This starts PostgreSQL, the Go MCP/HTTP server (with bundled indexer), and the web UI.

- **Web UI:** http://localhost:3000
- **REST API:** http://localhost:8080

### 2. Index via the web UI

Open http://localhost:3000 — if the database is empty, you'll be redirected to the setup page automatically.

1. Confirm the codebase path (default: `/codebase`)
2. Select languages (Python, TypeScript)
3. Click **Start Indexing** and watch live progress
4. When done, click **Go to Dashboard**

To re-index later, click **Re-index** in the sidebar.

### 3. Alternative: Index via CLI

```bash
CODEBASE_PATH=/path/to/your/codebase docker compose -f docker/docker-compose.yml --profile index run --rm indexer
```

### 4. Configure Claude Desktop

Add to your `claude_desktop_config.json`:

```json
{
  "mcpServers": {
    "codebase-knowledge-graph": {
      "command": "docker",
      "args": ["compose", "-f", "/absolute/path/to/docker/docker-compose.yml", "exec", "-i", "server", "codegraph-server"],
      "env": {}
    }
  }
}
```

Or if you built the server locally:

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

## Stopping

```bash
docker compose -f docker/docker-compose.yml down
```

Add `-v` to also delete the database volume.

## Development (without Docker)

### Prerequisites
- Go 1.25+
- Rust
- Node.js 22+
- PostgreSQL 16

### Run locally

```bash
# Terminal 1: PostgreSQL
docker compose -f docker/docker-compose.yml up -d postgres

# Terminal 2: Go server (MCP stdio + HTTP API on :8080)
cd server && go run .

# Terminal 3: Web UI on :3000
cd web && npm install && npm run dev

# Index a codebase
cd indexer && cargo run -- --path /your/codebase --db-url postgresql://codegraph:codegraph@localhost:5432/codegraph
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
├── server/              # Go MCP server + HTTP API
│   ├── main.go          # Stdio MCP + HTTP server
│   ├── graph/
│   │   ├── store.go     # Store interface
│   │   ├── postgres.go  # PostgreSQL implementation
│   │   └── algorithms.go # Tarjan's SCC + PageRank
│   ├── handlers/
│   │   ├── register.go  # MCP tool definitions + dispatch
│   │   └── http.go      # REST API endpoints (graph, tools, indexing)
│   └── indexer/
│       └── manager.go   # Indexer process manager (for web UI)
├── web/                 # Next.js web UI
│   └── src/
│       ├── app/
│       │   ├── setup/       # Onboarding / re-index page
│       │   └── (dashboard)/ # Dashboard, graph, 7 tool pages
│       ├── components/  # Sidebar, GraphViewer, SearchBar, etc.
│       └── lib/         # API client, graph utilities
├── docker/
│   ├── docker-compose.yml
│   ├── Dockerfile.combined  # Server + indexer (production)
│   ├── Dockerfile.indexer   # Standalone indexer
│   ├── Dockerfile.server    # Server only (dev)
│   └── Dockerfile.web
├── .github/workflows/
│   └── publish.yml      # Build + push images to ghcr.io
└── tests/fixtures/      # Sample Python + TypeScript projects
```

## Languages Supported

- Python (.py)
- TypeScript (.ts, .tsx)

More languages can be added by implementing a new extractor in `indexer/src/languages/`.
