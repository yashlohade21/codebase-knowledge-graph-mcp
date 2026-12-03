# Codebase Knowledge Graph MCP Server

An MCP (Model Context Protocol) server that indexes your entire codebase into a live, queryable knowledge graph. Every function, class, import, and call chain becomes a node or edge. Any MCP-compatible AI agent (Claude Desktop, Cursor, VS Code) can query it in real time.

---

## The Problem

AI coding agents (Claude Code, Cursor, Copilot) work with individual files. They don't understand how your entire codebase connects. When you ask "what breaks if I change this function?", they guess. They don't actually know the full call chain, dependency graph, or blast radius.

Google solved this internally with Kythe and CodeSearch. No open-source production-grade equivalent exists.

---

## What This Project Does

An MCP server that any AI agent can connect to and ask:

- "What calls this function?" -- returns every caller across the codebase
- "What breaks if I change this interface?" -- blast radius analysis with confidence scores
- "Show me the full call chain for this API endpoint" -- from HTTP handler to database query
- "Find all dead code" -- functions/classes with zero callers
- "What are the most critical files?" -- ranked by how many things depend on them
- "Show dependency cycles" -- circular imports and call chains

---

## Architecture

```
+------------------+     +-------------------+     +------------------+
|   Your Codebase  | --> |   Rust Indexer     | --> |   Neo4j / PG     |
|   (Python, TS,   |     |   (tree-sitter)    |     |   Graph Store    |
|    Java, Go)     |     |   Fast AST parsing |     |                  |
+------------------+     +-------------------+     +------------------+
                                                            |
                                                            v
                          +-------------------+     +------------------+
                          |   AI Agent        | <-- |   Go MCP Server  |
                          |   (Claude, Cursor)|     |   Query engine   |
                          +-------------------+     +------------------+
```

### Three Layers

1. **Rust Indexer** -- parses source code using tree-sitter, extracts AST nodes (functions, classes, imports, calls), builds the graph. Handles millions of lines fast.
2. **Go MCP Server** -- serves MCP tool definitions, handles concurrent queries from AI agents, traverses the graph, returns structured results.
3. **Graph Store** -- Neo4j (preferred) or PostgreSQL with recursive CTEs. Stores nodes (functions, classes, modules) and edges (calls, imports, inherits).

---

## Tech Stack

| Component | Technology | Why |
|---|---|---|
| Indexer | Rust + tree-sitter | Fast parsing of multiple languages. tree-sitter is the standard for AST parsing (used by GitHub, Neovim, Zed). |
| MCP Server | Go | Concurrency (goroutines), fast HTTP, standard for infra tools. Google uses Go heavily. |
| Graph Store | Neo4j or PostgreSQL | Neo4j for native graph queries (Cypher). PostgreSQL as a simpler alternative with recursive CTEs. |
| Containerization | Docker + Docker Compose | Easy setup, reproducible environment. |
| CI/CD | GitHub Actions | Automated testing, linting, releases. |

---

## MCP Tools Exposed

These are the tools AI agents can call:

### 1. `get_call_graph`
```json
{
  "function": "UserService.create_user",
  "depth": 3
}
```
Returns: Every function that `create_user` calls, up to 3 levels deep. Visualized as a tree.

### 2. `get_callers`
```json
{
  "function": "UserService.create_user"
}
```
Returns: Every function in the codebase that calls `create_user`, with file paths and line numbers.

### 3. `get_change_impact`
```json
{
  "function": "UserService.create_user",
  "change_type": "signature_change"
}
```
Returns: Blast radius -- every file and function affected by this change, with a severity score (direct caller = high, transitive = medium, test-only = low).

### 4. `find_dead_code`
```json
{
  "scope": "src/"
}
```
Returns: Functions and classes with zero callers (excluding entry points, exports, and test files).

### 5. `get_dependency_cycles`
```json
{
  "scope": "src/"
}
```
Returns: Circular import chains and circular call chains with the full cycle path.

### 6. `get_critical_files`
```json
{
  "top_n": 10
}
```
Returns: Top 10 files ranked by "how many things depend on them" (PageRank-style scoring on the dependency graph).

### 7. `search_symbols`
```json
{
  "query": "create_user",
  "type": "function"
}
```
Returns: All symbols matching the query with file paths, line numbers, and type (function, class, variable, import).

---

## Graph Schema

### Nodes

| Node Type | Properties |
|---|---|
| `Module` | path, language, line_count |
| `Function` | name, path, line_start, line_end, params, return_type |
| `Class` | name, path, line_start, line_end |
| `Method` | name, class_name, path, line_start, line_end |
| `Variable` | name, path, line, scope |

### Edges

| Edge Type | From | To | Properties |
|---|---|---|---|
| `CALLS` | Function | Function | line, count |
| `IMPORTS` | Module | Module | alias |
| `INHERITS` | Class | Class | |
| `DEFINES` | Module | Function/Class | |
| `USES` | Function | Variable | line |

---

## Supported Languages (Phase 1)

| Language | tree-sitter Grammar | Priority |
|---|---|---|
| Python | tree-sitter-python | Phase 1 |
| TypeScript/JavaScript | tree-sitter-typescript | Phase 1 |
| Go | tree-sitter-go | Phase 2 |
| Java | tree-sitter-java | Phase 2 |
| Rust | tree-sitter-rust | Phase 3 |
| C/C++ | tree-sitter-c / cpp | Phase 3 |

---

## Project Structure

```
codebase-knowledge-graph-mcp/
|
|-- indexer/                    # Rust crate
|   |-- Cargo.toml
|   |-- src/
|       |-- main.rs             # CLI entry point
|       |-- parser.rs           # tree-sitter parsing logic
|       |-- graph.rs            # Graph construction
|       |-- languages/
|           |-- python.rs       # Python-specific AST extraction
|           |-- typescript.rs   # TypeScript-specific AST extraction
|           |-- go.rs           # Go-specific AST extraction
|
|-- server/                     # Go module
|   |-- go.mod
|   |-- main.go                 # MCP server entry point
|   |-- handlers/
|       |-- call_graph.go       # get_call_graph handler
|       |-- callers.go          # get_callers handler
|       |-- impact.go           # get_change_impact handler
|       |-- dead_code.go        # find_dead_code handler
|       |-- cycles.go           # get_dependency_cycles handler
|       |-- critical.go         # get_critical_files handler
|       |-- search.go           # search_symbols handler
|   |-- graph/
|       |-- store.go            # Graph store interface
|       |-- neo4j.go            # Neo4j implementation
|       |-- postgres.go         # PostgreSQL fallback
|   |-- mcp/
|       |-- protocol.go         # MCP protocol handling
|       |-- tools.go            # Tool definitions
|
|-- docker/
|   |-- Dockerfile.indexer      # Rust indexer container
|   |-- Dockerfile.server       # Go server container
|   |-- docker-compose.yml      # Full stack setup
|
|-- tests/
|   |-- fixtures/               # Sample codebases for testing
|   |-- indexer_test.rs         # Rust unit tests
|   |-- server_test.go          # Go unit tests
|   |-- integration/            # End-to-end tests
|
|-- docs/
|   |-- setup.md                # Installation guide
|   |-- architecture.md         # Detailed architecture docs
|   |-- mcp-tools.md            # Tool API reference
|
|-- .github/
|   |-- workflows/
|       |-- ci.yml              # Build, test, lint
|       |-- release.yml         # Binary releases
|
|-- README.md
|-- LICENSE                     # MIT
```

---

## Build Plan

### Week 1 -- Learn Go basics + project setup
- Complete Tour of Go (go.dev/tour)
- Go by Example (gobyexample.com) -- focus on goroutines, channels, HTTP servers
- Set up project structure, Docker Compose with Neo4j, Go module init
- Build a basic MCP server in Go that returns hardcoded responses

### Week 2 -- Rust indexer (Python only)
- Learn Rust basics (Rustlings, chapters 1-6 of The Rust Book)
- Set up tree-sitter-python in Rust
- Parse a Python file and extract: functions, classes, imports, function calls
- Output the graph as JSON

### Week 3 -- Connect indexer to graph store
- Write Rust code to push parsed nodes/edges to Neo4j (or PostgreSQL)
- Index a real Python project (e.g., FastAPI, Flask)
- Write Cypher queries for call graph traversal
- Connect Go MCP server to Neo4j -- implement `get_call_graph` and `get_callers`

### Week 4 -- Implement remaining MCP tools
- `get_change_impact` -- BFS/DFS from changed node, score by distance
- `find_dead_code` -- nodes with zero incoming CALLS edges (excluding exports)
- `get_dependency_cycles` -- Tarjan's algorithm for strongly connected components
- `get_critical_files` -- PageRank on the dependency graph

### Week 5 -- TypeScript support + testing
- Add tree-sitter-typescript to the Rust indexer
- Handle cross-language imports (Python calling a TS API, etc.)
- Write unit tests for indexer (Rust) and server (Go)
- Integration tests: index a sample project, query via MCP, assert results

### Week 6 -- Polish and ship
- Write README with demo GIF
- Docker Compose one-command setup
- GitHub Actions CI/CD (build Rust + Go, run tests, release binaries)
- Publish MCP server config for Claude Desktop / Cursor
- Post on Reddit (r/programming, r/golang, r/rust), Hacker News, dev.to

---

## What You'll Learn

| Skill | How |
|---|---|
| Go | Building a concurrent MCP server, HTTP handling, goroutines |
| Rust | tree-sitter bindings, AST parsing, memory-safe systems programming |
| Graph algorithms | BFS, DFS, Tarjan's SCC, PageRank |
| MCP protocol | Building tools that AI agents can use |
| Neo4j / Cypher | Graph database queries |
| Docker | Multi-container setup, build optimization |
| CI/CD | GitHub Actions for Rust + Go |

---

## Resume Bullet Points (After Completion)

For Google/Amazon/Microsoft resumes:

- Solo-built an MCP server in Go that indexes codebases into a queryable knowledge graph using tree-sitter AST parsing in Rust.
- Implemented call graph traversal, blast radius analysis, dead code detection, and dependency cycle detection using graph algorithms (BFS, DFS, Tarjan's SCC, PageRank).
- Neo4j graph store with Cypher queries, Go MCP server handling concurrent agent requests via goroutines, Rust indexer parsing Python and TypeScript.
- Dockerized multi-service architecture with CI/CD, published as open-source MCP server compatible with Claude Desktop and Cursor.

---

## References and Inspiration

- Google Kythe -- https://kythe.io/ (Google's code indexing system)
- Google CodeSearch -- internal tool for searching across Google's monorepo
- GraphDev -- Anthropic Grand Prize winner at GitLab AI Hackathon 2026
- tree-sitter -- https://tree-sitter.github.io/ (the AST parsing standard)
- MCP specification -- https://modelcontextprotocol.io/
- Sourcegraph -- https://sourcegraph.com/ (commercial code intelligence)
- Kythe paper -- "A Platform for Language-Interoperable Semantic Code Analysis"
