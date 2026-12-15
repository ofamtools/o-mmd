package canvas

import (
	"maps"

	"ofam.dev/o-mmd/subsystems/values"
)

// Window is the paint input. Focus is supplied separately for each frame.
type Window struct {
	bounds      values.Rect
	selected    values.Ref
	connectFrom values.Ref
	palette     map[string]string
	text        values.TextMetrics
}

// NewWindow stores resolved SGR roles and the visible rectangle. For painting,
// Wrap(text, 1) must keep each grapheme together, even when wider than one cell.
func NewWindow(bounds values.Rect, selected values.Ref, palette map[string]string, text values.TextMetrics) Window {
	return Window{bounds: bounds, selected: selected, palette: maps.Clone(palette), text: text}
}

func (w Window) Bounds() values.Rect    { return w.bounds }
func (w Window) SelectedID() values.Ref { return w.selected }
func (w Window) SGR(role string) string { return w.palette[role] }

// MarkConnection marks the origin of an in-progress connection.
func (w Window) MarkConnection(ref values.Ref) Window {
	w.connectFrom = ref
	return w
}

func (w Window) connection() values.Ref { return w.connectFrom }

func (w Window) metrics(fallback values.TextMetrics) values.TextMetrics {
	if w.text != nil {
		return w.text
	}
	return fallback
}

func (w Window) visible(scene values.Rect) values.Rect {
	o, s := w.bounds.Origin(), w.bounds.Size()
	extent, origin := scene.Size(), scene.Origin()
	if s.Width <= 0 {
		s.Width = max(0, origin.X+extent.Width-o.X)
	}
	if s.Height <= 0 {
		s.Height = max(0, origin.Y+extent.Height-o.Y)
	}
	return values.NewRect(o, s)
}

func (w Window) style(roles ...string) string {
	for _, role := range roles {
		if style := w.SGR(role); style != "" {
			return style
		}
	}
	return ""
}
