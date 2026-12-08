package canvas_test

import (
	"ofam.dev/o-mmd/subsystems/canvas"
	"ofam.dev/o-mmd/subsystems/values"
)

// The Stage 2 entry and value queries are the host cutover contract.
var (
	_ func() canvas.Canvas                                                                                    = canvas.New
	_ func(canvas.Graph) canvas.Scene                                                                         = canvas.Layout
	_ func(canvas.Scene, canvas.Window, bool) canvas.Frame                                                    = canvas.Paint
	_ func(canvas.Canvas, canvas.Graph) canvas.Scene                                                          = canvas.Canvas.Layout
	_ func(canvas.Canvas, canvas.Scene, canvas.Window, bool) canvas.Frame                                     = canvas.Canvas.Paint
	_ func([]values.Item, []values.Link, []values.Cluster, values.Direction, values.Definitions) canvas.Graph = canvas.NewGraph
	_ func(canvas.Graph) canvas.Placement                                                                     = canvas.NewPlacement
	_ func(canvas.Placement) canvas.Scene                                                                     = canvas.Placement.Build
	_ func(canvas.Scene) canvas.Routing                                                                       = canvas.NewRouting
	_ func(canvas.Routing, []values.Link) []canvas.Route                                                      = canvas.Routing.Routes
	_ func(canvas.Scene) canvas.Painter                                                                       = canvas.NewPainter
	_ func(canvas.Painter, canvas.Window, bool) canvas.Frame                                                  = canvas.Painter.Frame
	_ func(values.Rect, values.Ref, map[string]string, values.TextMetrics) canvas.Window                      = canvas.NewWindow
	_ func(canvas.Window) values.Rect                                                                         = canvas.Window.Bounds
	_ func(canvas.Window) values.Ref                                                                          = canvas.Window.SelectedID
	_ func(canvas.Window, string) string                                                                      = canvas.Window.SGR
	_ func(canvas.Scene) values.Rect                                                                          = canvas.Scene.Bounds
	_ func(canvas.Scene) []values.Box                                                                         = canvas.Scene.Boxes
	_ func(canvas.Scene, values.Ref) (values.Box, bool)                                                       = canvas.Scene.Box
	_ func(canvas.Scene) []canvas.Route                                                                       = canvas.Scene.Routes
	_ func(canvas.Scene) (values.Ref, bool)                                                                   = canvas.Scene.FirstID
	_ func(canvas.Scene, values.Ref, values.Direction) (values.Ref, bool)                                     = canvas.Scene.Neighbor
	_ func(canvas.Route) []values.Point                                                                       = canvas.Route.Points
	_ func(canvas.Route) values.Point                                                                         = canvas.Route.Label
	_ func(canvas.Route) string                                                                               = canvas.Route.Glyph
	_ func(canvas.Frame) []string                                                                             = canvas.Frame.Lines
	_ func(canvas.Frame) values.Size                                                                          = canvas.Frame.Size
)
