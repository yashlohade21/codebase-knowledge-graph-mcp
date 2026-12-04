# codegraph-server

An MCP (Model Context Protocol) server that indexes codebases into a queryable knowledge graph. AI coding agents and humans can then ask questions like "what calls this function?", "what breaks if I change this?", or "show me dead code."

**Works with:** Claude Desktop, Claude Code, Cursor, VS Code + Copilot — any tool that supports MCP.

**Single binary.** No Docker, no PostgreSQL, no Node.js runtime needed. Just install and go.

---

## Quick Start

```bash
npm install -g codegraph-server
```

Or use directly without installing:

```bash
npx codegraph-server
```

---

## MCP Configuration

### Claude Desktop / Cursor

Add to your MCP config:

```json
{
  "mcpServers": {
    "codegraph": {
      "command": "npx",
      "args": ["-y", "codegraph-server"]
    }
  }
}
```

### Claude Code

```bash
claude mcp add codegraph -- npx -y codegraph-server
```

### One-Command Setup (All Tools)

Configures Claude Code, Claude Desktop, and Cursor in one shot:

```bash
npx -p codegraph-server codegraph-setup
```

Or if you installed globally:

```bash
codegraph-setup
```

This installs:
- `/codegraph` slash command for Claude Code (natural language interface)
- MCP server config for Claude Desktop and Cursor

---

## `/codegraph` Slash Command

After setup, type `/codegraph` followed by anything in Claude Code:

```
/codegraph analyze this codebase
/codegraph what breaks if I change handleAuth
/codegraph find dead code in src/
/codegraph trace the call chain of resolveEdges
/codegraph what does server/graph/sqlite.go import
/codegraph is it safe to refactor validateInput
```

It understands vague requests and picks the right tools automatically.

---

## 10 Tools Available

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
| `get_function_signature` | "What's the signature of this function?" | `get_function_signature("processOrder")` |
| `get_module_dependencies` | "What does this file import/export?" | `get_module_dependencies("src/auth/handler.go")` |
| `get_context_for_edit` | "What context do I need to edit this?" | `get_context_for_edit("validateInput")` |

---

## How It Works

On first query, the server automatically indexes the current working directory using tree-sitter parsing. The index is stored in a local SQLite database at `.codegraph/graph.db`.

**Supported languages:** Python, TypeScript, JavaScript, TSX, JSX, Go, Rust, Java, Scala, Ruby, Lua, C, C++.

**Incremental:** Files are SHA-256 hashed. Unchanged files are skipped on re-index.

---

## Web Dashboard

The server hosts a web UI at `http://localhost:8080` with:

- **Dashboard** — stats overview + interactive graph preview
- **Graph Explorer** — full-screen force-directed graph with tooltips and edge labels
- **10 Tool Pages** — form-based UI for each tool with summary bars
- **Search** — fuzzy symbol search
- **Setup / Re-index** — trigger indexing from the browser

---

## Safety

- **Read-only access:** Your code is only read, never modified
- **Local only:** Nothing leaves your machine. No external API calls, no telemetry
- **Clean removal:** `npm uninstall -g codegraph-server` and delete `.codegraph/`

---

## Links

- [GitHub](https://github.com/yashlohade21/codebase-knowledge-graph-mcp)
- [Issues](https://github.com/yashlohade21/codebase-knowledge-graph-mcp/issues)
- [Releases](https://github.com/yashlohade21/codebase-knowledge-graph-mcp/releases)

---

## License

MIT - Copyright (c) 2026 Yash Lohade
