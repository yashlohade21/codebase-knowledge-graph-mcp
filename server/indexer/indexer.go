package indexer

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// NodeRecord represents a parsed code entity
type NodeRecord struct {
	Kind                string
	Name                string
	QualifiedName       string
	FilePath            string
	Language            string
	LineStart           int
	LineEnd             int
	Params              *string
	ReturnType          *string
	ParentQualifiedName *string
	Docstring           *string
}

// EdgeRecord represents a parsed relationship
type EdgeRecord struct {
	Kind                string
	SourceQualifiedName string
	TargetName          string
	FilePath            string
	Line                int
}

// ParseResult holds extracted nodes and edges from a file
type ParseResult struct {
	Nodes []NodeRecord
	Edges []EdgeRecord
}

// IndexDirectory indexes a directory of source files into the graph database
func IndexDirectory(ctx context.Context, db *sql.DB, rootPath string, languages []string, progressFn func(string)) error {
	langSet := make(map[string]bool)
	for _, l := range languages {
		langSet[strings.TrimSpace(l)] = true
	}
	if len(langSet) == 0 {
		langSet["python"] = true
		langSet["typescript"] = true
	}

	files := walkFiles(rootPath, langSet)
	progressFn(fmt.Sprintf("Found %d files to process", len(files)))

	var indexedCount, skippedCount int

	for _, file := range files {
		if ctx.Err() != nil {
			return ctx.Err()
		}

		relPath, err := filepath.Rel(rootPath, file.path)
		if err != nil {
			relPath = file.path
		}
		relPath = filepath.ToSlash(relPath)

		source, err := os.ReadFile(file.path)
		if err != nil {
			progressFn(fmt.Sprintf("  Skip (read error): %s", relPath))
			continue
		}

		hash := hexSHA256(source)

		unchanged, err := isFileUnchanged(ctx, db, relPath, hash)
		if err != nil {
			progressFn(fmt.Sprintf("  Skip (db error): %s: %v", relPath, err))
			continue
		}
		if unchanged {
			skippedCount++
			continue
		}

		progressFn(fmt.Sprintf("  Indexing: %s", relPath))

		if err := deleteFileData(ctx, db, relPath); err != nil {
			progressFn(fmt.Sprintf("  Error deleting old data for %s: %v", relPath, err))
			continue
		}

		result, err := parseFile(string(source), file.language, relPath)
		if err != nil {
			progressFn(fmt.Sprintf("  Parse error: %s: %v", relPath, err))
			continue
		}

		if err := insertNodes(ctx, db, result.Nodes); err != nil {
			progressFn(fmt.Sprintf("  Insert nodes error: %s: %v", relPath, err))
			continue
		}

		if err := insertEdges(ctx, db, result.Edges); err != nil {
			progressFn(fmt.Sprintf("  Insert edges error: %s: %v", relPath, err))
			continue
		}

		if err := updateFileState(ctx, db, relPath, hash); err != nil {
			progressFn(fmt.Sprintf("  Update state error: %s: %v", relPath, err))
			continue
		}

		indexedCount++
	}

	progressFn(fmt.Sprintf("Indexed %d files, skipped %d unchanged", indexedCount, skippedCount))

	progressFn("Resolving edges...")
	resolved, err := resolveEdges(ctx, db)
	if err != nil {
		return fmt.Errorf("resolve edges: %w", err)
	}
	progressFn(fmt.Sprintf("Resolved %d edges", resolved))
	progressFn("Done.")

	return nil
}

type fileEntry struct {
	path     string
	language string
}

var extMap = map[string]string{
	".py":    "python",
	".ts":    "typescript",
	".tsx":   "typescript",
	".js":    "javascript",
	".jsx":   "javascript",
	".go":    "go",
	".java":  "java",
	".c":     "c",
	".h":     "c",
	".cpp":   "cpp",
	".hpp":   "cpp",
	".cc":    "cpp",
	".cxx":   "cpp",
	".rs":    "rust",
	".rb":    "ruby",
	".cs":    "csharp",
	".php":   "php",
	".swift": "swift",
	".kt":    "kotlin",
	".kts":   "kotlin",
	".scala": "scala",
	".lua":   "lua",
}

func walkFiles(root string, languages map[string]bool) []fileEntry {
	var files []fileEntry

	ignoreDirs := map[string]bool{
		"node_modules": true, "__pycache__": true, "target": true,
		"dist": true, "build": true, ".git": true, "venv": true,
		".venv": true, ".next": true, ".tox": true, "vendor": true,
		"out": true, ".codegraph": true,
	}

	filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if info.IsDir() {
			name := info.Name()
			if strings.HasPrefix(name, ".") && name != "." {
				return filepath.SkipDir
			}
			if ignoreDirs[name] {
				return filepath.SkipDir
			}
			return nil
		}

		ext := filepath.Ext(path)
		lang, ok := extMap[ext]
		if !ok {
			return nil
		}
		if !languages[lang] {
			return nil
		}

		files = append(files, fileEntry{path: path, language: lang})
		return nil
	})

	return files
}

func hexSHA256(data []byte) string {
	h := sha256.Sum256(data)
	return fmt.Sprintf("%x", h)
}

func parseFile(source, language, filePath string) (*ParseResult, error) {
	switch language {
	case "python":
		return extractPython(source, filePath)
	case "typescript":
		return extractTypeScript(source, filePath)
	case "javascript":
		return extractJavaScript(source, filePath)
	case "go":
		return extractGo(source, filePath)
	case "java":
		return extractJava(source, filePath)
	case "c":
		return extractC(source, filePath)
	case "cpp":
		return extractCpp(source, filePath)
	case "rust":
		return extractRust(source, filePath)
	case "ruby":
		return extractRuby(source, filePath)
	case "csharp":
		return extractCSharp(source, filePath)
	case "php":
		return extractPHP(source, filePath)
	case "swift":
		return extractSwift(source, filePath)
	case "kotlin":
		return extractKotlin(source, filePath)
	case "scala":
		return extractScala(source, filePath)
	case "lua":
		return extractLua(source, filePath)
	default:
		return nil, fmt.Errorf("unsupported language: %s", language)
	}
}

// --- Database operations ---

func isFileUnchanged(ctx context.Context, db *sql.DB, filePath, hash string) (bool, error) {
	var storedHash string
	err := db.QueryRowContext(ctx, "SELECT file_hash FROM file_index_state WHERE file_path = ?", filePath).Scan(&storedHash)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return storedHash == hash, nil
}

func deleteFileData(ctx context.Context, db *sql.DB, filePath string) error {
	if _, err := db.ExecContext(ctx, "DELETE FROM edges WHERE file_path = ?", filePath); err != nil {
		return err
	}
	if _, err := db.ExecContext(ctx, "DELETE FROM nodes WHERE file_path = ?", filePath); err != nil {
		return err
	}
	_, err := db.ExecContext(ctx, "DELETE FROM file_index_state WHERE file_path = ?", filePath)
	return err
}

func insertNodes(ctx context.Context, db *sql.DB, nodes []NodeRecord) error {
	for _, node := range nodes {
		_, err := db.ExecContext(ctx,
			`INSERT INTO nodes (kind, name, qualified_name, file_path, language, line_start, line_end, params, return_type, docstring)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			 ON CONFLICT (qualified_name, file_path) DO UPDATE SET
			    kind = excluded.kind,
			    line_start = excluded.line_start,
			    line_end = excluded.line_end,
			    params = excluded.params,
			    return_type = excluded.return_type,
			    docstring = excluded.docstring`,
			node.Kind, node.Name, node.QualifiedName, node.FilePath, node.Language,
			node.LineStart, node.LineEnd, node.Params, node.ReturnType, node.Docstring,
		)
		if err != nil {
			return fmt.Errorf("insert node %s: %w", node.QualifiedName, err)
		}
	}

	for _, node := range nodes {
		if node.ParentQualifiedName != nil {
			_, err := db.ExecContext(ctx,
				`UPDATE nodes SET parent_id = (
				   SELECT id FROM nodes p WHERE p.qualified_name = ? AND p.file_path = ?
				 )
				 WHERE qualified_name = ? AND file_path = ?`,
				*node.ParentQualifiedName, node.FilePath,
				node.QualifiedName, node.FilePath,
			)
			if err != nil {
				return fmt.Errorf("set parent for %s: %w", node.QualifiedName, err)
			}
		}
	}
	return nil
}

func insertEdges(ctx context.Context, db *sql.DB, edges []EdgeRecord) error {
	for _, edge := range edges {
		var sourceID int64
		err := db.QueryRowContext(ctx,
			"SELECT id FROM nodes WHERE qualified_name = ? AND file_path = ?",
			edge.SourceQualifiedName, edge.FilePath,
		).Scan(&sourceID)
		if err == sql.ErrNoRows {
			err = db.QueryRowContext(ctx,
				"SELECT id FROM nodes WHERE qualified_name = ? LIMIT 1",
				edge.SourceQualifiedName,
			).Scan(&sourceID)
		}
		if err != nil {
			continue
		}

		var targetID sql.NullInt64
		err = db.QueryRowContext(ctx,
			"SELECT id FROM nodes WHERE name = ? LIMIT 1",
			edge.TargetName,
		).Scan(&targetID)
		if err != nil && err != sql.ErrNoRows {
			continue
		}

		if targetID.Valid {
			_, err = db.ExecContext(ctx,
				"INSERT INTO edges (kind, source_id, target_id, target_name, file_path, line) VALUES (?, ?, ?, ?, ?, ?)",
				edge.Kind, sourceID, targetID.Int64, edge.TargetName, edge.FilePath, edge.Line,
			)
		} else {
			_, err = db.ExecContext(ctx,
				"INSERT INTO edges (kind, source_id, target_id, target_name, file_path, line) VALUES (?, ?, NULL, ?, ?, ?)",
				edge.Kind, sourceID, edge.TargetName, edge.FilePath, edge.Line,
			)
		}
		if err != nil {
			return fmt.Errorf("insert edge: %w", err)
		}
	}
	return nil
}

func resolveEdges(ctx context.Context, db *sql.DB) (int64, error) {
	var total int64

	// Pass 1: same file, exact name match — confidence 1.0
	res1, err := db.ExecContext(ctx,
		`UPDATE edges SET target_id = (
		   SELECT n.id FROM nodes n
		   WHERE n.name = edges.target_name AND n.file_path = edges.file_path
		   LIMIT 1
		 ), confidence = 1.0
		 WHERE edges.target_id IS NULL
		   AND edges.target_name IS NOT NULL
		   AND EXISTS (SELECT 1 FROM nodes n WHERE n.name = edges.target_name AND n.file_path = edges.file_path)`,
	)
	if err != nil {
		return 0, fmt.Errorf("resolve pass 1: %w", err)
	}
	n, _ := res1.RowsAffected()
	total += n

	// Pass 2: same language, exact name match — confidence 0.9
	res2, err := db.ExecContext(ctx,
		`UPDATE edges SET target_id = (
		   SELECT n.id FROM nodes n
		   JOIN nodes src ON src.file_path = edges.file_path
		   WHERE n.name = edges.target_name AND n.language = src.language
		   LIMIT 1
		 ), confidence = 0.9
		 WHERE edges.target_id IS NULL
		   AND edges.target_name IS NOT NULL
		   AND EXISTS (
		     SELECT 1 FROM nodes n
		     JOIN nodes src ON src.file_path = edges.file_path
		     WHERE n.name = edges.target_name AND n.language = src.language
		   )`,
	)
	if err != nil {
		return total, fmt.Errorf("resolve pass 2: %w", err)
	}
	n, _ = res2.RowsAffected()
	total += n

	// Pass 3: qualified name suffix match, prefer longer (more specific) — confidence 0.75
	res3, err := db.ExecContext(ctx,
		`UPDATE edges SET target_id = (
		   SELECT n.id FROM nodes n
		   WHERE n.qualified_name LIKE '%.' || edges.target_name
		   ORDER BY length(n.qualified_name) DESC
		   LIMIT 1
		 ), confidence = 0.75
		 WHERE edges.target_id IS NULL
		   AND edges.target_name IS NOT NULL
		   AND EXISTS (SELECT 1 FROM nodes n WHERE n.qualified_name LIKE '%.' || edges.target_name)`,
	)
	if err != nil {
		return total, fmt.Errorf("resolve pass 3: %w", err)
	}
	n, _ = res3.RowsAffected()
	total += n

	// Pass 4: any name match, last resort — confidence 0.5
	res4, err := db.ExecContext(ctx,
		`UPDATE edges SET target_id = (
		   SELECT n.id FROM nodes n WHERE n.name = edges.target_name LIMIT 1
		 ), confidence = 0.5
		 WHERE edges.target_id IS NULL
		   AND edges.target_name IS NOT NULL
		   AND EXISTS (SELECT 1 FROM nodes n WHERE n.name = edges.target_name)`,
	)
	if err != nil {
		return total, fmt.Errorf("resolve pass 4: %w", err)
	}
	n, _ = res4.RowsAffected()
	total += n

	return total, nil
}

// IndexFile re-indexes a single file: deletes old data, parses, inserts, and resolves edges.
// rootPath is the project root used to compute the relative path.
func IndexFile(ctx context.Context, db *sql.DB, rootPath, absPath string) error {
	relPath, err := filepath.Rel(rootPath, absPath)
	if err != nil {
		relPath = absPath
	}
	relPath = filepath.ToSlash(relPath)

	ext := filepath.Ext(absPath)
	lang, ok := extMap[ext]
	if !ok {
		return fmt.Errorf("unsupported file extension: %s", ext)
	}

	source, err := os.ReadFile(absPath)
	if err != nil {
		return fmt.Errorf("read file: %w", err)
	}

	hash := hexSHA256(source)

	unchanged, err := isFileUnchanged(ctx, db, relPath, hash)
	if err != nil {
		return fmt.Errorf("check file state: %w", err)
	}
	if unchanged {
		return nil
	}

	if err := deleteFileData(ctx, db, relPath); err != nil {
		return fmt.Errorf("delete old data: %w", err)
	}

	result, err := parseFile(string(source), lang, relPath)
	if err != nil {
		return fmt.Errorf("parse: %w", err)
	}

	if err := insertNodes(ctx, db, result.Nodes); err != nil {
		return fmt.Errorf("insert nodes: %w", err)
	}

	if err := insertEdges(ctx, db, result.Edges); err != nil {
		return fmt.Errorf("insert edges: %w", err)
	}

	if err := updateFileState(ctx, db, relPath, hash); err != nil {
		return fmt.Errorf("update state: %w", err)
	}

	// Re-resolve edges for the whole graph
	_, err = resolveEdges(ctx, db)
	return err
}

func updateFileState(ctx context.Context, db *sql.DB, filePath, hash string) error {
	_, err := db.ExecContext(ctx,
		`INSERT INTO file_index_state (file_path, file_hash)
		 VALUES (?, ?)
		 ON CONFLICT (file_path) DO UPDATE SET file_hash = excluded.file_hash, indexed_at = datetime('now')`,
		filePath, hash,
	)
	return err
}
