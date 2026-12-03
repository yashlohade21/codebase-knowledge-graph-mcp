# Codebase Knowledge Graph MCP Server

An MCP (Model Context Protocol) server that indexes any Python or TypeScript codebase into a queryable knowledge graph. AI coding agents and humans can then ask questions like "what calls this function?", "what breaks if I change this?", or "show me dead code."

**Works with:** Claude Desktop, Claude Code, Cursor, VS Code + Copilot — any tool that supports MCP.

---

## What It Does

You point it at your codebase. It reads every `.py` and `.ts` file, understands the structure (functions, classes, imports, calls, inheritance), and stores the relationships in a PostgreSQL graph. Then you query it.

```
Your Code → Rust Indexer (tree-sitter parser) → PostgreSQL (nodes + edges)
                                                        │
                                          ┌─────────────┴──────────────┐
                                          │                            │
                                    MCP stdio                   HTTP REST API
                                  AI agents query              Web UI queries
                              (Claude, Cursor, etc.)        (http://localhost:3000)
```

**Nothing is sent externally.** Everything runs locally in Docker on your machine. Your code is mounted read-only — it cannot be modified.

---

## 7 Tools Available

Once indexed, AI agents (or the web UI) can use these tools:

| Tool | What it answers | Example |
|------|----------------|---------|
| `get_call_graph` | "What does this function call?" | `get_call_graph("create_user", depth=3)` → shows `create_user → validate → save_to_db → log` |
| `get_callers` | "Who calls this function?" | `get_callers("send_email")` → lists every function that calls `send_email` with file paths and line numbers |
| `get_change_impact` | "What breaks if I change this?" | `get_change_impact("validate_input", "signature")` → all affected functions with severity: high/medium/low |
| `find_dead_code` | "What's never called?" | `find_dead_code("src/services/")` → functions with zero callers (candidates for deletion) |
| `get_dependency_cycles` | "Are there circular imports?" | `get_dependency_cycles()` → groups of files/modules that depend on each other in a loop |
| `get_critical_files` | "Which files are most important?" | `get_critical_files(10)` → top 10 files ranked by PageRank (most depended on) |
| `search_symbols` | "Find something by name" | `search_symbols("user", kind="function")` → fuzzy matches across the entire codebase |

---

## Installation

### Prerequisites

- **Docker** and **Docker Compose** (that's it — everything else runs in containers)

### Option A: Quick Install (no cloning)

Download the compose file and run — no need to clone the repo:

```bash
# Download the production compose file
curl -O https://raw.githubusercontent.com/yashlohade21/codebase-knowledge-graph-mcp/master/docker-compose.prod.yml

# Start everything (pulls pre-built images from GitHub Container Registry)
CODEBASE_PATH=/absolute/path/to/your/project docker compose -f docker-compose.prod.yml up -d
```

That's it. Three containers start:

| Container | Port | Purpose |
|-----------|------|---------|
| `postgres` | — | Stores the knowledge graph (internal only) |
| `server` | 8080 | Go server — MCP stdio for AI tools + HTTP REST API |
| `web` | 3000 | Next.js web UI dashboard |

> First run pulls ~500MB of images. After that, starts in seconds.

### Option B: Clone and Build Locally

If you prefer to build from source or want to contribute:

```bash
git clone https://github.com/yashlohade21/codebase-knowledge-graph-mcp.git
cd codebase-knowledge-graph-mcp
CODEBASE_PATH=/absolute/path/to/your/project docker compose -f docker/docker-compose.yml up -d
```

---

## Index Your Codebase

After starting the containers, you need to index your code once.

**Option A — Web UI (recommended):**

1. Open http://localhost:3000
2. Empty database → auto-redirects to `/setup`
3. Confirm path (`/codebase`), select languages, click **Start Indexing**
4. Watch live progress → click **Go to Dashboard** when done

**Option B — CLI (if you cloned the repo):**

```bash
CODEBASE_PATH=/path/to/project docker compose -f docker/docker-compose.yml --profile index run --rm indexer
```

---

## Connect Your AI Tool

The Docker containers must be running before connecting. Pick your tool:

### Claude Desktop

Add to `claude_desktop_config.json` (Settings → Developer):

**If you used Quick Install (Option A):**
```json
{
  "mcpServers": {
    "codebase-knowledge-graph": {
      "command": "docker",
      "args": [
        "compose",
        "-f", "/absolute/path/to/docker-compose.prod.yml",
        "exec", "-i", "server", "codegraph-server"
      ],
      "env": {}
    }
  }
}
```

**If you cloned the repo (Option B):**
```json
{
  "mcpServers": {
    "codebase-knowledge-graph": {
      "command": "docker",
      "args": [
        "compose",
        "-f", "/absolute/path/to/codebase-knowledge-graph-mcp/docker/docker-compose.yml",
        "exec", "-i", "server", "codegraph-server"
      ],
      "env": {}
    }
  }
}
```

### Claude Code

Add `.mcp.json` in your project root (same JSON as above).

### Cursor

Add to `.cursor/mcp.json` (same JSON as above).

> **Important:** Replace `/absolute/path/to/...` with the actual path to your compose file.

---

## Use It

Ask your AI agent things like:
- "What functions call `create_user`?"
- "What's the blast radius if I change `validate_input`?"
- "Find dead code in `src/services/`"
- "What are the most critical files in this project?"
- "Are there any circular dependencies?"

Or open http://localhost:3000 to explore visually.

---

## Web UI

The web dashboard at http://localhost:3000 gives you:

- **Dashboard** — stats overview (node/edge counts, language breakdown) + interactive graph preview
- **Graph Explorer** — full-screen force-directed graph. Drag, zoom, click nodes to see details
- **7 Tool Pages** — form-based UI for each tool with formatted results
- **Search** — fuzzy symbol search with 300ms debounce
- **Setup / Re-index** — trigger indexing from the browser (click "Re-index" in sidebar anytime)

---

## How It Works Internally

### 1. Indexing (Rust)

The indexer walks your project, reads each `.py`/`.ts` file, and uses [tree-sitter](https://tree-sitter.github.io/) to parse the AST. It extracts:

- **Nodes:** functions, classes, methods, modules
- **Edges:** calls (function A calls function B), imports, inheritance

Edges are resolved in two phases:
1. First pass: store edges with the target name as a string (because the target file might not be indexed yet)
2. Resolution pass: match target names to actual node IDs in the database

Incremental indexing: files are hashed (SHA-256). Unchanged files are skipped on re-index.

### 2. Storage (PostgreSQL)

Three tables:
- `nodes` — every function, class, method, module (with file path, line numbers, params)
- `edges` — every relationship (calls, imports, inherits) between nodes
- `file_index_state` — SHA-256 hash per file for incremental indexing

The schema is auto-created on first startup. Uses `pg_trgm` extension for fuzzy text search.

### 3. Querying (Go)

The Go server exposes the same 7 tools over two interfaces:
- **MCP stdio** — JSON-RPC over stdin/stdout for AI agents
- **HTTP REST API** — JSON over HTTP for the web UI

Query techniques:
- **Call graph / Callers / Impact:** PostgreSQL recursive CTEs (walk the edge graph in SQL)
- **Dependency cycles:** Load edges into memory, run Tarjan's SCC algorithm
- **Critical files:** Build file-level dependency graph, run PageRank (20 iterations, damping 0.85)
- **Search:** PostgreSQL `pg_trgm` similarity matching

### 4. Web UI (Next.js)

React frontend with `react-force-graph-2d` for interactive graph visualization. Proxies `/api/*` requests to the Go server on port 8080.

---

## Stopping and Cleanup

```bash
# If you used Quick Install:
docker compose -f docker-compose.prod.yml down       # stop (keeps data)
docker compose -f docker-compose.prod.yml down -v     # stop + delete all data

# If you cloned the repo:
docker compose -f docker/docker-compose.yml down      # stop (keeps data)
docker compose -f docker/docker-compose.yml down -v   # stop + delete all data
```

---

## Re-indexing

After code changes, re-index to update the graph:

- **Web UI:** Click **Re-index** in the sidebar
- **CLI:** Re-run the indexer command (it's incremental — only changed files are re-processed)

---

## Switching Projects

```bash
# Stop and clear the old graph
docker compose -f docker-compose.prod.yml down -v

# Start with new project
CODEBASE_PATH=/path/to/other/project docker compose -f docker-compose.prod.yml up -d
```

Then index via the web UI or CLI.

---

## Port Conflicts

| Default Port | Used By | If conflicting |
|-------------|---------|----------------|
| 5432 | PostgreSQL | Edit compose file: `"5433:5432"` |
| 8080 | Go server (HTTP API) | Set env `HTTP_PORT=9080` on server service |
| 3000 | Web UI | Edit compose file: `"3001:3000"` |

---

## Development (without Docker)

For contributing or local development:

### Prerequisites
- Go 1.25+
- Rust (latest stable)
- Node.js 22+
- PostgreSQL 16

### Run locally

```bash
# Terminal 1: Start PostgreSQL only
docker compose -f docker/docker-compose.yml up -d postgres

# Terminal 2: Go server (MCP stdio + HTTP API on :8080)
cd server && go run .

# Terminal 3: Web UI on :3000
cd web && npm install && npm run dev

# Terminal 4: Index a codebase
cd indexer && cargo run -- \
  --path /path/to/your/project \
  --db-url postgresql://codegraph:codegraph@localhost:5432/codegraph
```

---

## Languages Supported

- **Python** — `.py` files (functions, classes, methods, imports, calls, inheritance)
- **TypeScript** — `.ts`, `.tsx` files (functions, arrow functions, classes, methods, imports, exports, calls)

Adding a new language requires implementing a tree-sitter extractor in `indexer/src/languages/`.

---

## Safety

- **Read-only access:** Your code is mounted with `:ro` — the tool cannot modify your files
- **Isolated database:** Runs its own PostgreSQL in Docker — never touches your existing databases
- **Local only:** Nothing leaves your machine. No external API calls, no telemetry
- **Clean removal:** `docker compose down -v` removes everything. Zero trace left on your system
