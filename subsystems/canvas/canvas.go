// Package canvas places generic spatial graphs and paints clipped ANSI frames.
package canvas

// Canvas is the stateless entry to placement and painting.
type Canvas struct{}

func New() Canvas { return Canvas{} }

func (Canvas) Layout(graph Graph) Scene { return NewPlacement(graph).Build() }

func (Canvas) Paint(scene Scene, window Window, focused bool) Frame {
	return NewPainter(scene).Frame(window, focused)
}

func Layout(graph Graph) Scene { return NewPlacement(graph).Build() }

func Paint(scene Scene, window Window, focused bool) Frame {
	return NewPainter(scene).Frame(window, focused)
}
