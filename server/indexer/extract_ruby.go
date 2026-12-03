package indexer

import (
	"context"
	"strings"

	sitter "github.com/smacker/go-tree-sitter"
	"github.com/smacker/go-tree-sitter/ruby"
)

func extractRuby(source, filePath string) (*ParseResult, error) {
	parser := sitter.NewParser()
	parser.SetLanguage(ruby.GetLanguage())

	tree, err := parser.ParseCtx(context.Background(), nil, []byte(source))
	if err != nil {
		return nil, err
	}

	result := &ParseResult{}
	moduleName := filePathToModule(filePath, ".rb")
	sourceBytes := []byte(source)

	result.Nodes = append(result.Nodes, NodeRecord{
		Kind:          "module",
		Name:          moduleName,
		QualifiedName: moduleName,
		FilePath:      filePath,
		Language:      "ruby",
		LineStart:     0,
		LineEnd:       strings.Count(source, "\n") + 1,
	})

	visitRubyNode(tree.RootNode(), sourceBytes, filePath, moduleName, moduleName, result)
	return result, nil
}

func visitRubyNode(node *sitter.Node, source []byte, filePath, moduleName, scope string, result *ParseResult) {
	switch node.Type() {
	case "method":
		nameNode := node.ChildByFieldName("name")
		if nameNode != nil {
			name := nodeText(nameNode, source)
			qualifiedName := scope + "." + name
			parentQN := scope
			params := extractRubyParams(node, source)
			docstring := extractLineDocComments(node, source, "#")

			kind := "function"
			if scope != moduleName {
				kind = "method"
			}

			result.Nodes = append(result.Nodes, NodeRecord{
				Kind:                kind,
				Name:                name,
				QualifiedName:       qualifiedName,
				FilePath:            filePath,
				Language:            "ruby",
				LineStart:           int(node.StartPoint().Row) + 1,
				LineEnd:             int(node.EndPoint().Row) + 1,
				Params:              &params,
				ParentQualifiedName: &parentQN,
				Docstring:           docstring,
			})

			if body := node.ChildByFieldName("body"); body != nil {
				visitRubyNode(body, source, filePath, moduleName, qualifiedName, result)
			}
			return
		}

	case "singleton_method":
		nameNode := node.ChildByFieldName("name")
		if nameNode != nil {
			name := nodeText(nameNode, source)
			qualifiedName := scope + "." + name
			parentQN := scope
			params := extractRubyParams(node, source)

			result.Nodes = append(result.Nodes, NodeRecord{
				Kind:                "function",
				Name:                name,
				QualifiedName:       qualifiedName,
				FilePath:            filePath,
				Language:            "ruby",
				LineStart:           int(node.StartPoint().Row) + 1,
				LineEnd:             int(node.EndPoint().Row) + 1,
				Params:              &params,
				ParentQualifiedName: &parentQN,
			})

			if body := node.ChildByFieldName("body"); body != nil {
				visitRubyNode(body, source, filePath, moduleName, qualifiedName, result)
			}
			return
		}

	case "class":
		nameNode := node.ChildByFieldName("name")
		if nameNode != nil {
			name := nodeText(nameNode, source)
			qualifiedName := scope + "." + name
			parentQN := scope
			docstring := extractLineDocComments(node, source, "#")

			result.Nodes = append(result.Nodes, NodeRecord{
				Kind:                "class",
				Name:                name,
				QualifiedName:       qualifiedName,
				FilePath:            filePath,
				Language:            "ruby",
				LineStart:           int(node.StartPoint().Row) + 1,
				LineEnd:             int(node.EndPoint().Row) + 1,
				ParentQualifiedName: &parentQN,
				Docstring:           docstring,
			})

			// Extract superclass
			if superclass := node.ChildByFieldName("superclass"); superclass != nil {
				superName := nodeText(superclass, source)
				result.Edges = append(result.Edges, EdgeRecord{
					Kind:                "inherits",
					SourceQualifiedName: qualifiedName,
					TargetName:          superName,
					FilePath:            filePath,
					Line:                int(superclass.StartPoint().Row) + 1,
				})
			}

			if body := node.ChildByFieldName("body"); body != nil {
				visitRubyNode(body, source, filePath, moduleName, qualifiedName, result)
			}
			return
		}

	case "module":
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
				Language:            "ruby",
				LineStart:           int(node.StartPoint().Row) + 1,
				LineEnd:             int(node.EndPoint().Row) + 1,
				ParentQualifiedName: &parentQN,
			})

			if body := node.ChildByFieldName("body"); body != nil {
				visitRubyNode(body, source, filePath, moduleName, qualifiedName, result)
			}
			return
		}

	case "call":
		methodNode := node.ChildByFieldName("method")
		if methodNode != nil {
			name := nodeText(methodNode, source)
			if name == "require" || name == "require_relative" {
				// Extract the argument as an import
				if args := node.ChildByFieldName("arguments"); args != nil {
					for i := 0; i < int(args.NamedChildCount()); i++ {
						arg := args.NamedChild(i)
						if arg.Type() == "string" {
							text := nodeText(arg, source)
							text = strings.Trim(text, `"'`)
							parts := strings.Split(text, "/")
							importName := parts[len(parts)-1]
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
			} else {
				result.Edges = append(result.Edges, EdgeRecord{
					Kind:                "calls",
					SourceQualifiedName: scope,
					TargetName:          name,
					FilePath:            filePath,
					Line:                int(node.StartPoint().Row) + 1,
				})
			}
		}
	}

	for i := 0; i < int(node.ChildCount()); i++ {
		child := node.Child(i)
		visitRubyNode(child, source, filePath, moduleName, scope, result)
	}
}

func extractRubyParams(node *sitter.Node, source []byte) string {
	params := node.ChildByFieldName("parameters")
	if params == nil {
		return "[]"
	}
	var names []string
	for i := 0; i < int(params.NamedChildCount()); i++ {
		param := params.NamedChild(i)
		switch param.Type() {
		case "identifier":
			names = append(names, nodeText(param, source))
		case "optional_parameter":
			if nameNode := param.ChildByFieldName("name"); nameNode != nil {
				names = append(names, nodeText(nameNode, source))
			}
		case "splat_parameter", "hash_splat_parameter", "block_parameter":
			if nameNode := param.ChildByFieldName("name"); nameNode != nil {
				names = append(names, nodeText(nameNode, source))
			}
		case "keyword_parameter":
			if nameNode := param.ChildByFieldName("name"); nameNode != nil {
				names = append(names, nodeText(nameNode, source))
			}
		}
	}
	return paramsJSON(names)
}
