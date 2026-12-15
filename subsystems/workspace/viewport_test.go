package workspace

import (
	"testing"

	"ofam.dev/o-mmd/subsystems/canvas"
	"ofam.dev/o-mmd/subsystems/values"
)

func TestViewportPansAndCentersInMeasuredCanvas(t *testing.T) {
	ref := rootRef("item", "sample")
	scene := canvas.Layout(canvas.NewGraph([]values.Item{values.NewItem(ref, "Sample", "rect")}, nil, nil, "LR", values.NewDefinitions(nil)))
	selection := values.NewSelection(values.Path{}, &ref)
	inner := values.NewRect(values.Point{X: 8, Y: 2}, values.Size{Width: 79, Height: 35})
	measurements := values.NewGeometry(map[values.Ref]values.Rect{canvasPane: inner}, nil)

	initial := Viewport{infinite: true}.Center().Reconcile(selection, scene, true)
	if !initial.needsCenter || initial.Position() != (values.Point{}) {
		t.Fatalf("unmeasured center should defer: %+v", initial)
	}
	centered := initial.Resize(measurements).Reconcile(selection, scene, true)
	checkCentered(t, centered, scene.Bounds())
	if centered.Position().X >= 0 || centered.Position().Y >= 0 {
		t.Fatalf("small scene should center at a negative camera origin, got %v", centered.Position())
	}
	left := centered.Pan(canvasPane, "left")
	if left.Position().X != centered.Position().X-1 {
		t.Fatalf("left pan clamped: got %v", left.Position())
	}
	right := left.PanBy(values.Point{X: 100, Y: 100})
	if right.Position().X <= 0 || right.Position().Y <= 0 ||
		right.Reconcile(selection, scene, false).Position() != right.Position() {
		t.Fatalf("positive manual pan did not survive reconcile: %v", right.Position())
	}
	box, _ := scene.Box(ref)
	if left.Reveal(selection, scene).Position() != left.Position() {
		t.Fatal("revealing an already visible entity moved the viewport")
	}
	if got := right.Reveal(selection, scene).Position(); got != box.Rect().Origin() {
		t.Fatalf("minimal reveal from right/bottom = %v, want %v", got, box.Rect().Origin())
	}
	above := centered.PanBy(values.Point{X: -100, Y: -100}).Reveal(selection, scene)
	if above.Position().X >= 0 || above.Position().Y >= 0 {
		t.Fatalf("reveal from above/left clamped %v", above.Position())
	}

	bounded := Viewport{}.Center().Resize(measurements).Reconcile(selection, scene, true)
	for _, delta := range []values.Point{{X: -100, Y: -100}, {X: 100, Y: 100}} {
		if got := bounded.PanBy(delta).Position(); got != (values.Point{}) {
			t.Fatalf("bounded compatibility pan %v = %v", delta, got)
		}
	}
}

func checkCentered(t *testing.T, viewport Viewport, bounds values.Rect) {
	t.Helper()
	inner, _ := viewport.Bounds().Bounds(canvasPane)
	origin, center, size := viewport.Position(), bounds.Center(), inner.Size()
	if viewport.needsCenter || origin.X+size.Width/2 != center.X || origin.Y+size.Height/2 != center.Y {
		t.Fatalf("viewport origin %v, inner %v, bounds %v are not centered", origin, size, bounds)
	}
}

func TestCanvasCenterBindings(t *testing.T) {
	eng, script := openScriptedSession(t)
	checkCentered(t, eng.session.viewport, eng.session.scene.Bounds())
	script.Keys("L", "J", "0")
	checkCentered(t, eng.session.viewport, eng.session.scene.Bounds())
	script.Keys("z", "z")
	bounds, ok := selectionBounds(eng.session.pair.Location(), eng.session.scene)
	if !ok {
		t.Fatal("missing selected node bounds")
	}
	checkCentered(t, eng.session.viewport, bounds)
	script.Keys("n", "z", "z")
	selected, _ := eng.session.pair.Location().Entity()
	bounds, ok = eng.session.scene.RouteBounds(selected)
	if !ok {
		t.Fatalf("missing selected route bounds for %v", selected)
	}
	checkCentered(t, eng.session.viewport, bounds)
	if err := eng.session.configure(map[string]any{"canvas.infinitePan": false}); err != nil {
		t.Fatal(err)
	}
	script.Keys("0", "H", "K")
	if got := eng.session.viewport.Position(); got != (values.Point{}) {
		t.Fatalf("canvas.infinitePan=false panned off the origin: %v", got)
	}
}

func TestStickyMotionBindings(t *testing.T) {
	eng, script := openScriptedSession(t)
	ref, _ := eng.session.pair.Location().Entity()
	startX := selectedInt(t, eng.session, ref, "offsetX")
	script.Keys("alt+l", "alt+shift+l", "alt+L")
	if got := selectedInt(t, eng.session, ref, "offsetX"); got != startX+11 {
		t.Fatalf("normal modifier nudge = %d, want %d", got, startX+11)
	}
	script.Keys("m")
	if eng.session.focusMode() != "nudge" || !containsPlain(script.Frame(), "[NUDGE]") {
		t.Fatalf("nudge mode or indicator missing: %s", eng.session.focusMode())
	}
	script.Keys("l", "L", "alt+l", "alt+L")
	if got := selectedInt(t, eng.session, ref, "offsetX"); got != startX+30 {
		t.Fatalf("sticky modifier nudge = %d, want %d", got, startX+30)
	}
	position := eng.session.viewport.Position()
	script.Keys("ctrl+l", "ctrl+shift+l")
	if got := eng.session.viewport.Position().X - position.X; got != 10 {
		t.Fatalf("pan while nudging moved %d, want 10", got)
	}
	script.Keys("g", "p")
	if eng.session.focusMode() != "pan" || !containsPlain(script.Frame(), "[PAN]") {
		t.Fatalf("g p did not switch sticky modes: %s", eng.session.focusMode())
	}
	position = eng.session.viewport.Position()
	script.Keys("l", "L", "ctrl+l", "ctrl+L", "ctrl+shift+l")
	if got := eng.session.viewport.Position().X - position.X; got != 46 {
		t.Fatalf("sticky pan moved %d, want 46", got)
	}
	script.Keys("m")
	if eng.session.focusMode() != "nudge" {
		t.Fatalf("m did not switch sticky modes: %s", eng.session.focusMode())
	}
	script.Keys("0", "esc", "g", "p", "g", "p")
	if eng.session.focusMode() != "normal" || selectedInt(t, eng.session, ref, "offsetX") != 0 {
		t.Fatal("reset or sticky mode exit failed")
	}
}
