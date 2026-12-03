# Codebase Knowledge Graph MCP Server

An MCP (Model Context Protocol) server that indexes any Python or TypeScript codebase into a queryable knowledge graph. AI coding agents and humans can then ask questions like "what calls this function?", "what breaks if I change this?", or "show me dead code."

**Works with:** Claude Desktop, Claude Code, Cursor, VS Code + Copilot — any tool that supports MCP.

**Single binary.** No Docker, no PostgreSQL, no Node.js runtime. Just one executable.

---

## What It Does

You point it at your codebase. It reads every `.py` and `.ts` file, understands the structure (functions, classes, imports, calls, inheritance), and stores the relationships in an embedded SQLite database. Then you query it.

```
codegraph-server (single Go binary)
├── SQLite (embedded, file at .codegraph/graph.db)
├── Tree-sitter indexer (Go, built-in)
├── MCP stdio (JSON-RPC over stdin/stdout for AI agents)
├── HTTP server on :8080
│   ├── /api/* — REST API (7 tools + stats + graph + index)
│   └── /* — embedded static web UI
```

**Nothing is sent externally.** Everything runs locally. Your code is read-only.

---

## 7 Tools Available

Once indexed, AI agents (or the web UI) can use these tools:

| Tool | What it answers | Example |
|------|----------------|---------|
| `get_call_graph` | "What does this function call?" | `get_call_graph("create_user", depth=3)` |
| `get_callers` | "Who calls this function?" | `get_callers("send_email")` |
| `get_change_impact` | "What breaks if I change this?" | `get_change_impact("validate_input", "signature")` |
| `find_dead_code` | "What's never called?" | `find_dead_code("src/services/")` |
| `get_dependency_cycles` | "Are there circular imports?" | `get_dependency_cycles()` |
| `get_critical_files` | "Which files are most important?" | `get_critical_files(10)` |
| `search_symbols` | "Find something by name" | `search_symbols("user", kind="function")` |

---

## Installation

### Option A: npm (Easiest)

```bash
npm install -g codegraph-server
```

### Option B: Download Binary

Download the latest release for your platform from the [Releases](https://github.com/yashlohade21/codebase-knowledge-graph-mcp/releases) page.

### Option C: Go Install

```bash
go install github.com/yashlohade21/codebase-knowledge-graph-mcp/server@latest
```

### Option D: Build from Source

```bash
git clone https://github.com/yashlohade21/codebase-knowledge-graph-mcp.git
cd codebase-knowledge-graph-mcp

# Build web UI static files
cd web && npm install && npm run build && cd ..

# Copy static export into server for embedding
cp -r web/out server/web/out

# Build the binary
cd server && go build -o codegraph-server .
```

---

## MCP Configuration

### Claude Desktop

Add to `claude_desktop_config.json` (Settings → Developer):

```json
{
  "mcpServers": {
    "codebase-knowledge-graph": {
      "command": "/path/to/codegraph-server",
      "args": [],
      "env": {}
    }
  }
}
```

### Claude Code

Add `.mcp.json` to your project root:

```json
{
  "mcpServers": {
    "codegraph": {
      "command": "/path/to/codegraph-server"
    }
  }
}
```

### Cursor

Add to `.cursor/mcp.json`:

```json
{
  "mcpServers": {
    "codebase-knowledge-graph": {
      "command": "/path/to/codegraph-server"
    }
  }
}
```

Replace `/path/to/codegraph-server` with the actual binary path.

---

## Web UI

Open **http://localhost:8080** to use the web dashboard:

- **Dashboard** — stats overview (node/edge counts, language breakdown) + interactive graph preview
- **Graph Explorer** — full-screen force-directed graph. Drag, zoom, click nodes
- **7 Tool Pages** — form-based UI for each tool with formatted results
- **Search** — fuzzy symbol search
- **Setup / Re-index** — trigger indexing from the browser

---

## How Indexing Works

On first query or via the web UI, the server indexes your codebase:

1. Walks your project directory, skipping `.git`, `node_modules`, `__pycache__`, `venv`, etc.
2. Parses each `.py`/`.ts`/`.tsx` file using tree-sitter (built into the binary)
3. Extracts **nodes** (functions, classes, methods, modules) and **edges** (calls, imports, inheritance)
4. Stores everything in SQLite at `.codegraph/graph.db`
5. Resolves deferred edges (two-phase: exact name match, then qualified name match)

**Incremental:** Files are SHA-256 hashed. Unchanged files are skipped on re-index.

---

## Languages Supported

- **Python** — `.py` files (functions, classes, methods, imports, calls, inheritance)
- **TypeScript** — `.ts`, `.tsx` files (functions, arrow functions, classes, methods, imports, exports, calls)

---

## Command Line Options

```
codegraph-server [flags]

Flags:
  -db string     Path to SQLite database (default: .codegraph/graph.db)
  -port string   HTTP port (default: 8080)

Environment variables:
  CODEGRAPH_DB   Same as -db flag
  HTTP_PORT      Same as -port flag
```

---

## Development

### Prerequisites
- Go 1.25+ (with CGO support for tree-sitter)
- Node.js 22+ (for web UI development)

### Build & Run

```bash
# Build web UI
cd web && npm install && npm run build && cd ..

# Copy static export
cp -r web/out server/web/out

# Run server
cd server && go run .
```

### Docker (optional)

```bash
# Single-container build
docker compose -f docker/docker-compose.yml up --build
```

---

## Safety

- **Read-only access:** Your code is only read, never modified
- **Local database:** SQLite file at `.codegraph/graph.db` — no external databases
- **Local only:** Nothing leaves your machine. No external API calls, no telemetry
- **Clean removal:** Delete the binary and `.codegraph/` directory. Zero trace left

---

## License

MIT - Copyright (c) 2026 Yash Lohade
