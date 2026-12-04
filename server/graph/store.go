package graph

import "context"

// Node represents a code entity (function, class, method, module)
type Node struct {
	ID            int64  `json:"id"`
	Kind          string `json:"kind"`
	Name          string `json:"name"`
	QualifiedName string `json:"qualified_name"`
	FilePath      string `json:"file_path"`
	Language      string `json:"language"`
	LineStart     int    `json:"line_start"`
	LineEnd       int    `json:"line_end"`
	Params        string `json:"params,omitempty"`
	ReturnType    string `json:"return_type,omitempty"`
	Docstring     string `json:"docstring,omitempty"`
}

// Edge represents a relationship between nodes
type Edge struct {
	ID       int64  `json:"id"`
	Kind     string `json:"kind"`
	SourceID int64  `json:"source_id"`
	TargetID int64  `json:"target_id"`
}

// CallGraphEntry is a node with its depth in the call tree
type CallGraphEntry struct {
	Node  Node `json:"node"`
	Depth int  `json:"depth"`
}

// ImpactEntry describes a node affected by a change
type ImpactEntry struct {
	Node     Node   `json:"node"`
	Severity string `json:"severity"` // high, medium, low
	Path     string `json:"path"`     // how it's reached
}

// CycleEntry describes a dependency cycle
type CycleEntry struct {
	Nodes []Node `json:"nodes"`
}

// CriticalFile is a file ranked by importance
type CriticalFile struct {
	FilePath string  `json:"file_path"`
	Score    float64 `json:"score"`
	InDegree int     `json:"in_degree"`
}

// SearchResult is a symbol match
type SearchResult struct {
	Node       Node    `json:"node"`
	Similarity float64 `json:"similarity"`
}

// Stats holds aggregate counts for the dashboard
type Stats struct {
	NodesByKind       map[string]int `json:"nodes_by_kind"`
	EdgesByKind       map[string]int `json:"edges_by_kind"`
	LanguageBreakdown map[string]int `json:"language_breakdown"`
	TotalNodes        int            `json:"total_nodes"`
	TotalEdges        int            `json:"total_edges"`
	FileCount         int            `json:"file_count"`
	DirectoryRoots    []string       `json:"directory_roots"`
	LastIndexedAt     string         `json:"last_indexed_at,omitempty"`
}

// FunctionSignatureResult is the result of GetFunctionSignature
type FunctionSignatureResult struct {
	Node      Node   `json:"node"`
	Docstring string `json:"docstring"`
	Parent    *Node  `json:"parent,omitempty"`
	Children  []Node `json:"children,omitempty"`
}

// ModuleDependenciesResult is the result of GetModuleDependencies
type ModuleDependenciesResult struct {
	FilePath   string `json:"file_path"`
	Imports    []Node `json:"imports"`
	ImportedBy []Node `json:"imported_by"`
	Symbols    []Node `json:"symbols"`
}

// ImpactSummary holds counts of impact by severity
type ImpactSummary struct {
	High   int `json:"high"`
	Medium int `json:"medium"`
	Low    int `json:"low"`
}

// ContextForEditResult is the result of GetContextForEdit
type ContextForEditResult struct {
	Target        Node          `json:"target"`
	Signature     string        `json:"signature"`
	Docstring     string        `json:"docstring"`
	Callers       []Node        `json:"callers"`
	Callees       []Node        `json:"callees"`
	Parent        *Node         `json:"parent,omitempty"`
	Siblings      []Node        `json:"siblings,omitempty"`
	ImpactSummary ImpactSummary `json:"impact_summary"`
	FileSymbols   []Node        `json:"file_symbols"`
}

// DeadCodeResult is the enriched result of FindDeadCode
type DeadCodeResult struct {
	Nodes               []Node   `json:"nodes"`
	EntryPointsExcluded int      `json:"entry_points_excluded"`
	DynamicCallSites    int      `json:"dynamic_call_sites"`
	Caveats             []string `json:"caveats,omitempty"`
}

// Store defines the graph query interface
type Store interface {
	GetCallGraph(ctx context.Context, function string, depth int) ([]CallGraphEntry, error)
	GetCallers(ctx context.Context, function string) ([]Node, error)
	GetChangeImpact(ctx context.Context, function string, changeType string) ([]ImpactEntry, error)
	FindDeadCode(ctx context.Context, scope string) (*DeadCodeResult, error)
	GetDependencyCycles(ctx context.Context, scope string) ([]CycleEntry, error)
	GetCriticalFiles(ctx context.Context, topN int) ([]CriticalFile, error)
	SearchSymbols(ctx context.Context, query string, kind string) ([]SearchResult, error)
	GetFullGraph(ctx context.Context) ([]Node, []Edge, error)
	GetStats(ctx context.Context) (*Stats, error)
	GetFunctionSignature(ctx context.Context, function string) (*FunctionSignatureResult, error)
	GetModuleDependencies(ctx context.Context, filePath string) (*ModuleDependenciesResult, error)
	GetContextForEdit(ctx context.Context, function string, depth int) (*ContextForEditResult, error)
}
