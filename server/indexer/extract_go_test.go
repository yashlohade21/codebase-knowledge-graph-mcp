package indexer

import (
	"testing"
)

func TestExtractGo(t *testing.T) {
	tests := []struct {
		name      string
		source    string
		wantNodes []string
		wantEdges []string
	}{
		{
			name:      "function declaration",
			source:    "package main\nfunc Foo() {}\n",
			wantNodes: []string{"test.Foo"},
		},
		{
			name:      "struct type",
			source:    "package main\ntype MyStruct struct{ X int }\n",
			wantNodes: []string{"test.MyStruct"},
		},
		{
			name:      "interface type",
			source:    "package main\ntype Reader interface{ Read() }\n",
			wantNodes: []string{"test.Reader"},
		},
		{
			name:      "method on struct",
			source:    "package main\ntype S struct{}\nfunc (s S) Do() {}\n",
			wantNodes: []string{"test.S", "test.S.Do"},
		},
		{
			name:      "call edge",
			source:    "package main\nfunc A() { B() }\nfunc B() {}\n",
			wantEdges: []string{"test.A->B (calls)"},
		},
		{
			name: "interface satisfaction edge",
			source: `package main
type Doer interface { Do() }
type Impl struct{}
func (i Impl) Do() {}
`,
			wantEdges: []string{"test.Impl->test.Doer (implements)"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := extractGo(tt.source, "test.go")
			if err != nil {
				t.Fatalf("extractGo error: %v", err)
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
