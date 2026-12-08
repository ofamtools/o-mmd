package canvas

import (
	"slices"

	"ofam.dev/o-mmd/subsystems/values"
)

// Painter renders a spatial snapshot without altering it.
type Painter struct{ scene Scene }

func NewPainter(scene Scene) Painter { return Painter{scene: scene} }

func (p Painter) Frame(window Window, focused bool) Frame {
	visible := window.visible(p.scene.Bounds())
	s := newSurface(visible, window.metrics(p.scene.textMetrics()), window.SGR("canvas.background"), window.SGR("canvas"))
	glyphs := newGlyphCatalog(p.scene.glyphDefinitions())
	p.paintClusters(s, glyphs, window, focused)
	p.paintRoutes(s, glyphs, window)
	p.paintPorts(s, glyphs, window, focused)
	p.paintItems(s, glyphs, window, focused)
	return newFrame(s.lines(), visible.Size())
}

func (p Painter) selectionRole(id values.Ref, window Window, focused bool) (border, fill string) {
	if id == (values.Ref{}) || id != window.SelectedID() {
		return "", ""
	}
	if focused {
		return "focus.border", "selected"
	}
	return "selected.inactive", "selected.inactive"
}

func (p Painter) paintClusters(s *surface, glyphs glyphCatalog, window Window, focused bool) {
	for _, shape := range p.scene.clusterShapes() {
		bounds := shape.bounds()
		border, fill := p.shapeStyle(shape, window, focused, "canvas.cluster", "muted")
		s.border(bounds, glyphs.frame(shape.glyph(), "rounded"), border)
		s.textLines(add(bounds.Origin(), values.Point{X: 2, Y: 1}), plainLines(shape.title()), fill)
	}
}

func (p Painter) paintRoutes(s *surface, glyphs glyphCatalog, window Window) {
	routes := p.scene.Routes()
	style := window.style("canvas.edge", "muted")
	s.links(routes, glyphs, style, p.scene.Direction())
	for _, route := range routes {
		if route.hasLabel() {
			s.textLines(route.Label(), plainLines(route.Text()), style)
		}
	}
}

func (p Painter) paintPorts(s *surface, glyphs glyphCatalog, window Window, focused bool) {
	for _, shape := range p.scene.portShapes() {
		border, fill := p.shapeStyle(shape, window, focused, "canvas.port", "muted")
		s.port(shape, glyphs.link(shape.glyph()), p.scene.Direction(), border, fill)
	}
}

func (p Painter) paintItems(s *surface, glyphs glyphCatalog, window Window, focused bool) {
	for _, shape := range p.scene.itemShapes() {
		border, fill := p.shapeStyle(shape, window, focused, "text")
		s.box(shape, glyphs.frame(shape.glyph(), "rect"), border, fill)
	}
}

func (p Painter) shapeStyle(shape placedShape, window Window, focused bool, fallback ...string) (border, fill string) {
	if border, fill := p.selectionRole(shape.ref(), window, focused); border != "" {
		return window.SGR(border), window.SGR(fill)
	}
	if shape.ref() != (values.Ref{}) && shape.ref() == window.connection() {
		accent := window.SGR("accent")
		return accent, accent
	}
	style := window.style(append([]string{shape.detail("tone")}, fallback...)...)
	return style, style
}

// Frame is a detached clipped image measured in display cells.
type Frame struct {
	lines []string
	size  values.Size
}

func newFrame(lines []string, size values.Size) Frame {
	return Frame{lines: lines, size: size}
}

func (f Frame) Lines() []string   { return slices.Clone(f.lines) }
func (f Frame) Size() values.Size { return f.size }
