package domain_test

import (
	"slices"
	"testing"

	"ofam.dev/o-mmd/domain"
)

func TestDiagnosticsTraverseInvalidImportedGraphs(t *testing.T) {
	graph := &domain.GraphData{
		Order: []string{"cycle", "leaf"},
		Nodes: map[string]domain.NodeData{
			"leaf": {ID: "leaf"},
		},
		Edges: []domain.EdgeData{
			{ID: "duplicate", From: "leaf", To: "missing"},
			{ID: "duplicate", From: "leaf", To: "leaf"},
		},
	}
	graph.Nodes["cycle"] = domain.NodeData{ID: "cycle", Label: "Cycle", Children: graph}
	d := domain.FromData(domain.DiagramData{Root: domain.GraphData{Nodes: map[string]domain.NodeData{
		"inner": {ID: "inner", Label: "Inner", Children: graph},
	}}})
	if !d.Root().Valid() || d.Valid() {
		t.Fatal("local and whole-diagram validity should follow their scopes")
	}
	diagnostics := d.Diagnostics()
	for _, code := range []string{"empty-node-label", "dangling-edge", "duplicate-edge-id", "child-cycle"} {
		if !slices.ContainsFunc(diagnostics, func(diag domain.Diagnostic) bool {
			return diag.Code == code && diag.Path.Equal(domain.NewZoomPath("inner"))
		}) {
			t.Fatalf("missing %q diagnostic at /inner: %#v", code, diagnostics)
		}
	}
	if len(d.Outline()) != 3 {
		t.Fatal("outline did not stop at recursive graph reference")
	}
	snapshot := d.Data()
	inner := snapshot.Root.Nodes["inner"].Children
	if inner.Nodes["cycle"].Children != inner {
		t.Fatal("copy did not preserve imported cycle for inspection")
	}
}
