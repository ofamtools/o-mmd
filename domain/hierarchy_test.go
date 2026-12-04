package domain_test

import (
	"reflect"
	"slices"
	"testing"

	"ofam.dev/o-mmd/domain"
)

func TestNestAndPromotePreserveConnections(t *testing.T) {
	root := domain.RootPath()
	path := root.Child("container")
	d := domain.FromData(domain.DiagramData{Root: domain.GraphData{
		Order: []string{"peer", "one", "container", "two"},
		Nodes: map[string]domain.NodeData{
			"peer": {ID: "peer", Label: "Peer"},
			"one":  {ID: "one", Label: "One"},
			"container": {ID: "container", Label: "Container", Children: &domain.GraphData{
				Nodes: map[string]domain.NodeData{"existing": {ID: "existing", Label: "Existing"}},
				Edges: []domain.EdgeData{{ID: "e1", From: "existing", To: "existing"}},
			}},
			"two": {ID: "two", Label: "Two", Props: map[string]string{"offsetX": "3"}},
		},
		Edges: []domain.EdgeData{
			{ID: "e1", From: "one", To: "two", Label: "internal"},
			{ID: "same-internal", From: "one", To: "two", Label: "internal"},
			{ID: "in-one", From: "peer", To: "one", Label: "shared"},
			{ID: "in-two", From: "peer", To: "two", Label: "distinct"},
			{ID: "out-one", From: "one", To: "peer"},
			{ID: "out-two", From: "two", To: "peer"},
			{ID: "existing-in", From: "peer", To: "container", Label: "shared"},
			{ID: "absorbed", From: "container", To: "two"},
		},
		Groups: []domain.GroupData{
			{ID: "inside", Label: "Inside", NodeIDs: []string{"one", "two"}},
			{ID: "mixed", Label: "Mixed", NodeIDs: []string{"two", "peer"}},
		},
	}})
	before := d.Data()
	nested := applied(t, result(d.NestInto(root, "container", []string{"two", "one", "one"})))
	if got := nested.Data().Root.Order; !slices.Equal(got, []string{"peer", "container"}) {
		t.Fatalf("parent order = %v", got)
	}
	child := at(t, nested, path)
	if got := nodeAt(t, nested.Root(), "container").Data().Children.Order; !slices.Equal(got, []string{"existing", "one", "two"}) {
		t.Fatalf("child order = %v", got)
	}
	if got := child.Edges(); len(got) != 3 || got[0].ID() != "e1" || got[1].ID() == "e1" ||
		got[1].FromID() != "one" || got[1].ToID() != "two" || got[2].ID() != "same-internal" {
		t.Fatalf("internal edges were not preserved: %#v", nodeAt(t, nested.Root(), "container").Data().Children.Edges)
	}
	incoming, outgoing := child.IncomingPorts(), child.OutgoingPorts()
	if len(incoming) != 2 || incoming[0].Label() != "distinct" || incoming[1].Edge().ID() != "existing-in" ||
		len(outgoing) != 1 || outgoing[0].ExternalNode().ID() != "peer" || outgoing[0].Side() != domain.PortOut {
		t.Fatal("cross edges were not rewired and deduplicated")
	}
	if group, ok := child.Group("inside"); !ok || !slices.Equal(group.Data().NodeIDs, []string{"one", "two"}) {
		t.Fatal("group did not move with its members")
	}
	if group, ok := nested.Root().Group("mixed"); !ok || !slices.Equal(group.Data().NodeIDs, []string{"peer"}) {
		t.Fatal("mixed group did not retain remaining membership")
	}
	if x, y := nodeAt(t, child, "two").Offset(); x != 3 || y != 0 {
		t.Fatalf("moved node offset = %d,%d", x, y)
	}

	promoted := applied(t, result(nested.PromoteOut(path, "two")))
	if _, ok := promoted.Root().Node("two"); !ok || promoted.Root().NodeCount() != 3 {
		t.Fatal("promotion failed to lift node")
	}
	if at(t, promoted, path).EdgeCount() != 1 || !promoted.Valid() {
		t.Fatalf("promotion left invalid child topology: %#v", promoted.Diagnostics())
	}
	lifted := nodeAt(t, promoted.Root(), "two").Incoming()
	if len(lifted) != 2 || lifted[0].FromID() != "container" || lifted[1].FromID() != "container" {
		t.Fatal("promotion did not preserve the connections to the composite")
	}
	if !reflect.DeepEqual(d.Data(), before) || child.NodeCount() != 3 {
		t.Fatal("zoom edit changed a previous snapshot")
	}
	rejected := result(d.NestInto(root, "container", []string{"one", "unknown"}))
	if rejected.err == nil || !reflect.DeepEqual(rejected.diagram.Data(), before) || rejected.change.Op != "" {
		t.Fatal("invalid nest returned a partial transition")
	}
}

func TestBoundaryPortWiringFollowsParentEdits(t *testing.T) {
	d := domain.SampleC4()
	root := domain.RootPath()
	path := root.Child("orders")
	deepPath := path.Child("intake")
	d = applied(t, result(d.Connect(path, domain.EdgeData{ID: "intake-input", From: "in:submit", To: "intake"})))
	d = applied(t, result(d.Connect(deepPath, domain.EdgeData{ID: "receive", From: "in:intake-input", To: "decode"})))
	outer := at(t, d, path)
	deep := at(t, d, deepPath)
	if got := deep.IncomingPorts(); len(got) != 2 || got[1].ExternalNode().ID() != "shop" {
		t.Fatalf("deep incoming ports did not resolve the storefront: %#v", got)
	}
	next := applied(t, result(d.SetEdgeProp(root, "submit", "id", "checkout")))
	if got, ok := at(t, next, path).Edge("intake-input"); !ok || got.FromID() != "in:checkout" || got.IsDangling() {
		t.Fatal("renaming a parent edge did not update its explicit child wire")
	}
	if outer.IncomingPorts()[0].ID() != "in:submit" {
		t.Fatal("previous boundary ports changed")
	}
	promoted := applied(t, result(next.PromoteOut(path, "intake")))
	if edge, ok := promoted.Root().Edge("intake-input"); !ok || edge.FromID() != "shop" || edge.ToID() != "intake" {
		t.Fatal("promoting an explicitly wired node did not reconnect the upstream peer")
	}
	if !promoted.Valid() {
		t.Fatalf("promoted diagram is invalid: %#v", promoted.Diagnostics())
	}

	next = applied(t, result(next.Disconnect(root, "checkout")))
	if _, ok := at(t, next, path).Edge("intake-input"); ok {
		t.Fatal("removed parent edge left an explicit child wire")
	}
	if _, ok := at(t, next, deepPath).Edge("receive"); ok {
		t.Fatal("removing a child wire left a deeper dangling wire")
	}
	if !next.Valid() || !d.Valid() {
		t.Fatal("disconnect produced invalid wiring")
	}
}
