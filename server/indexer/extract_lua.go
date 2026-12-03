package indexer

import (
	"context"
	"strings"

	sitter "github.com/smacker/go-tree-sitter"
	"github.com/smacker/go-tree-sitter/lua"
)

func extractLua(source, filePath string) (*ParseResult, error) {
	parser := sitter.NewParser()
	parser.SetLanguage(lua.GetLanguage())

	tree, err := parser.ParseCtx(context.Background(), nil, []byte(source))
	if err != nil {
		return nil, err
	}

	result := &ParseResult{}
	moduleName := filePathToModule(filePath, ".lua")
	sourceBytes := []byte(source)

	result.Nodes = append(result.Nodes, NodeRecord{
		Kind:          "module",
		Name:          moduleName,
		QualifiedName: moduleName,
		FilePath:      filePath,
		Language:      "lua",
		LineStart:     0,
		LineEnd:       strings.Count(source, "\n") + 1,
	})

	visitLuaNode(tree.RootNode(), sourceBytes, filePath, moduleName, moduleName, result)
	return result, nil
}

func visitLuaNode(node *sitter.Node, source []byte, filePath, moduleName, scope string, result *ParseResult) {
	switch node.Type() {
	case "function_declaration":
		nameNode := node.ChildByFieldName("name")
		if nameNode != nil {
			name := nodeText(nameNode, source)
			// Handle dotted names like M.foo
			simpleName := name
			if idx := strings.LastIndex(name, "."); idx >= 0 {
				simpleName = name[idx+1:]
			}
			if idx := strings.LastIndex(name, ":"); idx >= 0 {
				simpleName = name[idx+1:]
			}

			qualifiedName := scope + "." + simpleName
			parentQN := scope
			params := extractLuaParams(node, source)
			docstring := extractLineDocComments(node, source, "--")

			result.Nodes = append(result.Nodes, NodeRecord{
				Kind:                "function",
				Name:                simpleName,
				QualifiedName:       qualifiedName,
				FilePath:            filePath,
				Language:            "lua",
				LineStart:           int(node.StartPoint().Row) + 1,
				LineEnd:             int(node.EndPoint().Row) + 1,
				Params:              &params,
				ParentQualifiedName: &parentQN,
				Docstring:           docstring,
			})

			if body := node.ChildByFieldName("body"); body != nil {
				visitLuaNode(body, source, filePath, moduleName, qualifiedName, result)
			}
			return
		}

	case "local_function_declaration":
		nameNode := node.ChildByFieldName("name")
		if nameNode != nil {
			name := nodeText(nameNode, source)
			qualifiedName := scope + "." + name
			parentQN := scope
			params := extractLuaParams(node, source)
			docstring := extractLineDocComments(node, source, "--")

			result.Nodes = append(result.Nodes, NodeRecord{
				Kind:                "function",
				Name:                name,
				QualifiedName:       qualifiedName,
				FilePath:            filePath,
				Language:            "lua",
				LineStart:           int(node.StartPoint().Row) + 1,
				LineEnd:             int(node.EndPoint().Row) + 1,
				Params:              &params,
				ParentQualifiedName: &parentQN,
				Docstring:           docstring,
			})

			if body := node.ChildByFieldName("body"); body != nil {
				visitLuaNode(body, source, filePath, moduleName, qualifiedName, result)
			}
			return
		}

	case "function_call":
		callee := extractLuaCallName(node, source)
		if callee == "require" {
			// Extract require argument as import
			if args := node.ChildByFieldName("arguments"); args != nil {
				for i := 0; i < int(args.NamedChildCount()); i++ {
					arg := args.NamedChild(i)
					if arg.Type() == "string" {
						text := nodeText(arg, source)
						text = strings.Trim(text, `"'`)
						parts := strings.Split(text, ".")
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
		} else if callee != "" {
			result.Edges = append(result.Edges, EdgeRecord{
				Kind:                "calls",
				SourceQualifiedName: scope,
				TargetName:          callee,
				FilePath:            filePath,
				Line:                int(node.StartPoint().Row) + 1,
			})
		}
	}

	for i := 0; i < int(node.ChildCount()); i++ {
		child := node.Child(i)
		visitLuaNode(child, source, filePath, moduleName, scope, result)
	}
}

func extractLuaCallName(node *sitter.Node, source []byte) string {
	nameNode := node.ChildByFieldName("name")
	if nameNode != nil {
		text := nodeText(nameNode, source)
		// Handle dotted names: take last part
		if idx := strings.LastIndex(text, "."); idx >= 0 {
			return text[idx+1:]
		}
		if idx := strings.LastIndex(text, ":"); idx >= 0 {
			return text[idx+1:]
		}
		return text
	}
	// Fallback: first child
	if node.NamedChildCount() > 0 {
		first := node.NamedChild(0)
		if first.Type() == "identifier" {
			return nodeText(first, source)
		}
		if first.Type() == "dot_index_expression" || first.Type() == "method_index_expression" {
			if first.NamedChildCount() > 0 {
				last := first.NamedChild(int(first.NamedChildCount()) - 1)
				return nodeText(last, source)
			}
		}
	}
	return ""
}

func extractLuaParams(node *sitter.Node, source []byte) string {
	params := node.ChildByFieldName("parameters")
	if params == nil {
		return "[]"
	}
	var names []string
	for i := 0; i < int(params.NamedChildCount()); i++ {
		param := params.NamedChild(i)
		if param.Type() == "identifier" {
			name := nodeText(param, source)
			if name != "self" {
				names = append(names, name)
			}
		}
	}
	return paramsJSON(names)
}
