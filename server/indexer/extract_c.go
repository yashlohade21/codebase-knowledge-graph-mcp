package indexer

import (
	"context"
	"strings"

	sitter "github.com/smacker/go-tree-sitter"
	"github.com/smacker/go-tree-sitter/c"
)

func extractC(source, filePath string) (*ParseResult, error) {
	parser := sitter.NewParser()
	parser.SetLanguage(c.GetLanguage())

	tree, err := parser.ParseCtx(context.Background(), nil, []byte(source))
	if err != nil {
		return nil, err
	}

	result := &ParseResult{}
	moduleName := filePathToModule(filePath, ".h", ".c")
	sourceBytes := []byte(source)

	result.Nodes = append(result.Nodes, NodeRecord{
		Kind:          "module",
		Name:          moduleName,
		QualifiedName: moduleName,
		FilePath:      filePath,
		Language:      "c",
		LineStart:     0,
		LineEnd:       strings.Count(source, "\n") + 1,
	})

	visitCNode(tree.RootNode(), sourceBytes, filePath, moduleName, moduleName, result)
	return result, nil
}

func visitCNode(node *sitter.Node, source []byte, filePath, moduleName, scope string, result *ParseResult) {
	switch node.Type() {
	case "function_definition":
		name := extractCFunctionName(node, source)
		if name != "" {
			qualifiedName := moduleName + "." + name
			parentQN := moduleName
			params := extractCParams(node, source)
			returnType := extractCReturnType(node, source)
			docstring := extractLineDocComments(node, source, "//")

			result.Nodes = append(result.Nodes, NodeRecord{
				Kind:                "function",
				Name:                name,
				QualifiedName:       qualifiedName,
				FilePath:            filePath,
				Language:            "c",
				LineStart:           int(node.StartPoint().Row) + 1,
				LineEnd:             int(node.EndPoint().Row) + 1,
				Params:              &params,
				ReturnType:          returnType,
				ParentQualifiedName: &parentQN,
				Docstring:           docstring,
			})

			if body := node.ChildByFieldName("body"); body != nil {
				visitCNode(body, source, filePath, moduleName, qualifiedName, result)
			}
			return
		}

	case "struct_specifier":
		nameNode := node.ChildByFieldName("name")
		if nameNode != nil {
			name := nodeText(nameNode, source)
			qualifiedName := moduleName + "." + name
			parentQN := moduleName
			docstring := extractLineDocComments(node, source, "//")

			result.Nodes = append(result.Nodes, NodeRecord{
				Kind:                "class",
				Name:                name,
				QualifiedName:       qualifiedName,
				FilePath:            filePath,
				Language:            "c",
				LineStart:           int(node.StartPoint().Row) + 1,
				LineEnd:             int(node.EndPoint().Row) + 1,
				ParentQualifiedName: &parentQN,
				Docstring:           docstring,
			})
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
			// Use basename without extension as target
			parts := strings.Split(text, "/")
			importName := parts[len(parts)-1]
			importName = strings.TrimSuffix(importName, ".h")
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
		visitCNode(child, source, filePath, moduleName, scope, result)
	}
}

// extractCFunctionName handles the nested declarator structure in C.
func extractCFunctionName(node *sitter.Node, source []byte) string {
	declarator := node.ChildByFieldName("declarator")
	if declarator == nil {
		return ""
	}
	return extractCDeclaratorName(declarator, source)
}

func extractCDeclaratorName(node *sitter.Node, source []byte) string {
	switch node.Type() {
	case "identifier":
		return nodeText(node, source)
	case "function_declarator":
		if inner := node.ChildByFieldName("declarator"); inner != nil {
			return extractCDeclaratorName(inner, source)
		}
	case "pointer_declarator":
		if inner := node.ChildByFieldName("declarator"); inner != nil {
			return extractCDeclaratorName(inner, source)
		}
	case "parenthesized_declarator":
		if node.NamedChildCount() > 0 {
			return extractCDeclaratorName(node.NamedChild(0), source)
		}
	}
	return ""
}

func extractCParams(node *sitter.Node, source []byte) string {
	declarator := node.ChildByFieldName("declarator")
	if declarator == nil {
		return "[]"
	}
	// Find the function_declarator which has the parameter list
	funcDecl := findNodeType(declarator, "function_declarator")
	if funcDecl == nil {
		return "[]"
	}
	params := funcDecl.ChildByFieldName("parameters")
	if params == nil {
		return "[]"
	}
	var names []string
	for i := 0; i < int(params.NamedChildCount()); i++ {
		param := params.NamedChild(i)
		if param.Type() == "parameter_declaration" {
			if nameNode := param.ChildByFieldName("declarator"); nameNode != nil {
				name := extractCDeclaratorName(nameNode, source)
				if name != "" {
					names = append(names, name)
				}
			}
		}
	}
	return paramsJSON(names)
}

func extractCReturnType(node *sitter.Node, source []byte) *string {
	rt := node.ChildByFieldName("type")
	if rt == nil {
		return nil
	}
	text := nodeText(rt, source)
	return &text
}

// findNodeType searches a node and its descendants for the given type.
func findNodeType(node *sitter.Node, nodeType string) *sitter.Node {
	if node.Type() == nodeType {
		return node
	}
	for i := 0; i < int(node.ChildCount()); i++ {
		if found := findNodeType(node.Child(i), nodeType); found != nil {
			return found
		}
	}
	return nil
}
