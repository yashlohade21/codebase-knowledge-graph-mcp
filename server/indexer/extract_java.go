package indexer

import (
	"context"
	"strings"

	sitter "github.com/smacker/go-tree-sitter"
	"github.com/smacker/go-tree-sitter/java"
)

func extractJava(source, filePath string) (*ParseResult, error) {
	parser := sitter.NewParser()
	parser.SetLanguage(java.GetLanguage())

	tree, err := parser.ParseCtx(context.Background(), nil, []byte(source))
	if err != nil {
		return nil, err
	}

	result := &ParseResult{}
	moduleName := filePathToModule(filePath, ".java")
	sourceBytes := []byte(source)

	result.Nodes = append(result.Nodes, NodeRecord{
		Kind:          "module",
		Name:          moduleName,
		QualifiedName: moduleName,
		FilePath:      filePath,
		Language:      "java",
		LineStart:     0,
		LineEnd:       strings.Count(source, "\n") + 1,
	})

	visitJavaNode(tree.RootNode(), sourceBytes, filePath, moduleName, moduleName, result)
	return result, nil
}

func visitJavaNode(node *sitter.Node, source []byte, filePath, moduleName, scope string, result *ParseResult) {
	switch node.Type() {
	case "class_declaration", "interface_declaration", "enum_declaration":
		nameNode := node.ChildByFieldName("name")
		if nameNode != nil {
			name := nodeText(nameNode, source)
			qualifiedName := scope + "." + name
			parentQN := scope
			docstring := extractBlockDocComment(node, source)

			kind := "class"
			if node.Type() == "interface_declaration" {
				kind = "interface"
			}

			result.Nodes = append(result.Nodes, NodeRecord{
				Kind:                kind,
				Name:                name,
				QualifiedName:       qualifiedName,
				FilePath:            filePath,
				Language:            "java",
				LineStart:           int(node.StartPoint().Row) + 1,
				LineEnd:             int(node.EndPoint().Row) + 1,
				ParentQualifiedName: &parentQN,
				Docstring:           docstring,
			})

			// Extract annotations as decorated_by edges
			emitJavaAnnotationEdges(node, source, filePath, qualifiedName, result)

			// Extract superclass and interfaces
			extractJavaInheritance(node, source, filePath, qualifiedName, result)

			if body := node.ChildByFieldName("body"); body != nil {
				visitJavaNode(body, source, filePath, moduleName, qualifiedName, result)
			}
			return
		}

	case "method_declaration", "constructor_declaration":
		nameNode := node.ChildByFieldName("name")
		if nameNode != nil {
			name := nodeText(nameNode, source)
			qualifiedName := scope + "." + name
			parentQN := scope
			params := extractJavaParams(node, source)
			returnType := extractJavaReturnType(node, source)
			docstring := extractBlockDocComment(node, source)

			kind := "method"
			if scope == moduleName {
				kind = "function"
			}

			result.Nodes = append(result.Nodes, NodeRecord{
				Kind:                kind,
				Name:                name,
				QualifiedName:       qualifiedName,
				FilePath:            filePath,
				Language:            "java",
				LineStart:           int(node.StartPoint().Row) + 1,
				LineEnd:             int(node.EndPoint().Row) + 1,
				Params:              &params,
				ReturnType:          returnType,
				ParentQualifiedName: &parentQN,
				Docstring:           docstring,
			})

			// Extract annotations as decorated_by edges
			emitJavaAnnotationEdges(node, source, filePath, qualifiedName, result)

			if body := node.ChildByFieldName("body"); body != nil {
				visitJavaNode(body, source, filePath, moduleName, qualifiedName, result)
			}
			return
		}

	case "method_invocation":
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

	case "import_declaration":
		for i := 0; i < int(node.NamedChildCount()); i++ {
			child := node.NamedChild(i)
			if child.Type() == "scoped_identifier" || child.Type() == "identifier" {
				text := nodeText(child, source)
				parts := strings.Split(text, ".")
				importName := parts[len(parts)-1]
				if importName != "*" {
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
		visitJavaNode(child, source, filePath, moduleName, scope, result)
	}
}

func extractJavaInheritance(node *sitter.Node, source []byte, filePath, classQN string, result *ParseResult) {
	if superclass := node.ChildByFieldName("superclass"); superclass != nil {
		name := nodeText(superclass, source)
		result.Edges = append(result.Edges, EdgeRecord{
			Kind:                "inherits",
			SourceQualifiedName: classQN,
			TargetName:          name,
			FilePath:            filePath,
			Line:                int(superclass.StartPoint().Row) + 1,
		})
	}
	if interfaces := node.ChildByFieldName("interfaces"); interfaces != nil {
		for i := 0; i < int(interfaces.NamedChildCount()); i++ {
			iface := interfaces.NamedChild(i)
			name := nodeText(iface, source)
			if name != "" {
				result.Edges = append(result.Edges, EdgeRecord{
					Kind:                "inherits",
					SourceQualifiedName: classQN,
					TargetName:          name,
					FilePath:            filePath,
					Line:                int(iface.StartPoint().Row) + 1,
				})
			}
		}
	}
}

func extractJavaParams(node *sitter.Node, source []byte) string {
	params := node.ChildByFieldName("parameters")
	if params == nil {
		return "[]"
	}
	var names []string
	for i := 0; i < int(params.NamedChildCount()); i++ {
		param := params.NamedChild(i)
		if param.Type() == "formal_parameter" || param.Type() == "spread_parameter" {
			if nameNode := param.ChildByFieldName("name"); nameNode != nil {
				names = append(names, nodeText(nameNode, source))
			}
		}
	}
	return paramsJSON(names)
}

func extractJavaReturnType(node *sitter.Node, source []byte) *string {
	rt := node.ChildByFieldName("type")
	if rt == nil {
		return nil
	}
	text := nodeText(rt, source)
	return &text
}

// emitJavaAnnotationEdges scans siblings/children for annotation nodes and emits decorated_by edges.
// In tree-sitter Java, annotations are siblings preceding the declaration inside a modifiers node,
// or direct children of the declaration node.
func emitJavaAnnotationEdges(node *sitter.Node, source []byte, filePath, symQN string, result *ParseResult) {
	for i := 0; i < int(node.ChildCount()); i++ {
		child := node.Child(i)
		if child.Type() == "modifiers" {
			for j := 0; j < int(child.ChildCount()); j++ {
				mod := child.Child(j)
				if mod.Type() == "marker_annotation" || mod.Type() == "annotation" {
					annotName := extractJavaAnnotationName(mod, source)
					if annotName != "" {
						result.Edges = append(result.Edges, EdgeRecord{
							Kind:                "decorated_by",
							SourceQualifiedName: symQN,
							TargetName:          annotName,
							FilePath:            filePath,
							Line:                int(mod.StartPoint().Row) + 1,
						})
					}
				}
			}
		}
	}
}

func extractJavaAnnotationName(node *sitter.Node, source []byte) string {
	for i := 0; i < int(node.ChildCount()); i++ {
		child := node.Child(i)
		if child.Type() == "identifier" {
			return nodeText(child, source)
		}
		if child.Type() == "scoped_identifier" {
			// e.g. @org.springframework.web.bind.annotation.GetMapping
			parts := strings.Split(nodeText(child, source), ".")
			return parts[len(parts)-1]
		}
	}
	return ""
}
