package indexer

import (
	"testing"
)

func TestExtractTypeScript(t *testing.T) {
	tests := []struct {
		name      string
		source    string
		wantNodes []string
		wantEdges []string
	}{
		{
			name:      "function declaration",
			source:    "function greet(name: string): void {}\n",
			wantNodes: []string{"test.greet"},
		},
		{
			name:      "arrow function const",
			source:    "const add = (a: number, b: number) => a + b;\n",
			wantNodes: []string{"test.add"},
		},
		{
			name:      "class with method",
			source:    "class Animal {\n  speak(): void {}\n}\n",
			wantNodes: []string{"test.Animal", "test.Animal.speak"},
		},
		{
			name:      "class field arrow method",
			source:    "class Foo {\n  bar = () => {};\n}\n",
			wantNodes: []string{"test.Foo", "test.Foo.bar"},
		},
		{
			name:      "class extends edge",
			source:    "class Dog extends Animal {}\n",
			wantEdges: []string{"test.Dog->Animal (inherits)"},
		},
		{
			name:      "call expression edge",
			source:    "function main() { helper(); }\n",
			wantEdges: []string{"test.main->helper (calls)"},
		},
		{
			name:      "decorator on class",
			source:    "@Injectable()\nclass Service {}\n",
			wantEdges: []string{"test.Service->Injectable (decorated_by)"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := extractTypeScript(tt.source, "test.ts")
			if err != nil {
				t.Fatalf("extractTypeScript error: %v", err)
			}

			qnames := map[string]bool{}
			for _, n := range result.Nodes {
				qnames[n.QualifiedName] = true
			}
			for _, wn := range tt.wantNodes {
				if !qnames[wn] {
					t.Errorf("missing node %q; got: %v", wn, nodeNames(result))
				}
			}

			edgeSet := map[string]bool{}
			for _, e := range result.Edges {
				edgeSet[e.SourceQualifiedName+"->"+e.TargetName+" ("+e.Kind+")"] = true
			}
			for _, we := range tt.wantEdges {
				if !edgeSet[we] {
					t.Errorf("missing edge %q; got: %v", we, edgeKeys(result))
				}
			}
		})
	}
}

func nodeNames(result *ParseResult) []string {
	out := make([]string, 0, len(result.Nodes))
	for _, n := range result.Nodes {
		out = append(out, n.QualifiedName)
	}
	return out
}
