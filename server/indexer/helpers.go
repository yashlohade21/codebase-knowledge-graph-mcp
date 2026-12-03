package indexer

import (
	"encoding/json"
	"strings"

	sitter "github.com/smacker/go-tree-sitter"
)

// nodeText returns the source text of a tree-sitter node.
func nodeText(node *sitter.Node, source []byte) string {
	return string(source[node.StartByte():node.EndByte()])
}

// filePathToModule converts a file path to a dot-separated module name
// by stripping the given extensions and replacing path separators with dots.
func filePathToModule(filePath string, exts ...string) string {
	mod := filePath
	for _, ext := range exts {
		mod = strings.TrimSuffix(mod, ext)
	}
	mod = strings.ReplaceAll(mod, "/", ".")
	mod = strings.ReplaceAll(mod, "\\", ".")
	return mod
}

// precedingSibling returns the sibling node immediately before the given node
// under the same parent. Returns nil if none exists.
func precedingSibling(node *sitter.Node) *sitter.Node {
	parent := node.Parent()
	if parent == nil {
		return nil
	}
	var prev *sitter.Node
	for i := 0; i < int(parent.ChildCount()); i++ {
		child := parent.Child(i)
		if child == node {
			break
		}
		prev = child
	}
	return prev
}

// extractBlockDocComment extracts a /** ... */ block doc comment preceding the
// given node. Used for JSDoc, JavaDoc, KDoc, PHPDoc, Doxygen etc.
func extractBlockDocComment(node *sitter.Node, source []byte) *string {
	prev := precedingSibling(node)
	if prev == nil {
		return nil
	}
	if prev.Type() != "comment" {
		return nil
	}
	text := nodeText(prev, source)
	if !strings.HasPrefix(text, "/**") {
		return nil
	}
	doc := cleanJSDoc(text)
	if doc == "" {
		return nil
	}
	return &doc
}

// extractLineDocComments collects consecutive line comments with the given
// prefix (e.g. "///", "//", "#") immediately preceding the node.
func extractLineDocComments(node *sitter.Node, source []byte, prefix string) *string {
	parent := node.Parent()
	if parent == nil {
		return nil
	}

	// Find our index in parent
	idx := -1
	for i := 0; i < int(parent.ChildCount()); i++ {
		if parent.Child(i) == node {
			idx = i
			break
		}
	}
	if idx <= 0 {
		return nil
	}

	// Walk backwards collecting contiguous comment nodes
	var lines []string
	for i := idx - 1; i >= 0; i-- {
		sibling := parent.Child(i)
		if sibling.Type() != "comment" {
			break
		}
		text := nodeText(sibling, source)
		if !strings.HasPrefix(text, prefix) {
			break
		}
		stripped := strings.TrimPrefix(text, prefix)
		stripped = strings.TrimSpace(stripped)
		lines = append([]string{stripped}, lines...)
	}
	if len(lines) == 0 {
		return nil
	}
	doc := strings.Join(lines, " ")
	if doc == "" {
		return nil
	}
	return &doc
}

// extractCallNameFromField extracts the call target name from a call expression
// node using the given field name (e.g. "function", "method", "name").
func extractCallNameFromField(node *sitter.Node, source []byte, fieldName string) string {
	fn := node.ChildByFieldName(fieldName)
	if fn == nil {
		return ""
	}
	switch fn.Type() {
	case "identifier", "field_identifier", "simple_identifier", "type_identifier":
		return nodeText(fn, source)
	case "member_expression", "attribute", "field_expression",
		"navigation_expression", "selector_expression", "scoped_identifier":
		// Try common child field names for the member/property part
		for _, f := range []string{"property", "attribute", "field", "name", "member_name"} {
			if prop := fn.ChildByFieldName(f); prop != nil {
				return nodeText(prop, source)
			}
		}
		// Fallback: last named child
		if fn.NamedChildCount() > 0 {
			return nodeText(fn.NamedChild(int(fn.NamedChildCount()-1)), source)
		}
	}
	return ""
}

// paramsJSON marshals a string slice to a JSON array string.
func paramsJSON(names []string) string {
	b, _ := json.Marshal(names)
	return string(b)
}

// cleanDocstring strips triple quotes and whitespace from a Python docstring.
func cleanDocstring(raw string) string {
	s := raw
	for _, q := range []string{`"""`, `'''`, `r"""`, `r'''`} {
		s = strings.TrimPrefix(s, q)
	}
	for _, q := range []string{`"""`, `'''`} {
		s = strings.TrimSuffix(s, q)
	}
	return strings.TrimSpace(s)
}

// cleanJSDoc strips /** */ and leading * from a JSDoc/JavaDoc/KDoc comment.
func cleanJSDoc(raw string) string {
	s := strings.TrimPrefix(raw, "/**")
	s = strings.TrimSuffix(s, "*/")
	lines := strings.Split(s, "\n")
	var cleaned []string
	for _, line := range lines {
		line = strings.TrimSpace(line)
		line = strings.TrimPrefix(line, "* ")
		line = strings.TrimPrefix(line, "*")
		line = strings.TrimSpace(line)
		if line != "" {
			cleaned = append(cleaned, line)
		}
	}
	return strings.Join(cleaned, " ")
}

// strPtr returns a pointer to s, or nil if s is empty.
func strPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
