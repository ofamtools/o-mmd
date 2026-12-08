package diagrams_test

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"ofam.dev/o-mmd/subsystems/diagrams"
	"ofam.dev/o-mmd/subsystems/values"
)

func property(key string, value any) values.Property { return values.NewProperty(key, value, "") }

func ref(kind, id string, path values.Path) values.Ref { return values.NewRef(kind, id, path) }

func entity(kind, id string, properties ...values.Property) diagrams.Entity {
	return diagrams.NewEntity(ref(kind, id, values.Path{}), properties, nil, values.Lineage{})
}

func node(id string, child ...diagrams.Level) diagrams.Entity {
	var level *diagrams.Level
	if len(child) != 0 {
		level = &child[0]
	}
	return diagrams.NewEntity(ref(diagrams.KindNode, id, values.Path{}),
		[]values.Property{property("id", id), property("label", id)}, level, values.Lineage{})
}

func edge(id, from, to, label string) diagrams.Entity {
	return entity(diagrams.KindEdge, id, property("from", from), property("to", to), property("label", label))
}

func group(id string, members ...string) diagrams.Entity {
	return entity(diagrams.KindGroup, id, property("label", id), property("nodeIDs", members))
}

func level(entities ...diagrams.Entity) diagrams.Level {
	return diagrams.NewLevel(values.Path{}, entities)
}

func model(entities ...diagrams.Entity) diagrams.Diagram {
	return diagrams.NewDiagram(level(entities...), nil)
}

func rootRef(d diagrams.Diagram, kind, id string) values.Ref {
	return ref(kind, id, d.Root().Path())
}

func apply(t *testing.T, d diagrams.Diagram, verb string, target values.Ref, props ...values.Property) diagrams.Diagram {
	t.Helper()
	next, err := diagrams.Apply(d, values.NewChange(verb, target, props))
	if err != nil {
		t.Fatal(err)
	}
	return next
}

func at(t *testing.T, d diagrams.Diagram, path values.Path) diagrams.Level {
	t.Helper()
	l, ok := d.Level(path)
	if !ok {
		t.Fatalf("missing level %+v", path.Segments())
	}
	return l
}

func inspected(t *testing.T, d diagrams.Diagram, r values.Ref) diagrams.Entity {
	t.Helper()
	e, ok := diagrams.Inspect(d, r)
	if !ok {
		t.Fatalf("missing %s %q at %+v", r.Kind(), r.ID(), r.Path().Segments())
	}
	return e
}

func value(t *testing.T, e diagrams.Entity, key string) any {
	t.Helper()
	p, ok := e.Property(key)
	if !ok {
		t.Fatalf("missing property %q on %s %q", key, e.Kind(), e.ID())
	}
	return p.Value()
}

func TestSnapshotIsolationAndIndependentBranches(t *testing.T) {
	child := level(node("decode"))
	owner := map[string]any{"team": []string{"old"}}
	props := []values.Property{property("id", "orders"), property("owner", owner)}
	input := []diagrams.Entity{diagrams.NewEntity(ref(diagrams.KindNode, "orders", values.Path{}), props, &child, values.Lineage{})}
	original := model(input...)
	path := diagrams.Path("orders")
	before := at(t, original, path)
	decode := ref(diagrams.KindNode, "decode", path)
	orders := rootRef(original, diagrams.KindNode, "orders")
	owner["team"].([]string)[0] = "mutated input"
	props[0] = property("id", "mutated props")
	child = level(node("new"))
	input[0] = node("mutated node")
	value(t, inspected(t, original, orders), "owner").(map[string]any)["team"].([]string)[0] = "mutated output"
	returned := original.Root().Entities()
	returned[0] = node("mutated entities")
	path.Segments()[0] = values.Segment{}

	first := apply(t, original, "edit", decode, property("label", "Decode JSON"))
	branch := apply(t, original, "edit", decode, property("label", "Decode XML"))
	if len(before.Nodes()) != 1 || before.Nodes()[0].Label() != "decode" ||
		inspected(t, first, decode).Label() != "Decode JSON" || inspected(t, branch, decode).Label() != "Decode XML" {
		t.Fatal("independent graph branches or an earlier level changed")
	}
	if got := value(t, inspected(t, original, orders), "owner").(map[string]any)["team"]; !reflect.DeepEqual(got, []string{"old"}) {
		t.Fatalf("property aliased mutable memory: %v", got)
	}
}

func TestEditablePropertiesAndRenameTransfer(t *testing.T) {
	child := level(node("nested"))
	d := model(node("container", child), node("peer"), edge("edge", "peer", "container", ""),
		group("group", "container", "peer"))
	container := rootRef(d, diagrams.KindNode, "container")
	nested := ref(diagrams.KindNode, "nested", diagrams.Path("container"))
	rel := rootRef(d, diagrams.KindRelation, "link")
	d = apply(t, d, "add", rel, property("from", container), property("to", nested), property("depth", 2))
	_, failed, err := diagrams.NewTransaction(d).CommitWithTransfer(values.NewChange("edit", container,
		[]values.Property{property("id", "peer"), property("label", "must not commit")}))
	if err == nil || !failed.Empty() || inspected(t, d, container).Label() != "container" {
		t.Fatal("collision did not roll back the whole property batch")
	}

	next, move, err := diagrams.NewTransaction(d).CommitWithTransfer(values.NewChange("edit", container,
		[]values.Property{property("id", "renamed"), property("label", "Renamed"), property("childLink", "relative.mmd"), property("flags", []bool{true})}))
	if err != nil {
		t.Fatal(err)
	}
	renamed := move.Ref(container)
	if renamed.ID() != "renamed" || move.Path(nested.Path()) != diagrams.Path("renamed") ||
		move.Selection(values.NewSelection(nested.Path(), &nested)).Path() != diagrams.Path("renamed") {
		t.Fatal("transfer did not rebase selection and source scopes")
	}
	if renamedNode := inspected(t, next, renamed); renamedNode.ChildLink() != "relative.mmd" || !renamedNode.HasChildren() {
		t.Fatal("rename lost the linked source")
	}
	wired := inspected(t, next, rootRef(d, diagrams.KindEdge, "edge"))
	members := inspected(t, next, rootRef(d, diagrams.KindGroup, "group")).Members()
	if wired.ToID() != renamed.ID() || !slices.Equal(members, []string{"renamed", "peer"}) {
		t.Fatal("rename did not atomically update legacy edge and group references")
	}
	relation := inspected(t, next, rel)
	if value(t, relation, "from") != renamed || value(t, relation, "to") != move.Ref(nested) {
		t.Fatal("rename did not atomically update typed relation scopes")
	}
	next = apply(t, next, "edit", next.Ref(), property("direction", "BT"), property("title", "Identity"))
	childLevel := at(t, next, diagrams.Path("renamed"))
	next = apply(t, next, "edit", childLevel.Ref(), property("direction", "LR"), property("note", 5))
	if at(t, next, diagrams.Path("renamed")).Direction() != diagrams.DirLR || next.Root().Direction() != diagrams.DirBT {
		t.Fatal("level override or diagram inheritance was lost")
	}
}

func TestCatalogSchemaStyleAndLineage(t *testing.T) {
	catalog := values.NewDefinitions([]values.Definition{
		values.NewDefinition(diagrams.SchemaRef("node", "id"), []values.Property{property("editor", "text")}),
		values.NewDefinition(diagrams.SchemaRef("node", "enabled"), []values.Property{property("editor", "bool"), property("default", true)}),
		values.NewDefinition(diagrams.SchemaRef("node", "shape"), []values.Property{property("editor", "enum")}),
		values.NewDefinition(ref("dialect", "test", values.Path{}), []values.Property{property("defaultDirection", "BT"), property("directions", []string{"BT", "RL"})}),
		values.NewDefinition(ref("shape", "first", values.Path{}), nil),
		values.NewDefinition(ref("style", "base", values.Path{}), []values.Property{property("defaultShape", "first"), property("tone", "muted")}),
	})
	d := model(node("one"), node("two"), node("three")).WithDefinitions(catalog)
	style := rootRef(d, diagrams.KindStyle, "base")
	one := rootRef(d, diagrams.KindNode, "one")
	two := rootRef(d, diagrams.KindNode, "two")
	three := rootRef(d, diagrams.KindNode, "three")
	d = apply(t, d, "edit", one, property("class", style), property("manual", map[string]int{"a": 2}))
	d = apply(t, d, "edit", d.Root().Ref(), property("lineage", values.NewLineage(map[int][]values.Ref{0: {two, three}})))
	view := inspected(t, d, one)
	if p, found := view.Property("enabled"); !found || p.Editor() != "bool" || p.Value() != true {
		t.Fatal("catalog field order, editor or default was lost")
	}
	if props := view.Properties(); len(props) < 3 || props[0].Key() != "id" || props[1].Key() != "enabled" || props[2].Key() != "shape" {
		t.Fatal("declared cells should precede extras")
	}
	if d.Direction() != diagrams.DirBT || view.Shape() != "first" || value(t, view, "class") != style {
		t.Fatal("definition did not supply inherited defaults")
	}
	if _, unique := view.Lineage().Nearest(diagrams.KindNode); unique || len(view.Lineage().Outgoing()[1]) != 2 {
		t.Fatal("lineage dropped same-depth ties")
	}
	d = apply(t, d, "edit", one, property("peer", three))
	if nearest, unique := inspected(t, d, one).Lineage().Nearest(diagrams.KindNode); !unique || nearest != three {
		t.Fatal("direct relation did not win over inherited ties")
	}
	d = apply(t, d, "edit", style, property("name", "local"), property("tone", "notice"))
	if got := inspected(t, d, one).Class(); got != "local" {
		t.Fatalf("style rename left stale assignment: %q", got)
	}
	local, ok := d.Root().Class("local")
	if !ok || len(local.Properties()) == 0 || len(d.Classes()) != 1 {
		t.Fatal("local style override did not publish through level")
	}
}

func TestDiagnosticsTraverseMalformedLevels(t *testing.T) {
	invalid := level(entity(diagrams.KindNode, "one"),
		edge("duplicate", "one", "unknown", ""), edge("duplicate", "one", "one", ""),
		group("bad", "missing"))
	d := model(node("inner", invalid), node("peer"))
	if !d.Root().Valid() || d.Valid() {
		t.Fatal("local and whole-graph validity lost their scope")
	}
	for _, code := range []string{"empty-node-label", "dangling-edge", "duplicate-edge-id", "dangling-group-member"} {
		found := slices.ContainsFunc(diagrams.Validate(d), func(got values.Diagnostic) bool {
			return strings.HasPrefix(got.Message(), code+":") && got.Span().Location().Origin() == "/inner"
		})
		if !found {
			t.Fatalf("missing %q diagnostic", code)
		}
	}
}

func TestBatchAndGeneratedIdentityPublishTogether(t *testing.T) {
	d := model(node("source"))
	nodeRef := rootRef(d, diagrams.KindNode, "new")
	edgeRef := rootRef(d, diagrams.KindEdge, "")
	addNode := values.NewChange("add", nodeRef, []values.Property{property("label", "New")})
	newEdge := func(endpoint values.Ref) values.Change {
		return values.NewChange("add", edgeRef, []values.Property{property("from", rootRef(d, diagrams.KindNode, "source")), property("to", endpoint)})
	}
	batch := func(wire values.Change) values.Change {
		return values.NewChange("batch", d.Ref(), []values.Property{property("changes", []values.Change{addNode, wire})})
	}
	txn := diagrams.NewTransaction(d)
	rejected, transfer, err := txn.CommitWithTransfer(batch(newEdge(rootRef(d, diagrams.KindNode, "missing"))))
	if err == nil || !transfer.Empty() || len(rejected.Root().Nodes()) != 1 || len(rejected.Root().Edges()) != 0 {
		t.Fatal("failed batch published an intermediate graph or identity")
	}
	next, transfer, err := txn.CommitWithTransfer(batch(newEdge(nodeRef)))
	if err != nil {
		t.Fatal(err)
	}
	created := transfer.Ref(edgeRef)
	if created.ID() != "e1" || inspected(t, next, created).ToID() != nodeRef.ID() || len(next.Root().Nodes()) != 2 {
		t.Fatal("successful batch did not publish both changes and the allocated edge ID")
	}
}
