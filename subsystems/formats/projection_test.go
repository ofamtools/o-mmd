package formats_test

import (
	"strings"
	"testing"

	"ofam.dev/o-mmd/subsystems/diagrams"
	"ofam.dev/o-mmd/subsystems/formats"
	"ofam.dev/o-mmd/subsystems/values"
)

func TestExportPlansShareCanonicalProjectionAndDeliveryData(t *testing.T) {
	const source = `flowchart TD
  svcA["Service A"]:::app -->|events| svcB["Service B"]
  classDef app fill:#234,stroke:#321
%% @zoom-begin svcA
%% flowchart LR
%% worker["A Worker"] --> sub["Deep Sub"]
%% %% @zoom-begin sub
%% %% flowchart TD
%% %% leaf("Leaf Step")
%% %% @zoom-end sub
%% @zoom-end svcA
%% @zoom-begin svcB
%% flowchart TD
%% worker["B Worker"]
%% @zoom-end svcB
`
	defs := grammar(t)
	graph := decode(t, unit("/exports.mmd", "mmd", source, defs), defs).Diagram()
	format := target("mmd", defs)
	image := definition("delivery", "svg", map[string]any{"projection": "level", "driver": "o-mermaid", "format": format, "theme": "dark"})
	dest := values.NewLocation("file", "/out/diagram.svg", "diagram.svg")
	plan, err := formats.Project(graph, values.NewExport("", diagrams.Path("svcA"), dest, image))
	if err != nil {
		t.Fatal(err)
	}
	if plan.Driver() != "o-mermaid" || plan.Target().Destination() != dest || plan.Target().Definition().Ref() != image.Ref() {
		t.Fatal("renderer plan lost delivery metadata")
	}
	level := string(plan.Bytes())
	requireParts(t, level, []string{"flowchart LR", "worker", "classDef app", "boundary_out_e1"})
	if strings.Contains(level, "@zoom") || strings.Contains(level, "@prop") {
		t.Fatalf("plain current level contains tool directives:\n%s", level)
	}
	content := plan.Bytes()
	content[0] = 'X'
	if string(plan.Bytes()) != level {
		t.Fatal("delivery mutated plan bytes")
	}
	if _, err := formats.Project(graph, values.NewExport("", diagrams.Path("absent"), dest, image)); err == nil {
		t.Fatal("missing level accepted")
	}

	unlimited := project(t, graph, format, "flatten", 0)
	requireParts(t, unlimited, []string{`subgraph svcA ["Service A"]`, `subgraph sub ["Deep Sub"]`, `leaf("Leaf Step")`, `svcB_worker["B Worker"]`, "svcA -->|events| svcB"})
	limited := project(t, graph, format, "flatten", 1)
	if strings.Contains(limited, "subgraph sub") {
		t.Fatalf("depth-one plan expanded a second level:\n%s", limited)
	}
	requireParts(t, limited, []string{`sub["Deep Sub"]`})
	bundle := project(t, graph, format, "bundle", 0)
	requireParts(t, bundle, []string{"## Level 1: Root", "## Level 2: Root / Service A", "## Level 2: Root / Service B", "## Level 3: Root / Service A / Deep Sub"})
	if strings.Count(bundle, "```mermaid\n") != 4 || strings.Index(bundle, "Root / Service B") > strings.Index(bundle, "Root / Service A / Deep Sub") {
		t.Fatalf("incorrect breadth-first Markdown bundle:\n%s", bundle)
	}
	encoded := project(t, graph, target("ommd", defs), "encode", 0)
	requireParts(t, encoded, []string{`"direction": "TD"`, `"children"`})
}

func project(t *testing.T, graph diagrams.Diagram, format values.Format, projection string, depth int) string {
	t.Helper()
	target := values.NewExport("stream", values.Path{}, values.Location{}, definition("delivery", projection,
		map[string]any{"projection": projection, "format": format, "depth": depth}))
	plan, err := formats.Project(graph, target)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Driver() != "stream" {
		t.Fatalf("driver = %q", plan.Driver())
	}
	return string(plan.Bytes())
}

func requireParts(t *testing.T, got string, parts []string) {
	t.Helper()
	for _, part := range parts {
		if !strings.Contains(got, part) {
			t.Errorf("missing %q in:\n%s", part, got)
		}
	}
}
