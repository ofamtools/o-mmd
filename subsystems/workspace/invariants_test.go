package workspace

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"ofam.dev/o-mmd/ext/terminal"
	"ofam.dev/o-mmd/subsystems/catalog"
	"ofam.dev/o-mmd/subsystems/diagrams"
	"ofam.dev/o-mmd/subsystems/documents"
	"ofam.dev/o-mmd/subsystems/presentation"
	"ofam.dev/o-mmd/subsystems/values"
	"ofam.dev/ochazuke/ui"
)

func openScriptedSession(t *testing.T) (*engine, *terminal.Script) {
	t.Helper()
	return openConfiguredScript(t, catalog.New(values.Location{}))
}

func openConfiguredScript(t *testing.T, source *catalog.Catalog) (*engine, *terminal.Script) {
	t.Helper()
	defs, err := source.Load()
	if err != nil {
		t.Fatal(err)
	}
	docs := documents.New(values.Location{})
	buf, err := docs.Open(values.NewLocation("scratch", "default", ""), defs.Values())
	if err != nil {
		t.Fatal(err)
	}
	eng := newEngine(values.Location{})
	transport, err := eng.prepare(NewSession(buf, defs).WithCatalog(source))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(eng.release)
	script := transport.Script()
	script.Resize(120, 36)
	return eng, script
}

func TestExclusiveFocusAndRenderPurity(t *testing.T) {
	eng, script := openScriptedSession(t)
	// Enable both Outline and Split View so Canvas, Outline, and Raw coexist.
	script.Keys("V", "z", "t")
	if eng.session.Snapshot().Page().Focused().ID() != "outline" {
		t.Fatalf("expected outline focus after zt, got %q", eng.session.Snapshot().Page().Focused().ID())
	}

	checkFocus := func(wantFocus string) {
		t.Helper()
		snapBefore := eng.session.Snapshot()
		pathBefore := snapBefore.Selection().Path()
		levelBefore := eng.session.ActiveLevel()
		view1 := presentation.View(snapBefore)
		view2 := presentation.View(snapBefore)
		if !reflect.DeepEqual(view1, view2) {
			t.Fatalf("focus %s: View mutated projection across consecutive renders", wantFocus)
		}
		if eng.session.Snapshot().Selection().Path() != pathBefore || eng.session.ActiveLevel().Path() != levelBefore.Path() {
			t.Fatalf("focus %s: ActiveLevel/Render mutated Path", wantFocus)
		}
		theme := eng.session.activeTheme()
		canvasNode := view1.ByID("canvas")
		if canvasNode == nil {
			t.Fatalf("focus %s: missing canvas node", wantFocus)
		}
		canvasANSI := strings.Join(canvasNode.Props["lines"].([]string), "\n")
		if wantFocus == "canvas" {
			if !strings.Contains(canvasANSI, theme.SGR("selected")) || strings.Contains(canvasANSI, theme.SGR("selected.inactive")) {
				t.Errorf("canvas focused must use selected and never selected.inactive")
			}
		} else {
			if !strings.Contains(canvasANSI, theme.SGR("selected.inactive")) || strings.Contains(canvasANSI, theme.SGR("focus.border")) {
				t.Errorf("canvas unfocused (focus=%s) must use selected.inactive and never focus.border", wantFocus)
			}
		}
	}

	checkFocus("outline")
	script.Keys("tab")
	if got := eng.session.Snapshot().Page().Focused().ID(); got != "canvas" {
		t.Fatalf("expected canvas focus after tab, got %q", got)
	}
	checkFocus("canvas")
	script.Keys("v")
	if got := eng.session.Snapshot().Page().Focused().ID(); got != "raw" {
		t.Fatalf("expected raw focus after v, got %q", got)
	}
	checkFocus("raw")
	script.Keys("tab", "E")
	if got := eng.session.Snapshot().Page().Focused().ID(); got != "modal.form" {
		t.Fatalf("expected modal.form focus after E, got %q", got)
	}
	checkFocus("modal.form")
}

func TestPairedLocationReveal(t *testing.T) {
	eng, script := openScriptedSession(t)
	script.Keys("z", "t")
	if eng.session.Snapshot().Page().Focused().ID() != "outline" {
		t.Fatalf("expected outline focus, got %q", eng.session.Snapshot().Page().Focused().ID())
	}
	// Move in Outline: Canvas paired selection updates while Outline retains focus.
	beforeSel, _ := eng.session.Snapshot().Selection().Entity()
	script.Keys("j")
	afterSel, _ := eng.session.Snapshot().Selection().Entity()
	if eng.session.Snapshot().Page().Focused().ID() != "outline" {
		t.Fatal("outline motion unexpectedly stole focus")
	}
	if afterSel == beforeSel {
		t.Fatalf("expected paired selection to move from %v, stayed %v", beforeSel, afterSel)
	}
	// Switch to Canvas and move spatially: Outline paired selection follows while Canvas retains focus.
	script.Keys("tab")
	if eng.session.Snapshot().Page().Focused().ID() != "canvas" {
		t.Fatalf("expected canvas focus, got %q", eng.session.Snapshot().Page().Focused().ID())
	}
	script.Keys("l")
	canvasSel, _ := eng.session.Snapshot().Selection().Entity()
	outlineSel, ok := eng.session.page.outlineSelection()
	if !ok || outlineSel != canvasSel {
		t.Fatalf("outline paired selection = %v (ok=%v), want %v", outlineSel, ok, canvasSel)
	}
	if eng.session.Snapshot().Page().Focused().ID() != "canvas" {
		t.Fatal("canvas motion unexpectedly lost focus")
	}
}

func TestNativeOverlayFocusAndIsolation(t *testing.T) {
	eng, script := openScriptedSession(t)
	target, ok := eng.session.Snapshot().Selection().Entity()
	if !ok {
		t.Fatal("expected initial selection")
	}
	script.Keys("E")
	if eng.session.focusMode() != "modal" || eng.session.Snapshot().Page().Focused().ID() != "modal.form" {
		t.Fatalf("expected modal mode + modal.form focus, got mode=%s focus=%s", eng.session.focusMode(), eng.session.Snapshot().Page().Focused().ID())
	}
	root := presentation.View(eng.session.Snapshot())
	if !ui.InFocusTrap(root, "modal.form") || ui.InFocusTrap(root, "canvas") {
		t.Fatal("native overlay failed to trap focus away from canvas")
	}
	// Navigation keys in modal must NOT change background Canvas selection.
	script.Keys("j", "k", "j")
	after, _ := eng.session.Snapshot().Selection().Entity()
	if after != target {
		t.Fatalf("background canvas selection leaked during modal nav: got %v want %v", after, target)
	}
	script.Keys("esc")
	if eng.session.focusMode() != "normal" || eng.session.Snapshot().Page().Focused().ID() != "canvas" || eng.session.hasOverlay() {
		t.Fatalf("esc did not restore normal canvas focus: mode=%s focus=%s overlay=%v",
			eng.session.focusMode(), eng.session.Snapshot().Page().Focused().ID(), eng.session.hasOverlay())
	}
}

func TestGenericPropertyMutation(t *testing.T) {
	eng, script := openScriptedSession(t)
	graph := eng.session.Snapshot().Graph()
	rootLevel := graph.Root()
	var groupRef values.Ref
	if groups := rootLevel.Groups(); len(groups) > 0 {
		groupRef = groups[0].Ref()
	} else {
		// Create a group in the active level so node, edge, group, and diagram are all exercised.
		nodes := rootLevel.Nodes()
		if _, err := eng.session.sourceBuffer().Apply(values.NewChange("add", values.NewRef(diagrams.KindGroup, "g1", values.Path{}), []values.Property{
			values.NewProperty("label", "Core Group", "text"),
			values.NewProperty("nodeIDs", []values.Ref{nodes[0].Ref()}, "refs"),
		})); err != nil {
			t.Fatal(err)
		}
		script.Command(toCommand(values.NewEvent("view.refresh", values.Ref{}, nil)))
		groupRef = values.NewRef(diagrams.KindGroup, "g1", values.Path{})
	}
	edgeRef := eng.session.Snapshot().Graph().Root().Edges()[0].Ref()
	nodeRef := eng.session.Snapshot().Graph().Root().Nodes()[0].Ref()
	diagramRef := eng.session.Snapshot().Graph().Ref()

	cases := []struct {
		name  string
		ref   values.Ref
		prop  string
		value any
	}{
		{"node", nodeRef, "label", "Edited Node"},
		{"edge", edgeRef, "label", "Edited Edge"},
		{"group", groupRef, "label", "Edited Group"},
		{"diagram", diagramRef, "direction", "TD"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			open := newInvocation(values.NewEvent("modal.open", tc.ref, nil), map[string]any{"overlay": "props"}, bindingContext{})
			if err := eng.session.openOverlay(open); err != nil {
				t.Fatalf("open overlay for %s: %v", tc.name, err)
			}
			if !eng.session.hasOverlay() || eng.session.page.current().scope() != tc.ref {
				t.Fatalf("overlay did not scope to %s (%v)", tc.name, tc.ref)
			}
			_ = eng.session.closeOverlay(invocation{})
			// Mutate via generic property.edit verb through Session.Transition.
			next, err := eng.session.Transition(values.NewEvent("property.edit", tc.ref, []values.Property{
				values.NewProperty(tc.prop, tc.value, ""),
			}))
			if err != nil {
				t.Fatalf("property.edit on %s: %v", tc.name, err)
			}
			eng.session = next
			if tc.ref.Kind() == diagrams.KindDiagram {
				if got := eng.session.Snapshot().Graph().Direction(); string(got) != tc.value {
					t.Fatalf("diagram direction = %q, want %v", got, tc.value)
				}
				return
			}
			entity, ok := diagrams.Inspect(eng.session.Snapshot().Graph(), tc.ref)
			if !ok {
				t.Fatalf("entity %v disappeared after edit", tc.ref)
			}
			prop, ok := entity.Property(tc.prop)
			if !ok || prop.Value() != tc.value {
				t.Fatalf("%s.%s = %v (ok=%v), want %v", tc.name, tc.prop, prop.Value(), ok, tc.value)
			}
		})
	}
	if err := context.Background().Err(); err != nil {
		t.Fatal(err)
	}
}

func TestAllOverlaysAndInlineLabelEdit(t *testing.T) {
	eng, script := openScriptedSession(t)
	target, ok := eng.session.Snapshot().Selection().Entity()
	if !ok {
		t.Fatal("expected initial selection")
	}

	// Quick inline label edit (`i`) must open without panic, allow typing
	// letters including modal nav keys (h/j/k/l/i/q/space), and save on Enter.
	script.Keys("i")
	if eng.session.focusMode() != "modal" || eng.session.Snapshot().Page().Overlay().ID() != "label" {
		t.Fatalf("i did not open label overlay: mode=%s overlay=%s", eng.session.focusMode(), eng.session.Snapshot().Page().Overlay().ID())
	}
	script.Keys("ctrl+u", "Quick", "space", "Hijqkl", "enter")
	if eng.session.hasOverlay() || eng.session.focusMode() != "normal" {
		t.Fatalf("enter did not submit and close label overlay: mode=%s overlay=%v", eng.session.focusMode(), eng.session.hasOverlay())
	}
	entity, ok := diagrams.Inspect(eng.session.Snapshot().Graph(), target)
	if !ok || entity.Label() != "Quick Hijqkl" {
		t.Fatalf("label after i edit = %q (ok=%v), want %q", entity.Label(), ok, "Quick Hijqkl")
	}

	// Cancel inline label edit with Esc leaves label unchanged.
	script.Keys("i", "ctrl+u", "Discarded", "esc")
	if eng.session.hasOverlay() || eng.session.focusMode() != "normal" {
		t.Fatalf("esc did not close label overlay: mode=%s overlay=%v", eng.session.focusMode(), eng.session.hasOverlay())
	}
	entity, _ = diagrams.Inspect(eng.session.Snapshot().Graph(), target)
	if entity.Label() != "Quick Hijqkl" {
		t.Fatalf("label mutated after esc cancel: got %q, want %q", entity.Label(), "Quick Hijqkl")
	}

	// Command Palette (`:`) lets the user type filter text immediately, including `h`/`l`.
	script.Keys(":", "h", "e", "l", "p")
	if eng.session.focusMode() != "modal" || eng.session.Snapshot().Page().Overlay().ID() != "palette" {
		t.Fatalf(": did not stay in palette overlay while filtering: mode=%s overlay=%s", eng.session.focusMode(), eng.session.Snapshot().Page().Overlay().ID())
	}
	if got := paletteNode(t, eng, "modal.palette.picker").Props["query"]; got != "help" {
		t.Fatalf("palette query = %q, want %q", got, "help")
	}
	script.Keys("esc", "esc")
	if eng.session.hasOverlay() || eng.session.focusMode() != "normal" {
		t.Fatalf("esc did not clear and close palette overlay: mode=%s overlay=%v", eng.session.focusMode(), eng.session.hasOverlay())
	}

	// Export overlay (`X`) and Help (`?`) open and close cleanly.
	for _, tc := range []struct {
		key     string
		overlay string
	}{
		{"X", "export"},
		{"?", "help"},
	} {
		script.Keys(tc.key)
		if eng.session.focusMode() != "modal" || eng.session.Snapshot().Page().Overlay().ID() != tc.overlay {
			t.Fatalf("%q did not open %s overlay: mode=%s overlay=%s", tc.key, tc.overlay, eng.session.focusMode(), eng.session.Snapshot().Page().Overlay().ID())
		}
		script.Keys("esc")
		if eng.session.hasOverlay() || eng.session.focusMode() != "normal" {
			t.Fatalf("esc did not close %s overlay: mode=%s overlay=%v", tc.overlay, eng.session.focusMode(), eng.session.hasOverlay())
		}
	}
}

func TestPropertyInspectorDynamicAddPropertyRows(t *testing.T) {
	eng, script := openScriptedSession(t)
	target, ok := eng.session.Snapshot().Selection().Entity()
	if !ok {
		t.Fatal("expected initial selection")
	}

	// Open Property Inspector (`E`), tab backwards past Apply onto [+ Add property].
	script.Keys("E")
	if !eng.session.hasOverlay() || eng.session.Snapshot().Page().Overlay().ID() != "props" {
		t.Fatalf("expected props overlay, got %v", eng.session.Snapshot().Page().Overlay())
	}
	// Tab backwards twice: 0 -> Apply -> [+ Add property].
	script.Keys("shift+tab", "shift+tab")
	if !eng.session.page.current().form.model.OnAddRow() {
		t.Fatalf("expected focus on [+ Add property] button, stops=%+v idx=%d",
			eng.session.page.current().form.model.FocusStops(),
			eng.session.page.current().form.model.FocusIndex())
	}

	// Press Space on [+ Add property] -> inserts 1st 2-input row (Key, Value) before Apply.
	script.Keys("space", "owner", "tab", "platform")
	// Tab lands on [+ Add property]; press Enter -> inserts 2nd 2-input row before Apply.
	script.Keys("tab", "enter", "tier", "tab", "core")
	// Tab to [+ Add property], Tab to Apply, Enter to save BOTH custom properties at once.
	script.Keys("tab", "tab", "enter")

	if eng.session.hasOverlay() || eng.session.focusMode() != "normal" {
		t.Fatalf("expected props overlay submitted and closed, mode=%s overlay=%v notice=%q",
			eng.session.focusMode(), eng.session.hasOverlay(), eng.session.page.current().noticeText())
	}
	entity, ok := diagrams.Inspect(eng.session.Snapshot().Graph(), target)
	if !ok {
		t.Fatal("target entity missing after property edits")
	}
	if prop, ok := entity.Property("owner"); !ok || prop.Value() != "platform" {
		t.Fatalf("owner property = %+v (ok=%v), want platform", prop, ok)
	}
	if prop, ok := entity.Property("tier"); !ok || prop.Value() != "core" {
		t.Fatalf("tier property = %+v (ok=%v), want core", prop, ok)
	}
}
