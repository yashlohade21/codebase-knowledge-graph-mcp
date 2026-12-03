package handlers

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/yashlohade21/codebase-knowledge-graph-mcp/server/graph"
)

// ToolDefinition describes an MCP tool
type ToolDefinition struct {
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	InputSchema map[string]interface{} `json:"inputSchema"`
}

// Handler processes MCP tool calls
type Handler struct {
	store graph.Store
}

// NewHandler creates a new handler
func NewHandler(store graph.Store) *Handler {
	return &Handler{store: store}
}

// Tools returns all tool definitions
func (h *Handler) Tools() []ToolDefinition {
	return []ToolDefinition{
		{
			Name:        "get_call_graph",
			Description: "Get the call graph for a function. Shows all functions called by the given function, recursively up to the specified depth.",
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"function": map[string]interface{}{
						"type":        "string",
						"description": "Function qualified name or simple name",
					},
					"depth": map[string]interface{}{
						"type":        "integer",
						"description": "Maximum traversal depth (default: 3)",
						"default":     3,
					},
				},
				"required": []string{"function"},
			},
		},
		{
			Name:        "get_callers",
			Description: "Find all functions that call the given function. Returns caller names, file paths, and line numbers.",
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"function": map[string]interface{}{
						"type":        "string",
						"description": "Function qualified name or simple name",
					},
				},
				"required": []string{"function"},
			},
		},
		{
			Name:        "get_change_impact",
			Description: "Analyze the blast radius of changing a function. Shows all affected nodes with severity (high/medium/low).",
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"function": map[string]interface{}{
						"type":        "string",
						"description": "Function to analyze",
					},
					"change_type": map[string]interface{}{
						"type":        "string",
						"description": "Type of change: signature, behavior, or removal",
						"enum":        []string{"signature", "behavior", "removal"},
						"default":     "behavior",
					},
				},
				"required": []string{"function"},
			},
		},
		{
			Name:        "find_dead_code",
			Description: "Find functions and methods with zero callers (potential dead code).",
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"scope": map[string]interface{}{
						"type":        "string",
						"description": "Directory prefix to scope the search (empty for all)",
						"default":     "",
					},
				},
			},
		},
		{
			Name:        "get_dependency_cycles",
			Description: "Find circular dependencies in the codebase using Tarjan's algorithm.",
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"scope": map[string]interface{}{
						"type":        "string",
						"description": "Directory prefix to scope the search (empty for all)",
						"default":     "",
					},
				},
			},
		},
		{
			Name:        "get_critical_files",
			Description: "Rank files by importance using PageRank on the dependency graph.",
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"top_n": map[string]interface{}{
						"type":        "integer",
						"description": "Number of top files to return (default: 10)",
						"default":     10,
					},
				},
			},
		},
		{
			Name:        "search_symbols",
			Description: "Fuzzy search for symbols (functions, classes, methods) by name.",
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"query": map[string]interface{}{
						"type":        "string",
						"description": "Search query (fuzzy matched)",
					},
					"kind": map[string]interface{}{
						"type":        "string",
						"description": "Filter by kind: function, class, method, module (optional)",
						"enum":        []string{"function", "class", "method", "module", ""},
					},
				},
				"required": []string{"query"},
			},
		},
		{
			Name:        "get_function_signature",
			Description: "Get a function's full signature, docstring, parent class/module, and children. Use this before calling or editing a function to understand its full context.",
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"function": map[string]interface{}{
						"type":        "string",
						"description": "Function qualified name or simple name",
					},
				},
				"required": []string{"function"},
			},
		},
		{
			Name:        "get_module_dependencies",
			Description: "Show what a file imports and what imports it. Returns all symbols defined in the file, its imports, and reverse imports.",
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"file_path": map[string]interface{}{
						"type":        "string",
						"description": "File path (relative to project root)",
					},
				},
				"required": []string{"file_path"},
			},
		},
		{
			Name:        "get_context_for_edit",
			Description: "Get everything an AI agent needs before editing a function: signature, docstring, callers, callees, parent class, sibling methods, impact summary, and other symbols in the same file.",
			InputSchema: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"function": map[string]interface{}{
						"type":        "string",
						"description": "Function qualified name or simple name",
					},
					"depth": map[string]interface{}{
						"type":        "integer",
						"description": "Depth for impact analysis (default: 2)",
						"default":     2,
					},
				},
				"required": []string{"function"},
			},
		},
	}
}

// CallTool dispatches a tool call to the appropriate handler
func (h *Handler) CallTool(ctx context.Context, name string, args json.RawMessage) (interface{}, error) {
	switch name {
	case "get_call_graph":
		return h.handleCallGraph(ctx, args)
	case "get_callers":
		return h.handleCallers(ctx, args)
	case "get_change_impact":
		return h.handleChangeImpact(ctx, args)
	case "find_dead_code":
		return h.handleDeadCode(ctx, args)
	case "get_dependency_cycles":
		return h.handleCycles(ctx, args)
	case "get_critical_files":
		return h.handleCriticalFiles(ctx, args)
	case "search_symbols":
		return h.handleSearch(ctx, args)
	case "get_function_signature":
		return h.handleFunctionSignature(ctx, args)
	case "get_module_dependencies":
		return h.handleModuleDependencies(ctx, args)
	case "get_context_for_edit":
		return h.handleContextForEdit(ctx, args)
	default:
		return nil, fmt.Errorf("unknown tool: %s", name)
	}
}

func (h *Handler) handleCallGraph(ctx context.Context, args json.RawMessage) (interface{}, error) {
	var params struct {
		Function string `json:"function"`
		Depth    int    `json:"depth"`
	}
	if err := json.Unmarshal(args, &params); err != nil {
		return nil, fmt.Errorf("invalid args: %w", err)
	}
	if params.Depth == 0 {
		params.Depth = 3
	}
	return h.store.GetCallGraph(ctx, params.Function, params.Depth)
}

func (h *Handler) handleCallers(ctx context.Context, args json.RawMessage) (interface{}, error) {
	var params struct {
		Function string `json:"function"`
	}
	if err := json.Unmarshal(args, &params); err != nil {
		return nil, fmt.Errorf("invalid args: %w", err)
	}
	return h.store.GetCallers(ctx, params.Function)
}

func (h *Handler) handleChangeImpact(ctx context.Context, args json.RawMessage) (interface{}, error) {
	var params struct {
		Function   string `json:"function"`
		ChangeType string `json:"change_type"`
	}
	if err := json.Unmarshal(args, &params); err != nil {
		return nil, fmt.Errorf("invalid args: %w", err)
	}
	if params.ChangeType == "" {
		params.ChangeType = "behavior"
	}
	return h.store.GetChangeImpact(ctx, params.Function, params.ChangeType)
}

func (h *Handler) handleDeadCode(ctx context.Context, args json.RawMessage) (interface{}, error) {
	var params struct {
		Scope string `json:"scope"`
	}
	if err := json.Unmarshal(args, &params); err != nil {
		return nil, fmt.Errorf("invalid args: %w", err)
	}
	return h.store.FindDeadCode(ctx, params.Scope)
}

func (h *Handler) handleCycles(ctx context.Context, args json.RawMessage) (interface{}, error) {
	var params struct {
		Scope string `json:"scope"`
	}
	if err := json.Unmarshal(args, &params); err != nil {
		return nil, fmt.Errorf("invalid args: %w", err)
	}
	return h.store.GetDependencyCycles(ctx, params.Scope)
}

func (h *Handler) handleCriticalFiles(ctx context.Context, args json.RawMessage) (interface{}, error) {
	var params struct {
		TopN int `json:"top_n"`
	}
	if err := json.Unmarshal(args, &params); err != nil {
		return nil, fmt.Errorf("invalid args: %w", err)
	}
	if params.TopN == 0 {
		params.TopN = 10
	}
	return h.store.GetCriticalFiles(ctx, params.TopN)
}

func (h *Handler) handleSearch(ctx context.Context, args json.RawMessage) (interface{}, error) {
	var params struct {
		Query string `json:"query"`
		Kind  string `json:"kind"`
	}
	if err := json.Unmarshal(args, &params); err != nil {
		return nil, fmt.Errorf("invalid args: %w", err)
	}
	return h.store.SearchSymbols(ctx, params.Query, params.Kind)
}

func (h *Handler) handleFunctionSignature(ctx context.Context, args json.RawMessage) (interface{}, error) {
	var params struct {
		Function string `json:"function"`
	}
	if err := json.Unmarshal(args, &params); err != nil {
		return nil, fmt.Errorf("invalid args: %w", err)
	}
	return h.store.GetFunctionSignature(ctx, params.Function)
}

func (h *Handler) handleModuleDependencies(ctx context.Context, args json.RawMessage) (interface{}, error) {
	var params struct {
		FilePath string `json:"file_path"`
	}
	if err := json.Unmarshal(args, &params); err != nil {
		return nil, fmt.Errorf("invalid args: %w", err)
	}
	return h.store.GetModuleDependencies(ctx, params.FilePath)
}

func (h *Handler) handleContextForEdit(ctx context.Context, args json.RawMessage) (interface{}, error) {
	var params struct {
		Function string `json:"function"`
		Depth    int    `json:"depth"`
	}
	if err := json.Unmarshal(args, &params); err != nil {
		return nil, fmt.Errorf("invalid args: %w", err)
	}
	if params.Depth == 0 {
		params.Depth = 2
	}
	return h.store.GetContextForEdit(ctx, params.Function, params.Depth)
}
