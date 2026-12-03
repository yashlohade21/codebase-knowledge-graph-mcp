package indexer

import (
	"context"
	"strings"

	sitter "github.com/smacker/go-tree-sitter"
	"github.com/smacker/go-tree-sitter/csharp"
)

func extractCSharp(source, filePath string) (*ParseResult, error) {
	parser := sitter.NewParser()
	parser.SetLanguage(csharp.GetLanguage())

	tree, err := parser.ParseCtx(context.Background(), nil, []byte(source))
	if err != nil {
		return nil, err
	}

	result := &ParseResult{}
	moduleName := filePathToModule(filePath, ".cs")
	sourceBytes := []byte(source)

	result.Nodes = append(result.Nodes, NodeRecord{
		Kind:          "module",
		Name:          moduleName,
		QualifiedName: moduleName,
		FilePath:      filePath,
		Language:      "csharp",
		LineStart:     0,
		LineEnd:       strings.Count(source, "\n") + 1,
	})

	visitCSharpNode(tree.RootNode(), sourceBytes, filePath, moduleName, moduleName, result)
	return result, nil
}

func visitCSharpNode(node *sitter.Node, source []byte, filePath, moduleName, scope string, result *ParseResult) {
	switch node.Type() {
	case "class_declaration", "struct_declaration", "interface_declaration", "enum_declaration":
		nameNode := node.ChildByFieldName("name")
		if nameNode != nil {
			name := nodeText(nameNode, source)
			qualifiedName := scope + "." + name
			parentQN := scope
			docstring := extractLineDocComments(node, source, "///")

			kind := "class"
			if node.Type() == "interface_declaration" {
				kind = "interface"
			}

			result.Nodes = append(result.Nodes, NodeRecord{
				Kind:                kind,
				Name:                name,
				QualifiedName:       qualifiedName,
				FilePath:            filePath,
				Language:            "csharp",
				LineStart:           int(node.StartPoint().Row) + 1,
				LineEnd:             int(node.EndPoint().Row) + 1,
				ParentQualifiedName: &parentQN,
				Docstring:           docstring,
			})

			// Extract base types
			if bases := node.ChildByFieldName("bases"); bases != nil {
				for i := 0; i < int(bases.NamedChildCount()); i++ {
					base := bases.NamedChild(i)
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
				visitCSharpNode(body, source, filePath, moduleName, qualifiedName, result)
			}
			return
		}

	case "method_declaration", "constructor_declaration":
		nameNode := node.ChildByFieldName("name")
		if nameNode != nil {
			name := nodeText(nameNode, source)
			qualifiedName := scope + "." + name
			parentQN := scope
			params := extractCSharpParams(node, source)
			returnType := extractCSharpReturnType(node, source)
			docstring := extractLineDocComments(node, source, "///")

			kind := "method"
			if scope == moduleName {
				kind = "function"
			}

			result.Nodes = append(result.Nodes, NodeRecord{
				Kind:                kind,
				Name:                name,
				QualifiedName:       qualifiedName,
				FilePath:            filePath,
				Language:            "csharp",
				LineStart:           int(node.StartPoint().Row) + 1,
				LineEnd:             int(node.EndPoint().Row) + 1,
				Params:              &params,
				ReturnType:          returnType,
				ParentQualifiedName: &parentQN,
				Docstring:           docstring,
			})

			if body := node.ChildByFieldName("body"); body != nil {
				visitCSharpNode(body, source, filePath, moduleName, qualifiedName, result)
			}
			return
		}

	case "invocation_expression":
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

	case "namespace_declaration":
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
				Language:            "csharp",
				LineStart:           int(node.StartPoint().Row) + 1,
				LineEnd:             int(node.EndPoint().Row) + 1,
				ParentQualifiedName: &parentQN,
			})

			if body := node.ChildByFieldName("body"); body != nil {
				visitCSharpNode(body, source, filePath, moduleName, qualifiedName, result)
			}
			return
		}

	case "using_directive":
		for i := 0; i < int(node.NamedChildCount()); i++ {
			child := node.NamedChild(i)
			text := nodeText(child, source)
			parts := strings.Split(text, ".")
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

	for i := 0; i < int(node.ChildCount()); i++ {
		child := node.Child(i)
		visitCSharpNode(child, source, filePath, moduleName, scope, result)
	}
}

func extractCSharpParams(node *sitter.Node, source []byte) string {
	params := node.ChildByFieldName("parameters")
	if params == nil {
		return "[]"
	}
	var names []string
	for i := 0; i < int(params.NamedChildCount()); i++ {
		param := params.NamedChild(i)
		if param.Type() == "parameter" {
			if nameNode := param.ChildByFieldName("name"); nameNode != nil {
				names = append(names, nodeText(nameNode, source))
			}
		}
	}
	return paramsJSON(names)
}

func extractCSharpReturnType(node *sitter.Node, source []byte) *string {
	rt := node.ChildByFieldName("type")
	if rt == nil {
		return nil
	}
	text := nodeText(rt, source)
	return &text
}
