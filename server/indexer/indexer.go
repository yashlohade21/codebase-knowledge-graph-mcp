package indexer

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	sitter "github.com/smacker/go-tree-sitter"
	"github.com/smacker/go-tree-sitter/python"
	"github.com/smacker/go-tree-sitter/typescript/typescript"
)

// NodeRecord represents a parsed code entity
type NodeRecord struct {
	Kind               string
	Name               string
	QualifiedName      string
	FilePath           string
	Language           string
	LineStart          int
	LineEnd            int
	Params             *string
	ReturnType         *string
	ParentQualifiedName *string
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

func walkFiles(root string, languages map[string]bool) []fileEntry {
	var files []fileEntry

	extMap := map[string]string{
		".py":  "python",
		".ts":  "typescript",
		".tsx": "typescript",
	}

	ignoreDirs := map[string]bool{
		"node_modules": true, "__pycache__": true, "target": true,
		"dist": true, "build": true, ".git": true, "venv": true,
		".venv": true, ".next": true, ".tox": true, "vendor": true,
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
			`INSERT INTO nodes (kind, name, qualified_name, file_path, language, line_start, line_end, params, return_type)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
			 ON CONFLICT (qualified_name, file_path) DO UPDATE SET
			    kind = excluded.kind,
			    line_start = excluded.line_start,
			    line_end = excluded.line_end,
			    params = excluded.params,
			    return_type = excluded.return_type`,
			node.Kind, node.Name, node.QualifiedName, node.FilePath, node.Language,
			node.LineStart, node.LineEnd, node.Params, node.ReturnType,
		)
		if err != nil {
			return fmt.Errorf("insert node %s: %w", node.QualifiedName, err)
		}
	}

	// Set parent_id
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
		// Look up source node
		var sourceID int64
		err := db.QueryRowContext(ctx,
			"SELECT id FROM nodes WHERE qualified_name = ? AND file_path = ?",
			edge.SourceQualifiedName, edge.FilePath,
		).Scan(&sourceID)
		if err == sql.ErrNoRows {
			// Try by qualified_name only
			err = db.QueryRowContext(ctx,
				"SELECT id FROM nodes WHERE qualified_name = ? LIMIT 1",
				edge.SourceQualifiedName,
			).Scan(&sourceID)
		}
		if err != nil {
			continue // Skip edge if source not found
		}

		// Try to resolve target immediately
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
	// Phase 1: Exact name match
	res1, err := db.ExecContext(ctx,
		`UPDATE edges SET target_id = (
		   SELECT n.id FROM nodes n WHERE n.name = edges.target_name LIMIT 1
		 )
		 WHERE edges.target_id IS NULL
		   AND edges.target_name IS NOT NULL
		   AND EXISTS (SELECT 1 FROM nodes n WHERE n.name = edges.target_name)`,
	)
	if err != nil {
		return 0, fmt.Errorf("resolve phase 1: %w", err)
	}
	resolved1, _ := res1.RowsAffected()

	// Phase 2: Qualified name match
	res2, err := db.ExecContext(ctx,
		`UPDATE edges SET target_id = (
		   SELECT n.id FROM nodes n WHERE n.qualified_name LIKE '%.' || edges.target_name LIMIT 1
		 )
		 WHERE edges.target_id IS NULL
		   AND edges.target_name IS NOT NULL
		   AND EXISTS (SELECT 1 FROM nodes n WHERE n.qualified_name LIKE '%.' || edges.target_name)`,
	)
	if err != nil {
		return resolved1, fmt.Errorf("resolve phase 2: %w", err)
	}
	resolved2, _ := res2.RowsAffected()

	return resolved1 + resolved2, nil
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

// --- Python extractor ---

func extractPython(source, filePath string) (*ParseResult, error) {
	parser := sitter.NewParser()
	parser.SetLanguage(python.GetLanguage())

	tree, err := parser.ParseCtx(context.Background(), nil, []byte(source))
	if err != nil {
		return nil, fmt.Errorf("parse python: %w", err)
	}

	result := &ParseResult{}
	moduleName := filePathToModulePython(filePath)
	sourceBytes := []byte(source)

	// Add module node
	result.Nodes = append(result.Nodes, NodeRecord{
		Kind:          "module",
		Name:          moduleName,
		QualifiedName: moduleName,
		FilePath:      filePath,
		Language:      "python",
		LineStart:     0,
		LineEnd:       strings.Count(source, "\n") + 1,
	})

	visitPythonNode(tree.RootNode(), sourceBytes, filePath, moduleName, "", result)
	return result, nil
}

func visitPythonNode(node *sitter.Node, source []byte, filePath, moduleName, scope string, result *ParseResult) {
	currentScope := scope
	if currentScope == "" {
		currentScope = moduleName
	}

	switch node.Type() {
	case "function_definition":
		nameNode := node.ChildByFieldName("name")
		if nameNode != nil {
			name := nodeText(nameNode, source)
			qualifiedName := currentScope + "." + name

			kind := "function"
			if scope != "" && strings.Count(currentScope, ".") > strings.Count(moduleName, ".") {
				kind = "method"
			}

			params := extractPythonParams(node, source)
			returnType := extractPythonReturnType(node, source)
			parentQN := currentScope

			result.Nodes = append(result.Nodes, NodeRecord{
				Kind:                kind,
				Name:                name,
				QualifiedName:       qualifiedName,
				FilePath:            filePath,
				Language:            "python",
				LineStart:           int(node.StartPoint().Row) + 1,
				LineEnd:             int(node.EndPoint().Row) + 1,
				Params:              &params,
				ReturnType:          returnType,
				ParentQualifiedName: &parentQN,
			})

			if body := node.ChildByFieldName("body"); body != nil {
				visitPythonNode(body, source, filePath, moduleName, qualifiedName, result)
			}
			return
		}

	case "class_definition":
		nameNode := node.ChildByFieldName("name")
		if nameNode != nil {
			name := nodeText(nameNode, source)
			qualifiedName := currentScope + "." + name
			parentQN := currentScope

			result.Nodes = append(result.Nodes, NodeRecord{
				Kind:                "class",
				Name:                name,
				QualifiedName:       qualifiedName,
				FilePath:            filePath,
				Language:            "python",
				LineStart:           int(node.StartPoint().Row) + 1,
				LineEnd:             int(node.EndPoint().Row) + 1,
				ParentQualifiedName: &parentQN,
			})

			// Extract inheritance
			if args := node.ChildByFieldName("superclasses"); args != nil {
				for i := 0; i < int(args.NamedChildCount()); i++ {
					base := args.NamedChild(i)
					baseName := nodeText(base, source)
					result.Edges = append(result.Edges, EdgeRecord{
						Kind:                "inherits",
						SourceQualifiedName: qualifiedName,
						TargetName:          baseName,
						FilePath:            filePath,
						Line:                int(base.StartPoint().Row) + 1,
					})
				}
			}

			if body := node.ChildByFieldName("body"); body != nil {
				visitPythonNode(body, source, filePath, moduleName, qualifiedName, result)
			}
			return
		}

	case "call":
		callee := extractPythonCallName(node, source)
		if callee != "" && !isPythonBuiltin(callee) {
			result.Edges = append(result.Edges, EdgeRecord{
				Kind:                "calls",
				SourceQualifiedName: currentScope,
				TargetName:          callee,
				FilePath:            filePath,
				Line:                int(node.StartPoint().Row) + 1,
			})
		}

	case "import_statement":
		for i := 0; i < int(node.NamedChildCount()); i++ {
			child := node.NamedChild(i)
			if child.Type() == "dotted_name" || child.Type() == "aliased_import" {
				importName := ""
				if child.Type() == "aliased_import" {
					if nameNode := child.ChildByFieldName("name"); nameNode != nil {
						importName = nodeText(nameNode, source)
					}
				} else {
					importName = nodeText(child, source)
				}
				if importName != "" {
					result.Edges = append(result.Edges, EdgeRecord{
						Kind:                "imports",
						SourceQualifiedName: currentScope,
						TargetName:          importName,
						FilePath:            filePath,
						Line:                int(node.StartPoint().Row) + 1,
					})
				}
			}
		}

	case "import_from_statement":
		for i := 0; i < int(node.NamedChildCount()); i++ {
			child := node.NamedChild(i)
			if child.Type() == "dotted_name" && i > 0 {
				name := nodeText(child, source)
				result.Edges = append(result.Edges, EdgeRecord{
					Kind:                "imports",
					SourceQualifiedName: currentScope,
					TargetName:          name,
					FilePath:            filePath,
					Line:                int(node.StartPoint().Row) + 1,
				})
			} else if child.Type() == "aliased_import" {
				if nameNode := child.ChildByFieldName("name"); nameNode != nil {
					name := nodeText(nameNode, source)
					if name != "" {
						result.Edges = append(result.Edges, EdgeRecord{
							Kind:                "imports",
							SourceQualifiedName: currentScope,
							TargetName:          name,
							FilePath:            filePath,
							Line:                int(node.StartPoint().Row) + 1,
						})
					}
				}
			}
		}
	}

	// Recurse into children
	for i := 0; i < int(node.ChildCount()); i++ {
		child := node.Child(i)
		visitPythonNode(child, source, filePath, moduleName, scope, result)
	}
}

func extractPythonCallName(node *sitter.Node, source []byte) string {
	fn := node.ChildByFieldName("function")
	if fn == nil {
		return ""
	}
	switch fn.Type() {
	case "identifier":
		return nodeText(fn, source)
	case "attribute":
		if attr := fn.ChildByFieldName("attribute"); attr != nil {
			return nodeText(attr, source)
		}
	}
	return ""
}

func extractPythonParams(node *sitter.Node, source []byte) string {
	params := node.ChildByFieldName("parameters")
	if params == nil {
		return "[]"
	}
	names := make([]string, 0)
	for i := 0; i < int(params.ChildCount()); i++ {
		child := params.Child(i)
		switch child.Type() {
		case "identifier":
			name := nodeText(child, source)
			if name != "self" && name != "cls" {
				names = append(names, name)
			}
		case "typed_parameter", "default_parameter", "typed_default_parameter":
			if nameNode := child.ChildByFieldName("name"); nameNode != nil {
				name := nodeText(nameNode, source)
				if name != "self" && name != "cls" {
					names = append(names, name)
				}
			}
		}
	}
	b, _ := json.Marshal(names)
	return string(b)
}

func extractPythonReturnType(node *sitter.Node, source []byte) *string {
	rt := node.ChildByFieldName("return_type")
	if rt == nil {
		return nil
	}
	text := nodeText(rt, source)
	return &text
}

func isPythonBuiltin(name string) bool {
	builtins := map[string]bool{
		"print": true, "len": true, "range": true, "str": true, "int": true,
		"float": true, "bool": true, "list": true, "dict": true, "set": true,
		"tuple": true, "type": true, "isinstance": true, "issubclass": true,
		"hasattr": true, "getattr": true, "setattr": true, "super": true,
		"property": true, "staticmethod": true, "classmethod": true,
		"enumerate": true, "zip": true, "map": true, "filter": true,
		"sorted": true, "reversed": true, "any": true, "all": true,
		"min": true, "max": true, "sum": true, "abs": true, "round": true,
		"open": true, "input": true, "repr": true, "id": true, "hash": true,
		"hex": true, "oct": true, "bin": true, "format": true, "vars": true,
		"dir": true, "help": true, "next": true, "iter": true,
	}
	return builtins[name]
}

func filePathToModulePython(filePath string) string {
	mod := strings.TrimSuffix(filePath, ".py")
	mod = strings.ReplaceAll(mod, "/", ".")
	mod = strings.ReplaceAll(mod, "\\", ".")
	return mod
}

// --- TypeScript extractor ---

func extractTypeScript(source, filePath string) (*ParseResult, error) {
	parser := sitter.NewParser()
	parser.SetLanguage(typescript.GetLanguage())

	tree, err := parser.ParseCtx(context.Background(), nil, []byte(source))
	if err != nil {
		return nil, fmt.Errorf("parse typescript: %w", err)
	}

	result := &ParseResult{}
	moduleName := filePathToModuleTS(filePath)
	sourceBytes := []byte(source)

	result.Nodes = append(result.Nodes, NodeRecord{
		Kind:          "module",
		Name:          moduleName,
		QualifiedName: moduleName,
		FilePath:      filePath,
		Language:      "typescript",
		LineStart:     0,
		LineEnd:       strings.Count(source, "\n") + 1,
	})

	visitTSNode(tree.RootNode(), sourceBytes, filePath, moduleName, "", result)
	return result, nil
}

func visitTSNode(node *sitter.Node, source []byte, filePath, moduleName, scope string, result *ParseResult) {
	currentScope := scope
	if currentScope == "" {
		currentScope = moduleName
	}

	switch node.Type() {
	case "function_declaration":
		nameNode := node.ChildByFieldName("name")
		if nameNode != nil {
			name := nodeText(nameNode, source)
			qualifiedName := currentScope + "." + name
			params := extractTSParams(node, source)
			returnType := extractTSReturnType(node, source)
			parentQN := currentScope

			result.Nodes = append(result.Nodes, NodeRecord{
				Kind:                "function",
				Name:                name,
				QualifiedName:       qualifiedName,
				FilePath:            filePath,
				Language:            "typescript",
				LineStart:           int(node.StartPoint().Row) + 1,
				LineEnd:             int(node.EndPoint().Row) + 1,
				Params:              &params,
				ReturnType:          returnType,
				ParentQualifiedName: &parentQN,
			})

			if body := node.ChildByFieldName("body"); body != nil {
				visitTSNode(body, source, filePath, moduleName, qualifiedName, result)
			}
			return
		}

	case "lexical_declaration":
		for i := 0; i < int(node.ChildCount()); i++ {
			child := node.Child(i)
			if child.Type() == "variable_declarator" {
				nameNode := child.ChildByFieldName("name")
				value := child.ChildByFieldName("value")
				if nameNode != nil && value != nil {
					if value.Type() == "arrow_function" || value.Type() == "function_expression" {
						name := nodeText(nameNode, source)
						qualifiedName := currentScope + "." + name
						params := extractTSParams(value, source)
						returnType := extractTSReturnType(value, source)
						parentQN := currentScope

						result.Nodes = append(result.Nodes, NodeRecord{
							Kind:                "function",
							Name:                name,
							QualifiedName:       qualifiedName,
							FilePath:            filePath,
							Language:            "typescript",
							LineStart:           int(node.StartPoint().Row) + 1,
							LineEnd:             int(node.EndPoint().Row) + 1,
							Params:              &params,
							ReturnType:          returnType,
							ParentQualifiedName: &parentQN,
						})

						if body := value.ChildByFieldName("body"); body != nil {
							visitTSNode(body, source, filePath, moduleName, qualifiedName, result)
						}
						return
					}
				}
			}
		}

	case "class_declaration":
		nameNode := node.ChildByFieldName("name")
		if nameNode != nil {
			name := nodeText(nameNode, source)
			qualifiedName := currentScope + "." + name
			parentQN := currentScope

			result.Nodes = append(result.Nodes, NodeRecord{
				Kind:                "class",
				Name:                name,
				QualifiedName:       qualifiedName,
				FilePath:            filePath,
				Language:            "typescript",
				LineStart:           int(node.StartPoint().Row) + 1,
				LineEnd:             int(node.EndPoint().Row) + 1,
				ParentQualifiedName: &parentQN,
			})

			extractTSHeritage(node, source, filePath, qualifiedName, result)

			if body := node.ChildByFieldName("body"); body != nil {
				visitTSNode(body, source, filePath, moduleName, qualifiedName, result)
			}
			return
		}

	case "method_definition":
		nameNode := node.ChildByFieldName("name")
		if nameNode != nil {
			name := nodeText(nameNode, source)
			qualifiedName := currentScope + "." + name
			params := extractTSParams(node, source)
			returnType := extractTSReturnType(node, source)
			parentQN := currentScope

			result.Nodes = append(result.Nodes, NodeRecord{
				Kind:                "method",
				Name:                name,
				QualifiedName:       qualifiedName,
				FilePath:            filePath,
				Language:            "typescript",
				LineStart:           int(node.StartPoint().Row) + 1,
				LineEnd:             int(node.EndPoint().Row) + 1,
				Params:              &params,
				ReturnType:          returnType,
				ParentQualifiedName: &parentQN,
			})

			if body := node.ChildByFieldName("body"); body != nil {
				visitTSNode(body, source, filePath, moduleName, qualifiedName, result)
			}
			return
		}

	case "call_expression":
		callee := extractTSCallName(node, source)
		if callee != "" && !isTSBuiltin(callee) {
			result.Edges = append(result.Edges, EdgeRecord{
				Kind:                "calls",
				SourceQualifiedName: currentScope,
				TargetName:          callee,
				FilePath:            filePath,
				Line:                int(node.StartPoint().Row) + 1,
			})
		}

	case "import_statement":
		extractTSImports(node, source, filePath, currentScope, result)

	case "export_statement":
		for i := 0; i < int(node.ChildCount()); i++ {
			child := node.Child(i)
			switch child.Type() {
			case "function_declaration", "class_declaration", "lexical_declaration":
				visitTSNode(child, source, filePath, moduleName, scope, result)
				return
			}
		}
	}

	// Recurse into children
	for i := 0; i < int(node.ChildCount()); i++ {
		child := node.Child(i)
		visitTSNode(child, source, filePath, moduleName, scope, result)
	}
}

func extractTSCallName(node *sitter.Node, source []byte) string {
	fn := node.ChildByFieldName("function")
	if fn == nil {
		return ""
	}
	switch fn.Type() {
	case "identifier":
		return nodeText(fn, source)
	case "member_expression":
		if prop := fn.ChildByFieldName("property"); prop != nil {
			return nodeText(prop, source)
		}
	}
	return ""
}

func extractTSImports(node *sitter.Node, source []byte, filePath, scope string, result *ParseResult) {
	for i := 0; i < int(node.ChildCount()); i++ {
		child := node.Child(i)
		if child.Type() == "import_clause" {
			for j := 0; j < int(child.ChildCount()); j++ {
				importChild := child.Child(j)
				switch importChild.Type() {
				case "identifier":
					name := nodeText(importChild, source)
					result.Edges = append(result.Edges, EdgeRecord{
						Kind:                "imports",
						SourceQualifiedName: scope,
						TargetName:          name,
						FilePath:            filePath,
						Line:                int(node.StartPoint().Row) + 1,
					})
				case "named_imports":
					for k := 0; k < int(importChild.ChildCount()); k++ {
						spec := importChild.Child(k)
						if spec.Type() == "import_specifier" {
							if nameNode := spec.ChildByFieldName("name"); nameNode != nil {
								name := nodeText(nameNode, source)
								result.Edges = append(result.Edges, EdgeRecord{
									Kind:                "imports",
									SourceQualifiedName: scope,
									TargetName:          name,
									FilePath:            filePath,
									Line:                int(node.StartPoint().Row) + 1,
								})
							}
						}
					}
				}
			}
		}
	}
}

func extractTSHeritage(node *sitter.Node, source []byte, filePath, classQN string, result *ParseResult) {
	for i := 0; i < int(node.ChildCount()); i++ {
		child := node.Child(i)
		if child.Type() == "class_heritage" {
			for j := 0; j < int(child.ChildCount()); j++ {
				heritageChild := child.Child(j)
				if heritageChild.Type() == "extends_clause" || heritageChild.Type() == "implements_clause" {
					for k := 0; k < int(heritageChild.ChildCount()); k++ {
						typeNode := heritageChild.Child(k)
						if typeNode.Type() == "identifier" || typeNode.Type() == "type_identifier" {
							name := nodeText(typeNode, source)
							if name != "extends" && name != "implements" {
								result.Edges = append(result.Edges, EdgeRecord{
									Kind:                "inherits",
									SourceQualifiedName: classQN,
									TargetName:          name,
									FilePath:            filePath,
									Line:                int(typeNode.StartPoint().Row) + 1,
								})
							}
						}
					}
				}
			}
		}
	}
}

func extractTSParams(node *sitter.Node, source []byte) string {
	params := node.ChildByFieldName("parameters")
	if params == nil {
		return "[]"
	}
	names := make([]string, 0)
	for i := 0; i < int(params.ChildCount()); i++ {
		child := params.Child(i)
		switch child.Type() {
		case "required_parameter", "optional_parameter":
			if pat := child.ChildByFieldName("pattern"); pat != nil {
				names = append(names, nodeText(pat, source))
			}
		case "identifier":
			names = append(names, nodeText(child, source))
		}
	}
	b, _ := json.Marshal(names)
	return string(b)
}

func extractTSReturnType(node *sitter.Node, source []byte) *string {
	rt := node.ChildByFieldName("return_type")
	if rt == nil {
		return nil
	}
	text := strings.TrimLeft(nodeText(rt, source), ": ")
	text = strings.TrimSpace(text)
	return &text
}

func isTSBuiltin(name string) bool {
	builtins := map[string]bool{
		"console": true, "log": true, "warn": true, "error": true,
		"setTimeout": true, "setInterval": true, "clearTimeout": true,
		"clearInterval": true, "parseInt": true, "parseFloat": true,
		"JSON": true, "stringify": true, "parse": true, "Array": true,
		"Object": true, "String": true, "Number": true, "Boolean": true,
		"Promise": true, "require": true, "then": true, "catch": true,
		"finally": true, "map": true, "filter": true, "reduce": true,
		"forEach": true, "find": true, "some": true, "every": true,
		"includes": true, "push": true, "pop": true, "shift": true,
	}
	return builtins[name]
}

func filePathToModuleTS(filePath string) string {
	mod := strings.TrimSuffix(filePath, ".tsx")
	mod = strings.TrimSuffix(mod, ".ts")
	mod = strings.ReplaceAll(mod, "/", ".")
	mod = strings.ReplaceAll(mod, "\\", ".")
	return mod
}

// --- Utility ---

func nodeText(node *sitter.Node, source []byte) string {
	return string(source[node.StartByte():node.EndByte()])
}
