package indexer

import (
	"context"
	"strings"

	sitter "github.com/smacker/go-tree-sitter"
	"github.com/smacker/go-tree-sitter/golang"
)

func extractGo(source, filePath string) (*ParseResult, error) {
	parser := sitter.NewParser()
	parser.SetLanguage(golang.GetLanguage())

	tree, err := parser.ParseCtx(context.Background(), nil, []byte(source))
	if err != nil {
		return nil, err
	}

	result := &ParseResult{}
	moduleName := filePathToModule(filePath, ".go")
	sourceBytes := []byte(source)

	result.Nodes = append(result.Nodes, NodeRecord{
		Kind:          "module",
		Name:          moduleName,
		QualifiedName: moduleName,
		FilePath:      filePath,
		Language:      "go",
		LineStart:     0,
		LineEnd:       strings.Count(source, "\n") + 1,
	})

	visitGoNode(tree.RootNode(), sourceBytes, filePath, moduleName, moduleName, result)
	return result, nil
}

func visitGoNode(node *sitter.Node, source []byte, filePath, moduleName, scope string, result *ParseResult) {
	switch node.Type() {
	case "function_declaration":
		nameNode := node.ChildByFieldName("name")
		if nameNode != nil {
			name := nodeText(nameNode, source)
			qualifiedName := moduleName + "." + name
			params := extractGoParams(node, source)
			returnType := extractGoReturnType(node, source)
			parentQN := moduleName
			docstring := extractLineDocComments(node, source, "//")

			result.Nodes = append(result.Nodes, NodeRecord{
				Kind:                "function",
				Name:                name,
				QualifiedName:       qualifiedName,
				FilePath:            filePath,
				Language:            "go",
				LineStart:           int(node.StartPoint().Row) + 1,
				LineEnd:             int(node.EndPoint().Row) + 1,
				Params:              &params,
				ReturnType:          returnType,
				ParentQualifiedName: &parentQN,
				Docstring:           docstring,
			})

			if body := node.ChildByFieldName("body"); body != nil {
				visitGoNode(body, source, filePath, moduleName, qualifiedName, result)
			}
			return
		}

	case "method_declaration":
		nameNode := node.ChildByFieldName("name")
		if nameNode != nil {
			name := nodeText(nameNode, source)
			receiver := extractGoReceiver(node, source)
			var qualifiedName string
			var parentQN string
			if receiver != "" {
				parentQN = moduleName + "." + receiver
				qualifiedName = parentQN + "." + name
			} else {
				parentQN = moduleName
				qualifiedName = moduleName + "." + name
			}
			params := extractGoParams(node, source)
			returnType := extractGoReturnType(node, source)
			docstring := extractLineDocComments(node, source, "//")

			result.Nodes = append(result.Nodes, NodeRecord{
				Kind:                "method",
				Name:                name,
				QualifiedName:       qualifiedName,
				FilePath:            filePath,
				Language:            "go",
				LineStart:           int(node.StartPoint().Row) + 1,
				LineEnd:             int(node.EndPoint().Row) + 1,
				Params:              &params,
				ReturnType:          returnType,
				ParentQualifiedName: &parentQN,
				Docstring:           docstring,
			})

			if body := node.ChildByFieldName("body"); body != nil {
				visitGoNode(body, source, filePath, moduleName, qualifiedName, result)
			}
			return
		}

	case "type_declaration":
		for i := 0; i < int(node.NamedChildCount()); i++ {
			spec := node.NamedChild(i)
			if spec.Type() == "type_spec" {
				nameNode := spec.ChildByFieldName("name")
				typeNode := spec.ChildByFieldName("type")
				if nameNode != nil {
					name := nodeText(nameNode, source)
					qualifiedName := moduleName + "." + name
					parentQN := moduleName
					docstring := extractLineDocComments(node, source, "//")

					kind := "class" // struct → class for graph purposes
					if typeNode != nil && typeNode.Type() == "interface_type" {
						kind = "interface"
					}

					result.Nodes = append(result.Nodes, NodeRecord{
						Kind:                kind,
						Name:                name,
						QualifiedName:       qualifiedName,
						FilePath:            filePath,
						Language:            "go",
						LineStart:           int(node.StartPoint().Row) + 1,
						LineEnd:             int(node.EndPoint().Row) + 1,
						ParentQualifiedName: &parentQN,
						Docstring:           docstring,
					})
				}
			}
		}

	case "call_expression":
		callee := extractCallNameFromField(node, source, "function")
		if callee != "" && !isGoBuiltin(callee) {
			result.Edges = append(result.Edges, EdgeRecord{
				Kind:                "calls",
				SourceQualifiedName: scope,
				TargetName:          callee,
				FilePath:            filePath,
				Line:                int(node.StartPoint().Row) + 1,
			})
		}

	case "import_declaration":
		for i := 0; i < int(node.NamedChildCount()); i++ {
			child := node.NamedChild(i)
			if child.Type() == "import_spec_list" {
				for j := 0; j < int(child.NamedChildCount()); j++ {
					spec := child.NamedChild(j)
					if spec.Type() == "import_spec" {
						if path := spec.ChildByFieldName("path"); path != nil {
							importPath := strings.Trim(nodeText(path, source), `"`)
							parts := strings.Split(importPath, "/")
							importName := parts[len(parts)-1]
							result.Edges = append(result.Edges, EdgeRecord{
								Kind:                "imports",
								SourceQualifiedName: moduleName,
								TargetName:          importName,
								FilePath:            filePath,
								Line:                int(spec.StartPoint().Row) + 1,
							})
						}
					}
				}
			} else if child.Type() == "import_spec" {
				if path := child.ChildByFieldName("path"); path != nil {
					importPath := strings.Trim(nodeText(path, source), `"`)
					parts := strings.Split(importPath, "/")
					importName := parts[len(parts)-1]
					result.Edges = append(result.Edges, EdgeRecord{
						Kind:                "imports",
						SourceQualifiedName: moduleName,
						TargetName:          importName,
						FilePath:            filePath,
						Line:                int(child.StartPoint().Row) + 1,
					})
				}
			}
		}
	}

	for i := 0; i < int(node.ChildCount()); i++ {
		child := node.Child(i)
		visitGoNode(child, source, filePath, moduleName, scope, result)
	}
}

func extractGoReceiver(node *sitter.Node, source []byte) string {
	params := node.ChildByFieldName("parameters")
	if params == nil {
		return ""
	}
	// The receiver is the first parameter_list before the name
	// In tree-sitter-go, method_declaration has a "receiver" field
	recv := node.ChildByFieldName("receiver")
	if recv == nil {
		return ""
	}
	// receiver is a parameter_list; extract the type name
	for i := 0; i < int(recv.NamedChildCount()); i++ {
		param := recv.NamedChild(i)
		if param.Type() == "parameter_declaration" {
			if typeNode := param.ChildByFieldName("type"); typeNode != nil {
				typeName := nodeText(typeNode, source)
				typeName = strings.TrimPrefix(typeName, "*")
				return typeName
			}
		}
	}
	return ""
}

func extractGoParams(node *sitter.Node, source []byte) string {
	params := node.ChildByFieldName("parameters")
	if params == nil {
		return "[]"
	}
	var names []string
	for i := 0; i < int(params.NamedChildCount()); i++ {
		param := params.NamedChild(i)
		if param.Type() == "parameter_declaration" {
			if nameNode := param.ChildByFieldName("name"); nameNode != nil {
				names = append(names, nodeText(nameNode, source))
			}
		}
	}
	return paramsJSON(names)
}

func extractGoReturnType(node *sitter.Node, source []byte) *string {
	rt := node.ChildByFieldName("result")
	if rt == nil {
		return nil
	}
	text := nodeText(rt, source)
	return &text
}

func isGoBuiltin(name string) bool {
	builtins := map[string]bool{
		"make": true, "new": true, "len": true, "cap": true, "append": true,
		"copy": true, "delete": true, "close": true, "panic": true,
		"recover": true, "print": true, "println": true, "error": true,
	}
	return builtins[name]
}
