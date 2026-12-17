package workspace

import (
	"ofam.dev/o-mmd/subsystems/canvas"
	"ofam.dev/o-mmd/subsystems/values"
	"ofam.dev/ochazuke/traits"
)

var canvasPane = pane("canvas")

// Viewport retains independent region measurements and reveal positions.
type Viewport struct {
	measurements values.Geometry
	screen       values.Size
	position     values.Point
	outline      int
	content      values.Size
	infinite     bool
	needsCenter  bool
	centerEntity bool
}

func (v Viewport) Resize(geometry values.Geometry) Viewport {
	v.measurements = geometry
	return v
}

// Reconcile settles a pending center against the active scene and measured pane.
func (v Viewport) Reconcile(selection values.Selection, scene canvas.Scene, reveal bool) Viewport {
	v.content = scene.Bounds().Size()
	if v.needsCenter {
		if !v.measurable() {
			return v
		}
		v.needsCenter = false
		bounds := scene.Bounds()
		if v.centerEntity {
			bounds, _ = selectionBounds(selection, scene)
		}
		return v.centerOn(bounds)
	}
	if reveal {
		return v.Reveal(selection, scene)
	}
	return v.clamp()
}

func (v Viewport) Reveal(selection values.Selection, scene canvas.Scene) Viewport {
	if !v.measurable() {
		return v
	}
	bounds, ok := selectionBounds(selection, scene)
	if !ok {
		return v.clamp()
	}
	origin, size := bounds.Origin(), bounds.Size()
	state := v.scroll()
	if v.infinite {
		v.position.X = revealPosition(v.position.X, state.ViewW, origin.X, size.Width)
		v.position.Y = revealPosition(v.position.Y, state.ViewH, origin.Y, size.Height)
		return v
	}
	span := traits.ItemSpan{X: origin.X, Y: origin.Y, W: size.Width, H: size.Height}
	state = traits.ScrollReveal(state, traits.ScrollConfig{}, span)
	state = traits.ScrollRevealX(state, traits.ScrollConfig{}, span)
	return v.at(state)
}

func selectionBounds(selection values.Selection, scene canvas.Scene) (values.Rect, bool) {
	ref, _ := selection.Entity()
	if box, ok := scene.Box(ref); ok {
		return box.Rect(), true
	}
	return scene.RouteBounds(ref)
}

func revealPosition(position, viewport, start, length int) int {
	end := start + length
	if length <= viewport {
		return min(max(position, end-viewport), start)
	}
	// A large selection can cover the viewport. Keep the current position
	// when it does, otherwise expose as much of the selection as possible.
	return min(max(position, start), end-viewport)
}

func (v Viewport) PanBy(delta values.Point) Viewport {
	v.needsCenter = false
	v.position.X += delta.X
	v.position.Y += delta.Y
	return v.clamp()
}

func (v Viewport) Pan(pane values.Ref, direction values.Direction) Viewport {
	if pane != canvasPane {
		return v
	}
	var delta values.Point
	switch direction {
	case "left":
		delta.X = -1
	case "right":
		delta.X = 1
	case "up":
		delta.Y = -1
	case "down":
		delta.Y = 1
	default:
		return v
	}
	return v.PanBy(delta)
}

func (v Viewport) Center() Viewport {
	v.needsCenter, v.centerEntity = true, false
	return v
}

func (v Viewport) CenterSelection() Viewport {
	v.needsCenter, v.centerEntity = true, true
	return v
}

func (v Viewport) centerOn(bounds values.Rect) Viewport {
	if !v.infinite && !v.centerEntity {
		v.position = values.Point{}
		return v
	}
	screen, _ := v.measurements.Bounds(canvasPane)
	center, size := bounds.Center(), screen.Size()
	v.position = values.Point{X: center.X - size.Width/2, Y: center.Y - size.Height/2}
	return v.clamp()
}

func (v Viewport) clamp() Viewport {
	if v.infinite {
		return v
	}
	return v.at(traits.ScrollClamp(v.scroll(), traits.ScrollConfig{}))
}

func (v Viewport) WithInfinitePan(enabled bool) Viewport {
	v.infinite = enabled
	return v
}

func (v Viewport) WithOutline(offset int) Viewport {
	v.outline = offset
	return v
}

func (v Viewport) WithScreen(size values.Size) Viewport {
	v.screen = size
	return v
}

func (v Viewport) Screen() values.Size    { return v.screen }
func (v Viewport) Position() values.Point { return v.position }

func measuredPanes() []string {
	return []string{
		"canvas", "outline", "raw", "properties",
		"modal.form", "modal.help", "modal.slots", "modal.palette.picker", "modal.palette.form",
	}
}

func (v Viewport) Bounds() values.Geometry {
	bounds := map[values.Ref]values.Rect{}
	for _, id := range measuredPanes() {
		ref := pane(id)
		if rect, ok := v.measurements.Bounds(ref); ok {
			bounds[ref] = rect
		}
	}
	return values.NewGeometry(bounds, map[values.Ref]values.Point{
		canvasPane: v.position, pane("outline"): {Y: v.outline},
	})
}

func (v Viewport) SameBounds(other values.Geometry) bool {
	for _, id := range measuredPanes() {
		before, had := v.measurements.Bounds(pane(id))
		after, has := other.Bounds(pane(id))
		if before != after || had != has {
			return false
		}
	}
	return true
}

func (v Viewport) AtTop(ref values.Ref) bool    { return v.fact(ref, "atTop") }
func (v Viewport) AtBottom(ref values.Ref) bool { return v.fact(ref, "atBottom") }
func (v Viewport) AtLeft(ref values.Ref) bool   { return v.fact(ref, "atLeft") }
func (v Viewport) AtRight(ref values.Ref) bool  { return v.fact(ref, "atRight") }

func (v Viewport) fact(ref values.Ref, key string) bool {
	return !v.infinite && ref == canvasPane && traits.ScrollFacts(v.scroll(), traits.ScrollConfig{})[key] == true
}

func (v Viewport) measurable() bool {
	rect, ok := v.measurements.Bounds(canvasPane)
	size := rect.Size()
	return ok && size.Width > 0 && size.Height > 0
}

func (v Viewport) scroll() traits.ScrollState {
	rect, _ := v.measurements.Bounds(canvasPane)
	size := rect.Size()
	return traits.ScrollState{
		OffsetX: v.position.X, OffsetY: v.position.Y,
		ViewW: size.Width, ViewH: size.Height,
		ContentW: v.content.Width, ContentH: v.content.Height,
	}
}

func (v Viewport) at(state traits.ScrollState) Viewport {
	v.position = values.Point{X: state.OffsetX, Y: state.OffsetY}
	return v
}

func (v Viewport) SameCanvas(geometry values.Geometry) bool {
	current, has := v.measurements.Bounds(canvasPane)
	next, added := geometry.Bounds(canvasPane)
	return has == added && current.Size() == next.Size()
}
