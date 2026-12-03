package indexer

import (
	"context"
	"encoding/json"
	"strings"

	sitter "github.com/smacker/go-tree-sitter"
	"github.com/smacker/go-tree-sitter/python"
)

func extractPython(source, filePath string) (*ParseResult, error) {
	parser := sitter.NewParser()
	parser.SetLanguage(python.GetLanguage())

	tree, err := parser.ParseCtx(context.Background(), nil, []byte(source))
	if err != nil {
		return nil, err
	}

	result := &ParseResult{}
	moduleName := filePathToModule(filePath, ".py")
	sourceBytes := []byte(source)

	result.Nodes = append(result.Nodes, NodeRecord{
		Kind:          "module",
		Name:          moduleName,
		QualifiedName: moduleName,
		FilePath:      filePath,
		Language:      "python",
		LineStart:     0,
		LineEnd:       strings.Count(source, "\n") + 1,
	})

	visitPythonNode(tree.RootNode(), sourceBytes, filePath, moduleName, "", result)
	return result, nil
}

func visitPythonNode(node *sitter.Node, source []byte, filePath, moduleName, scope string, result *ParseResult) {
	currentScope := scope
	if currentScope == "" {
		currentScope = moduleName
	}

	switch node.Type() {
	case "decorated_definition":
		// Collect decorator edges, then recurse into the actual definition (last child)
		childCount := int(node.ChildCount())
		for i := 0; i < childCount-1; i++ {
			child := node.Child(i)
			if child.Type() == "decorator" {
				decorName := extractPythonDecoratorName(child, source)
				if decorName != "" {
					// The decorated symbol's qualified name comes from the last child
					// We need to peek at it to get the name
					last := node.Child(childCount - 1)
					if last != nil {
						if defName := last.ChildByFieldName("name"); defName != nil {
							symQN := currentScope + "." + nodeText(defName, source)
							result.Edges = append(result.Edges, EdgeRecord{
								Kind:                "decorated_by",
								SourceQualifiedName: symQN,
								TargetName:          decorName,
								FilePath:            filePath,
								Line:                int(child.StartPoint().Row) + 1,
							})
						}
					}
				}
			}
		}
		// Recurse into the actual definition (last child)
		if last := node.Child(childCount - 1); last != nil {
			visitPythonNode(last, source, filePath, moduleName, scope, result)
		}
		return

	case "function_definition":
		nameNode := node.ChildByFieldName("name")
		if nameNode != nil {
			name := nodeText(nameNode, source)
			qualifiedName := currentScope + "." + name

			kind := "function"
			if scope != "" && strings.Count(currentScope, ".") > strings.Count(moduleName, ".") {
				kind = "method"
			}
			// Detect async functions
			for i := 0; i < int(node.ChildCount()); i++ {
				child := node.Child(i)
				if child.Type() == "async" {
					kind = "async_" + kind
					break
				}
			}

			params := extractPythonParams(node, source)
			returnType := extractPythonReturnType(node, source)
			parentQN := currentScope
			docstring := extractPythonDocstring(node, source)

			result.Nodes = append(result.Nodes, NodeRecord{
				Kind:                kind,
				Name:                name,
				QualifiedName:       qualifiedName,
				FilePath:            filePath,
				Language:            "python",
				LineStart:           int(node.StartPoint().Row) + 1,
				LineEnd:             int(node.EndPoint().Row) + 1,
				Params:              &params,
				ReturnType:          returnType,
				ParentQualifiedName: &parentQN,
				Docstring:           docstring,
			})

			if body := node.ChildByFieldName("body"); body != nil {
				visitPythonNode(body, source, filePath, moduleName, qualifiedName, result)
			}
			return
		}

	case "class_definition":
		nameNode := node.ChildByFieldName("name")
		if nameNode != nil {
			name := nodeText(nameNode, source)
			qualifiedName := currentScope + "." + name
			parentQN := currentScope
			docstring := extractPythonDocstring(node, source)

			result.Nodes = append(result.Nodes, NodeRecord{
				Kind:                "class",
				Name:                name,
				QualifiedName:       qualifiedName,
				FilePath:            filePath,
				Language:            "python",
				LineStart:           int(node.StartPoint().Row) + 1,
				LineEnd:             int(node.EndPoint().Row) + 1,
				ParentQualifiedName: &parentQN,
				Docstring:           docstring,
			})

			if args := node.ChildByFieldName("superclasses"); args != nil {
				for i := 0; i < int(args.NamedChildCount()); i++ {
					base := args.NamedChild(i)
					baseName := nodeText(base, source)
					result.Edges = append(result.Edges, EdgeRecord{
						Kind:                "inherits",
						SourceQualifiedName: qualifiedName,
						TargetName:          baseName,
						FilePath:            filePath,
						Line:                int(base.StartPoint().Row) + 1,
					})
				}
			}

			if body := node.ChildByFieldName("body"); body != nil {
				visitPythonNode(body, source, filePath, moduleName, qualifiedName, result)
			}
			return
		}

	case "call":
		callee := extractPythonCallName(node, source)
		if callee != "" && !isPythonBuiltin(callee) {
			result.Edges = append(result.Edges, EdgeRecord{
				Kind:                "calls",
				SourceQualifiedName: currentScope,
				TargetName:          callee,
				FilePath:            filePath,
				Line:                int(node.StartPoint().Row) + 1,
			})
		}

	case "import_statement":
		for i := 0; i < int(node.NamedChildCount()); i++ {
			child := node.NamedChild(i)
			if child.Type() == "dotted_name" || child.Type() == "aliased_import" {
				importName := ""
				if child.Type() == "aliased_import" {
					if nameNode := child.ChildByFieldName("name"); nameNode != nil {
						importName = nodeText(nameNode, source)
					}
				} else {
					importName = nodeText(child, source)
				}
				if importName != "" {
					result.Edges = append(result.Edges, EdgeRecord{
						Kind:                "imports",
						SourceQualifiedName: currentScope,
						TargetName:          importName,
						FilePath:            filePath,
						Line:                int(node.StartPoint().Row) + 1,
					})
				}
			}
		}

	case "import_from_statement":
		for i := 0; i < int(node.NamedChildCount()); i++ {
			child := node.NamedChild(i)
			if child.Type() == "dotted_name" && i > 0 {
				name := nodeText(child, source)
				result.Edges = append(result.Edges, EdgeRecord{
					Kind:                "imports",
					SourceQualifiedName: currentScope,
					TargetName:          name,
					FilePath:            filePath,
					Line:                int(node.StartPoint().Row) + 1,
				})
			} else if child.Type() == "aliased_import" {
				if nameNode := child.ChildByFieldName("name"); nameNode != nil {
					name := nodeText(nameNode, source)
					if name != "" {
						result.Edges = append(result.Edges, EdgeRecord{
							Kind:                "imports",
							SourceQualifiedName: currentScope,
							TargetName:          name,
							FilePath:            filePath,
							Line:                int(node.StartPoint().Row) + 1,
						})
					}
				}
			}
		}
	}

	for i := 0; i < int(node.ChildCount()); i++ {
		child := node.Child(i)
		visitPythonNode(child, source, filePath, moduleName, scope, result)
	}
}

func extractPythonDecoratorName(node *sitter.Node, source []byte) string {
	// decorator node: "@" followed by identifier or dotted_name or call
	for i := 0; i < int(node.ChildCount()); i++ {
		child := node.Child(i)
		switch child.Type() {
		case "identifier":
			return nodeText(child, source)
		case "attribute":
			if attr := child.ChildByFieldName("attribute"); attr != nil {
				return nodeText(attr, source)
			}
		case "call":
			fn := child.ChildByFieldName("function")
			if fn != nil {
				switch fn.Type() {
				case "identifier":
					return nodeText(fn, source)
				case "attribute":
					if attr := fn.ChildByFieldName("attribute"); attr != nil {
						return nodeText(attr, source)
					}
				}
			}
		}
	}
	return ""
}

func extractPythonCallName(node *sitter.Node, source []byte) string {
	fn := node.ChildByFieldName("function")
	if fn == nil {
		return ""
	}
	switch fn.Type() {
	case "identifier":
		return nodeText(fn, source)
	case "attribute":
		if attr := fn.ChildByFieldName("attribute"); attr != nil {
			return nodeText(attr, source)
		}
	}
	return ""
}

func extractPythonParams(node *sitter.Node, source []byte) string {
	params := node.ChildByFieldName("parameters")
	if params == nil {
		return "[]"
	}
	names := make([]string, 0)
	for i := 0; i < int(params.ChildCount()); i++ {
		child := params.Child(i)
		switch child.Type() {
		case "identifier":
			name := nodeText(child, source)
			if name != "self" && name != "cls" {
				names = append(names, name)
			}
		case "typed_parameter", "default_parameter", "typed_default_parameter":
			if nameNode := child.ChildByFieldName("name"); nameNode != nil {
				name := nodeText(nameNode, source)
				if name != "self" && name != "cls" {
					names = append(names, name)
				}
			}
		}
	}
	b, _ := json.Marshal(names)
	return string(b)
}

func extractPythonReturnType(node *sitter.Node, source []byte) *string {
	rt := node.ChildByFieldName("return_type")
	if rt == nil {
		return nil
	}
	text := nodeText(rt, source)
	return &text
}

func isPythonBuiltin(name string) bool {
	builtins := map[string]bool{
		"print": true, "len": true, "range": true, "str": true, "int": true,
		"float": true, "bool": true, "list": true, "dict": true, "set": true,
		"tuple": true, "type": true, "isinstance": true, "issubclass": true,
		"hasattr": true, "getattr": true, "setattr": true, "super": true,
		"property": true, "staticmethod": true, "classmethod": true,
		"enumerate": true, "zip": true, "map": true, "filter": true,
		"sorted": true, "reversed": true, "any": true, "all": true,
		"min": true, "max": true, "sum": true, "abs": true, "round": true,
		"open": true, "input": true, "repr": true, "id": true, "hash": true,
		"hex": true, "oct": true, "bin": true, "format": true, "vars": true,
		"dir": true, "help": true, "next": true, "iter": true,
	}
	return builtins[name]
}

func extractPythonDocstring(node *sitter.Node, source []byte) *string {
	body := node.ChildByFieldName("body")
	if body == nil {
		return nil
	}
	if body.NamedChildCount() == 0 {
		return nil
	}
	first := body.NamedChild(0)
	if first == nil || first.Type() != "expression_statement" {
		return nil
	}
	if first.NamedChildCount() == 0 {
		return nil
	}
	strNode := first.NamedChild(0)
	if strNode == nil || strNode.Type() != "string" {
		return nil
	}
	raw := nodeText(strNode, source)
	doc := cleanDocstring(raw)
	if doc == "" {
		return nil
	}
	return &doc
}
