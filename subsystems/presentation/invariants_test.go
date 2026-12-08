package presentation

import (
	"slices"
	"strings"
	"testing"

	"ofam.dev/o-mmd/subsystems/diagrams"
	"ofam.dev/o-mmd/subsystems/values"
	"ofam.dev/ochazuke/core"
	"ofam.dev/ochazuke/ui"
)

func TestUniversalPropertyParity(t *testing.T) {
	definitions := defaults(t)
	nodeA := diagrams.NewEntity(localRef(diagrams.KindNode, "a"), []values.Property{
		values.NewProperty("label", "Alpha", "text"),
		values.NewProperty("shape", "rect", "enum"),
		values.NewProperty("owner", "platform", "text"),
	}, nil, values.Lineage{})
	nodeB := diagrams.NewEntity(localRef(diagrams.KindNode, "b"), []values.Property{
		values.NewProperty("label", "Beta", "text"),
	}, nil, values.Lineage{})
	edge := diagrams.NewEntity(localRef(diagrams.KindEdge, "e1"), []values.Property{
		values.NewProperty("from", nodeA.Ref(), "ref"),
		values.NewProperty("to", nodeB.Ref(), "ref"),
		values.NewProperty("label", "calls", "text"),
		values.NewProperty("kind", "arrow", "enum"),
	}, nil, values.Lineage{})
	group := diagrams.NewEntity(localRef(diagrams.KindGroup, "g1"), []values.Property{
		values.NewProperty("label", "Cluster", "text"),
		values.NewProperty("nodeIDs", []values.Ref{nodeA.Ref(), nodeB.Ref()}, "refs"),
	}, nil, values.Lineage{})
	root := diagrams.NewLevel(values.Path{}, []diagrams.Entity{nodeA, nodeB, edge, group})
	graph := diagrams.NewDiagram(root, []values.Property{
		values.NewProperty("dialect", "flowchart", "enum"),
		values.NewProperty("direction", "LR", "enum"),
	}).WithDefinitions(definitions.Values())
	snapshot := testSnapshot(graph, values.Path{}, definitions, "canvas", values.Ref{}, 100, nil)

	targets := []struct {
		name     string
		ref      values.Ref
		wantKeys []string
	}{
		{"node", nodeA.Ref(), []string{"id", "label", "shape", "class", "owner"}},
		{"edge", edge.Ref(), []string{"id", "from", "to", "label", "kind"}},
		{"group", group.Ref(), []string{"id", "label", "direction", "nodeIDs"}},
		{"diagram", localRef(diagrams.KindDiagram, "diagram"), []string{"id", "dialect", "direction"}},
		{"setting", localRef("setting", "theme"), []string{"id", "value"}},
	}

	for _, tc := range targets {
		t.Run(tc.name, func(t *testing.T) {
			props := PropertiesFor(snapshot, tc.ref)
			rows := props.Rows()
			keys := make([]string, 0, len(rows))
			for _, row := range rows {
				keys = append(keys, row.Key())
			}
			for _, want := range tc.wantKeys {
				if !slices.Contains(keys, want) {
					t.Errorf("%s missing property %q in rows %v", tc.name, want, keys)
				}
			}
			formNode := props.Compose(ui.ViewNode{ID: "form", Kind: ui.KindForm})
			fields, _ := formNode.Props["fields"].([]core.ParamSpec)
			if len(fields) != len(rows) {
				t.Errorf("%s form exposed %d fields, want all %d rows", tc.name, len(fields), len(rows))
			}
			tableNode := props.Compose(ui.ViewNode{ID: "table", Kind: ui.KindTable})
			tableRows, _ := tableNode.Props["rows"].([][]string)
			if len(tableRows) != len(rows) {
				t.Errorf("%s table exposed %d rows, want all %d rows", tc.name, len(tableRows), len(rows))
			}
		})
	}
}

func TestNativeTrailsAndOptOuts(t *testing.T) {
	definitions := defaults(t)
	graph, path := nestedGraph(definitions, "Long System Name", "Long Container Name", "Long Component Name", "Leaf", "Detail")
	for _, placement := range []string{ui.TrailHeader, ui.TrailTitle, ui.TrailOff} {
		t.Run(placement, func(t *testing.T) {
			configured, err := definitions.WithSettings(map[string]any{"trail.placement": placement})
			if err != nil {
				t.Fatal(err)
			}
			snapshot := testSnapshot(graph, path, configured, "canvas", values.Ref{}, 36, nil)
			root := View(snapshot)
			trail := ui.TrailAt(root, "canvas")
			if len(trail) != 5 || trail[0].Label != "Root" || trail[4].Label != "Leaf" {
				t.Fatalf("unexpected trail: %#v", trail)
			}
			renderer := ui.NewRenderer(1)
			renderer.Trail = snapshot.TrailOptions()
			frame, _ := renderer.Render(root, snapshot.Native().Theme(), "canvas", 36, 24)
			if placement == ui.TrailOff {
				if strings.Contains(frame.ANSI, "Leaf") {
					t.Errorf("trail.placement=off still rendered breadcrumb:\n%s", frame.ANSI)
				}
				return
			}
			if !strings.Contains(frame.ANSI, "Root") || !strings.Contains(frame.ANSI, "…") || !strings.Contains(frame.ANSI, "Leaf") {
				t.Errorf("trail.placement=%s failed middle-elision:\n%s", placement, frame.ANSI)
			}
		})
	}
}
