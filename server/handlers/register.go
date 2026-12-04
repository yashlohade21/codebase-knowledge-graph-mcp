package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/yashlohade21/codebase-knowledge-graph-mcp/server/graph"
)

// ToolResult wraps a tool's data with a human-readable summary for MCP output.
type ToolResult struct {
	Summary string      `json:"summary"`
	Data    interface{} `json:"data"`
}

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
	data, err := h.store.GetCallGraph(ctx, params.Function, params.Depth)
	if err != nil {
		return nil, err
	}
	files := make(map[string]bool)
	maxDepth := 0
	for _, e := range data {
		files[e.Node.FilePath] = true
		if e.Depth > maxDepth {
			maxDepth = e.Depth
		}
	}
	summary := fmt.Sprintf("Call graph for '%s': %d functions across %d files, max depth %d", params.Function, len(data), len(files), maxDepth)
	return ToolResult{Summary: summary, Data: data}, nil
}

func (h *Handler) handleCallers(ctx context.Context, args json.RawMessage) (interface{}, error) {
	var params struct {
		Function string `json:"function"`
	}
	if err := json.Unmarshal(args, &params); err != nil {
		return nil, fmt.Errorf("invalid args: %w", err)
	}
	data, err := h.store.GetCallers(ctx, params.Function)
	if err != nil {
		return nil, err
	}
	files := make(map[string]bool)
	for _, n := range data {
		files[n.FilePath] = true
	}
	summary := fmt.Sprintf("Found %d callers of '%s' across %d files", len(data), params.Function, len(files))
	return ToolResult{Summary: summary, Data: data}, nil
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
	data, err := h.store.GetChangeImpact(ctx, params.Function, params.ChangeType)
	if err != nil {
		return nil, err
	}
	high, med, low := 0, 0, 0
	for _, e := range data {
		switch e.Severity {
		case "high":
			high++
		case "medium":
			med++
		default:
			low++
		}
	}
	summary := fmt.Sprintf("Impact of changing '%s': %d high, %d medium, %d low severity", params.Function, high, med, low)
	return ToolResult{Summary: summary, Data: data}, nil
}

func (h *Handler) handleDeadCode(ctx context.Context, args json.RawMessage) (interface{}, error) {
	var params struct {
		Scope string `json:"scope"`
	}
	if err := json.Unmarshal(args, &params); err != nil {
		return nil, fmt.Errorf("invalid args: %w", err)
	}
	data, err := h.store.FindDeadCode(ctx, params.Scope)
	if err != nil {
		return nil, err
	}
	files := make(map[string]bool)
	for _, n := range data.Nodes {
		files[n.FilePath] = true
	}
	summary := fmt.Sprintf("Found %d potentially dead functions across %d files", len(data.Nodes), len(files))
	if data.EntryPointsExcluded > 0 {
		summary += fmt.Sprintf(" | %d decorated entry points excluded (route handlers, fixtures, DI)", data.EntryPointsExcluded)
	}
	if data.DynamicCallSites > 0 {
		summary += fmt.Sprintf(" | %d dynamic call sites detected — results may have false positives", data.DynamicCallSites)
	}
	if data.DynamicCallSites == 0 && data.EntryPointsExcluded == 0 {
		summary += " | no dynamic dispatch or decorated entry points detected — high confidence"
	}
	return ToolResult{Summary: summary, Data: data}, nil
}

func (h *Handler) handleCycles(ctx context.Context, args json.RawMessage) (interface{}, error) {
	var params struct {
		Scope string `json:"scope"`
	}
	if err := json.Unmarshal(args, &params); err != nil {
		return nil, fmt.Errorf("invalid args: %w", err)
	}
	data, err := h.store.GetDependencyCycles(ctx, params.Scope)
	if err != nil {
		return nil, err
	}
	totalNodes := 0
	for _, c := range data {
		totalNodes += len(c.Nodes)
	}
	summary := fmt.Sprintf("Found %d dependency cycles involving %d nodes", len(data), totalNodes)
	return ToolResult{Summary: summary, Data: data}, nil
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
	data, err := h.store.GetCriticalFiles(ctx, params.TopN)
	if err != nil {
		return nil, err
	}
	highest := ""
	if len(data) > 0 {
		highest = fmt.Sprintf(" (highest: %s, score %.4f)", data[0].FilePath, data[0].Score)
	}
	summary := fmt.Sprintf("Top %d critical files%s", len(data), highest)
	return ToolResult{Summary: summary, Data: data}, nil
}

func (h *Handler) handleSearch(ctx context.Context, args json.RawMessage) (interface{}, error) {
	var params struct {
		Query string `json:"query"`
		Kind  string `json:"kind"`
	}
	if err := json.Unmarshal(args, &params); err != nil {
		return nil, fmt.Errorf("invalid args: %w", err)
	}
	data, err := h.store.SearchSymbols(ctx, params.Query, params.Kind)
	if err != nil {
		return nil, err
	}
	kindCounts := make(map[string]int)
	for _, r := range data {
		kindCounts[r.Node.Kind]++
	}
	var parts []string
	for k, v := range kindCounts {
		parts = append(parts, fmt.Sprintf("%d %ss", v, k))
	}
	breakdown := ""
	if len(parts) > 0 {
		breakdown = " (" + strings.Join(parts, ", ") + ")"
	}
	summary := fmt.Sprintf("Found %d symbols matching '%s'%s", len(data), params.Query, breakdown)
	return ToolResult{Summary: summary, Data: data}, nil
}

func (h *Handler) handleFunctionSignature(ctx context.Context, args json.RawMessage) (interface{}, error) {
	var params struct {
		Function string `json:"function"`
	}
	if err := json.Unmarshal(args, &params); err != nil {
		return nil, fmt.Errorf("invalid args: %w", err)
	}
	data, err := h.store.GetFunctionSignature(ctx, params.Function)
	if err != nil {
		return nil, err
	}
	n := data.Node
	sig := n.Name
	if n.Params != "" {
		sig += "(" + n.Params + ")"
	}
	if n.ReturnType != "" {
		sig += " → " + n.ReturnType
	}
	lineRange := fmt.Sprintf("%d", n.LineStart)
	if n.LineEnd > n.LineStart {
		lineRange = fmt.Sprintf("%d-%d", n.LineStart, n.LineEnd)
	}
	summary := fmt.Sprintf("%s in %s:%s [%s %s]", sig, n.FilePath, lineRange, n.Language, n.Kind)
	return ToolResult{Summary: summary, Data: data}, nil
}

func (h *Handler) handleModuleDependencies(ctx context.Context, args json.RawMessage) (interface{}, error) {
	var params struct {
		FilePath string `json:"file_path"`
	}
	if err := json.Unmarshal(args, &params); err != nil {
		return nil, fmt.Errorf("invalid args: %w", err)
	}
	data, err := h.store.GetModuleDependencies(ctx, params.FilePath)
	if err != nil {
		return nil, err
	}
	summary := fmt.Sprintf("%s: %d symbols, imports %d modules, imported by %d modules",
		params.FilePath, len(data.Symbols), len(data.Imports), len(data.ImportedBy))
	return ToolResult{Summary: summary, Data: data}, nil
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
	data, err := h.store.GetContextForEdit(ctx, params.Function, params.Depth)
	if err != nil {
		return nil, err
	}
	is := data.ImpactSummary
	summary := fmt.Sprintf("Context for '%s': %d callers, %d callees, impact: %dH/%dM/%dL",
		params.Function, len(data.Callers), len(data.Callees), is.High, is.Medium, is.Low)
	return ToolResult{Summary: summary, Data: data}, nil
}
