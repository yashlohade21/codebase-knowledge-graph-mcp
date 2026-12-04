package graph

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// SQLiteStore implements Store using SQLite
type SQLiteStore struct {
	db *sql.DB
}

// NewSQLiteStore creates a new SQLite-backed store
func NewSQLiteStore(db *sql.DB) *SQLiteStore {
	return &SQLiteStore{db: db}
}

func (s *SQLiteStore) GetCallGraph(ctx context.Context, function string, depth int) ([]CallGraphEntry, error) {
	query := `
		WITH RECURSIVE call_tree AS (
			SELECT n.id, n.kind, n.name, n.qualified_name, n.file_path, n.language,
			       n.line_start, n.line_end, COALESCE(n.params, '') as params,
			       COALESCE(n.return_type, '') as return_type,
			       COALESCE(n.docstring, '') as docstring,
			       0 AS depth
			FROM nodes n
			WHERE n.qualified_name = ? OR n.name = ?
			UNION ALL
			SELECT n2.id, n2.kind, n2.name, n2.qualified_name, n2.file_path, n2.language,
			       n2.line_start, n2.line_end, COALESCE(n2.params, '') as params,
			       COALESCE(n2.return_type, '') as return_type,
			       COALESCE(n2.docstring, '') as docstring,
			       ct.depth + 1
			FROM call_tree ct
			JOIN edges e ON e.source_id = ct.id AND e.kind = 'calls'
			  AND COALESCE(e.confidence, 0.5) >= 0.6
			JOIN nodes n2 ON n2.id = e.target_id
			WHERE ct.depth < ?
		)
		SELECT DISTINCT id, kind, name, qualified_name, file_path, language,
		       line_start, line_end, params, return_type, docstring, depth
		FROM call_tree
		ORDER BY depth, name
	`
	rows, err := s.db.QueryContext(ctx, query, function, function, depth)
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
			&entry.Node.ReturnType, &entry.Node.Docstring, &entry.Depth,
		)
		if err != nil {
			return nil, fmt.Errorf("scan call_graph: %w", err)
		}
		results = append(results, entry)
	}
	return results, rows.Err()
}

func (s *SQLiteStore) GetCallers(ctx context.Context, function string) ([]Node, error) {
	query := `
		SELECT DISTINCT n.id, n.kind, n.name, n.qualified_name, n.file_path, n.language,
		       n.line_start, n.line_end, COALESCE(n.params, '') as params,
		       COALESCE(n.return_type, '') as return_type,
		       COALESCE(n.docstring, '') as docstring
		FROM nodes n
		JOIN edges e ON e.source_id = n.id AND e.kind = 'calls'
		JOIN nodes target ON target.id = e.target_id
		WHERE target.qualified_name = ? OR target.name = ?
		ORDER BY n.file_path, n.line_start
	`
	rows, err := s.db.QueryContext(ctx, query, function, function)
	if err != nil {
		return nil, fmt.Errorf("get_callers: %w", err)
	}
	defer rows.Close()

	var results []Node
	for rows.Next() {
		var n Node
		err := rows.Scan(&n.ID, &n.Kind, &n.Name, &n.QualifiedName, &n.FilePath,
			&n.Language, &n.LineStart, &n.LineEnd, &n.Params, &n.ReturnType, &n.Docstring)
		if err != nil {
			return nil, fmt.Errorf("scan callers: %w", err)
		}
		results = append(results, n)
	}
	return results, rows.Err()
}

func (s *SQLiteStore) GetChangeImpact(ctx context.Context, function string, changeType string) ([]ImpactEntry, error) {
	maxDepth := 3
	if changeType == "removal" {
		maxDepth = 5
	}

	query := `
		WITH RECURSIVE impact AS (
			SELECT n.id, n.kind, n.name, n.qualified_name, n.file_path, n.language,
			       n.line_start, n.line_end, COALESCE(n.params, '') as params,
			       COALESCE(n.return_type, '') as return_type,
			       COALESCE(n.docstring, '') as docstring,
			       0 AS depth,
			       n.qualified_name AS path
			FROM nodes n
			WHERE n.qualified_name = ? OR n.name = ?
			UNION ALL
			SELECT n2.id, n2.kind, n2.name, n2.qualified_name, n2.file_path, n2.language,
			       n2.line_start, n2.line_end, COALESCE(n2.params, '') as params,
			       COALESCE(n2.return_type, '') as return_type,
			       COALESCE(n2.docstring, '') as docstring,
			       i.depth + 1,
			       i.path || ' -> ' || n2.qualified_name
			FROM impact i
			JOIN edges e ON e.target_id = i.id AND e.kind = 'calls'
			JOIN nodes n2 ON n2.id = e.source_id
			WHERE i.depth < ?
		)
		SELECT DISTINCT id, kind, name, qualified_name, file_path, language,
		       line_start, line_end, params, return_type, docstring, depth, path
		FROM impact
		WHERE depth > 0
		ORDER BY depth, name
	`
	rows, err := s.db.QueryContext(ctx, query, function, function, maxDepth)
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
			&entry.Node.ReturnType, &entry.Node.Docstring, &depth, &entry.Path,
		)
		if err != nil {
			return nil, fmt.Errorf("scan impact: %w", err)
		}

		switch {
		case depth == 1:
			entry.Severity = "high"
		case depth == 2:
			entry.Severity = "medium"
		default:
			entry.Severity = "low"
		}

		if isTestFile(entry.Node.FilePath) {
			entry.Severity = "low"
		}

		results = append(results, entry)
	}
	return results, rows.Err()
}

// entryPointDecorators are decorators that mark functions as externally reachable
// (framework route handlers, test fixtures, DI bindings, event handlers, etc.)
var entryPointDecorators = map[string]bool{
	// Python web frameworks
	"get": true, "post": true, "put": true, "delete": true, "patch": true,
	"route": true, "api_view": true, "action": true, "websocket": true,
	// FastAPI / Flask / Django
	"app": true, "router": true, "blueprint": true,
	// Testing
	"fixture": true, "parametrize": true, "mark": true,
	"test": true, "before": true, "after": true,
	// Celery / async tasks
	"task": true, "shared_task": true, "periodic_task": true,
	// Event / signal handlers
	"receiver": true, "on_event": true, "listener": true, "handler": true,
	"subscribe": true, "hook": true,
	// Dependency injection
	"inject": true, "provider": true, "singleton": true, "component": true,
	// CLI
	"command": true, "group": true, "argument": true, "option": true,
	// TypeScript / JS
	"Controller": true, "Get": true, "Post": true, "Put": true, "Delete": true,
	"Patch": true, "Injectable": true, "Component": true, "Module": true,
	"Resolver": true, "Subscription": true, "Query": true, "Mutation": true,
	// Java / Spring
	"RequestMapping": true, "GetMapping": true, "PostMapping": true,
	"Bean": true, "Service": true, "Repository": true, "Autowired": true,
	"EventListener": true, "Scheduled": true, "Override": true,
}

// dynamicDispatchPatterns are function names that indicate dynamic/reflective calls
var dynamicDispatchPatterns = map[string]bool{
	// Python
	"getattr": true, "setattr": true, "delattr": true,
	"__getattr__": true, "__getattribute__": true,
	"importlib": true, "import_module": true,
	// Go
	"reflect": true, "ValueOf": true, "MethodByName": true, "Call": true,
	// Java
	"getMethod": true, "invoke": true, "getDeclaredMethod": true,
	"forName": true, "newInstance": true,
	// JS/TS
	"eval": true, "Reflect": true, "Proxy": true,
}

func (s *SQLiteStore) FindDeadCode(ctx context.Context, scope string) (*DeadCodeResult, error) {
	result := &DeadCodeResult{}

	// Count entry points excluded: functions with no callers BUT decorated by entry-point decorators
	entryPointQuery := `
		SELECT COUNT(DISTINCT n.id)
		FROM nodes n
		JOIN edges e ON e.source_id = n.id AND e.kind = 'decorated_by'
		WHERE n.kind IN ('function', 'method', 'async_function', 'async_method')
		  AND (? = '' OR n.file_path LIKE ? || '%')
		  AND NOT EXISTS (
			SELECT 1 FROM edges e2 WHERE e2.target_id = n.id AND e2.kind = 'calls'
		  )
	`
	_ = s.db.QueryRowContext(ctx, entryPointQuery, scope, scope).Scan(&result.EntryPointsExcluded)

	// Count dynamic call sites: edges where target_name matches dynamic dispatch patterns
	dynamicQuery := `
		SELECT COUNT(*)
		FROM edges e
		JOIN nodes ns ON ns.id = e.source_id
		WHERE e.kind = 'calls'
		  AND (? = '' OR ns.file_path LIKE ? || '%')
		  AND e.target_name IN (
			'getattr', 'setattr', 'delattr', '__getattr__', '__getattribute__',
			'import_module', 'reflect', 'ValueOf', 'MethodByName',
			'getMethod', 'invoke', 'getDeclaredMethod', 'forName', 'newInstance',
			'eval', 'Reflect', 'Proxy'
		  )
	`
	_ = s.db.QueryRowContext(ctx, dynamicQuery, scope, scope).Scan(&result.DynamicCallSites)

	// Main dead code query: exclude decorated entry points
	query := `
		SELECT n.id, n.kind, n.name, n.qualified_name, n.file_path, n.language,
		       n.line_start, n.line_end, COALESCE(n.params, '') as params,
		       COALESCE(n.return_type, '') as return_type,
		       COALESCE(n.docstring, '') as docstring
		FROM nodes n
		WHERE n.kind IN ('function', 'method', 'async_function', 'async_method')
		  AND (? = '' OR n.file_path LIKE ? || '%')
		  AND n.name NOT LIKE '\_%'
		  AND n.name NOT IN ('main', '__init__', 'setup', 'teardown')
		  AND NOT EXISTS (
			SELECT 1 FROM edges e WHERE e.target_id = n.id AND e.kind = 'calls'
		  )
		  AND NOT EXISTS (
			SELECT 1 FROM edges d WHERE d.source_id = n.id AND d.kind = 'decorated_by'
		  )
		ORDER BY n.file_path, n.line_start
	`
	rows, err := s.db.QueryContext(ctx, query, scope, scope)
	if err != nil {
		return nil, fmt.Errorf("find_dead_code: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var n Node
		err := rows.Scan(&n.ID, &n.Kind, &n.Name, &n.QualifiedName, &n.FilePath,
			&n.Language, &n.LineStart, &n.LineEnd, &n.Params, &n.ReturnType, &n.Docstring)
		if err != nil {
			return nil, fmt.Errorf("scan dead_code: %w", err)
		}
		result.Nodes = append(result.Nodes, n)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Build caveats
	if result.EntryPointsExcluded > 0 {
		result.Caveats = append(result.Caveats,
			fmt.Sprintf("%d decorated entry points (route handlers, fixtures, etc.) excluded — not dead code", result.EntryPointsExcluded))
	}
	if result.DynamicCallSites > 0 {
		result.Caveats = append(result.Caveats,
			fmt.Sprintf("%d dynamic call sites (getattr, reflection, eval) detected — some 'dead' functions may be called dynamically", result.DynamicCallSites))
	}

	return result, nil
}

func (s *SQLiteStore) GetDependencyCycles(ctx context.Context, scope string) ([]CycleEntry, error) {
	query := `
		SELECT e.source_id, e.target_id, e.kind
		FROM edges e
		JOIN nodes ns ON ns.id = e.source_id
		WHERE e.target_id IS NOT NULL
		  AND (? = '' OR ns.file_path LIKE ? || '%')
	`
	rows, err := s.db.QueryContext(ctx, query, scope, scope)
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

	sccs := tarjanSCC(adjList, nodeIDs)

	var cycles []CycleEntry
	for _, scc := range sccs {
		if len(scc) <= 1 {
			continue
		}
		nodes, err := s.getNodesByIDs(ctx, scc)
		if err != nil {
			return nil, err
		}
		cycles = append(cycles, CycleEntry{Nodes: nodes})
	}
	return cycles, nil
}

func (s *SQLiteStore) GetCriticalFiles(ctx context.Context, topN int) ([]CriticalFile, error) {
	query := `
		SELECT DISTINCT ns.file_path AS src_file, nt.file_path AS tgt_file
		FROM edges e
		JOIN nodes ns ON ns.id = e.source_id
		JOIN nodes nt ON nt.id = e.target_id
		WHERE e.kind IN ('calls', 'imports')
		  AND ns.file_path != nt.file_path
	`
	rows, err := s.db.QueryContext(ctx, query)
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

	scores := pageRank(fileEdges, allFiles, 20, 0.85)

	type fileScore struct {
		file  string
		score float64
	}
	var sorted []fileScore
	for file, score := range scores {
		sorted = append(sorted, fileScore{file, score})
	}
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

func (s *SQLiteStore) SearchSymbols(ctx context.Context, query string, kind string) ([]SearchResult, error) {
	likePattern := "%" + query + "%"
	sqlQuery := `
		SELECT n.id, n.kind, n.name, n.qualified_name, n.file_path, n.language,
		       n.line_start, n.line_end, COALESCE(n.params, '') as params,
		       COALESCE(n.return_type, '') as return_type,
		       COALESCE(n.docstring, '') as docstring
		FROM nodes n
		WHERE (n.name LIKE ? OR n.qualified_name LIKE ?)
		  AND (? = '' OR n.kind = ?)
		LIMIT 200
	`
	rows, err := s.db.QueryContext(ctx, sqlQuery, likePattern, likePattern, kind, kind)
	if err != nil {
		return nil, fmt.Errorf("search_symbols: %w", err)
	}
	defer rows.Close()

	queryLower := strings.ToLower(query)

	var results []SearchResult
	for rows.Next() {
		var r SearchResult
		err := rows.Scan(&r.Node.ID, &r.Node.Kind, &r.Node.Name, &r.Node.QualifiedName,
			&r.Node.FilePath, &r.Node.Language, &r.Node.LineStart, &r.Node.LineEnd,
			&r.Node.Params, &r.Node.ReturnType, &r.Node.Docstring)
		if err != nil {
			return nil, fmt.Errorf("scan search: %w", err)
		}

		nameLower := strings.ToLower(r.Node.Name)
		qualLower := strings.ToLower(r.Node.QualifiedName)

		// Scoring: exact > prefix > name contains > qualified_name contains
		var score float64
		switch {
		case nameLower == queryLower:
			score = 1.0
		case strings.HasPrefix(nameLower, queryLower):
			score = 0.9
		case strings.Contains(nameLower, queryLower):
			score = 0.6
		case strings.Contains(qualLower, queryLower):
			score = 0.7
		default:
			score = trigramScore(queryLower, nameLower)
		}

		// Boost functions and methods over variables
		switch r.Node.Kind {
		case "function", "method":
			score += 0.05
		case "class", "interface":
			score += 0.03
		}

		// Levenshtein as tiebreaker
		score += levenshteinSimilarity(queryLower, nameLower) * 0.01

		r.Similarity = score
		results = append(results, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Sort by score descending
	for i := 1; i < len(results); i++ {
		for j := i; j > 0 && results[j].Similarity > results[j-1].Similarity; j-- {
			results[j], results[j-1] = results[j-1], results[j]
		}
	}

	if len(results) > 50 {
		results = results[:50]
	}
	return results, nil
}

// trigramScore scores how many 3-char windows of query appear in target
func trigramScore(query, target string) float64 {
	if len(query) < 3 {
		return 0.0
	}
	trigrams := len(query) - 2
	matches := 0
	for i := 0; i <= len(query)-3; i++ {
		if strings.Contains(target, query[i:i+3]) {
			matches++
		}
	}
	return float64(matches) / float64(trigrams) * 0.5
}

func (s *SQLiteStore) GetFullGraph(ctx context.Context) ([]Node, []Edge, error) {
	nodeQuery := `
		SELECT id, kind, name, qualified_name, file_path, language,
		       line_start, line_end, COALESCE(params, '') as params,
		       COALESCE(return_type, '') as return_type,
		       COALESCE(docstring, '') as docstring
		FROM nodes ORDER BY id
	`
	rows, err := s.db.QueryContext(ctx, nodeQuery)
	if err != nil {
		return nil, nil, fmt.Errorf("get_full_graph nodes: %w", err)
	}
	defer rows.Close()

	var nodes []Node
	for rows.Next() {
		var n Node
		if err := rows.Scan(&n.ID, &n.Kind, &n.Name, &n.QualifiedName, &n.FilePath,
			&n.Language, &n.LineStart, &n.LineEnd, &n.Params, &n.ReturnType, &n.Docstring); err != nil {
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
	eRows, err := s.db.QueryContext(ctx, edgeQuery)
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

func (s *SQLiteStore) GetStats(ctx context.Context) (*Stats, error) {
	stats := &Stats{
		NodesByKind:       make(map[string]int),
		EdgesByKind:       make(map[string]int),
		LanguageBreakdown: make(map[string]int),
	}

	rows, err := s.db.QueryContext(ctx, `SELECT kind, COUNT(*) FROM nodes GROUP BY kind`)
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

	rows, err = s.db.QueryContext(ctx, `SELECT kind, COUNT(*) FROM edges WHERE target_id IS NOT NULL GROUP BY kind`)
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

	rows, err = s.db.QueryContext(ctx, `SELECT language, COUNT(*) FROM nodes GROUP BY language`)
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

	// Distinct file count
	var fileCount int
	err = s.db.QueryRowContext(ctx, `SELECT COUNT(DISTINCT file_path) FROM nodes`).Scan(&fileCount)
	if err == nil {
		stats.FileCount = fileCount
	}

	// Top-level directory roots
	dirRows, err := s.db.QueryContext(ctx, `
		SELECT DISTINCT
			CASE WHEN INSTR(file_path, '/') > 0
				THEN SUBSTR(file_path, 1, INSTR(file_path, '/') - 1)
				ELSE file_path
			END AS root
		FROM nodes
		WHERE file_path != ''
		ORDER BY root
	`)
	if err == nil {
		for dirRows.Next() {
			var root string
			if err := dirRows.Scan(&root); err == nil && root != "" {
				stats.DirectoryRoots = append(stats.DirectoryRoots, root)
			}
		}
		dirRows.Close()
	}

	// Last indexed timestamp (if file_index_state table exists)
	var lastIndexed string
	err = s.db.QueryRowContext(ctx, `SELECT MAX(indexed_at) FROM file_index_state`).Scan(&lastIndexed)
	if err == nil && lastIndexed != "" {
		stats.LastIndexedAt = lastIndexed
	}

	return stats, nil
}

func (s *SQLiteStore) getNodesByIDs(ctx context.Context, ids []int64) ([]Node, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	placeholders := make([]string, len(ids))
	args := make([]interface{}, len(ids))
	for i, id := range ids {
		placeholders[i] = "?"
		args[i] = id
	}
	query := fmt.Sprintf(`
		SELECT id, kind, name, qualified_name, file_path, language,
		       line_start, line_end, COALESCE(params, '') as params,
		       COALESCE(return_type, '') as return_type,
		       COALESCE(docstring, '') as docstring
		FROM nodes WHERE id IN (%s)
	`, strings.Join(placeholders, ","))

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("get_nodes_by_ids: %w", err)
	}
	defer rows.Close()

	var nodes []Node
	for rows.Next() {
		var n Node
		err := rows.Scan(&n.ID, &n.Kind, &n.Name, &n.QualifiedName, &n.FilePath,
			&n.Language, &n.LineStart, &n.LineEnd, &n.Params, &n.ReturnType, &n.Docstring)
		if err != nil {
			return nil, fmt.Errorf("scan node: %w", err)
		}
		nodes = append(nodes, n)
	}
	return nodes, rows.Err()
}

// scanNode scans a standard node row (11 columns)
func scanNode(rows *sql.Rows) (Node, error) {
	var n Node
	err := rows.Scan(&n.ID, &n.Kind, &n.Name, &n.QualifiedName, &n.FilePath,
		&n.Language, &n.LineStart, &n.LineEnd, &n.Params, &n.ReturnType, &n.Docstring)
	return n, err
}

// scanNodeRow scans a single node row
func scanNodeRow(row *sql.Row) (Node, error) {
	var n Node
	err := row.Scan(&n.ID, &n.Kind, &n.Name, &n.QualifiedName, &n.FilePath,
		&n.Language, &n.LineStart, &n.LineEnd, &n.Params, &n.ReturnType, &n.Docstring)
	return n, err
}

const nodeColumns = `id, kind, name, qualified_name, file_path, language,
	line_start, line_end, COALESCE(params, '') as params,
	COALESCE(return_type, '') as return_type,
	COALESCE(docstring, '') as docstring`

func (s *SQLiteStore) GetFunctionSignature(ctx context.Context, function string) (*FunctionSignatureResult, error) {
	// Find the target node
	query := fmt.Sprintf(`SELECT %s FROM nodes WHERE qualified_name = ? OR name = ? LIMIT 1`, nodeColumns)
	node, err := scanNodeRow(s.db.QueryRowContext(ctx, query, function, function))
	if err != nil {
		return nil, fmt.Errorf("get_function_signature: function %q not found: %w", function, err)
	}

	result := &FunctionSignatureResult{
		Node:      node,
		Docstring: node.Docstring,
	}

	// Get parent
	parentQuery := fmt.Sprintf(`
		SELECT %s FROM nodes WHERE id = (
			SELECT parent_id FROM nodes WHERE id = ?
		)`, nodeColumns)
	parent, err := scanNodeRow(s.db.QueryRowContext(ctx, parentQuery, node.ID))
	if err == nil {
		result.Parent = &parent
	}

	// Get children
	childQuery := fmt.Sprintf(`SELECT %s FROM nodes WHERE parent_id = ? ORDER BY line_start`, nodeColumns)
	childRows, err := s.db.QueryContext(ctx, childQuery, node.ID)
	if err != nil {
		return result, nil // return what we have
	}
	defer childRows.Close()

	for childRows.Next() {
		child, err := scanNode(childRows)
		if err != nil {
			break
		}
		result.Children = append(result.Children, child)
	}

	return result, nil
}

func (s *SQLiteStore) GetModuleDependencies(ctx context.Context, filePath string) (*ModuleDependenciesResult, error) {
	result := &ModuleDependenciesResult{
		FilePath: filePath,
	}

	// Symbols in this file
	symbolQuery := fmt.Sprintf(`SELECT %s FROM nodes WHERE file_path = ? ORDER BY line_start`, nodeColumns)
	symRows, err := s.db.QueryContext(ctx, symbolQuery, filePath)
	if err != nil {
		return nil, fmt.Errorf("get_module_dependencies symbols: %w", err)
	}
	defer symRows.Close()

	var symbolIDs []int64
	for symRows.Next() {
		n, err := scanNode(symRows)
		if err != nil {
			return nil, fmt.Errorf("scan symbol: %w", err)
		}
		result.Symbols = append(result.Symbols, n)
		symbolIDs = append(symbolIDs, n.ID)
	}
	if err := symRows.Err(); err != nil {
		return nil, err
	}

	if len(symbolIDs) == 0 {
		return result, nil
	}

	// Build ID placeholders
	placeholders := make([]string, len(symbolIDs))
	args := make([]interface{}, len(symbolIDs))
	for i, id := range symbolIDs {
		placeholders[i] = "?"
		args[i] = id
	}
	idList := strings.Join(placeholders, ",")

	// Imports: nodes targeted by 'imports' edges from this file's symbols
	importQuery := fmt.Sprintf(`
		SELECT DISTINCT %s FROM nodes
		WHERE id IN (
			SELECT e.target_id FROM edges e
			WHERE e.kind = 'imports' AND e.source_id IN (%s) AND e.target_id IS NOT NULL
		)`, nodeColumns, idList)
	impRows, err := s.db.QueryContext(ctx, importQuery, args...)
	if err != nil {
		return result, nil
	}
	defer impRows.Close()
	for impRows.Next() {
		n, err := scanNode(impRows)
		if err != nil {
			break
		}
		result.Imports = append(result.Imports, n)
	}

	// Imported_by: nodes whose 'imports' edges target symbols in this file
	importedByQuery := fmt.Sprintf(`
		SELECT DISTINCT %s FROM nodes
		WHERE id IN (
			SELECT e.source_id FROM edges e
			WHERE e.kind = 'imports' AND e.target_id IN (%s)
		)
		AND file_path != ?`, nodeColumns, idList)
	ibArgs := append(args, filePath)
	ibRows, err := s.db.QueryContext(ctx, importedByQuery, ibArgs...)
	if err != nil {
		return result, nil
	}
	defer ibRows.Close()
	for ibRows.Next() {
		n, err := scanNode(ibRows)
		if err != nil {
			break
		}
		result.ImportedBy = append(result.ImportedBy, n)
	}

	return result, nil
}

func (s *SQLiteStore) GetContextForEdit(ctx context.Context, function string, depth int) (*ContextForEditResult, error) {
	if depth <= 0 {
		depth = 2
	}

	// Find the target node
	query := fmt.Sprintf(`SELECT %s FROM nodes WHERE qualified_name = ? OR name = ? LIMIT 1`, nodeColumns)
	target, err := scanNodeRow(s.db.QueryRowContext(ctx, query, function, function))
	if err != nil {
		return nil, fmt.Errorf("get_context_for_edit: function %q not found: %w", function, err)
	}

	// Build signature string
	sig := target.Name
	if target.Params != "" && target.Params != "[]" {
		sig += "(" + target.Params + ")"
	} else {
		sig += "()"
	}
	if target.ReturnType != "" {
		sig += " → " + target.ReturnType
	}

	result := &ContextForEditResult{
		Target:    target,
		Signature: sig,
		Docstring: target.Docstring,
	}

	// Callers (depth 1)
	callers, err := s.GetCallers(ctx, function)
	if err == nil {
		result.Callers = callers
	}

	// Callees (depth 1 call graph, skip the root node)
	callees, err := s.GetCallGraph(ctx, function, 1)
	if err == nil {
		for _, entry := range callees {
			if entry.Depth > 0 {
				result.Callees = append(result.Callees, entry.Node)
			}
		}
	}

	// Parent
	parentQuery := fmt.Sprintf(`
		SELECT %s FROM nodes WHERE id = (
			SELECT parent_id FROM nodes WHERE id = ?
		)`, nodeColumns)
	parent, err := scanNodeRow(s.db.QueryRowContext(ctx, parentQuery, target.ID))
	if err == nil {
		result.Parent = &parent

		// Siblings (other children of same parent)
		sibQuery := fmt.Sprintf(`SELECT %s FROM nodes WHERE parent_id = ? AND id != ? ORDER BY line_start`, nodeColumns)
		sibRows, err := s.db.QueryContext(ctx, sibQuery, parent.ID, target.ID)
		if err == nil {
			defer sibRows.Close()
			for sibRows.Next() {
				n, err := scanNode(sibRows)
				if err != nil {
					break
				}
				result.Siblings = append(result.Siblings, n)
			}
		}
	}

	// Impact summary
	impacts, err := s.GetChangeImpact(ctx, function, "behavior")
	if err == nil {
		for _, imp := range impacts {
			switch imp.Severity {
			case "high":
				result.ImpactSummary.High++
			case "medium":
				result.ImpactSummary.Medium++
			default:
				result.ImpactSummary.Low++
			}
		}
	}

	// File symbols (other functions in same file)
	fileQuery := fmt.Sprintf(`SELECT %s FROM nodes WHERE file_path = ? AND id != ? AND kind != 'module' ORDER BY line_start`, nodeColumns)
	fileRows, err := s.db.QueryContext(ctx, fileQuery, target.FilePath, target.ID)
	if err == nil {
		defer fileRows.Close()
		for fileRows.Next() {
			n, err := scanNode(fileRows)
			if err != nil {
				break
			}
			result.FileSymbols = append(result.FileSymbols, n)
		}
	}

	return result, nil
}

func isTestFile(path string) bool {
	if len(path) < 8 {
		return false
	}
	return path[:5] == "test_" || path[:5] == "tests" ||
		path[len(path)-8:] == "_test.py" || path[len(path)-8:] == "_test.go" ||
		path[len(path)-8:] == ".test.ts" || path[len(path)-8:] == ".spec.ts"
}

// levenshteinSimilarity returns a similarity score between 0 and 1
func levenshteinSimilarity(a, b string) float64 {
	if a == b {
		return 1.0
	}
	la, lb := len(a), len(b)
	if la == 0 || lb == 0 {
		return 0.0
	}

	// Levenshtein distance
	d := make([][]int, la+1)
	for i := range d {
		d[i] = make([]int, lb+1)
		d[i][0] = i
	}
	for j := 1; j <= lb; j++ {
		d[0][j] = j
	}
	for i := 1; i <= la; i++ {
		for j := 1; j <= lb; j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			d[i][j] = min(d[i-1][j]+1, min(d[i][j-1]+1, d[i-1][j-1]+cost))
		}
	}

	maxLen := la
	if lb > maxLen {
		maxLen = lb
	}
	return 1.0 - float64(d[la][lb])/float64(maxLen)
}
