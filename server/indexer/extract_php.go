package indexer

import (
	"context"
	"strings"

	sitter "github.com/smacker/go-tree-sitter"
	"github.com/smacker/go-tree-sitter/php"
)

func extractPHP(source, filePath string) (*ParseResult, error) {
	parser := sitter.NewParser()
	parser.SetLanguage(php.GetLanguage())

	tree, err := parser.ParseCtx(context.Background(), nil, []byte(source))
	if err != nil {
		return nil, err
	}

	result := &ParseResult{}
	moduleName := filePathToModule(filePath, ".php")
	sourceBytes := []byte(source)

	result.Nodes = append(result.Nodes, NodeRecord{
		Kind:          "module",
		Name:          moduleName,
		QualifiedName: moduleName,
		FilePath:      filePath,
		Language:      "php",
		LineStart:     0,
		LineEnd:       strings.Count(source, "\n") + 1,
	})

	visitPHPNode(tree.RootNode(), sourceBytes, filePath, moduleName, moduleName, result)
	return result, nil
}

func visitPHPNode(node *sitter.Node, source []byte, filePath, moduleName, scope string, result *ParseResult) {
	switch node.Type() {
	case "function_definition":
		nameNode := node.ChildByFieldName("name")
		if nameNode != nil {
			name := nodeText(nameNode, source)
			qualifiedName := scope + "." + name
			parentQN := scope
			params := extractPHPParams(node, source)
			returnType := extractPHPReturnType(node, source)
			docstring := extractBlockDocComment(node, source)

			result.Nodes = append(result.Nodes, NodeRecord{
				Kind:                "function",
				Name:                name,
				QualifiedName:       qualifiedName,
				FilePath:            filePath,
				Language:            "php",
				LineStart:           int(node.StartPoint().Row) + 1,
				LineEnd:             int(node.EndPoint().Row) + 1,
				Params:              &params,
				ReturnType:          returnType,
				ParentQualifiedName: &parentQN,
				Docstring:           docstring,
			})

			if body := node.ChildByFieldName("body"); body != nil {
				visitPHPNode(body, source, filePath, moduleName, qualifiedName, result)
			}
			return
		}

	case "method_declaration":
		nameNode := node.ChildByFieldName("name")
		if nameNode != nil {
			name := nodeText(nameNode, source)
			qualifiedName := scope + "." + name
			parentQN := scope
			params := extractPHPParams(node, source)
			returnType := extractPHPReturnType(node, source)
			docstring := extractBlockDocComment(node, source)

			result.Nodes = append(result.Nodes, NodeRecord{
				Kind:                "method",
				Name:                name,
				QualifiedName:       qualifiedName,
				FilePath:            filePath,
				Language:            "php",
				LineStart:           int(node.StartPoint().Row) + 1,
				LineEnd:             int(node.EndPoint().Row) + 1,
				Params:              &params,
				ReturnType:          returnType,
				ParentQualifiedName: &parentQN,
				Docstring:           docstring,
			})

			if body := node.ChildByFieldName("body"); body != nil {
				visitPHPNode(body, source, filePath, moduleName, qualifiedName, result)
			}
			return
		}

	case "class_declaration":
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
				Language:            "php",
				LineStart:           int(node.StartPoint().Row) + 1,
				LineEnd:             int(node.EndPoint().Row) + 1,
				ParentQualifiedName: &parentQN,
				Docstring:           docstring,
			})

			// Extract base class
			if superclass := node.ChildByFieldName("base_clause"); superclass != nil {
				for i := 0; i < int(superclass.NamedChildCount()); i++ {
					base := superclass.NamedChild(i)
					baseName := nodeText(base, source)
					if baseName != "" {
						result.Edges = append(result.Edges, EdgeRecord{
							Kind:                "inherits",
							SourceQualifiedName: qualifiedName,
							TargetName:          baseName,
							FilePath:            filePath,
							Line:                int(base.StartPoint().Row) + 1,
						})
					}
				}
			}

			if body := node.ChildByFieldName("body"); body != nil {
				visitPHPNode(body, source, filePath, moduleName, qualifiedName, result)
			}
			return
		}

	case "interface_declaration":
		nameNode := node.ChildByFieldName("name")
		if nameNode != nil {
			name := nodeText(nameNode, source)
			qualifiedName := scope + "." + name
			parentQN := scope
			docstring := extractBlockDocComment(node, source)

			result.Nodes = append(result.Nodes, NodeRecord{
				Kind:                "interface",
				Name:                name,
				QualifiedName:       qualifiedName,
				FilePath:            filePath,
				Language:            "php",
				LineStart:           int(node.StartPoint().Row) + 1,
				LineEnd:             int(node.EndPoint().Row) + 1,
				ParentQualifiedName: &parentQN,
				Docstring:           docstring,
			})

			if body := node.ChildByFieldName("body"); body != nil {
				visitPHPNode(body, source, filePath, moduleName, qualifiedName, result)
			}
			return
		}

	case "function_call_expression":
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

	case "member_call_expression":
		nameNode := node.ChildByFieldName("name")
		if nameNode != nil {
			name := nodeText(nameNode, source)
			if name != "" {
				result.Edges = append(result.Edges, EdgeRecord{
					Kind:                "calls",
					SourceQualifiedName: scope,
					TargetName:          name,
					FilePath:            filePath,
					Line:                int(node.StartPoint().Row) + 1,
				})
			}
		}

	case "namespace_use_declaration":
		for i := 0; i < int(node.NamedChildCount()); i++ {
			child := node.NamedChild(i)
			if child.Type() == "namespace_use_clause" {
				text := nodeText(child, source)
				parts := strings.Split(text, "\\")
				importName := parts[len(parts)-1]
				if importName != "" {
					result.Edges = append(result.Edges, EdgeRecord{
						Kind:                "imports",
						SourceQualifiedName: moduleName,
						TargetName:          importName,
						FilePath:            filePath,
						Line:                int(node.StartPoint().Row) + 1,
					})
				}
			}
		}
	}

	for i := 0; i < int(node.ChildCount()); i++ {
		child := node.Child(i)
		visitPHPNode(child, source, filePath, moduleName, scope, result)
	}
}

func extractPHPParams(node *sitter.Node, source []byte) string {
	params := node.ChildByFieldName("parameters")
	if params == nil {
		return "[]"
	}
	var names []string
	for i := 0; i < int(params.NamedChildCount()); i++ {
		param := params.NamedChild(i)
		if param.Type() == "simple_parameter" || param.Type() == "variadic_parameter" || param.Type() == "property_promotion_parameter" {
			if nameNode := param.ChildByFieldName("name"); nameNode != nil {
				name := nodeText(nameNode, source)
				name = strings.TrimPrefix(name, "$")
				names = append(names, name)
			}
		}
	}
	return paramsJSON(names)
}

func extractPHPReturnType(node *sitter.Node, source []byte) *string {
	rt := node.ChildByFieldName("return_type")
	if rt == nil {
		return nil
	}
	text := nodeText(rt, source)
	text = strings.TrimPrefix(text, ": ")
	text = strings.TrimSpace(text)
	return &text
}
