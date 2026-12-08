package formats_test

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"ofam.dev/o-mmd/subsystems/diagrams"
	"ofam.dev/o-mmd/subsystems/formats"
	"ofam.dev/o-mmd/subsystems/values"
)

func definition(kind, id string, fields map[string]any) values.Definition {
	props := make([]values.Property, 0, len(fields))
	for key, value := range fields {
		props = append(props, values.NewProperty(key, value, ""))
	}
	return values.NewDefinition(values.NewRef(kind, id, values.Path{}), props)
}

func grammar(t *testing.T) values.Definitions {
	t.Helper()
	const syntax = `[["shape","rect",{"open":"[","close":"]"}],
["shape","rounded",{"open":"(","close":")"}],
["shape","stadium",{"open":"([","close":"])"}],
["shape","diamond",{"open":"{","close":"}"}],
["shape","cylinder",{"open":"[(","close":")]"}],
["shape","subroutine",{"open":"[[","close":"]]"}],
["shape","circle",{"open":"((","close":"))"}],
["shape","hexagon",{"open":"{{","close":"}}"}],
["edge-kind","arrow",{"token":"-->","labeledPrefix":"-->|","labeledSuffix":"|","inlinePrefix":"--","inlineSuffix":"-->"}],
["edge-kind","dotted",{"token":"-.->","labeledPrefix":"-.->|","labeledSuffix":"|","inlinePrefix":"-.","inlineSuffix":".->"}],
["edge-kind","thick",{"token":"==>","labeledPrefix":"==>|","labeledSuffix":"|","inlinePrefix":"==","inlineSuffix":"==>"}],
["edge-kind","open",{"token":"---","labeledPrefix":"---|","labeledSuffix":"|","inlinePrefix":"--","inlineSuffix":"---"}],
["edge-kind","bidirectional",{"token":"<-->","labeledPrefix":"<-->|","labeledSuffix":"|"}],
["dialect","flowchart",{"header":"flowchart","aliases":["graph"],"directions":["TD","LR","BT","RL"],"defaultDirection":"TD"}],
["directive","zoom-begin",{"token":"@zoom-begin","handler":"zoom-begin"}],
["directive","zoom-end",{"token":"@zoom-end","handler":"zoom-end"}],
["directive","zoom-file",{"token":"@zoom-file","handler":"zoom-file"}],
["directive","prop",{"token":"@prop","handler":"prop"}]]`
	var rows [][3]json.RawMessage
	if err := json.Unmarshal([]byte(syntax), &rows); err != nil {
		t.Fatal(err)
	}
	entries := make([]values.Definition, 0, len(rows))
	for _, row := range rows {
		var kind, id string
		var props map[string]any
		if err := json.Unmarshal(row[0], &kind); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(row[1], &id); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(row[2], &props); err != nil {
			t.Fatal(err)
		}
		entries = append(entries, definition(kind, id, props))
	}
	return values.NewDefinitions(entries)
}

func target(key string, defs values.Definitions) values.Format {
	return values.NewFormat(key, definition("format", key, map[string]any{"codec": key, "grammar": defs}))
}

func unit(path, key, content string, defs values.Definitions) values.Source {
	return values.NewSource(values.NewLocation("file", path, path), target(key, defs), []byte(content))
}

func decode(t *testing.T, source values.Source, defs values.Definitions) formats.ParseResult {
	t.Helper()
	result := formats.Decode(values.NewSources(source, nil, nil), defs)
	if !result.OK() {
		t.Fatalf("decode %s: %v", source.Location().Key(), messages(result.Diagnostics()))
	}
	return result
}

func messages(diagnostics []values.Diagnostic) []string {
	var out []string
	for _, finding := range diagnostics {
		out = append(out, finding.Message())
	}
	return out
}

func TestMermaidShapesEdgesSubgraphAndClasses(t *testing.T) {
	const source = `graph TB
  nRect["Rect [1]"]:::app
  nRound(Rounded Label)
  nStad(["Stadium (Data)"])
  nDiam{"Decision?"}
  nCyl[("Postgres DB")]
  nSub[["Subroutine"]]
  nCirc(("Circle"))
  nHex{{"Hexagon"}}

  subgraph core ["Core Pipeline"]
    direction LR
    S1["Ingest"] --> S2["Transform"] --> S3["Emit"]
  end

  nRect -->|pipe arrow| nRound
  nRound -- inline arrow --> nStad
  nStad -. inline dotted .-> nDiam
  nDiam == inline thick ==> nCyl
  nCyl ---|open link| nSub
  nSub <-->|both ways| nCirc
  nCirc -.->|pipe dotted| nHex
  nHex ==>|pipe thick| S1

  classDef app fill:#1e3a8a,stroke:#60a5fa,stroke-width:2px,color:#ffffff
  classDef biz fill:#fef3c7,stroke:#d97706,stroke-width:2px,stroke-dasharray:5 5,color:#78350f
  class nRound,nDiam biz
`
	defs := grammar(t)
	result := decode(t, unit("/all.mmd", "mmd", source, defs), defs)
	graph := result.Diagram()
	if string(graph.Direction()) != "TD" {
		t.Errorf("direction = %v", graph.Direction())
	}
	root := graph.Root()
	for _, want := range []struct{ id, shape, label, class string }{
		{"nRect", "rect", "Rect [1]", "app"}, {"nRound", "rounded", "Rounded Label", "biz"}, {"nStad", "stadium", "Stadium (Data)", ""},
		{"nDiam", "diamond", "Decision?", "biz"}, {"nCyl", "cylinder", "Postgres DB", ""}, {"nSub", "subroutine", "Subroutine", ""},
		{"nCirc", "circle", "Circle", ""}, {"nHex", "hexagon", "Hexagon", ""},
	} {
		node, ok := root.Node(want.id)
		if !ok || node.Shape() != want.shape || node.Label() != want.label || node.Class() != want.class {
			t.Errorf("%s: shape %q, label %q, class %q", want.id, node.Shape(), node.Label(), node.Class())
		}
	}
	group, ok := root.Group("core")
	if !ok || group.Label() != "Core Pipeline" || !slices.Equal(group.Members(), []string{"S1", "S2", "S3"}) {
		t.Errorf("core: %t, label %q, members %v", ok, group.Label(), group.Members())
	}
	edges := root.Edges()
	if len(edges) != 10 {
		t.Fatalf("edges: %d", len(edges))
	}
	for _, want := range []struct {
		index       int
		kind, label string
	}{
		{2, "arrow", "pipe arrow"}, {3, "arrow", "inline arrow"}, {4, "dotted", "inline dotted"},
		{5, "thick", "inline thick"}, {6, "open", "open link"}, {7, "bidirectional", "both ways"},
		{8, "dotted", "pipe dotted"}, {9, "thick", "pipe thick"},
	} {
		edge := edges[want.index]
		if edge.EdgeKind() != want.kind || edge.Label() != want.label {
			t.Errorf("edge %d: %q %q", want.index, edge.EdgeKind(), edge.Label())
		}
	}
	if len(graph.Classes()) != 2 {
		t.Errorf("classes: %v", graph.Classes())
	}
	requireCanonical(t, result, defs)
}

func TestMalformedMermaidKeepsValidNodesAndSource(t *testing.T) {
	const source = `flowchart INVALID
  A["Good Node"] --> B["Also Good"]
  C["Unterminated
  subgraph unclosed ["Open Group"]
    D[Inside]
  %% @zoom-end orphan
  %% @zoom-begin D
  %% flowchart TD
  %%   X[Partial Child]
`
	defs := grammar(t)
	path := values.NewLocation("file", "/bad.mmd", "./bad.mmd")
	input := []byte(source)
	result := formats.Decode(values.NewSources(values.NewSource(path, target("mmd", defs), input), nil, nil), defs)
	if result.OK() {
		t.Fatal("malformed source accepted")
	}
	for _, want := range []string{"invalid direction", "unterminated", "unexpected @zoom-end", "unclosed @zoom-begin", "unclosed subgraph"} {
		if !strings.Contains(strings.Join(messages(result.Diagnostics()), "\n"), want) {
			t.Errorf("missing %s in %v", want, messages(result.Diagnostics()))
		}
	}
	for _, id := range []string{"A", "D"} {
		if _, ok := result.Diagram().Root().Node(id); !ok {
			t.Errorf("lost intact node %s", id)
		}
	}
	input[0] = 'X'
	src := result.Source().Bytes()
	src[0] = 'Y'
	if string(result.Source().Bytes()) != source {
		t.Fatal("caller mutated Source")
	}
	findings := result.Diagnostics()
	first := findings[0]
	findings[0] = values.Diagnostic{}
	if got := result.Diagnostics()[0]; got != first || got.Span().Location() != path || got.Span().Start().Y != 1 {
		t.Fatalf("diagnostic not detached or source span lost: %v", got)
	}
}

func TestExistingExamplesRoundTrip(t *testing.T) {
	defs := grammar(t)
	for _, key := range []string{"mmd", "ommd"} {
		t.Run(key, func(t *testing.T) {
			raw, err := os.ReadFile("../../examples/c4-architecture." + key)
			if err != nil {
				t.Fatal(err)
			}
			result := decode(t, unit("/example."+key, key, string(raw), defs), defs)
			graph := result.Diagram()
			if _, ok := graph.Level(diagrams.Path("orders", "intake")); !ok {
				// The example must still carry three levels after migration.
				deepest := false
				for _, entity := range graph.Outline() {
					deepest = deepest || len(entity.Ref().Path().Segments()) >= 2
				}
				if !deepest {
					t.Fatal("three-level example collapsed")
				}
			}
			requireCanonical(t, result, defs)
		})
	}
}

func requireCanonical(t *testing.T, result formats.ParseResult, defs values.Definitions) {
	t.Helper()
	source := result.Source()
	first, err := formats.Encode(result.Diagram(), source.Format())
	if err != nil {
		t.Fatal(err)
	}
	second := decode(t, values.NewSource(source.Location(), source.Format(), first), defs)
	again, err := formats.Encode(second.Diagram(), source.Format())
	if err != nil || string(again) != string(first) {
		t.Fatalf("canonical output changed: %v\nfirst:\n%s\nagain:\n%s", err, first, again)
	}
}
