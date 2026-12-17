package workspace

import (
	"slices"
	"strings"
	"testing"

	"ofam.dev/o-mmd/ext/terminal"
	"ofam.dev/o-mmd/subsystems/diagrams"
	"ofam.dev/ochazuke/core"
	"ofam.dev/ochazuke/ui"
)

func paletteNode(t *testing.T, eng *engine, id string) *ui.ViewNode {
	t.Helper()
	view := eng.view()
	node := view.ByID(id)
	if node == nil {
		t.Fatalf("palette is missing %s", id)
	}
	return node
}

func expectFocus(t *testing.T, eng *engine, want string) {
	t.Helper()
	if got := eng.session.Snapshot().Page().Focused().ID(); got != want {
		t.Fatalf("focus = %q, want %q", got, want)
	}
}

func expectClosed(t *testing.T, eng *engine) {
	t.Helper()
	if eng.session.hasOverlay() {
		t.Fatalf("overlay %s is still open: %s", eng.session.Snapshot().Page().Overlay().ID(), eng.session.page.current().noticeText())
	}
}

func selectedEntity(t *testing.T, eng *engine) diagrams.Entity {
	t.Helper()
	ref, _ := eng.session.Snapshot().Selection().Entity()
	entity, ok := diagrams.Inspect(eng.session.Snapshot().Graph(), ref)
	if !ok {
		t.Fatal("nothing is selected")
	}
	return entity
}

func TestPaletteOpensInEveryMode(t *testing.T) {
	for mode, keys := range map[string][]string{
		"normal": nil, "nudge": {"m"}, "pan": {"g", "p"}, "connect": {"c"}, "structured": {"v"}, "raw": {"v", "g", "r"},
	} {
		t.Run(mode, func(t *testing.T) {
			eng, script := openScriptedSession(t)
			script.Keys(keys...)
			script.Keys(":")
			expectFocus(t, eng, "modal.palette.picker")
			script.Keys("esc")
			expectClosed(t, eng)
			if got := eng.session.focusMode(); got != mode {
				t.Fatalf("mode after close = %q, want %q", got, mode)
			}
		})
	}
	t.Run("raw insert types a colon", func(t *testing.T) {
		eng, script := openScriptedSession(t)
		script.Keys("v", "g", "r", "o", "%% ", ":", "esc")
		if eng.session.hasOverlay() || !strings.Contains(string(eng.session.Snapshot().Source().Bytes()), "%% :") {
			t.Fatal("raw insert mode did not type the colon")
		}
	})
}

func TestPaletteFiltersCommandsAndShowsArguments(t *testing.T) {
	eng, script := openScriptedSession(t)
	query := func() any { return paletteNode(t, eng, "modal.palette.picker").Props["query"] }

	// Every key that navigates elsewhere is typed into the filter.
	script.Keys(":", "j", "k", "q", "/", "?")
	if query() != "jkq/?" {
		t.Fatalf("query = %q", query())
	}
	script.Keys("ctrl+u", "node.add xx", "ctrl+w", "backspace", "ctrl+a", "right", "left", "ctrl+e")
	if query() != "node.add" {
		t.Fatalf("readline edits left query %q, want node.add", query())
	}
	first := paletteNode(t, eng, "modal.palette.picker").Facts["focusedId"]
	script.Keys("down")
	if moved := paletteNode(t, eng, "modal.palette.picker").Facts["focusedId"]; moved == first {
		t.Fatal("down did not move through the filtered commands")
	}

	for command, field := range map[string]string{
		"node.add": "shape", "canvas.nav": "dir", "diagram.direction.set": "direction",
	} {
		script.Keys("ctrl+u", command)
		if paletteNode(t, eng, "modal.palette.form"); !strings.Contains(stripANSI(script.Frame()), "Arguments · "+command) {
			t.Fatalf("%s did not draw its argument form:\n%s", command, stripANSI(script.Frame()))
		}
		if !strings.Contains(stripANSI(script.Frame()), field) {
			t.Fatalf("%s form is missing %s", command, field)
		}
	}
	script.Keys("ctrl+u", "zoom.root")
	if view := eng.view(); view.ByID("modal.palette.form") != nil {
		t.Fatal("a command without parameters drew an argument form")
	}
}

func TestPaletteRunsNodeAddWithTypedArguments(t *testing.T) {
	eng, script := openScriptedSession(t)
	script.Keys(":", "node.add", "tab")
	expectFocus(t, eng, "modal.palette.form")
	// Text fields, then the shape (h wraps to the last choice) and class.
	script.Keys("enter", "billing", "enter", "j", "enter", "Billing: hjkl q?", "enter")
	script.Keys("j", "h", "j", "l", "l")
	class := paletteNode(t, eng, "modal.palette.form").Props["values"].(map[string]any)["class"]
	if want := definitionIDs(eng.session.configuration(), "style")[1]; class != want {
		t.Fatalf("class choice = %v, want %s", class, want)
	}
	script.Keys("shift+tab")
	expectFocus(t, eng, "modal.palette.picker")
	script.Keys("tab", "ctrl+s")
	expectClosed(t, eng)

	added := selectedEntity(t, eng)
	shapes := definitionIDs(eng.session.configuration(), "shape")
	if added.ID() != "billing" || added.Label() != "Billing: hjkl q?" || propertyOf(added, "shape") != shapes[len(shapes)-1] || propertyOf(added, "class") != class {
		t.Fatalf("added %s %q shape=%s class=%s", added.ID(), added.Label(), propertyOf(added, "shape"), propertyOf(added, "class"))
	}
}

func propertyOf(entity diagrams.Entity, key string) string {
	property, _ := entity.Property(key)
	return choiceID(property)
}

func TestPaletteLinkedNodeUsesChosenEdge(t *testing.T) {
	eng, script := openScriptedSession(t)
	from := selectedEntity(t, eng).ID()
	script.Keys(":", "node.add.linked", "tab", "j", "j", "j", "j", "l", "l")
	want := text(paletteNode(t, eng, "modal.palette.form").Props["values"].(map[string]any)["link"])
	// The Run row submits too.
	script.Keys("j", "enter")
	expectClosed(t, eng)
	added := selectedEntity(t, eng)
	for _, edge := range eng.session.ActiveLevel().Edges() {
		if edge.FromID() == from && edge.ToID() == added.ID() {
			if got := propertyOf(edge, "kind"); want == "" || got != want {
				t.Fatalf("edge kind = %q, want %q", got, want)
			}
			return
		}
	}
	t.Fatalf("no edge from %s to %s", from, added.ID())
}

func TestPaletteSetsChosenValue(t *testing.T) {
	for _, tc := range []struct {
		command string
		field   string
		value   string
		read    func(*testing.T, *engine) string
	}{
		{"canvas.nav", "dir", "right", nil},
		{"node.select", "id", "warehouse", func(t *testing.T, eng *engine) string { return selectedEntity(t, eng).ID() }},
		{"node.shape.set", "shape", "cylinder", func(t *testing.T, eng *engine) string { return propertyOf(selectedEntity(t, eng), "shape") }},
		{"node.class.set", "class", "dat", func(t *testing.T, eng *engine) string { return propertyOf(selectedEntity(t, eng), "class") }},
		{"edge.kind.set", "kind", "thick", func(t *testing.T, eng *engine) string {
			edge, _ := eng.session.ActiveLevel().Entity(eng.session.workingEdge(selectedEntity(t, eng).Ref()))
			return propertyOf(edge, "kind")
		}},
		{"diagram.direction.set", "direction", "BT", func(_ *testing.T, eng *engine) string {
			return string(eng.session.ActiveLevel().Direction())
		}},
		{"view.theme.set", "theme", "c4-paper", func(_ *testing.T, eng *engine) string {
			return eng.session.configuration().Settings().String("theme", "")
		}},
	} {
		t.Run(tc.command, func(t *testing.T) {
			eng, script := openScriptedSession(t)
			before := selectedEntity(t, eng).ID()
			// Enter on the list with the required value missing moves to the form.
			script.Keys(":", tc.command, "enter")
			expectFocus(t, eng, "modal.palette.form")
			chooseValue(t, eng, script, tc.field, tc.value)
			script.Keys("enter")
			expectClosed(t, eng)
			if tc.read == nil {
				if selectedEntity(t, eng).ID() == before {
					t.Fatal("canvas.nav did not move the selection")
				}
			} else if got := tc.read(t, eng); got != tc.value {
				t.Fatalf("%s = %q, want %q", tc.field, got, tc.value)
			}
		})
	}
}

func chooseValue(t *testing.T, eng *engine, script *terminal.Script, field, want string) {
	t.Helper()
	var seen []string
	for range 60 {
		fields := paletteNode(t, eng, "modal.palette.form").Props["values"].(map[string]any)
		if got := text(fields[field]); got == want {
			return
		} else if !slices.Contains(seen, got) {
			seen = append(seen, got)
		}
		script.Keys("l")
	}
	t.Fatalf("%s never offered %q, only %q", field, want, seen)
}

func TestPaletteMotionCommandsTakeIntegers(t *testing.T) {
	for _, command := range []string{"node.nudge", "selection.nudge"} {
		t.Run(command, func(t *testing.T) {
			eng, script := openScriptedSession(t)
			script.Keys(":", command, "tab", "enter", "7", "enter", "j", "enter", "-2", "enter", "ctrl+s")
			expectClosed(t, eng)
			if node := selectedEntity(t, eng); propertyOf(node, "offsetX") != "7" || propertyOf(node, "offsetY") != "-2" {
				t.Fatalf("offset = %s,%s, want 7,-2", propertyOf(node, "offsetX"), propertyOf(node, "offsetY"))
			}
		})
	}
	t.Run("canvas.pan", func(t *testing.T) {
		eng, script := openScriptedSession(t)
		before := eng.session.viewport.Position()
		script.Keys(":", "canvas.pan", "tab", "enter", "5", "ctrl+s")
		expectClosed(t, eng)
		if after := eng.session.viewport.Position(); after.X != before.X+5 || after.Y != before.Y {
			t.Fatalf("viewport moved from %v to %v, want 5 columns right", before, after)
		}
	})
}

func TestPaletteEscapeBacksOutOneStepAtATime(t *testing.T) {
	eng, script := openScriptedSession(t)
	before := selectedEntity(t, eng).Ref()
	script.Keys(":", "node.add", "tab", "enter", "draft")
	if !eng.session.page.current().editing() {
		t.Fatal("enter did not start editing the field")
	}
	script.Keys("esc")
	expectFocus(t, eng, "modal.palette.form")
	if eng.session.page.current().editing() {
		t.Fatal("first escape did not stop the field edit")
	}
	script.Keys("esc")
	expectFocus(t, eng, "modal.palette.picker")
	script.Keys("esc")
	if got := paletteNode(t, eng, "modal.palette.picker").Props["query"]; !eng.session.hasOverlay() || got != "" {
		t.Fatalf("third escape left query %q", got)
	}
	// The cleared list is still ready to filter.
	script.Keys("j", "esc", "esc")
	expectClosed(t, eng)
	if selectedEntity(t, eng).Ref() != before || eng.session.sourceBuffer().Dirty() {
		t.Fatal("cancelled palette changed the diagram")
	}
}

func TestPaletteReportsCommandErrors(t *testing.T) {
	eng, script := openScriptedSession(t)
	taken := selectedEntity(t, eng).ID()
	script.Keys(":", "node.add", "tab", "enter", taken, "ctrl+s")
	expectClosed(t, eng)
	if notice := eng.session.page.Notice().Text(); !strings.Contains(notice, "already exists") || eng.session.sourceBuffer().Dirty() {
		t.Fatalf("duplicate ID notice = %q, dirty = %t", notice, eng.session.sourceBuffer().Dirty())
	}
}

func TestPaletteFollowsFocusMovedByClick(t *testing.T) {
	eng, script := openScriptedSession(t)
	script.Keys(":", "node.add")
	script.Command(core.Command{ID: core.CmdFocusTo, Args: map[string]any{"id": "modal.palette.form"}})
	script.Keys("enter", "clicked", "enter")
	script.Command(core.Command{ID: core.CmdFocusTo, Args: map[string]any{"id": "modal.palette.picker"}})
	script.Keys(".linked")
	if got := paletteNode(t, eng, "modal.palette.picker").Props["query"]; got != "node.add.linked" {
		t.Fatalf("query = %q after focus returned to the list", got)
	}
	script.Command(core.Command{ID: core.CmdFocusTo, Args: map[string]any{"id": "canvas"}})
	expectFocus(t, eng, "modal.palette.picker")
}

func TestClassCycleOffersEveryC4Class(t *testing.T) {
	eng, script := openScriptedSession(t)
	var seen []string
	for range 3 {
		script.Keys("t")
		seen = append(seen, propertyOf(selectedEntity(t, eng), "class"))
	}
	if slices.Sort(seen); !slices.Equal(seen, []string{"app", "biz", "dat"}) {
		t.Fatalf("t cycled through %q", seen)
	}
}
