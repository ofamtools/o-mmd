package domain_test

import (
	"reflect"
	"slices"
	"testing"

	"ofam.dev/o-mmd/domain"
)

type editResult struct {
	diagram domain.Diagram
	change  domain.ChangeSet
	err     error
}

func result(diagram domain.Diagram, change domain.ChangeSet, err error) editResult {
	return editResult{diagram: diagram, change: change, err: err}
}

func applied(t *testing.T, edit editResult) domain.Diagram {
	t.Helper()
	if edit.err != nil {
		t.Fatal(edit.err)
	}
	return edit.diagram
}

func at(t *testing.T, diagram domain.Diagram, path domain.ZoomPath) domain.Level {
	t.Helper()
	level, err := diagram.Level(path)
	if err != nil {
		t.Fatal(err)
	}
	return level
}

func nodeAt(t *testing.T, level domain.Level, id string) domain.Node {
	t.Helper()
	node, ok := level.Node(id)
	if !ok {
		t.Fatalf("missing node %q at %s", id, level.Path())
	}
	return node
}

func TestSnapshotIsolation(t *testing.T) {
	input := domain.SampleC4().Data()
	d := domain.FromData(input)
	original := d.Data()

	ordersPath := domain.NewZoomPath("orders")
	intakePath := ordersPath.Child("intake")
	intake := at(t, d, intakePath)
	source := nodeAt(t, d.Root(), "orders")
	input.Props["title"] = "changed by caller"
	input.Root.Nodes["orders"].Props["c4Role"] = "changed by caller"
	delete(input.Root.Nodes["orders"].Children.Nodes, "intake")
	delete(input.Classes, "app")
	input.Root.Order[0] = "changed by caller"

	export := d.Data()
	export.Root.Nodes["orders"].Children.Groups[0].NodeIDs[0] = "changed by caller"
	export.Root.Nodes["orders"].Children.Edges[0].From = "changed by caller"
	source.Data().Children.Order[0] = "changed by caller"
	source.Data().Props["c4Role"] = "changed by caller"
	intake.Path().Segments()[0] = "changed by caller"
	intake.Breadcrumbs()[1].Path.Segments()[0] = "changed by caller"

	payload := domain.NodeData{ID: "trace", Label: "Trace", Props: map[string]string{"owner": "ops"}}
	next := applied(t, result(d.AddNode(intakePath, payload)))
	payload.Props["owner"] = "changed by caller"
	next = applied(t, result(next.SetNodeProp(intakePath, "decode", "label", "Decode JSON")))
	branch := applied(t, result(d.SetNodeProp(intakePath, "decode", "label", "Decode XML")))
	if got := nodeAt(t, at(t, next, intakePath), "decode").Label(); got != "Decode JSON" {
		t.Fatalf("first branch label = %q", got)
	}
	if got := nodeAt(t, at(t, branch, intakePath), "decode").Label(); got != "Decode XML" {
		t.Fatalf("second branch label = %q", got)
	}
	if got, _ := nodeAt(t, at(t, next, intakePath), "trace").Prop("owner"); got != "ops" {
		t.Fatalf("new node aliases payload map: %q", got)
	}
	if got := nodeAt(t, intake, "decode").Label(); got != "Decode Request" {
		t.Fatalf("previous level view changed: %q", got)
	}
	if !reflect.DeepEqual(d.Data(), original) {
		t.Fatal("previous diagram changed")
	}
}

func TestEditablePropertiesAndRenaming(t *testing.T) {
	d := domain.SampleC4()
	root := domain.RootPath()
	path := root.Child("orders")
	d = applied(t, result(d.SetClass(domain.StyleClass{Name: "custom"})))
	d = applied(t, result(d.SetNodeProp(path, "intake", "aaa", "first custom property")))
	d = applied(t, result(d.SetNodeProp(path, "intake", "id", "receive")))
	d = applied(t, result(d.SetNodeProp(path, "receive", "label", "Receive Order")))
	d = applied(t, result(d.SetNodeProp(path, "receive", "shape", "rounded")))
	d = applied(t, result(d.SetNodeProp(path, "receive", "class", "custom")))
	d = applied(t, result(d.SetNodeProp(path, "receive", "childLink", "./intake.mmd")))
	level := at(t, d, path)
	node := nodeAt(t, level, "receive")
	for _, prop := range node.Properties() {
		if got, ok := node.Prop(prop.Key); got != prop.Value || !ok {
			t.Fatalf("node %q query = %q, %v; property value = %q", prop.Key, got, ok, prop.Value)
		}
	}
	assertProperties(t, node.Properties(), "id", "label", "shape", "class", "childLink", "aaa", "c4Role")
	if node.Properties()[2].Kind != "enum" || !slices.Contains(node.Properties()[2].Choices, "stadium") ||
		!slices.Contains(node.Properties()[3].Choices, "app") || !slices.Contains(node.Properties()[3].Choices, "custom") ||
		node.Properties()[4].Kind != "path" {
		t.Fatalf("node property kinds or choices = %#v", node.Properties())
	}
	if level.Nodes()[1].ID() != "receive" || node.Incoming()[0].ToID() != "receive" ||
		node.Outgoing()[0].FromID() != "receive" {
		t.Fatal("renaming did not update order and incident edges")
	}
	group, ok := node.Group()
	if !ok || !slices.Equal(group.Data().NodeIDs, []string{"receive", "dispatch"}) ||
		!group.Contains("receive") || group.Contains("intake") {
		t.Fatal("renaming did not update group membership")
	}
	if members := group.Members(); len(members) != 2 || members[0].ID() != "receive" || members[1].ID() != "dispatch" {
		t.Fatal("membership query did not follow the declared order")
	}
	if _, err := d.Level(path.Child("receive")); err != nil {
		t.Fatal(err)
	}

	d = applied(t, result(d.SetNodeProp(path, "receive", "aaa", "")))
	d = applied(t, result(d.SetEdgeProp(path, "ledger-write", "id", "write")))
	d = applied(t, result(d.SetEdgeProp(path, "write", "from", "receive")))
	d = applied(t, result(d.SetEdgeProp(path, "write", "to", "publisher")))
	d = applied(t, result(d.SetEdgeProp(path, "write", "label", "publish")))
	d = applied(t, result(d.SetEdgeProp(path, "write", "kind", "thick")))
	d = applied(t, result(d.SetEdgeProp(path, "write", "z", "edge property")))
	d = applied(t, result(d.SetEdgeProp(path, "write", "a", "another property")))
	level = at(t, d, path)
	edge, ok := level.Edge("write")
	if !ok || edge.FromID() != "receive" || edge.ToID() != "publisher" || edge.Label() != "publish" || edge.Kind() != "thick" {
		t.Fatalf("edited edge = %#v", edge.Data())
	}
	if !slices.Contains(edge.Properties()[4].Choices, "dotted") {
		t.Fatal("edge kind choices are missing registered kinds")
	}
	assertProperties(t, edge.Properties(), "id", "from", "to", "label", "kind", "a", "z")

	d = applied(t, result(d.SetGroupProp(path, "processing", "id", "routing")))
	d = applied(t, result(d.SetGroupProp(path, "routing", "label", "Routing")))
	d = applied(t, result(d.SetGroupProp(path, "routing", "direction", "BT")))
	d = applied(t, result(d.SetGroupProp(path, "routing", "z", "last")))
	d = applied(t, result(d.SetGroupProp(path, "routing", "a", "first")))
	group, ok = at(t, d, path).Group("routing")
	if !ok || group.Label() != "Routing" || group.Direction() != domain.DirBT {
		t.Fatalf("edited group = %#v", group.Data())
	}
	assertProperties(t, group.Properties(), "id", "label", "direction", "a", "z")

	d = applied(t, result(d.SetProp("dialect", "graph")))
	d = applied(t, result(d.SetProp("direction", "RL")))
	d = applied(t, result(d.SetProp("author", "ops")))
	assertProperties(t, d.Properties(), "dialect", "direction", "author", "description", "title")
	if d.Dialect() != "graph" || d.Root().Direction() != domain.DirRL || at(t, d, path).Direction() != domain.DirLR {
		t.Fatal("diagram direction did not preserve the child override")
	}
	d = applied(t, result(d.SetDirection(path, "")))
	if at(t, d, path).Direction() != domain.DirRL {
		t.Fatal("child direction did not inherit parent direction")
	}
	before := d.Data()
	failed := result(d.SetNodeProp(path, "receive", "id", "dispatch"))
	if failed.err == nil || !reflect.DeepEqual(before, failed.diagram.Data()) {
		t.Fatal("colliding rename must fail without changing the diagram")
	}
}

func assertProperties(t *testing.T, properties []domain.Property, want ...string) {
	t.Helper()
	keys := make([]string, 0, len(properties))
	for _, prop := range properties {
		keys = append(keys, prop.Key)
	}
	if !slices.Equal(keys, want) {
		t.Fatalf("property keys = %v; want %v", keys, want)
	}
}

func TestSampleAndRegistry(t *testing.T) {
	d := domain.SampleC4()
	if diagnostics := d.Diagnostics(); len(diagnostics) != 0 {
		t.Fatalf("sample diagnostics = %#v", diagnostics)
	}
	depthTwo := domain.NewZoomPath("orders", "intake")
	intake := at(t, d, depthTwo)
	if intake.Depth() != 2 || intake.Direction() != domain.DirTD || intake.NodeCount() < 3 {
		t.Fatalf("unexpected third level at %s", depthTwo)
	}
	if nodeAt(t, intake, "snapshot").Shape() != "stadium" || nodeAt(t, intake, "check").Shape() != "rect" {
		t.Fatal("sample does not distinguish data from business logic")
	}

	registry := domain.DefaultRegistry()
	for _, name := range []string{"app", "biz", "dat"} {
		cls, ok := d.Class(name)
		preset, found := registry.Preset(name)
		if !ok || !found || cls != preset {
			t.Fatalf("sample class %q does not use its preset", name)
		}
	}
	if registry.NextShape("hexagon") != "rect" || registry.NextEdgeKind("bidirectional") != "arrow" ||
		registry.NextPreset("dat") != "app" {
		t.Fatal("registry cycling does not wrap in declaration order")
	}
	dialect, ok := registry.Dialect("graph")
	if !ok || dialect.ID != "flowchart" {
		t.Fatalf("alias did not resolve: %#v", dialect)
	}
	dialect.Directions[0] = "changed by caller"
	registry.Dialects()[0].Aliases[0] = "changed by caller"
	registry.Shapes()[0].ID = "changed by caller"
	if spec, ok := registry.Dialect("graph"); !ok || spec.Directions[0] != domain.DirTD || registry.NextShape("") != "rect" {
		t.Fatal("query leaked mutable registry slices")
	}
	entries := d.Outline()
	if len(entries) != 12 || !entries[4].ParentPath.Equal(depthTwo) {
		t.Fatalf("outline does not traverse all levels in order: %#v", entries)
	}
}
