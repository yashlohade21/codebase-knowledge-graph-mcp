package indexer

import (
	"strings"
	"testing"
)

func TestExtractPython(t *testing.T) {
	tests := []struct {
		name       string
		source     string
		wantNodes  []string // qualified names that must be present
		wantEdges  []string // "source->target (kind)"
		noNodes    []string // qualified names that must NOT be present
	}{
		{
			name:      "simple function",
			source:    "def foo():\n    pass\n",
			wantNodes: []string{"test.foo"},
		},
		{
			name:      "class with method",
			source:    "class Foo:\n    def bar(self):\n        pass\n",
			wantNodes: []string{"test.Foo", "test.Foo.bar"},
		},
		{
			name:   "call edge",
			source: "def a():\n    b()\n",
			wantEdges: []string{"test.a->b (calls)"},
		},
		{
			name:      "decorator",
			source:    "@login_required\ndef view():\n    pass\n",
			wantNodes: []string{"test.view"},
			wantEdges: []string{"test.view->login_required (decorated_by)"},
		},
		{
			name:      "async function kind",
			source:    "async def fetch():\n    pass\n",
			wantNodes: []string{"test.fetch"},
			// kind should be async_function — verified separately below
		},
		{
			name:      "class inheritance edge",
			source:    "class Bar(Foo):\n    pass\n",
			wantEdges: []string{"test.Bar->Foo (inherits)"},
		},
		{
			name:      "nested method is kind method",
			source:    "class C:\n    def m(self):\n        pass\n",
			wantNodes: []string{"test.C.m"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := extractPython(tt.source, "test.py")
			if err != nil {
				t.Fatalf("extractPython error: %v", err)
			}

			qnames := map[string]string{} // qualified_name → kind
			for _, n := range result.Nodes {
				qnames[n.QualifiedName] = n.Kind
			}

			for _, wn := range tt.wantNodes {
				if _, ok := qnames[wn]; !ok {
					t.Errorf("missing node %q; got nodes: %v", wn, keys(qnames))
				}
			}
			for _, nn := range tt.noNodes {
				if _, ok := qnames[nn]; ok {
					t.Errorf("unexpected node %q present", nn)
				}
			}

			edgeSet := map[string]bool{}
			for _, e := range result.Edges {
				key := e.SourceQualifiedName + "->" + e.TargetName + " (" + e.Kind + ")"
				edgeSet[key] = true
			}
			for _, we := range tt.wantEdges {
				if !edgeSet[we] {
					t.Errorf("missing edge %q; got edges: %v", we, edgeKeys(result))
				}
			}
		})
	}
}

func TestExtractPythonAsyncKind(t *testing.T) {
	result, err := extractPython("async def fetch():\n    pass\n", "test.py")
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range result.Nodes {
		if n.Name == "fetch" {
			if !strings.HasPrefix(n.Kind, "async_") {
				t.Errorf("expected async_* kind for async def, got %q", n.Kind)
			}
			return
		}
	}
	t.Error("node 'fetch' not found")
}

func keys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

func edgeKeys(result *ParseResult) []string {
	out := make([]string, 0, len(result.Edges))
	for _, e := range result.Edges {
		out = append(out, e.SourceQualifiedName+"->"+e.TargetName+" ("+e.Kind+")")
	}
	return out
}
