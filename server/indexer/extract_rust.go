package indexer

import (
	"context"
	"strings"

	sitter "github.com/smacker/go-tree-sitter"
	"github.com/smacker/go-tree-sitter/rust"
)

func extractRust(source, filePath string) (*ParseResult, error) {
	parser := sitter.NewParser()
	parser.SetLanguage(rust.GetLanguage())

	tree, err := parser.ParseCtx(context.Background(), nil, []byte(source))
	if err != nil {
		return nil, err
	}

	result := &ParseResult{}
	moduleName := filePathToModule(filePath, ".rs")
	sourceBytes := []byte(source)

	result.Nodes = append(result.Nodes, NodeRecord{
		Kind:          "module",
		Name:          moduleName,
		QualifiedName: moduleName,
		FilePath:      filePath,
		Language:      "rust",
		LineStart:     0,
		LineEnd:       strings.Count(source, "\n") + 1,
	})

	visitRustNode(tree.RootNode(), sourceBytes, filePath, moduleName, moduleName, result)
	return result, nil
}

func visitRustNode(node *sitter.Node, source []byte, filePath, moduleName, scope string, result *ParseResult) {
	switch node.Type() {
	case "function_item":
		nameNode := node.ChildByFieldName("name")
		if nameNode != nil {
			name := nodeText(nameNode, source)
			qualifiedName := scope + "." + name
			parentQN := scope
			params := extractRustParams(node, source)
			returnType := extractRustReturnType(node, source)
			docstring := extractLineDocComments(node, source, "///")

			kind := "function"
			if scope != moduleName && !strings.HasSuffix(scope, moduleName) {
				kind = "method"
			}

			result.Nodes = append(result.Nodes, NodeRecord{
				Kind:                kind,
				Name:                name,
				QualifiedName:       qualifiedName,
				FilePath:            filePath,
				Language:            "rust",
				LineStart:           int(node.StartPoint().Row) + 1,
				LineEnd:             int(node.EndPoint().Row) + 1,
				Params:              &params,
				ReturnType:          returnType,
				ParentQualifiedName: &parentQN,
				Docstring:           docstring,
			})

			if body := node.ChildByFieldName("body"); body != nil {
				visitRustNode(body, source, filePath, moduleName, qualifiedName, result)
			}
			return
		}

	case "struct_item":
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
				Language:            "rust",
				LineStart:           int(node.StartPoint().Row) + 1,
				LineEnd:             int(node.EndPoint().Row) + 1,
				ParentQualifiedName: &parentQN,
				Docstring:           docstring,
			})
		}

	case "enum_item":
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
				Language:            "rust",
				LineStart:           int(node.StartPoint().Row) + 1,
				LineEnd:             int(node.EndPoint().Row) + 1,
				ParentQualifiedName: &parentQN,
				Docstring:           docstring,
			})
		}

	case "trait_item":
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
				Language:            "rust",
				LineStart:           int(node.StartPoint().Row) + 1,
				LineEnd:             int(node.EndPoint().Row) + 1,
				ParentQualifiedName: &parentQN,
				Docstring:           docstring,
			})

			if body := node.ChildByFieldName("body"); body != nil {
				visitRustNode(body, source, filePath, moduleName, qualifiedName, result)
			}
			return
		}

	case "impl_item":
		// impl Type { methods } or impl Trait for Type { methods }
		typNode := node.ChildByFieldName("type")
		if typNode != nil {
			typeName := nodeText(typNode, source)
			implScope := moduleName + "." + typeName

			// Check for trait impl
			if traitNode := node.ChildByFieldName("trait"); traitNode != nil {
				traitName := nodeText(traitNode, source)
				result.Edges = append(result.Edges, EdgeRecord{
					Kind:                "inherits",
					SourceQualifiedName: implScope,
					TargetName:          traitName,
					FilePath:            filePath,
					Line:                int(traitNode.StartPoint().Row) + 1,
				})
			}

			if body := node.ChildByFieldName("body"); body != nil {
				visitRustNode(body, source, filePath, moduleName, implScope, result)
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

	case "use_declaration":
		// Extract the last segment of the use path
		if arg := node.ChildByFieldName("argument"); arg != nil {
			text := nodeText(arg, source)
			parts := strings.Split(text, "::")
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

	case "mod_item":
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
				Language:            "rust",
				LineStart:           int(node.StartPoint().Row) + 1,
				LineEnd:             int(node.EndPoint().Row) + 1,
				ParentQualifiedName: &parentQN,
			})

			if body := node.ChildByFieldName("body"); body != nil {
				visitRustNode(body, source, filePath, moduleName, qualifiedName, result)
			}
			return
		}
	}

	for i := 0; i < int(node.ChildCount()); i++ {
		child := node.Child(i)
		visitRustNode(child, source, filePath, moduleName, scope, result)
	}
}

func extractRustParams(node *sitter.Node, source []byte) string {
	params := node.ChildByFieldName("parameters")
	if params == nil {
		return "[]"
	}
	var names []string
	for i := 0; i < int(params.NamedChildCount()); i++ {
		param := params.NamedChild(i)
		if param.Type() == "parameter" {
			if pat := param.ChildByFieldName("pattern"); pat != nil {
				name := nodeText(pat, source)
				if name != "self" && name != "&self" && name != "&mut self" {
					names = append(names, name)
				}
			}
		} else if param.Type() == "self_parameter" {
			// skip self
		}
	}
	return paramsJSON(names)
}

func extractRustReturnType(node *sitter.Node, source []byte) *string {
	rt := node.ChildByFieldName("return_type")
	if rt == nil {
		return nil
	}
	text := nodeText(rt, source)
	text = strings.TrimSpace(text)
	return &text
}
