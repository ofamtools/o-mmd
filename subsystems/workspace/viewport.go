package workspace

import (
	"ofam.dev/o-mmd/subsystems/canvas"
	"ofam.dev/o-mmd/subsystems/values"
	"ofam.dev/ochazuke/core"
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
}

func (v Viewport) Resize(geometry values.Geometry) Viewport {
	v.measurements = geometry
	return v
}

func (v Viewport) Reconcile(selection values.Selection, scene canvas.Scene, reveal bool) Viewport {
	v.content = scene.Bounds().Size()
	state := v.scroll()
	clamped := traits.ScrollClamp(state, traits.ScrollConfig{})
	if reveal || clamped != state {
		return v.Reveal(selection, scene)
	}
	return v
}

func (v Viewport) Reveal(selection values.Selection, scene canvas.Scene) Viewport {
	if !v.measurable() {
		return v
	}
	state := traits.ScrollClamp(v.scroll(), traits.ScrollConfig{})
	ref, _ := selection.Entity()
	if box, ok := scene.Box(ref); ok {
		origin, size := box.Rect().Origin(), box.Rect().Size()
		span := traits.ItemSpan{X: origin.X, Y: origin.Y, W: size.Width, H: size.Height}
		state = traits.ScrollReveal(state, traits.ScrollConfig{}, span)
		state = traits.ScrollRevealX(state, traits.ScrollConfig{}, span)
	}
	return v.at(state)
}

func (v Viewport) PanBy(delta values.Point) Viewport {
	state := v.scroll()
	state.OffsetX += delta.X
	state.OffsetY += delta.Y
	return v.at(traits.ScrollClamp(state, traits.ScrollConfig{}))
}

func (v Viewport) Pan(pane values.Ref, direction values.Direction) Viewport {
	if pane != canvasPane {
		return v
	}
	state, _, _ := traits.ScrollStep(v.scroll(), traits.ScrollConfig{}, scrollCommand(direction))
	return v.at(state)
}

func (v Viewport) Center() Viewport {
	v.position = values.Point{}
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

func (v Viewport) Bounds() values.Geometry {
	bounds := map[values.Ref]values.Rect{}
	for _, id := range []string{"canvas", "outline", "raw", "modal.form", "modal.palette", "modal.help"} {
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
	for _, id := range []string{"canvas", "outline", "raw", "modal.form", "modal.palette", "modal.help"} {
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
	return ref == canvasPane && traits.ScrollFacts(v.scroll(), traits.ScrollConfig{})[key] == true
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

func scrollCommand(direction values.Direction) core.Command {
	return core.Command{ID: "motion.scroll." + string(direction)}
}

func (v Viewport) SameCanvas(geometry values.Geometry) bool {
	current, has := v.measurements.Bounds(canvasPane)
	next, added := geometry.Bounds(canvasPane)
	return has == added && current.Size() == next.Size()
}
