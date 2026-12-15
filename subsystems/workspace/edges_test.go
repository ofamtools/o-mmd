package workspace

import (
	"strings"
	"testing"

	"ofam.dev/o-mmd/subsystems/diagrams"
	"ofam.dev/o-mmd/subsystems/presentation"
	"ofam.dev/o-mmd/subsystems/values"
)

func selectedInt(t *testing.T, s Session, ref values.Ref, key string) int {
	t.Helper()
	return number(entityValue(t, s, ref, key))
}

func entityValue(t *testing.T, s Session, ref values.Ref, key string) any {
	t.Helper()
	entity, ok := diagrams.Inspect(s.Snapshot().Graph(), ref)
	if !ok {
		t.Fatalf("missing entity %v", ref)
	}
	property, ok := entity.Property(key)
	if !ok {
		t.Fatalf("missing property %s on %v", key, ref)
	}
	return property.Value()
}

func containsPlain(frame, expected string) bool {
	return strings.Contains(stripANSI(frame), expected)
}

func TestCanvasEdgeBindings(t *testing.T) {
	eng, script := openScriptedSession(t)
	node, _ := eng.session.pair.Location().Entity()
	attached := eng.session.attachedEdges(node)
	if len(attached) == 0 {
		t.Fatal("starter selection has no edges")
	}
	first := attached[0]
	side := "fromSide"
	if first.ToID() == node.ID() {
		side = "toSide"
	}
	script.Keys("S")
	if got := entityValue(t, eng.session, first.Ref(), side); got != "top" {
		t.Fatalf("node-side cycle = %v", got)
	}
	script.Keys("n")
	chosen, _ := eng.session.pair.Location().Entity()
	if chosen != first.Ref() {
		t.Fatalf("n selected %v, want attached %v", chosen, first.Ref())
	}
	script.Keys("n")
	second, _ := eng.session.pair.Location().Entity()
	if second == chosen {
		t.Fatal("n did not advance past a focused edge")
	}
	script.Keys("N", "s", "S", "r", "alt+l", "alt+j")
	if chosenAgain, _ := eng.session.pair.Location().Entity(); chosenAgain != chosen {
		t.Fatalf("N did not cycle back to %v, got %v", chosen, chosenAgain)
	}
	for key, expected := range map[string]any{"arrows": "both", "fromOffset": 1, "toOffset": 1, "bendOffset": 1} {
		if got := entityValue(t, eng.session, chosen, key); text(got) != text(expected) {
			t.Fatalf("%s after edge edits = %v, want %v", key, got, expected)
		}
	}
	for _, key := range []string{"fromSide", "toSide"} {
		if got := entityValue(t, eng.session, chosen, key); got == "auto" {
			t.Fatalf("%s remained automatic after cycling", key)
		}
	}
	script.Keys("C")
	if got := entityValue(t, eng.session, chosen, "kind"); got == "bidirectional" {
		t.Fatalf("C did not cycle away from the edge preset: %v", got)
	}
	script.Keys("alt+0", "i", "ctrl+u", "Edited edge", "enter")
	for key, expected := range map[string]any{"fromOffset": 0, "toOffset": 0, "bendOffset": 0, "fromSide": "auto", "toSide": "auto", "label": "Edited edge"} {
		if got := entityValue(t, eng.session, chosen, key); text(got) != text(expected) {
			t.Fatalf("%s after reset/edit = %v, want %v", key, got, expected)
		}
	}
	script.Keys("E")
	if eng.session.page.current().scope() != chosen {
		t.Fatal("Inspector did not target the edge")
	}
	script.Keys("esc", "enter")
	endpoint, _ := eng.session.pair.Location().Entity()
	if endpoint.Kind() != diagrams.KindNode || endpoint.ID() != first.FromID() && endpoint.ID() != first.ToID() || endpoint == node {
		t.Fatalf("Enter selected %v, want other endpoint of %v", endpoint, first.Ref())
	}
	script.Command(toCommand(values.NewEvent("location.select", chosen, nil)))
	route, ok := eng.session.scene.RouteBounds(chosen)
	if !ok {
		t.Fatal("focused edge has no route")
	}
	start := route.Center()
	target, _ := eng.session.scene.Box(endpoint)
	key := "h"
	switch p := target.Rect().Center(); {
	case p.X > start.X:
		key = "l"
	case p.Y < start.Y:
		key = "k"
	case p.Y > start.Y:
		key = "j"
	}
	script.Keys(key)
	if selected, _ := eng.session.pair.Location().Entity(); selected.Kind() != diagrams.KindNode {
		t.Fatalf("spatial navigation %s stayed on %v", key, selected)
	}

	for _, keys := range [][]string{{"d", "d"}, {"x"}} {
		script.Command(toCommand(values.NewEvent("location.select", chosen, nil)))
		script.Keys(keys...)
		if _, ok := diagrams.Inspect(eng.session.Snapshot().Graph(), chosen); ok {
			t.Fatalf("%v did not delete %v", keys, chosen)
		}
		script.Keys("u")
		if _, ok := diagrams.Inspect(eng.session.Snapshot().Graph(), chosen); !ok {
			t.Fatalf("undo did not restore %v after %v", chosen, keys)
		}
	}
}

func TestOutlineSelectsAndColorsEdge(t *testing.T) {
	eng, script := openScriptedSession(t)
	script.Keys("n", "z", "z")
	edge, _ := eng.session.pair.Location().Entity()
	assertRole := func(role string) {
		t.Helper()
		view := presentation.View(eng.session.Snapshot())
		lines := strings.Join(view.ByID("canvas").Props["lines"].([]string), "\n")
		if !strings.Contains(lines, eng.session.activeTheme().SGR(role)) {
			t.Fatalf("selected route has no %s tone", role)
		}
	}
	assertRole("focus.border")
	script.Keys("P", "z", "t")
	if selected, _ := eng.session.page.outlineSelection(); selected != edge {
		t.Fatalf("outline selection=%v, want active edge %v", selected, edge)
	}
	assertRole("selected.inactive")
	view := presentation.View(eng.session.Snapshot())
	dock := view.ByID("properties")
	if dock == nil || dock.Title != "Properties · Edge "+edge.ID() {
		t.Fatalf("edge Properties title missing for %v: %+v", edge, dock)
	}
	script.Keys("enter")
	if selected, _ := eng.session.pair.Location().Entity(); selected != edge || !eng.session.focus.Is(canvasPane) {
		t.Fatalf("outline jump selected %v with focus %v", selected, eng.session.focus.Active())
	}
}
