# codegraph-server

MCP server that indexes codebases into a queryable knowledge graph. Works with Claude Desktop, Claude Code, Cursor, and any MCP-compatible tool.

## Install

```bash
npm install -g codegraph-server
```

Or use directly with npx:

```bash
npx codegraph-server
```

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

## Tools

| Tool | Description |
|------|-------------|
| `get_call_graph` | Trace downstream call chains from any function |
| `get_callers` | Find all callers of a function (reverse call graph) |
| `get_change_impact` | Predict blast radius of changing a function |
| `find_dead_code` | Detect unreachable functions |
| `get_dependency_cycles` | Find circular dependency chains |
| `get_critical_files` | Rank files by connectivity (PageRank) |
| `search_symbols` | Fuzzy-search functions, classes, and modules |

## How It Works

On first query, the server automatically indexes the current working directory using tree-sitter parsing. The index is stored in a local SQLite database at `.codegraph/graph.db`.

Supported languages: Python, TypeScript, JavaScript, TSX, JSX.

## Web Dashboard

The server also hosts a web UI at `http://localhost:8080` with an interactive graph visualization and indexing controls.

## Links

- [GitHub](https://github.com/yashlohade21/codebase-knowledge-graph-mcp)
- [Issues](https://github.com/yashlohade21/codebase-knowledge-graph-mcp/issues)
