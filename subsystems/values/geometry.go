package values

import (
	"maps"
	"slices"
)

// Point and Size are geometry inputs measured in cells.
type Point struct{ X, Y int }
type Size struct{ Width, Height int }

// Direction is a layout or movement direction.
type Direction string

// TextMetrics supplies pure text measurement and wrapping.
type TextMetrics interface {
	Width(string) int
	Wrap(string, int) []string
}

// Rect is a rectangle with an origin and size.
type Rect struct {
	origin Point
	size   Size
}

func NewRect(origin Point, size Size) Rect {
	return Rect{origin: origin, size: size}
}

func (r Rect) Origin() Point { return r.origin }
func (r Rect) Size() Size    { return r.size }
func (r Rect) Center() Point {
	return r.origin.offset(r.size.half())
}

func (p Point) offset(delta Point) Point {
	return Point{X: p.X + delta.X, Y: p.Y + delta.Y}
}

func (s Size) half() Point {
	return Point{X: s.Width / 2, Y: s.Height / 2}
}

// Box associates a rectangle with its placed identity.
type Box struct {
	ref  Ref
	rect Rect
}

func NewBox(ref Ref, rect Rect) Box {
	return Box{ref: ref, rect: rect}
}

func (b Box) Ref() Ref   { return b.ref }
func (b Box) Rect() Rect { return b.rect }

// Geometry is a snapshot of pane bounds and scroll offsets.
type Geometry struct {
	bounds  map[Ref]Rect
	offsets map[Ref]Point
}

func NewGeometry(bounds map[Ref]Rect, offsets map[Ref]Point) Geometry {
	return Geometry{bounds: maps.Clone(bounds), offsets: maps.Clone(offsets)}
}

func (g Geometry) Bounds(pane Ref) (Rect, bool) {
	bounds, ok := g.bounds[pane]
	return bounds, ok
}

func (g Geometry) Offset(pane Ref) (Point, bool) {
	offset, ok := g.offsets[pane]
	return offset, ok
}

// Item is a renderable ref with a label and semantic style.
type Item struct {
	ref   Ref
	label string
	style string
}

func NewItem(ref Ref, label, style string) Item {
	return Item{ref: ref, label: label, style: style}
}

func (i Item) Ref() Ref      { return i.ref }
func (i Item) Label() string { return i.label }
func (i Item) Style() string { return i.style }

// Link connects two renderable identities.
type Link struct {
	endpoints [2]Ref
	style     string
	routing   LinkRouting
}

func NewLink(from, to Ref, style string) Link {
	return Link{endpoints: [2]Ref{from, to}, style: style}
}

func (l Link) Endpoints() (Ref, Ref) { return l.endpoints[0], l.endpoints[1] }
func (l Link) Style() string         { return l.style }

// LinkRouting describes optional attachment, path, and arrow choices.
type LinkRouting struct {
	fromSide, toSide                 string
	fromOffset, toOffset, bendOffset int
	arrows                           string
}

func NewLinkRouting(fromSide, toSide string, fromOffset, toOffset, bendOffset int, arrows string) LinkRouting {
	return LinkRouting{fromSide: fromSide, toSide: toSide, fromOffset: fromOffset, toOffset: toOffset, bendOffset: bendOffset, arrows: arrows}
}

func (r LinkRouting) FromSide() string { return r.fromSide }
func (r LinkRouting) ToSide() string   { return r.toSide }
func (r LinkRouting) FromOffset() int  { return r.fromOffset }
func (r LinkRouting) ToOffset() int    { return r.toOffset }
func (r LinkRouting) BendOffset() int  { return r.bendOffset }
func (r LinkRouting) Arrows() string   { return r.arrows }

func (l Link) Routing() LinkRouting { return l.routing }

func (l Link) WithRouting(routing LinkRouting) Link {
	l.routing = routing
	return l
}

// Cluster is a collection of identities with a shared frame style.
type Cluster struct {
	members []Ref
	style   string
}

func NewCluster(members []Ref, style string) Cluster {
	return Cluster{members: slices.Clone(members), style: style}
}

func (c Cluster) Members() []Ref { return slices.Clone(c.members) }
func (c Cluster) Style() string  { return c.style }
