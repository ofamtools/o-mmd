// Package canvas provides a domain-agnostic 2D spatial layout engine and
// Unicode box-drawing renderer producing styled terminal frames for ui.KindRaw.
//
// canvas has zero knowledge of diagram syntaxes or domain nouns.
package canvas

import "ofam.dev/ochazuke/ui"

// NavDir is a cardinal spatial navigation direction on the 2D canvas.
type NavDir string

const (
	NavLeft  NavDir = "left"
	NavRight NavDir = "right"
	NavUp    NavDir = "up"
	NavDown  NavDir = "down"
)

// Point is an integer cell coordinate on the canvas.
type Point struct {
	X int
	Y int
}

// Rect is an integer cell rectangle on the canvas.
type Rect struct {
	X int
	Y int
	W int
	H int
}

// Center returns the geometric center cell of r.
func (r Rect) Center() Point {
	return Point{X: r.X + r.W/2, Y: r.Y + r.H/2}
}

// Graph is the pure generic input to the 2D layout engine.
type Graph struct {
	Direction string // "TD", "LR", "BT", "RL"
	Items     []Item
	Links     []Link
	Clusters  []Cluster
	Ports     []Port
}

// Item is one positioned rectangular unit on the canvas.
type Item struct {
	ID      string
	Label   string
	Frame   string // "rect", "rounded", "pill", "diamond", "cylinder", "double", "circle", "hex"
	Badge   string // optional short indicator (e.g. "⊞ 4")
	Accent  string // optional ui.Theme tone name
	Nested  bool   // true when the item can be drilled into
	OffsetX int    // optional manual horizontal nudge
	OffsetY int    // optional manual vertical nudge
}

// Link is a directed or undirected connector between two items.
type Link struct {
	ID    string
	From  string
	To    string
	Label string
	Style string // "solid", "dotted", "thick", "open", "both"
}

// Cluster visually encloses a set of sibling items.
type Cluster struct {
	ID      string
	Label   string
	ItemIDs []string
}

// Port represents an external boundary stub entering or exiting the canvas.
type Port struct {
	ID        string
	Side      string // "in" or "out"
	PeerLabel string
	EdgeLabel string
}

// LayoutConfig controls spacing and box sizing for Layout.
type LayoutConfig struct {
	MinBoxW int
	MaxBoxW int
	GapX    int
	GapY    int
	PadX    int
	PadY    int
}

// RenderOptions parameterizes Scene.Render without mutating the Scene.
type RenderOptions struct {
	Theme         ui.Theme
	SelectedID    string
	ConnectFromID string
	ViewportX     int
	ViewportY     int
	Width         int
	Height        int
	ShowPorts     bool
	ShowBadges    bool
}

// Box is one laid-out Item with its computed Rect.
type Box struct {
	Item Item
	Rect Rect
	Rank int
}

// Route is one routed orthogonal polyline for a Link.
type Route struct {
	Link     Link
	Points   []Point
	LabelPos Point
	HasLabel bool
}

// ClusterBox is one laid-out Cluster with its enclosing Rect.
type ClusterBox struct {
	Cluster Cluster
	Rect    Rect
}

// PortBox is one laid-out boundary Port stub with its Rect.
type PortBox struct {
	Port Port
	Rect Rect
}

// Frame is the rendered, viewport-clipped ANSI output ready for ui.KindRaw.
type Frame struct {
	Lines    []string
	Bounds   Rect
	Viewport Rect
}

// Scene is the immutable blackbox result of Layout(g, cfg).
// Construct once, then query geometry, spatial neighbors, and render frames.
type Scene struct {
	direction string
	bounds    Rect
	boxes     []Box
	boxIndex  map[string]int
	routes    []Route
	routeIdx  map[string]int
	clusters  []ClusterBox
	ports     []PortBox
}
