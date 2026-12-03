package indexer

import (
	"context"
	"strings"

	sitter "github.com/smacker/go-tree-sitter"
	"github.com/smacker/go-tree-sitter/kotlin"
)

func extractKotlin(source, filePath string) (*ParseResult, error) {
	parser := sitter.NewParser()
	parser.SetLanguage(kotlin.GetLanguage())

	tree, err := parser.ParseCtx(context.Background(), nil, []byte(source))
	if err != nil {
		return nil, err
	}

	result := &ParseResult{}
	moduleName := filePathToModule(filePath, ".kts", ".kt")
	sourceBytes := []byte(source)

	result.Nodes = append(result.Nodes, NodeRecord{
		Kind:          "module",
		Name:          moduleName,
		QualifiedName: moduleName,
		FilePath:      filePath,
		Language:      "kotlin",
		LineStart:     0,
		LineEnd:       strings.Count(source, "\n") + 1,
	})

	visitKotlinNode(tree.RootNode(), sourceBytes, filePath, moduleName, moduleName, result)
	return result, nil
}

func visitKotlinNode(node *sitter.Node, source []byte, filePath, moduleName, scope string, result *ParseResult) {
	switch node.Type() {
	case "function_declaration":
		nameNode := node.ChildByFieldName("name")
		if nameNode == nil {
			// Kotlin tree-sitter may use simple_identifier
			nameNode = findChildByType(node, "simple_identifier")
		}
		if nameNode != nil {
			name := nodeText(nameNode, source)
			qualifiedName := scope + "." + name
			parentQN := scope
			params := extractKotlinParams(node, source)
			returnType := extractKotlinReturnType(node, source)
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
				Language:            "kotlin",
				LineStart:           int(node.StartPoint().Row) + 1,
				LineEnd:             int(node.EndPoint().Row) + 1,
				Params:              &params,
				ReturnType:          returnType,
				ParentQualifiedName: &parentQN,
				Docstring:           docstring,
			})

			if body := node.ChildByFieldName("body"); body != nil {
				visitKotlinNode(body, source, filePath, moduleName, qualifiedName, result)
			}
			return
		}

	case "class_declaration":
		nameNode := node.ChildByFieldName("name")
		if nameNode == nil {
			nameNode = findChildByType(node, "type_identifier")
		}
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
				Language:            "kotlin",
				LineStart:           int(node.StartPoint().Row) + 1,
				LineEnd:             int(node.EndPoint().Row) + 1,
				ParentQualifiedName: &parentQN,
				Docstring:           docstring,
			})

			// Extract delegation specifiers (superclass/interfaces)
			extractKotlinInheritance(node, source, filePath, qualifiedName, result)

			if body := node.ChildByFieldName("body"); body != nil {
				visitKotlinNode(body, source, filePath, moduleName, qualifiedName, result)
			}
			return
		}

	case "object_declaration":
		nameNode := node.ChildByFieldName("name")
		if nameNode == nil {
			nameNode = findChildByType(node, "type_identifier")
		}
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
				Language:            "kotlin",
				LineStart:           int(node.StartPoint().Row) + 1,
				LineEnd:             int(node.EndPoint().Row) + 1,
				ParentQualifiedName: &parentQN,
				Docstring:           docstring,
			})

			if body := node.ChildByFieldName("body"); body != nil {
				visitKotlinNode(body, source, filePath, moduleName, qualifiedName, result)
			}
			return
		}

	case "call_expression":
		callee := extractCallNameFromField(node, source, "function")
		if callee == "" {
			// Kotlin may use different structure
			if node.NamedChildCount() > 0 {
				first := node.NamedChild(0)
				if first.Type() == "simple_identifier" {
					callee = nodeText(first, source)
				} else if first.Type() == "navigation_expression" {
					if first.NamedChildCount() > 0 {
						last := first.NamedChild(int(first.NamedChildCount()) - 1)
						callee = nodeText(last, source)
					}
				}
			}
		}
		if callee != "" {
			result.Edges = append(result.Edges, EdgeRecord{
				Kind:                "calls",
				SourceQualifiedName: scope,
				TargetName:          callee,
				FilePath:            filePath,
				Line:                int(node.StartPoint().Row) + 1,
			})
		}

	case "import_header":
		if id := node.ChildByFieldName("identifier"); id != nil {
			text := nodeText(id, source)
			parts := strings.Split(text, ".")
			importName := parts[len(parts)-1]
			if importName != "*" && importName != "" {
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

	for i := 0; i < int(node.ChildCount()); i++ {
		child := node.Child(i)
		visitKotlinNode(child, source, filePath, moduleName, scope, result)
	}
}

func findChildByType(node *sitter.Node, typeName string) *sitter.Node {
	for i := 0; i < int(node.ChildCount()); i++ {
		child := node.Child(i)
		if child.Type() == typeName {
			return child
		}
	}
	return nil
}

func extractKotlinInheritance(node *sitter.Node, source []byte, filePath, classQN string, result *ParseResult) {
	for i := 0; i < int(node.ChildCount()); i++ {
		child := node.Child(i)
		if child.Type() == "delegation_specifier" || child.Type() == "delegation_specifiers" {
			for j := 0; j < int(child.NamedChildCount()); j++ {
				spec := child.NamedChild(j)
				// Look for user_type or constructor_invocation
				text := nodeText(spec, source)
				// Extract just the type name (before any parens or generics)
				name := strings.Split(text, "(")[0]
				name = strings.Split(name, "<")[0]
				name = strings.TrimSpace(name)
				if name != "" {
					result.Edges = append(result.Edges, EdgeRecord{
						Kind:                "inherits",
						SourceQualifiedName: classQN,
						TargetName:          name,
						FilePath:            filePath,
						Line:                int(spec.StartPoint().Row) + 1,
					})
				}
			}
		}
	}
}

func extractKotlinParams(node *sitter.Node, source []byte) string {
	params := node.ChildByFieldName("parameters")
	if params == nil {
		params = findChildByType(node, "function_value_parameters")
	}
	if params == nil {
		return "[]"
	}
	var names []string
	for i := 0; i < int(params.NamedChildCount()); i++ {
		param := params.NamedChild(i)
		if param.Type() == "parameter" {
			if nameNode := param.ChildByFieldName("name"); nameNode != nil {
				names = append(names, nodeText(nameNode, source))
			} else if nameNode := findChildByType(param, "simple_identifier"); nameNode != nil {
				names = append(names, nodeText(nameNode, source))
			}
		}
	}
	return paramsJSON(names)
}

func extractKotlinReturnType(node *sitter.Node, source []byte) *string {
	rt := node.ChildByFieldName("return_type")
	if rt == nil {
		return nil
	}
	text := nodeText(rt, source)
	text = strings.TrimPrefix(text, ": ")
	text = strings.TrimSpace(text)
	return &text
}
