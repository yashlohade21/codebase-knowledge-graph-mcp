# Codebase Knowledge Graph MCP Server

An MCP (Model Context Protocol) server that indexes your codebase into a queryable knowledge graph. AI coding agents and humans can then ask questions like "what calls this function?", "what breaks if I change this?", "show me dead code", or "give me full context before I edit this."

**Works with:** Claude Desktop, Claude Code, Cursor, VS Code + Copilot — any tool that supports MCP.

**Single binary.** No Docker, no PostgreSQL, no Node.js runtime. Just one executable.

---

## What It Does

You point it at your codebase. It parses every source file using tree-sitter, extracts the structure (functions, classes, methods, imports, calls, inheritance, decorators, interface implementations), and stores the relationships in an embedded SQLite database. Then you query it.

```
codegraph-server (single Go binary)
├── SQLite (embedded, file at .codegraph/graph.db)
├── Tree-sitter indexer (15 languages, built-in)
├── MCP stdio (JSON-RPC over stdin/stdout for AI agents)
├── HTTP server on :8080
│   ├── /api/* — REST API (10 tools + stats + graph + index)
│   └── /* — embedded static web UI
```

**Nothing is sent externally.** Everything runs locally. Your code is read-only.

---

## 10 Tools Available

Once indexed, AI agents (or the web UI) can use these tools:

### Analysis Tools

| Tool | What it answers | Example |
|------|----------------|---------|
| `get_call_graph` | "What does this function call?" | `get_call_graph("create_user", depth=3)` |
| `get_callers` | "Who calls this function?" | `get_callers("send_email")` |
| `get_change_impact` | "What breaks if I change this?" | `get_change_impact("validate_input", "signature")` |
| `find_dead_code` | "What's never called?" (excludes decorated entry points, warns on dynamic dispatch) | `find_dead_code("src/services/")` |
| `get_dependency_cycles` | "Are there circular imports?" | `get_dependency_cycles()` |
| `get_critical_files` | "Which files are most important?" | `get_critical_files(10)` |
| `search_symbols` | "Find something by name" | `search_symbols("user", kind="function")` |

### Context Tools (for AI agents)

| Tool | What it answers | Example |
|------|----------------|---------|
| `get_function_signature` | "What are this function's params, return type, and docstring?" | `get_function_signature("create_user")` |
| `get_module_dependencies` | "What does this file import, and what imports it?" | `get_module_dependencies("src/auth.py")` |
| `get_context_for_edit` | "Give me everything I need before editing this function" | `get_context_for_edit("validate_input")` |

`get_context_for_edit` returns the function's signature, docstring, callers, callees, parent class, sibling methods, impact summary, and all other symbols in the same file — everything an AI agent needs to make a safe edit.

---

## Languages Supported

15 languages with tree-sitter parsers built into the binary:

| Language | Extensions | Extracts |
|----------|-----------|----------|
| **Python** | `.py` | functions, classes, methods, imports, calls, inheritance, decorators, async functions |
| **TypeScript** | `.ts`, `.tsx` | functions, arrow functions, classes, methods, imports, exports, calls, heritage, decorators, class field methods |
| **JavaScript** | `.js`, `.jsx` | functions, arrow functions, classes, methods, imports, calls |
| **Go** | `.go` | functions, methods, structs, interfaces, imports, calls, interface satisfaction |
| **Java** | `.java` | classes, methods, imports, calls, inheritance, annotations |
| **C** | `.c`, `.h` | functions, calls, includes |
| **C++** | `.cpp`, `.hpp`, `.cc`, `.cxx` | functions, classes, methods, calls, includes, inheritance |
| **Rust** | `.rs` | functions, structs, impls, traits, calls, use declarations |
| **Ruby** | `.rb` | classes, modules, methods, calls, requires |
| **C#** | `.cs` | classes, methods, using directives, calls, inheritance |
| **PHP** | `.php` | classes, functions, methods, calls, use/require |
| **Swift** | `.swift` | classes, structs, functions, methods, calls, imports |
| **Kotlin** | `.kt`, `.kts` | classes, functions, methods, calls, imports |
| **Scala** | `.scala` | classes, objects, traits, methods, calls, imports |
| **Lua** | `.lua` | functions, calls, requires |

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

> **Note:** `go install` builds a working server but without the embedded web UI. Use the MCP tools or REST API to interact with it.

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

#### Windows (Build from Source)

```powershell
git clone https://github.com/yashlohade21/codebase-knowledge-graph-mcp.git
cd codebase-knowledge-graph-mcp

# Build web UI
cd web && npm install && npm run build && cd ..

# Copy static export
xcopy /E /I web\out server\web\out

# Build (requires GCC — install via MSYS2 or TDM-GCC)
cd server && go build -o codegraph-server.exe .
```

---

## MCP Configuration

### Claude Desktop

Add to `claude_desktop_config.json` (Settings > Developer):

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
- **Graph Explorer** — full-screen force-directed graph visualization (drag, zoom, click nodes)
- **Tool Pages** — form-based UI for each tool with formatted results
- **Search** — symbol search across the entire graph
- **Setup / Re-index** — select languages and trigger indexing from the browser

---

## How Indexing Works

Indexing must be triggered explicitly — either via the web UI's "Setup / Re-index" page or by calling the `/api/index` REST endpoint. The server does **not** auto-index on first query. Once triggered:

1. Walks your project directory, skipping `.git`, `node_modules`, `__pycache__`, `venv`, `vendor`, `dist`, `build`, etc.
2. Parses each source file using tree-sitter (built into the binary)
3. Extracts **nodes** (functions, classes, methods, modules) and **edges** (calls, imports, inheritance, decorators, annotations, interface implementations)
4. Stores everything in SQLite at `.codegraph/graph.db`
5. Resolves edges in 4 passes with confidence scoring:
   - Same file, exact name match (confidence 1.0)
   - Same language, exact name match (confidence 0.9)
   - Qualified name suffix match, most specific first (confidence 0.75)
   - Any name match, last resort (confidence 0.5)
6. The call graph filters out edges with confidence below 0.6

### Dead Code Awareness

`find_dead_code` doesn't just report functions with zero callers — it understands the difference between truly dead code and framework entry points:

- **Decorated entry points excluded:** Functions with `@app.get`, `@GetMapping`, `@Injectable`, `@fixture`, `@task`, etc. are recognized as externally reachable and excluded from dead code results
- **Dynamic dispatch detection:** Calls to `getattr()`, `reflect`, `eval`, `invoke()` are counted. When present, the response includes a caveat: *"N dynamic call sites detected — results may have false positives"*
- **Confidence signaling:** Each response tells the AI agent whether results are high-confidence (no dynamic dispatch) or should be treated as suggestions

Supported: Python decorators, TypeScript/JS decorators, Java annotations.

**Incremental:** Files are SHA-256 hashed. Unchanged files are skipped on re-index.

---

## REST API

The HTTP server exposes these endpoints:

| Method | Endpoint | Description |
|--------|----------|-------------|
| `GET` | `/api/stats` | Node/edge counts, language breakdown |
| `GET` | `/api/graph` | Full graph (all nodes + edges) |
| `POST` | `/api/tools/{name}` | Invoke any tool by name (JSON body = tool args) |
| `POST` | `/api/index` | Start indexing (`{"path": "/your/project", "languages": ["python","go"]}`) |
| `GET` | `/api/index/status` | Poll indexing progress |
| `POST` | `/api/index/cancel` | Cancel a running indexing job |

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
  HTTP_HOST      Listen address (default: 127.0.0.1, set to 0.0.0.0 for LAN access)
```

To run multiple instances on different projects, use different ports:

```bash
HTTP_PORT=8081 codegraph-server -db /path/to/project-a/.codegraph/graph.db
HTTP_PORT=8082 codegraph-server -db /path/to/project-b/.codegraph/graph.db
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

### Run Tests

```bash
cd server
go test ./indexer/... -v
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
