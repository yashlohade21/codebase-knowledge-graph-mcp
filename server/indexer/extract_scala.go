package indexer

import (
	"context"
	"strings"

	sitter "github.com/smacker/go-tree-sitter"
	"github.com/smacker/go-tree-sitter/scala"
)

func extractScala(source, filePath string) (*ParseResult, error) {
	parser := sitter.NewParser()
	parser.SetLanguage(scala.GetLanguage())

	tree, err := parser.ParseCtx(context.Background(), nil, []byte(source))
	if err != nil {
		return nil, err
	}

	result := &ParseResult{}
	moduleName := filePathToModule(filePath, ".scala")
	sourceBytes := []byte(source)

	result.Nodes = append(result.Nodes, NodeRecord{
		Kind:          "module",
		Name:          moduleName,
		QualifiedName: moduleName,
		FilePath:      filePath,
		Language:      "scala",
		LineStart:     0,
		LineEnd:       strings.Count(source, "\n") + 1,
	})

	visitScalaNode(tree.RootNode(), sourceBytes, filePath, moduleName, moduleName, result)
	return result, nil
}

func visitScalaNode(node *sitter.Node, source []byte, filePath, moduleName, scope string, result *ParseResult) {
	switch node.Type() {
	case "function_definition":
		nameNode := node.ChildByFieldName("name")
		if nameNode != nil {
			name := nodeText(nameNode, source)
			qualifiedName := scope + "." + name
			parentQN := scope
			params := extractScalaParams(node, source)
			returnType := extractScalaReturnType(node, source)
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
				Language:            "scala",
				LineStart:           int(node.StartPoint().Row) + 1,
				LineEnd:             int(node.EndPoint().Row) + 1,
				Params:              &params,
				ReturnType:          returnType,
				ParentQualifiedName: &parentQN,
				Docstring:           docstring,
			})

			if body := node.ChildByFieldName("body"); body != nil {
				visitScalaNode(body, source, filePath, moduleName, qualifiedName, result)
			}
			return
		}

	case "class_definition":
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
				Language:            "scala",
				LineStart:           int(node.StartPoint().Row) + 1,
				LineEnd:             int(node.EndPoint().Row) + 1,
				ParentQualifiedName: &parentQN,
				Docstring:           docstring,
			})

			extractScalaInheritance(node, source, filePath, qualifiedName, result)

			if body := node.ChildByFieldName("body"); body != nil {
				visitScalaNode(body, source, filePath, moduleName, qualifiedName, result)
			}
			return
		}

	case "object_definition":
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
				Language:            "scala",
				LineStart:           int(node.StartPoint().Row) + 1,
				LineEnd:             int(node.EndPoint().Row) + 1,
				ParentQualifiedName: &parentQN,
				Docstring:           docstring,
			})

			extractScalaInheritance(node, source, filePath, qualifiedName, result)

			if body := node.ChildByFieldName("body"); body != nil {
				visitScalaNode(body, source, filePath, moduleName, qualifiedName, result)
			}
			return
		}

	case "trait_definition":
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
				Language:            "scala",
				LineStart:           int(node.StartPoint().Row) + 1,
				LineEnd:             int(node.EndPoint().Row) + 1,
				ParentQualifiedName: &parentQN,
				Docstring:           docstring,
			})

			extractScalaInheritance(node, source, filePath, qualifiedName, result)

			if body := node.ChildByFieldName("body"); body != nil {
				visitScalaNode(body, source, filePath, moduleName, qualifiedName, result)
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
			text := nodeText(child, source)
			parts := strings.Split(text, ".")
			importName := parts[len(parts)-1]
			if importName != "_" && importName != "" {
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
		visitScalaNode(child, source, filePath, moduleName, scope, result)
	}
}

func extractScalaInheritance(node *sitter.Node, source []byte, filePath, classQN string, result *ParseResult) {
	if extends := node.ChildByFieldName("extends"); extends != nil {
		name := nodeText(extends, source)
		name = strings.Split(name, "(")[0]
		name = strings.Split(name, "[")[0]
		name = strings.TrimSpace(name)
		if name != "" {
			result.Edges = append(result.Edges, EdgeRecord{
				Kind:                "inherits",
				SourceQualifiedName: classQN,
				TargetName:          name,
				FilePath:            filePath,
				Line:                int(extends.StartPoint().Row) + 1,
			})
		}
	}
	// Look for "with" clauses (mixin traits)
	for i := 0; i < int(node.ChildCount()); i++ {
		child := node.Child(i)
		if child.Type() == "extends_clause" {
			for j := 0; j < int(child.NamedChildCount()); j++ {
				typeNode := child.NamedChild(j)
				name := nodeText(typeNode, source)
				name = strings.Split(name, "(")[0]
				name = strings.Split(name, "[")[0]
				name = strings.TrimSpace(name)
				if name != "" && name != "with" && name != "extends" {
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

func extractScalaParams(node *sitter.Node, source []byte) string {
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

func extractScalaReturnType(node *sitter.Node, source []byte) *string {
	rt := node.ChildByFieldName("return_type")
	if rt == nil {
		return nil
	}
	text := nodeText(rt, source)
	text = strings.TrimPrefix(text, ": ")
	text = strings.TrimSpace(text)
	return &text
}
