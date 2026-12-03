package graph

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// PostgresStore implements Store using PostgreSQL with recursive CTEs
type PostgresStore struct {
	pool *pgxpool.Pool
}

// NewPostgresStore creates a new PostgreSQL-backed store
func NewPostgresStore(pool *pgxpool.Pool) *PostgresStore {
	return &PostgresStore{pool: pool}
}

func (s *PostgresStore) GetCallGraph(ctx context.Context, function string, depth int) ([]CallGraphEntry, error) {
	query := `
		WITH RECURSIVE call_tree AS (
			SELECT n.id, n.kind, n.name, n.qualified_name, n.file_path, n.language,
			       n.line_start, n.line_end, COALESCE(n.params, '') as params,
			       COALESCE(n.return_type, '') as return_type,
			       0 AS depth
			FROM nodes n
			WHERE n.qualified_name = $1 OR n.name = $1
			UNION ALL
			SELECT n2.id, n2.kind, n2.name, n2.qualified_name, n2.file_path, n2.language,
			       n2.line_start, n2.line_end, COALESCE(n2.params, '') as params,
			       COALESCE(n2.return_type, '') as return_type,
			       ct.depth + 1
			FROM call_tree ct
			JOIN edges e ON e.source_id = ct.id AND e.kind = 'calls'
			JOIN nodes n2 ON n2.id = e.target_id
			WHERE ct.depth < $2
		)
		SELECT DISTINCT id, kind, name, qualified_name, file_path, language,
		       line_start, line_end, params, return_type, depth
		FROM call_tree
		ORDER BY depth, name
	`
	rows, err := s.pool.Query(ctx, query, function, depth)
	if err != nil {
		return nil, fmt.Errorf("get_call_graph: %w", err)
	}
	defer rows.Close()

	var results []CallGraphEntry
	for rows.Next() {
		var entry CallGraphEntry
		err := rows.Scan(
			&entry.Node.ID, &entry.Node.Kind, &entry.Node.Name,
			&entry.Node.QualifiedName, &entry.Node.FilePath, &entry.Node.Language,
			&entry.Node.LineStart, &entry.Node.LineEnd, &entry.Node.Params,
			&entry.Node.ReturnType, &entry.Depth,
		)
		if err != nil {
			return nil, fmt.Errorf("scan call_graph: %w", err)
		}
		results = append(results, entry)
	}
	return results, rows.Err()
}

func (s *PostgresStore) GetCallers(ctx context.Context, function string) ([]Node, error) {
	query := `
		SELECT DISTINCT n.id, n.kind, n.name, n.qualified_name, n.file_path, n.language,
		       n.line_start, n.line_end, COALESCE(n.params, '') as params,
		       COALESCE(n.return_type, '') as return_type
		FROM nodes n
		JOIN edges e ON e.source_id = n.id AND e.kind = 'calls'
		JOIN nodes target ON target.id = e.target_id
		WHERE target.qualified_name = $1 OR target.name = $1
		ORDER BY n.file_path, n.line_start
	`
	rows, err := s.pool.Query(ctx, query, function)
	if err != nil {
		return nil, fmt.Errorf("get_callers: %w", err)
	}
	defer rows.Close()

	var results []Node
	for rows.Next() {
		var n Node
		err := rows.Scan(&n.ID, &n.Kind, &n.Name, &n.QualifiedName, &n.FilePath,
			&n.Language, &n.LineStart, &n.LineEnd, &n.Params, &n.ReturnType)
		if err != nil {
			return nil, fmt.Errorf("scan callers: %w", err)
		}
		results = append(results, n)
	}
	return results, rows.Err()
}

func (s *PostgresStore) GetChangeImpact(ctx context.Context, function string, changeType string) ([]ImpactEntry, error) {
	// BFS from the changed node through callers
	maxDepth := 3
	if changeType == "removal" {
		maxDepth = 5
	}

	query := `
		WITH RECURSIVE impact AS (
			SELECT n.id, n.kind, n.name, n.qualified_name, n.file_path, n.language,
			       n.line_start, n.line_end, COALESCE(n.params, '') as params,
			       COALESCE(n.return_type, '') as return_type,
			       0 AS depth,
			       n.qualified_name AS path
			FROM nodes n
			WHERE n.qualified_name = $1 OR n.name = $1
			UNION ALL
			SELECT n2.id, n2.kind, n2.name, n2.qualified_name, n2.file_path, n2.language,
			       n2.line_start, n2.line_end, COALESCE(n2.params, '') as params,
			       COALESCE(n2.return_type, '') as return_type,
			       i.depth + 1,
			       i.path || ' -> ' || n2.qualified_name
			FROM impact i
			JOIN edges e ON e.target_id = i.id AND e.kind = 'calls'
			JOIN nodes n2 ON n2.id = e.source_id
			WHERE i.depth < $2
		)
		SELECT DISTINCT id, kind, name, qualified_name, file_path, language,
		       line_start, line_end, params, return_type, depth, path
		FROM impact
		WHERE depth > 0
		ORDER BY depth, name
	`
	rows, err := s.pool.Query(ctx, query, function, maxDepth)
	if err != nil {
		return nil, fmt.Errorf("get_change_impact: %w", err)
	}
	defer rows.Close()

	var results []ImpactEntry
	for rows.Next() {
		var entry ImpactEntry
		var depth int
		err := rows.Scan(
			&entry.Node.ID, &entry.Node.Kind, &entry.Node.Name,
			&entry.Node.QualifiedName, &entry.Node.FilePath, &entry.Node.Language,
			&entry.Node.LineStart, &entry.Node.LineEnd, &entry.Node.Params,
			&entry.Node.ReturnType, &depth, &entry.Path,
		)
		if err != nil {
			return nil, fmt.Errorf("scan impact: %w", err)
		}

		// Assign severity based on depth and change type
		switch {
		case depth == 1:
			entry.Severity = "high"
		case depth == 2:
			entry.Severity = "medium"
		default:
			entry.Severity = "low"
		}

		// Test files are always low severity
		if isTestFile(entry.Node.FilePath) {
			entry.Severity = "low"
		}

		results = append(results, entry)
	}
	return results, rows.Err()
}

func (s *PostgresStore) FindDeadCode(ctx context.Context, scope string) ([]Node, error) {
	query := `
		SELECT n.id, n.kind, n.name, n.qualified_name, n.file_path, n.language,
		       n.line_start, n.line_end, COALESCE(n.params, '') as params,
		       COALESCE(n.return_type, '') as return_type
		FROM nodes n
		WHERE n.kind IN ('function', 'method')
		  AND ($1 = '' OR n.file_path LIKE $1 || '%')
		  AND n.name NOT LIKE '\_%'
		  AND n.name NOT IN ('main', '__init__', 'setup', 'teardown')
		  AND NOT EXISTS (
			SELECT 1 FROM edges e WHERE e.target_id = n.id AND e.kind = 'calls'
		  )
		ORDER BY n.file_path, n.line_start
	`
	rows, err := s.pool.Query(ctx, query, scope)
	if err != nil {
		return nil, fmt.Errorf("find_dead_code: %w", err)
	}
	defer rows.Close()

	var results []Node
	for rows.Next() {
		var n Node
		err := rows.Scan(&n.ID, &n.Kind, &n.Name, &n.QualifiedName, &n.FilePath,
			&n.Language, &n.LineStart, &n.LineEnd, &n.Params, &n.ReturnType)
		if err != nil {
			return nil, fmt.Errorf("scan dead_code: %w", err)
		}
		results = append(results, n)
	}
	return results, rows.Err()
}

func (s *PostgresStore) GetDependencyCycles(ctx context.Context, scope string) ([]CycleEntry, error) {
	// Load all edges into memory and run Tarjan's SCC
	query := `
		SELECT e.source_id, e.target_id, e.kind
		FROM edges e
		JOIN nodes ns ON ns.id = e.source_id
		WHERE e.target_id IS NOT NULL
		  AND ($1 = '' OR ns.file_path LIKE $1 || '%')
	`
	rows, err := s.pool.Query(ctx, query, scope)
	if err != nil {
		return nil, fmt.Errorf("get_cycles edges: %w", err)
	}
	defer rows.Close()

	adjList := make(map[int64][]int64)
	nodeIDs := make(map[int64]bool)
	for rows.Next() {
		var src, tgt int64
		var kind string
		if err := rows.Scan(&src, &tgt, &kind); err != nil {
			return nil, fmt.Errorf("scan edge: %w", err)
		}
		adjList[src] = append(adjList[src], tgt)
		nodeIDs[src] = true
		nodeIDs[tgt] = true
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Run Tarjan's
	sccs := tarjanSCC(adjList, nodeIDs)

	// Only keep SCCs with more than 1 node (actual cycles)
	var cycles []CycleEntry
	for _, scc := range sccs {
		if len(scc) <= 1 {
			continue
		}
		// Fetch node details
		nodes, err := s.getNodesByIDs(ctx, scc)
		if err != nil {
			return nil, err
		}
		cycles = append(cycles, CycleEntry{Nodes: nodes})
	}
	return cycles, nil
}

func (s *PostgresStore) GetCriticalFiles(ctx context.Context, topN int) ([]CriticalFile, error) {
	// Load file-level dependency edges and run PageRank
	query := `
		SELECT DISTINCT ns.file_path AS src_file, nt.file_path AS tgt_file
		FROM edges e
		JOIN nodes ns ON ns.id = e.source_id
		JOIN nodes nt ON nt.id = e.target_id
		WHERE e.kind IN ('calls', 'imports')
		  AND ns.file_path != nt.file_path
	`
	rows, err := s.pool.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("get_critical_files: %w", err)
	}
	defer rows.Close()

	fileEdges := make(map[string][]string)
	inDegree := make(map[string]int)
	allFiles := make(map[string]bool)

	for rows.Next() {
		var src, tgt string
		if err := rows.Scan(&src, &tgt); err != nil {
			return nil, fmt.Errorf("scan file edge: %w", err)
		}
		fileEdges[src] = append(fileEdges[src], tgt)
		inDegree[tgt]++
		allFiles[src] = true
		allFiles[tgt] = true
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Run PageRank
	scores := pageRank(fileEdges, allFiles, 20, 0.85)

	// Sort and return top N
	type fileScore struct {
		file  string
		score float64
	}
	var sorted []fileScore
	for file, score := range scores {
		sorted = append(sorted, fileScore{file, score})
	}
	// Simple insertion sort (small dataset)
	for i := 1; i < len(sorted); i++ {
		for j := i; j > 0 && sorted[j].score > sorted[j-1].score; j-- {
			sorted[j], sorted[j-1] = sorted[j-1], sorted[j]
		}
	}

	if topN > len(sorted) {
		topN = len(sorted)
	}

	var results []CriticalFile
	for i := 0; i < topN; i++ {
		results = append(results, CriticalFile{
			FilePath: sorted[i].file,
			Score:    sorted[i].score,
			InDegree: inDegree[sorted[i].file],
		})
	}
	return results, nil
}

func (s *PostgresStore) SearchSymbols(ctx context.Context, query string, kind string) ([]SearchResult, error) {
	sqlQuery := `
		SELECT n.id, n.kind, n.name, n.qualified_name, n.file_path, n.language,
		       n.line_start, n.line_end, COALESCE(n.params, '') as params,
		       COALESCE(n.return_type, '') as return_type,
		       similarity(n.name, $1) AS sim
		FROM nodes n
		WHERE n.name % $1
		  AND ($2 = '' OR n.kind = $2)
		ORDER BY sim DESC
		LIMIT 20
	`
	rows, err := s.pool.Query(ctx, sqlQuery, query, kind)
	if err != nil {
		return nil, fmt.Errorf("search_symbols: %w", err)
	}
	defer rows.Close()

	var results []SearchResult
	for rows.Next() {
		var r SearchResult
		err := rows.Scan(&r.Node.ID, &r.Node.Kind, &r.Node.Name, &r.Node.QualifiedName,
			&r.Node.FilePath, &r.Node.Language, &r.Node.LineStart, &r.Node.LineEnd,
			&r.Node.Params, &r.Node.ReturnType, &r.Similarity)
		if err != nil {
			return nil, fmt.Errorf("scan search: %w", err)
		}
		results = append(results, r)
	}
	return results, rows.Err()
}

func (s *PostgresStore) GetFullGraph(ctx context.Context) ([]Node, []Edge, error) {
	nodeQuery := `
		SELECT id, kind, name, qualified_name, file_path, language,
		       line_start, line_end, COALESCE(params, '') as params,
		       COALESCE(return_type, '') as return_type
		FROM nodes ORDER BY id
	`
	rows, err := s.pool.Query(ctx, nodeQuery)
	if err != nil {
		return nil, nil, fmt.Errorf("get_full_graph nodes: %w", err)
	}
	defer rows.Close()

	var nodes []Node
	for rows.Next() {
		var n Node
		if err := rows.Scan(&n.ID, &n.Kind, &n.Name, &n.QualifiedName, &n.FilePath,
			&n.Language, &n.LineStart, &n.LineEnd, &n.Params, &n.ReturnType); err != nil {
			return nil, nil, fmt.Errorf("scan node: %w", err)
		}
		nodes = append(nodes, n)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}

	edgeQuery := `
		SELECT id, kind, source_id, target_id
		FROM edges WHERE target_id IS NOT NULL ORDER BY id
	`
	eRows, err := s.pool.Query(ctx, edgeQuery)
	if err != nil {
		return nil, nil, fmt.Errorf("get_full_graph edges: %w", err)
	}
	defer eRows.Close()

	var edges []Edge
	for eRows.Next() {
		var e Edge
		if err := eRows.Scan(&e.ID, &e.Kind, &e.SourceID, &e.TargetID); err != nil {
			return nil, nil, fmt.Errorf("scan edge: %w", err)
		}
		edges = append(edges, e)
	}
	return nodes, edges, eRows.Err()
}

func (s *PostgresStore) GetStats(ctx context.Context) (*Stats, error) {
	stats := &Stats{
		NodesByKind:       make(map[string]int),
		EdgesByKind:       make(map[string]int),
		LanguageBreakdown: make(map[string]int),
	}

	// Nodes by kind
	rows, err := s.pool.Query(ctx, `SELECT kind, COUNT(*)::int FROM nodes GROUP BY kind`)
	if err != nil {
		return nil, fmt.Errorf("stats nodes_by_kind: %w", err)
	}
	for rows.Next() {
		var kind string
		var count int
		if err := rows.Scan(&kind, &count); err != nil {
			rows.Close()
			return nil, err
		}
		stats.NodesByKind[kind] = count
		stats.TotalNodes += count
	}
	rows.Close()

	// Edges by kind
	rows, err = s.pool.Query(ctx, `SELECT kind, COUNT(*)::int FROM edges WHERE target_id IS NOT NULL GROUP BY kind`)
	if err != nil {
		return nil, fmt.Errorf("stats edges_by_kind: %w", err)
	}
	for rows.Next() {
		var kind string
		var count int
		if err := rows.Scan(&kind, &count); err != nil {
			rows.Close()
			return nil, err
		}
		stats.EdgesByKind[kind] = count
		stats.TotalEdges += count
	}
	rows.Close()

	// Language breakdown
	rows, err = s.pool.Query(ctx, `SELECT language, COUNT(*)::int FROM nodes GROUP BY language`)
	if err != nil {
		return nil, fmt.Errorf("stats language: %w", err)
	}
	for rows.Next() {
		var lang string
		var count int
		if err := rows.Scan(&lang, &count); err != nil {
			rows.Close()
			return nil, err
		}
		stats.LanguageBreakdown[lang] = count
	}
	rows.Close()

	return stats, nil
}

func (s *PostgresStore) getNodesByIDs(ctx context.Context, ids []int64) ([]Node, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	query := `
		SELECT id, kind, name, qualified_name, file_path, language,
		       line_start, line_end, COALESCE(params, '') as params,
		       COALESCE(return_type, '') as return_type
		FROM nodes WHERE id = ANY($1)
	`
	rows, err := s.pool.Query(ctx, query, ids)
	if err != nil {
		return nil, fmt.Errorf("get_nodes_by_ids: %w", err)
	}
	defer rows.Close()

	var nodes []Node
	for rows.Next() {
		var n Node
		err := rows.Scan(&n.ID, &n.Kind, &n.Name, &n.QualifiedName, &n.FilePath,
			&n.Language, &n.LineStart, &n.LineEnd, &n.Params, &n.ReturnType)
		if err != nil {
			return nil, fmt.Errorf("scan node: %w", err)
		}
		nodes = append(nodes, n)
	}
	return nodes, rows.Err()
}

func isTestFile(path string) bool {
	if len(path) < 8 {
		return false
	}
	return path[:5] == "test_" || path[:5] == "tests" ||
		path[len(path)-8:] == "_test.py" || path[len(path)-8:] == "_test.go" ||
		path[len(path)-8:] == ".test.ts" || path[len(path)-8:] == ".spec.ts"
}
