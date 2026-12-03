package indexer

import (
	"context"
	"strings"

	sitter "github.com/smacker/go-tree-sitter"
	"github.com/smacker/go-tree-sitter/javascript"
)

func extractJavaScript(source, filePath string) (*ParseResult, error) {
	parser := sitter.NewParser()
	parser.SetLanguage(javascript.GetLanguage())

	tree, err := parser.ParseCtx(context.Background(), nil, []byte(source))
	if err != nil {
		return nil, err
	}

	result := &ParseResult{}
	moduleName := filePathToModule(filePath, ".jsx", ".js")
	sourceBytes := []byte(source)

	result.Nodes = append(result.Nodes, NodeRecord{
		Kind:          "module",
		Name:          moduleName,
		QualifiedName: moduleName,
		FilePath:      filePath,
		Language:      "javascript",
		LineStart:     0,
		LineEnd:       strings.Count(source, "\n") + 1,
	})

	visitJSNode(tree.RootNode(), sourceBytes, filePath, moduleName, "", result)
	return result, nil
}

func visitJSNode(node *sitter.Node, source []byte, filePath, moduleName, scope string, result *ParseResult) {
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
			params := extractJSParams(node, source)
			parentQN := currentScope
			docstring := extractBlockDocComment(node, source)

			result.Nodes = append(result.Nodes, NodeRecord{
				Kind:                "function",
				Name:                name,
				QualifiedName:       qualifiedName,
				FilePath:            filePath,
				Language:            "javascript",
				LineStart:           int(node.StartPoint().Row) + 1,
				LineEnd:             int(node.EndPoint().Row) + 1,
				Params:              &params,
				ParentQualifiedName: &parentQN,
				Docstring:           docstring,
			})

			if body := node.ChildByFieldName("body"); body != nil {
				visitJSNode(body, source, filePath, moduleName, qualifiedName, result)
			}
			return
		}

	case "lexical_declaration", "variable_declaration":
		for i := 0; i < int(node.ChildCount()); i++ {
			child := node.Child(i)
			if child.Type() == "variable_declarator" {
				nameNode := child.ChildByFieldName("name")
				value := child.ChildByFieldName("value")
				if nameNode != nil && value != nil {
					if value.Type() == "arrow_function" || value.Type() == "function_expression" {
						name := nodeText(nameNode, source)
						qualifiedName := currentScope + "." + name
						params := extractJSParams(value, source)
						parentQN := currentScope
						docstring := extractBlockDocComment(node, source)

						result.Nodes = append(result.Nodes, NodeRecord{
							Kind:                "function",
							Name:                name,
							QualifiedName:       qualifiedName,
							FilePath:            filePath,
							Language:            "javascript",
							LineStart:           int(node.StartPoint().Row) + 1,
							LineEnd:             int(node.EndPoint().Row) + 1,
							Params:              &params,
							ParentQualifiedName: &parentQN,
							Docstring:           docstring,
						})

						if body := value.ChildByFieldName("body"); body != nil {
							visitJSNode(body, source, filePath, moduleName, qualifiedName, result)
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
			docstring := extractBlockDocComment(node, source)

			result.Nodes = append(result.Nodes, NodeRecord{
				Kind:                "class",
				Name:                name,
				QualifiedName:       qualifiedName,
				FilePath:            filePath,
				Language:            "javascript",
				LineStart:           int(node.StartPoint().Row) + 1,
				LineEnd:             int(node.EndPoint().Row) + 1,
				ParentQualifiedName: &parentQN,
				Docstring:           docstring,
			})

			// Extract extends
			extractTSHeritage(node, source, filePath, qualifiedName, result)

			if body := node.ChildByFieldName("body"); body != nil {
				visitJSNode(body, source, filePath, moduleName, qualifiedName, result)
			}
			return
		}

	case "method_definition":
		nameNode := node.ChildByFieldName("name")
		if nameNode != nil {
			name := nodeText(nameNode, source)
			qualifiedName := currentScope + "." + name
			params := extractJSParams(node, source)
			parentQN := currentScope
			docstring := extractBlockDocComment(node, source)

			result.Nodes = append(result.Nodes, NodeRecord{
				Kind:                "method",
				Name:                name,
				QualifiedName:       qualifiedName,
				FilePath:            filePath,
				Language:            "javascript",
				LineStart:           int(node.StartPoint().Row) + 1,
				LineEnd:             int(node.EndPoint().Row) + 1,
				Params:              &params,
				ParentQualifiedName: &parentQN,
				Docstring:           docstring,
			})

			if body := node.ChildByFieldName("body"); body != nil {
				visitJSNode(body, source, filePath, moduleName, qualifiedName, result)
			}
			return
		}

	case "call_expression":
		callee := extractCallNameFromField(node, source, "function")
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
				visitJSNode(child, source, filePath, moduleName, scope, result)
				return
			}
		}
	}

	for i := 0; i < int(node.ChildCount()); i++ {
		child := node.Child(i)
		visitJSNode(child, source, filePath, moduleName, scope, result)
	}
}

func extractJSParams(node *sitter.Node, source []byte) string {
	params := node.ChildByFieldName("parameters")
	if params == nil {
		return "[]"
	}
	var names []string
	for i := 0; i < int(params.ChildCount()); i++ {
		child := params.Child(i)
		switch child.Type() {
		case "identifier":
			names = append(names, nodeText(child, source))
		case "assignment_pattern":
			if left := child.ChildByFieldName("left"); left != nil {
				names = append(names, nodeText(left, source))
			}
		case "rest_pattern":
			if child.NamedChildCount() > 0 {
				names = append(names, nodeText(child.NamedChild(0), source))
			}
		}
	}
	return paramsJSON(names)
}
