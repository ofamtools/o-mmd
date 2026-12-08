package diagrams_test

import (
	"slices"
	"testing"

	"ofam.dev/o-mmd/subsystems/diagrams"
	"ofam.dev/o-mmd/subsystems/values"
)

func TestNestAndPromotePreserveConnections(t *testing.T) {
	child := level(node("existing"), edge("e1", "existing", "existing", ""))
	d := model(node("peer"), node("one"), node("container", child), node("two"),
		edge("e1", "one", "two", "internal"), edge("same-internal", "one", "two", "internal"),
		edge("in-one", "peer", "one", "shared"), edge("in-two", "peer", "two", "distinct"),
		edge("out-one", "one", "peer", ""), edge("out-two", "two", "peer", ""),
		edge("existing-in", "peer", "container", "shared"), edge("absorbed", "container", "two", ""),
		group("inside", "one", "two"), group("mixed", "two", "peer"))
	path := diagrams.Path("container")
	container := rootRef(d, diagrams.KindNode, "container")
	nested, transfer, err := diagrams.NewTransaction(d).CommitWithTransfer(values.NewChange("nest-into", container,
		[]values.Property{property("nodes", []string{"two", "one", "one"})}))
	if err != nil {
		t.Fatal(err)
	}
	children := at(t, nested, path)
	if nodes := children.Nodes(); len(nodes) != 3 || nodes[0].ID() != "existing" || nodes[1].ID() != "one" || nodes[2].ID() != "two" {
		t.Fatal("nesting did not preserve node order")
	}
	if edges := children.Edges(); len(edges) != 3 || edges[0].ID() != "e1" || edges[1].ID() == "e1" ||
		edges[1].FromID() != "one" || edges[1].ToID() != "two" || edges[2].ID() != "same-internal" {
		t.Fatal("nesting did not preserve internal edges")
	}
	incoming, outgoing := children.IncomingPorts(), children.OutgoingPorts()
	if len(incoming) != 2 || incoming[0].Label() != "distinct" ||
		value(t, incoming[1], "edge").(values.Ref).ID() != "existing-in" || len(outgoing) != 1 ||
		value(t, outgoing[0], "external").(values.Ref).ID() != "peer" {
		t.Fatal("cross edges were not rewired and deduplicated")
	}
	if group, _ := children.Group("inside"); !slices.Equal(group.Members(), []string{"one", "two"}) {
		t.Fatal("group did not follow its members")
	}
	if group, _ := nested.Root().Group("mixed"); !slices.Equal(group.Members(), []string{"peer"}) {
		t.Fatal("mixed group lost remaining members")
	}
	moved := transfer.Ref(rootRef(d, diagrams.KindNode, "two"))
	if moved.Path() != path || transfer.Ref(rootRef(d, diagrams.KindEdge, "e1")).ID() == "e1" {
		t.Fatal("transfer missed moved node or reassigned edge ID")
	}
	promoted := apply(t, nested, "promote-out", moved)
	lifted := inspected(t, promoted, rootRef(d, diagrams.KindNode, "two")).Incoming()
	if len(lifted) != 2 || lifted[0].FromID() != "container" || lifted[1].FromID() != "container" || !promoted.Valid() {
		t.Fatal("promotion did not lift existing wires")
	}
	if len(d.Root().Nodes()) != 4 || len(children.Edges()) != 3 {
		t.Fatal("hierarchy edit mutated a previous snapshot")
	}
}

func TestBoundaryPortWiringFollowsParentEdits(t *testing.T) {
	root := model(node("shop"), node("orders",
		level(node("intake", level(node("decode"))), node("request"), edge("local", "request", "intake", ""))),
		edge("submit", "shop", "orders", ""))
	path := diagrams.Path("orders")
	deep := diagrams.Path("orders", "intake")
	d := apply(t, root, "add", ref(diagrams.KindEdge, "intake-input", path),
		property("from", ref(diagrams.KindBoundary, "in:submit", path)), property("to", "intake"))
	d = apply(t, d, "add", ref(diagrams.KindEdge, "receive", deep),
		property("from", "in:intake-input"), property("to", "decode"))
	ports := at(t, d, deep).IncomingPorts()
	if len(ports) != 2 || value(t, ports[1], "external").(values.Ref).ID() != "shop" {
		t.Fatal("nested incoming port lost the upstream peer")
	}
	next, transfer, err := diagrams.NewTransaction(d).CommitWithTransfer(values.NewChange("edit",
		rootRef(d, diagrams.KindEdge, "submit"), []values.Property{property("id", "checkout")}))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := at(t, next, path).Edge("intake-input"); got.FromID() != "in:checkout" || got.IsDangling() {
		t.Fatal("parent edge rename did not update explicit child wire")
	}
	if moved := transfer.Ref(ref(diagrams.KindBoundary, "in:submit", path)); moved.ID() != "in:checkout" {
		t.Fatal("parent edge rename did not transfer the derived port identity")
	}
	if at(t, d, path).IncomingPorts()[0].ID() != "in:submit" {
		t.Fatal("old boundary ports changed")
	}
	promoted := apply(t, next, "promote-out", ref(diagrams.KindNode, "intake", path))
	if lifted, _ := promoted.Root().Edge("intake-input"); lifted.FromID() != "shop" || lifted.ToID() != "intake" {
		t.Fatal("promoting an explicitly wired node did not reconnect its upstream peer")
	}
	removed := apply(t, next, "remove", rootRef(d, diagrams.KindEdge, "checkout"))
	if _, ok := at(t, removed, path).Edge("intake-input"); ok {
		t.Fatal("removed parent edge left an explicit child wire")
	}
	if _, ok := at(t, removed, deep).Edge("receive"); ok {
		t.Fatal("removing a child wire left a deeper dangling wire")
	}
}
