package indexer

import (
	"context"
	"strings"

	sitter "github.com/smacker/go-tree-sitter"
	"github.com/smacker/go-tree-sitter/typescript/typescript"
)

func extractTypeScript(source, filePath string) (*ParseResult, error) {
	parser := sitter.NewParser()
	parser.SetLanguage(typescript.GetLanguage())

	tree, err := parser.ParseCtx(context.Background(), nil, []byte(source))
	if err != nil {
		return nil, err
	}

	result := &ParseResult{}
	moduleName := filePathToModule(filePath, ".tsx", ".ts")
	sourceBytes := []byte(source)

	result.Nodes = append(result.Nodes, NodeRecord{
		Kind:          "module",
		Name:          moduleName,
		QualifiedName: moduleName,
		FilePath:      filePath,
		Language:      "typescript",
		LineStart:     0,
		LineEnd:       strings.Count(source, "\n") + 1,
	})

	visitTSNode(tree.RootNode(), sourceBytes, filePath, moduleName, "", result)
	return result, nil
}

func visitTSNode(node *sitter.Node, source []byte, filePath, moduleName, scope string, result *ParseResult) {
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
			params := extractTSParams(node, source)
			returnType := extractTSReturnType(node, source)
			parentQN := currentScope
			docstring := extractBlockDocComment(node, source)

			result.Nodes = append(result.Nodes, NodeRecord{
				Kind:                "function",
				Name:                name,
				QualifiedName:       qualifiedName,
				FilePath:            filePath,
				Language:            "typescript",
				LineStart:           int(node.StartPoint().Row) + 1,
				LineEnd:             int(node.EndPoint().Row) + 1,
				Params:              &params,
				ReturnType:          returnType,
				ParentQualifiedName: &parentQN,
				Docstring:           docstring,
			})

			if body := node.ChildByFieldName("body"); body != nil {
				visitTSNode(body, source, filePath, moduleName, qualifiedName, result)
			}
			return
		}

	case "lexical_declaration":
		for i := 0; i < int(node.ChildCount()); i++ {
			child := node.Child(i)
			if child.Type() == "variable_declarator" {
				nameNode := child.ChildByFieldName("name")
				value := child.ChildByFieldName("value")
				if nameNode != nil && value != nil {
					if value.Type() == "arrow_function" || value.Type() == "function_expression" {
						name := nodeText(nameNode, source)
						qualifiedName := currentScope + "." + name
						params := extractTSParams(value, source)
						returnType := extractTSReturnType(value, source)
						parentQN := currentScope
						docstring := extractBlockDocComment(node, source)

						result.Nodes = append(result.Nodes, NodeRecord{
							Kind:                "function",
							Name:                name,
							QualifiedName:       qualifiedName,
							FilePath:            filePath,
							Language:            "typescript",
							LineStart:           int(node.StartPoint().Row) + 1,
							LineEnd:             int(node.EndPoint().Row) + 1,
							Params:              &params,
							ReturnType:          returnType,
							ParentQualifiedName: &parentQN,
							Docstring:           docstring,
						})

						if body := value.ChildByFieldName("body"); body != nil {
							visitTSNode(body, source, filePath, moduleName, qualifiedName, result)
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
				Language:            "typescript",
				LineStart:           int(node.StartPoint().Row) + 1,
				LineEnd:             int(node.EndPoint().Row) + 1,
				ParentQualifiedName: &parentQN,
				Docstring:           docstring,
			})

			emitTSDecoratorEdges(node, source, filePath, qualifiedName, result)
			extractTSHeritage(node, source, filePath, qualifiedName, result)

			if body := node.ChildByFieldName("body"); body != nil {
				visitTSNode(body, source, filePath, moduleName, qualifiedName, result)
			}
			return
		}

	case "method_definition":
		nameNode := node.ChildByFieldName("name")
		if nameNode != nil {
			name := nodeText(nameNode, source)
			qualifiedName := currentScope + "." + name
			params := extractTSParams(node, source)
			returnType := extractTSReturnType(node, source)
			parentQN := currentScope
			docstring := extractBlockDocComment(node, source)

			result.Nodes = append(result.Nodes, NodeRecord{
				Kind:                "method",
				Name:                name,
				QualifiedName:       qualifiedName,
				FilePath:            filePath,
				Language:            "typescript",
				LineStart:           int(node.StartPoint().Row) + 1,
				LineEnd:             int(node.EndPoint().Row) + 1,
				Params:              &params,
				ReturnType:          returnType,
				ParentQualifiedName: &parentQN,
				Docstring:           docstring,
			})

			if body := node.ChildByFieldName("body"); body != nil {
				visitTSNode(body, source, filePath, moduleName, qualifiedName, result)
			}
			return
		}

	case "public_field_definition":
		// Class field: `name = () => {}` — treat arrow_function value as a method
		nameNode := node.ChildByFieldName("name")
		value := node.ChildByFieldName("value")
		if nameNode != nil && value != nil && (value.Type() == "arrow_function" || value.Type() == "function_expression") {
			name := nodeText(nameNode, source)
			qualifiedName := currentScope + "." + name
			params := extractTSParams(value, source)
			returnType := extractTSReturnType(value, source)
			parentQN := currentScope
			docstring := extractBlockDocComment(node, source)

			result.Nodes = append(result.Nodes, NodeRecord{
				Kind:                "method",
				Name:                name,
				QualifiedName:       qualifiedName,
				FilePath:            filePath,
				Language:            "typescript",
				LineStart:           int(node.StartPoint().Row) + 1,
				LineEnd:             int(node.EndPoint().Row) + 1,
				Params:              &params,
				ReturnType:          returnType,
				ParentQualifiedName: &parentQN,
				Docstring:           docstring,
			})

			if body := value.ChildByFieldName("body"); body != nil {
				visitTSNode(body, source, filePath, moduleName, qualifiedName, result)
			}
			return
		}

	case "call_expression":
		callee := extractTSCallName(node, source)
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
				visitTSNode(child, source, filePath, moduleName, scope, result)
				return
			}
		}
	}

	for i := 0; i < int(node.ChildCount()); i++ {
		child := node.Child(i)
		visitTSNode(child, source, filePath, moduleName, scope, result)
	}
}

func extractTSCallName(node *sitter.Node, source []byte) string {
	fn := node.ChildByFieldName("function")
	if fn == nil {
		return ""
	}
	switch fn.Type() {
	case "identifier":
		return nodeText(fn, source)
	case "member_expression":
		if prop := fn.ChildByFieldName("property"); prop != nil {
			return nodeText(prop, source)
		}
	}
	return ""
}

func extractTSImports(node *sitter.Node, source []byte, filePath, scope string, result *ParseResult) {
	for i := 0; i < int(node.ChildCount()); i++ {
		child := node.Child(i)
		if child.Type() == "import_clause" {
			for j := 0; j < int(child.ChildCount()); j++ {
				importChild := child.Child(j)
				switch importChild.Type() {
				case "identifier":
					name := nodeText(importChild, source)
					result.Edges = append(result.Edges, EdgeRecord{
						Kind:                "imports",
						SourceQualifiedName: scope,
						TargetName:          name,
						FilePath:            filePath,
						Line:                int(node.StartPoint().Row) + 1,
					})
				case "named_imports":
					for k := 0; k < int(importChild.ChildCount()); k++ {
						spec := importChild.Child(k)
						if spec.Type() == "import_specifier" {
							if nameNode := spec.ChildByFieldName("name"); nameNode != nil {
								name := nodeText(nameNode, source)
								result.Edges = append(result.Edges, EdgeRecord{
									Kind:                "imports",
									SourceQualifiedName: scope,
									TargetName:          name,
									FilePath:            filePath,
									Line:                int(node.StartPoint().Row) + 1,
								})
							}
						}
					}
				}
			}
		}
	}
}

func extractTSHeritage(node *sitter.Node, source []byte, filePath, classQN string, result *ParseResult) {
	for i := 0; i < int(node.ChildCount()); i++ {
		child := node.Child(i)
		if child.Type() == "class_heritage" {
			for j := 0; j < int(child.ChildCount()); j++ {
				heritageChild := child.Child(j)
				if heritageChild.Type() == "extends_clause" || heritageChild.Type() == "implements_clause" {
					for k := 0; k < int(heritageChild.ChildCount()); k++ {
						typeNode := heritageChild.Child(k)
						if typeNode.Type() == "identifier" || typeNode.Type() == "type_identifier" {
							name := nodeText(typeNode, source)
							if name != "extends" && name != "implements" {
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
		}
	}
}

func extractTSParams(node *sitter.Node, source []byte) string {
	params := node.ChildByFieldName("parameters")
	if params == nil {
		return "[]"
	}
	names := make([]string, 0)
	for i := 0; i < int(params.ChildCount()); i++ {
		child := params.Child(i)
		switch child.Type() {
		case "required_parameter", "optional_parameter":
			if pat := child.ChildByFieldName("pattern"); pat != nil {
				names = append(names, nodeText(pat, source))
			}
		case "identifier":
			names = append(names, nodeText(child, source))
		}
	}
	return paramsJSON(names)
}

func extractTSReturnType(node *sitter.Node, source []byte) *string {
	rt := node.ChildByFieldName("return_type")
	if rt == nil {
		return nil
	}
	text := strings.TrimLeft(nodeText(rt, source), ": ")
	text = strings.TrimSpace(text)
	return &text
}

// emitTSDecoratorEdges scans the children of a class/method node for decorator
// nodes and emits a "decorated_by" edge for each one found.
func emitTSDecoratorEdges(node *sitter.Node, source []byte, filePath, symQN string, result *ParseResult) {
	for i := 0; i < int(node.ChildCount()); i++ {
		child := node.Child(i)
		if child.Type() == "decorator" {
			decorName := extractTSDecoratorName(child, source)
			if decorName != "" {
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

func extractTSDecoratorName(node *sitter.Node, source []byte) string {
	// decorator: "@" identifier | "@" call_expression | "@" member_expression
	for i := 0; i < int(node.ChildCount()); i++ {
		child := node.Child(i)
		switch child.Type() {
		case "identifier":
			return nodeText(child, source)
		case "member_expression":
			if prop := child.ChildByFieldName("property"); prop != nil {
				return nodeText(prop, source)
			}
		case "call_expression":
			fn := child.ChildByFieldName("function")
			if fn != nil {
				switch fn.Type() {
				case "identifier":
					return nodeText(fn, source)
				case "member_expression":
					if prop := fn.ChildByFieldName("property"); prop != nil {
						return nodeText(prop, source)
					}
				}
			}
		}
	}
	return ""
}

func isTSBuiltin(name string) bool {
	builtins := map[string]bool{
		"console": true, "log": true, "warn": true, "error": true,
		"setTimeout": true, "setInterval": true, "clearTimeout": true,
		"clearInterval": true, "parseInt": true, "parseFloat": true,
		"JSON": true, "stringify": true, "parse": true, "Array": true,
		"Object": true, "String": true, "Number": true, "Boolean": true,
		"Promise": true, "require": true, "then": true, "catch": true,
		"finally": true, "map": true, "filter": true, "reduce": true,
		"forEach": true, "find": true, "some": true, "every": true,
		"includes": true, "push": true, "pop": true, "shift": true,
	}
	return builtins[name]
}
