package formats_test

import (
	"fmt"
	"strings"
	"testing"

	"ofam.dev/o-mmd/subsystems/catalog"
	"ofam.dev/o-mmd/subsystems/diagrams"
	"ofam.dev/o-mmd/subsystems/formats"
	"ofam.dev/o-mmd/subsystems/values"
)

func TestMermaidEdgeOperatorsAndEditableLayoutRoundTrip(t *testing.T) {
	catalog, err := catalog.New(values.Location{}).Load()
	if err != nil {
		t.Fatal(err)
	}
	defs := catalog.Values()
	const input = `flowchart LR
  A -->|relationship| B
  A --> B
  e2[Same id as an edge]
%% @prop e2 from=A note=node-data to=B
%% @zoom-begin B
%% flowchart LR
%%   C --> D
%% @zoom-end B
`
	rootID := values.NewRef(diagrams.KindEdge, "e1", values.Path{})
	childID := values.NewRef(diagrams.KindEdge, "e1", diagrams.Path("B"))
	for line, tokens := range map[string]map[string]string{
		"solid":  {"end": "-->", "none": "---", "both": "<-->", "start": "-->"},
		"dotted": {"end": "-.->", "none": "-.-", "both": "<-.->", "start": "-.->"},
		"thick":  {"end": "==>", "none": "===", "both": "<==>", "start": "==>"},
	} {
		for arrows, token := range tokens {
			t.Run(line+"/"+arrows, func(t *testing.T) {
				base := decode(t, unit("/diagram.mmd", "mmd", input, defs), defs).Diagram()
				rootProps := map[string]any{"id": "e2", "lineStyle": line, "arrows": arrows,
					"fromSide": "top", "toSide": "left", "fromOffset": -3, "toOffset": 4, "bendOffset": -8,
					"refKind": "custom-value"}
				// Moving the parallel identity first exercises generated ID
				// collisions when a custom ID matches the next input ordinal.
				base = changeEdge(t, base, values.NewRef(diagrams.KindEdge, "e2", values.Path{}), map[string]any{"id": "parallel"})
				base = changeEdge(t, base, rootID, rootProps)
				base = changeEdge(t, base, childID, map[string]any{"arrows": "start", "bendOffset": 6})
				for _, kind := range []string{"mmd", "ommd"} {
					encoded, err := formats.Encode(base, target(kind, defs))
					if err != nil {
						t.Fatal(err)
					}
					if kind == "mmd" {
						from, to := "A", "B"
						if arrows == "start" {
							from, to = to, from
							if !strings.Contains(string(encoded), "%% @prop e2 arrows=start from=A to=B") {
								t.Fatalf("missing logical reversal metadata: %s", encoded)
							}
						}
						want := fmt.Sprintf("  %s %s|relationship| %s\n", from, token, to)
						if !strings.Contains(string(encoded), want) {
							t.Fatalf("missing Mermaid link %q in %s", want, encoded)
						}
					}
					decoded := decode(t, unit("/diagram."+kind, kind, string(encoded), defs), defs)
					root := decoded.Diagram().Root()
					edge, ok := root.Edge("e2")
					if !ok || edge.FromID() != "A" || edge.ToID() != "B" || edge.Label() != "relationship" {
						t.Fatalf("lost logical identity, endpoints or label: %v (%t)", edge, ok)
					}
					assertProperties(t, edge, rootProps)
					peer, ok := root.Edge("parallel")
					if !ok || peer.FromID() != "A" || peer.ToID() != "B" {
						t.Fatalf("parallel identity lost: %v (%t)", peer, ok)
					}
					node, _ := root.Node("e2")
					assertProperties(t, node, map[string]any{"note": "node-data"})
					child, _ := decoded.Diagram().Level(diagrams.Path("B"))
					inner, _ := child.Edge("e1")
					assertProperties(t, inner, map[string]any{"arrows": "start", "bendOffset": 6})
					if inner.FromID() != "C" || inner.ToID() != "D" {
						t.Fatalf("nested edge reversal lost: %v", inner)
					}
					requireCanonical(t, decoded, defs)
				}
			})
		}
	}
}

func TestEdgeAppearanceChangesUseOneTransaction(t *testing.T) {
	catalog, err := catalog.New(values.Location{}).Load()
	if err != nil {
		t.Fatal(err)
	}
	defs := catalog.Values()
	diagram := decode(t, unit("/edge.mmd", "mmd", "flowchart LR\nA --> B\n", defs), defs).Diagram()
	ref := values.NewRef(diagrams.KindEdge, "e1", values.Path{})
	for _, step := range []struct {
		change, want map[string]any
	}{
		{map[string]any{"kind": "dotted"}, map[string]any{"kind": "dotted", "lineStyle": "dotted", "arrows": "end"}},
		{map[string]any{"arrows": "both"}, map[string]any{"kind": "bidirectional", "lineStyle": "dotted", "arrows": "both"}},
		{map[string]any{"lineStyle": "thick"}, map[string]any{"kind": "bidirectional", "lineStyle": "thick", "arrows": "both"}},
		{map[string]any{"arrows": "start"}, map[string]any{"kind": "thick", "lineStyle": "thick", "arrows": "start"}},
		{map[string]any{"kind": "open"}, map[string]any{"kind": "open", "lineStyle": "solid", "arrows": "none"}},
		{map[string]any{"arrows": "end"}, map[string]any{"kind": "arrow", "lineStyle": "solid", "arrows": "end"}},
	} {
		diagram = changeEdge(t, diagram, ref, step.change)
		edge, _ := diagram.Root().Edge("e1")
		assertProperties(t, edge, step.want)
	}
}

func changeEdge(t *testing.T, diagram diagrams.Diagram, ref values.Ref, patch map[string]any) diagrams.Diagram {
	t.Helper()
	properties := make([]values.Property, 0, len(patch))
	for key, value := range patch {
		properties = append(properties, values.NewProperty(key, value, ""))
	}
	next, err := diagrams.NewTransaction(diagram).Commit(values.NewChange("edit", ref, properties))
	if err != nil {
		t.Fatal(err)
	}
	return next
}

func assertProperties(t *testing.T, entity diagrams.Entity, want map[string]any) {
	t.Helper()
	for key, value := range want {
		if prop, ok := entity.Property(key); !ok || prop.Value() != value {
			t.Errorf("%v property %s = %v (%t), want %v", entity.Ref(), key, prop.Value(), ok, value)
		}
	}
}
