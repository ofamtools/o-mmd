package canvas_test

import "ofam.dev/o-mmd/canvas"

// Compile-time blackbox API contract for package canvas.
// Do NOT alter these signatures without architect sign-off.
var (
	_ func() canvas.LayoutConfig                           = canvas.DefaultLayoutConfig
	_ func(canvas.Graph, canvas.LayoutConfig) canvas.Scene = canvas.Layout

	// Scene queries
	_ func(canvas.Scene) canvas.Rect                           = canvas.Scene.Bounds
	_ func(canvas.Scene) string                                = canvas.Scene.Direction
	_ func(canvas.Scene) []canvas.Box                          = canvas.Scene.Boxes
	_ func(canvas.Scene, string) (canvas.Box, bool)            = canvas.Scene.Box
	_ func(canvas.Scene) []canvas.Route                        = canvas.Scene.Routes
	_ func(canvas.Scene, string) (canvas.Route, bool)          = canvas.Scene.Route
	_ func(canvas.Scene) []canvas.ClusterBox                   = canvas.Scene.Clusters
	_ func(canvas.Scene) []canvas.PortBox                      = canvas.Scene.Ports
	_ func(canvas.Scene, string, canvas.NavDir) (string, bool) = canvas.Scene.Neighbor
	_ func(canvas.Scene) string                                = canvas.Scene.FirstID
	_ func(canvas.Scene, canvas.RenderOptions) canvas.Frame    = canvas.Scene.Render
)
