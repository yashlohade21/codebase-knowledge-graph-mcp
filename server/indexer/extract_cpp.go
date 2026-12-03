package indexer

import (
	"context"
	"strings"

	sitter "github.com/smacker/go-tree-sitter"
	"github.com/smacker/go-tree-sitter/cpp"
)

func extractCpp(source, filePath string) (*ParseResult, error) {
	parser := sitter.NewParser()
	parser.SetLanguage(cpp.GetLanguage())

	tree, err := parser.ParseCtx(context.Background(), nil, []byte(source))
	if err != nil {
		return nil, err
	}

	result := &ParseResult{}
	moduleName := filePathToModule(filePath, ".hpp", ".cpp", ".cc", ".cxx", ".h")
	sourceBytes := []byte(source)

	result.Nodes = append(result.Nodes, NodeRecord{
		Kind:          "module",
		Name:          moduleName,
		QualifiedName: moduleName,
		FilePath:      filePath,
		Language:      "cpp",
		LineStart:     0,
		LineEnd:       strings.Count(source, "\n") + 1,
	})

	visitCppNode(tree.RootNode(), sourceBytes, filePath, moduleName, moduleName, result)
	return result, nil
}

func visitCppNode(node *sitter.Node, source []byte, filePath, moduleName, scope string, result *ParseResult) {
	switch node.Type() {
	case "function_definition":
		name := extractCFunctionName(node, source)
		if name != "" {
			qualifiedName := scope + "." + name
			parentQN := scope
			params := extractCParams(node, source)
			returnType := extractCReturnType(node, source)
			docstring := extractBlockDocComment(node, source)

			kind := "function"
			if scope != moduleName {
				kind = "method"
			}

			result.Nodes = append(result.Nodes, NodeRecord{
				Kind:                kind,
				Name:                name,
				QualifiedName:       qualifiedName,
				FilePath:            filePath,
				Language:            "cpp",
				LineStart:           int(node.StartPoint().Row) + 1,
				LineEnd:             int(node.EndPoint().Row) + 1,
				Params:              &params,
				ReturnType:          returnType,
				ParentQualifiedName: &parentQN,
				Docstring:           docstring,
			})

			if body := node.ChildByFieldName("body"); body != nil {
				visitCppNode(body, source, filePath, moduleName, qualifiedName, result)
			}
			return
		}

	case "class_specifier", "struct_specifier":
		nameNode := node.ChildByFieldName("name")
		if nameNode != nil {
			name := nodeText(nameNode, source)
			qualifiedName := scope + "." + name
			parentQN := scope
			docstring := extractBlockDocComment(node, source)

			result.Nodes = append(result.Nodes, NodeRecord{
				Kind:                "class",
				Name:                name,
				QualifiedName:       qualifiedName,
				FilePath:            filePath,
				Language:            "cpp",
				LineStart:           int(node.StartPoint().Row) + 1,
				LineEnd:             int(node.EndPoint().Row) + 1,
				ParentQualifiedName: &parentQN,
				Docstring:           docstring,
			})

			// Extract base classes
			extractCppBases(node, source, filePath, qualifiedName, result)

			if body := node.ChildByFieldName("body"); body != nil {
				visitCppNode(body, source, filePath, moduleName, qualifiedName, result)
			}
			return
		}

	case "namespace_definition":
		nameNode := node.ChildByFieldName("name")
		if nameNode != nil {
			name := nodeText(nameNode, source)
			qualifiedName := scope + "." + name
			parentQN := scope

			result.Nodes = append(result.Nodes, NodeRecord{
				Kind:                "module",
				Name:                name,
				QualifiedName:       qualifiedName,
				FilePath:            filePath,
				Language:            "cpp",
				LineStart:           int(node.StartPoint().Row) + 1,
				LineEnd:             int(node.EndPoint().Row) + 1,
				ParentQualifiedName: &parentQN,
			})

			if body := node.ChildByFieldName("body"); body != nil {
				visitCppNode(body, source, filePath, moduleName, qualifiedName, result)
			}
			return
		}

	case "call_expression":
		callee := extractCallNameFromField(node, source, "function")
		if callee != "" {
			result.Edges = append(result.Edges, EdgeRecord{
				Kind:                "calls",
				SourceQualifiedName: scope,
				TargetName:          callee,
				FilePath:            filePath,
				Line:                int(node.StartPoint().Row) + 1,
			})
		}

	case "preproc_include":
		if path := node.ChildByFieldName("path"); path != nil {
			text := nodeText(path, source)
			text = strings.Trim(text, `"<>`)
			parts := strings.Split(text, "/")
			importName := parts[len(parts)-1]
			importName = strings.TrimSuffix(importName, ".h")
			importName = strings.TrimSuffix(importName, ".hpp")
			result.Edges = append(result.Edges, EdgeRecord{
				Kind:                "imports",
				SourceQualifiedName: moduleName,
				TargetName:          importName,
				FilePath:            filePath,
				Line:                int(node.StartPoint().Row) + 1,
			})
		}
	}

	for i := 0; i < int(node.ChildCount()); i++ {
		child := node.Child(i)
		visitCppNode(child, source, filePath, moduleName, scope, result)
	}
}

func extractCppBases(node *sitter.Node, source []byte, filePath, classQN string, result *ParseResult) {
	for i := 0; i < int(node.ChildCount()); i++ {
		child := node.Child(i)
		if child.Type() == "base_class_clause" {
			for j := 0; j < int(child.NamedChildCount()); j++ {
				base := child.NamedChild(j)
				if base.Type() == "base_class_specifier" {
					// The type name is typically the last named child or the type field
					if typNode := base.ChildByFieldName("type"); typNode != nil {
						name := nodeText(typNode, source)
						result.Edges = append(result.Edges, EdgeRecord{
							Kind:                "inherits",
							SourceQualifiedName: classQN,
							TargetName:          name,
							FilePath:            filePath,
							Line:                int(typNode.StartPoint().Row) + 1,
						})
					} else if base.NamedChildCount() > 0 {
						last := base.NamedChild(int(base.NamedChildCount()) - 1)
						name := nodeText(last, source)
						if name != "public" && name != "protected" && name != "private" {
							result.Edges = append(result.Edges, EdgeRecord{
								Kind:                "inherits",
								SourceQualifiedName: classQN,
								TargetName:          name,
								FilePath:            filePath,
								Line:                int(last.StartPoint().Row) + 1,
							})
						}
					}
				}
			}
		}
	}
}
