package indexer

import (
	"context"
	"strings"

	sitter "github.com/smacker/go-tree-sitter"
	"github.com/smacker/go-tree-sitter/swift"
)

func extractSwift(source, filePath string) (*ParseResult, error) {
	parser := sitter.NewParser()
	parser.SetLanguage(swift.GetLanguage())

	tree, err := parser.ParseCtx(context.Background(), nil, []byte(source))
	if err != nil {
		return nil, err
	}

	result := &ParseResult{}
	moduleName := filePathToModule(filePath, ".swift")
	sourceBytes := []byte(source)

	result.Nodes = append(result.Nodes, NodeRecord{
		Kind:          "module",
		Name:          moduleName,
		QualifiedName: moduleName,
		FilePath:      filePath,
		Language:      "swift",
		LineStart:     0,
		LineEnd:       strings.Count(source, "\n") + 1,
	})

	visitSwiftNode(tree.RootNode(), sourceBytes, filePath, moduleName, moduleName, result)
	return result, nil
}

func visitSwiftNode(node *sitter.Node, source []byte, filePath, moduleName, scope string, result *ParseResult) {
	switch node.Type() {
	case "function_declaration":
		nameNode := node.ChildByFieldName("name")
		if nameNode != nil {
			name := nodeText(nameNode, source)
			qualifiedName := scope + "." + name
			parentQN := scope
			params := extractSwiftParams(node, source)
			docstring := extractLineDocComments(node, source, "///")

			kind := "function"
			if scope != moduleName {
				kind = "method"
			}

			result.Nodes = append(result.Nodes, NodeRecord{
				Kind:                kind,
				Name:                name,
				QualifiedName:       qualifiedName,
				FilePath:            filePath,
				Language:            "swift",
				LineStart:           int(node.StartPoint().Row) + 1,
				LineEnd:             int(node.EndPoint().Row) + 1,
				Params:              &params,
				ParentQualifiedName: &parentQN,
				Docstring:           docstring,
			})

			if body := node.ChildByFieldName("body"); body != nil {
				visitSwiftNode(body, source, filePath, moduleName, qualifiedName, result)
			}
			return
		}

	case "class_declaration":
		nameNode := node.ChildByFieldName("name")
		if nameNode != nil {
			name := nodeText(nameNode, source)
			qualifiedName := scope + "." + name
			parentQN := scope
			docstring := extractLineDocComments(node, source, "///")

			result.Nodes = append(result.Nodes, NodeRecord{
				Kind:                "class",
				Name:                name,
				QualifiedName:       qualifiedName,
				FilePath:            filePath,
				Language:            "swift",
				LineStart:           int(node.StartPoint().Row) + 1,
				LineEnd:             int(node.EndPoint().Row) + 1,
				ParentQualifiedName: &parentQN,
				Docstring:           docstring,
			})

			extractSwiftInheritance(node, source, filePath, qualifiedName, result)

			if body := node.ChildByFieldName("body"); body != nil {
				visitSwiftNode(body, source, filePath, moduleName, qualifiedName, result)
			}
			return
		}

	case "protocol_declaration":
		nameNode := node.ChildByFieldName("name")
		if nameNode != nil {
			name := nodeText(nameNode, source)
			qualifiedName := scope + "." + name
			parentQN := scope
			docstring := extractLineDocComments(node, source, "///")

			result.Nodes = append(result.Nodes, NodeRecord{
				Kind:                "interface",
				Name:                name,
				QualifiedName:       qualifiedName,
				FilePath:            filePath,
				Language:            "swift",
				LineStart:           int(node.StartPoint().Row) + 1,
				LineEnd:             int(node.EndPoint().Row) + 1,
				ParentQualifiedName: &parentQN,
				Docstring:           docstring,
			})

			if body := node.ChildByFieldName("body"); body != nil {
				visitSwiftNode(body, source, filePath, moduleName, qualifiedName, result)
			}
			return
		}

	case "struct_declaration":
		nameNode := node.ChildByFieldName("name")
		if nameNode != nil {
			name := nodeText(nameNode, source)
			qualifiedName := scope + "." + name
			parentQN := scope
			docstring := extractLineDocComments(node, source, "///")

			result.Nodes = append(result.Nodes, NodeRecord{
				Kind:                "class",
				Name:                name,
				QualifiedName:       qualifiedName,
				FilePath:            filePath,
				Language:            "swift",
				LineStart:           int(node.StartPoint().Row) + 1,
				LineEnd:             int(node.EndPoint().Row) + 1,
				ParentQualifiedName: &parentQN,
				Docstring:           docstring,
			})

			extractSwiftInheritance(node, source, filePath, qualifiedName, result)

			if body := node.ChildByFieldName("body"); body != nil {
				visitSwiftNode(body, source, filePath, moduleName, qualifiedName, result)
			}
			return
		}

	case "enum_declaration":
		nameNode := node.ChildByFieldName("name")
		if nameNode != nil {
			name := nodeText(nameNode, source)
			qualifiedName := scope + "." + name
			parentQN := scope

			result.Nodes = append(result.Nodes, NodeRecord{
				Kind:                "class",
				Name:                name,
				QualifiedName:       qualifiedName,
				FilePath:            filePath,
				Language:            "swift",
				LineStart:           int(node.StartPoint().Row) + 1,
				LineEnd:             int(node.EndPoint().Row) + 1,
				ParentQualifiedName: &parentQN,
			})

			if body := node.ChildByFieldName("body"); body != nil {
				visitSwiftNode(body, source, filePath, moduleName, qualifiedName, result)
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

	case "import_declaration":
		for i := 0; i < int(node.NamedChildCount()); i++ {
			child := node.NamedChild(i)
			if child.Type() == "identifier" {
				name := nodeText(child, source)
				result.Edges = append(result.Edges, EdgeRecord{
					Kind:                "imports",
					SourceQualifiedName: moduleName,
					TargetName:          name,
					FilePath:            filePath,
					Line:                int(node.StartPoint().Row) + 1,
				})
			}
		}
	}

	for i := 0; i < int(node.ChildCount()); i++ {
		child := node.Child(i)
		visitSwiftNode(child, source, filePath, moduleName, scope, result)
	}
}

func extractSwiftInheritance(node *sitter.Node, source []byte, filePath, classQN string, result *ParseResult) {
	for i := 0; i < int(node.ChildCount()); i++ {
		child := node.Child(i)
		if child.Type() == "type_inheritance_clause" {
			for j := 0; j < int(child.NamedChildCount()); j++ {
				inherited := child.NamedChild(j)
				name := nodeText(inherited, source)
				if name != "" {
					result.Edges = append(result.Edges, EdgeRecord{
						Kind:                "inherits",
						SourceQualifiedName: classQN,
						TargetName:          name,
						FilePath:            filePath,
						Line:                int(inherited.StartPoint().Row) + 1,
					})
				}
			}
		}
	}
}

func extractSwiftParams(node *sitter.Node, source []byte) string {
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
			} else if nameNode := param.ChildByFieldName("external_name"); nameNode != nil {
				names = append(names, nodeText(nameNode, source))
			}
		}
	}
	return paramsJSON(names)
}
