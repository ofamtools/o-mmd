// Package domain defines the pure business model for diagrams, hierarchical
// C4 zoom levels, boundary ports, diagnostics, atomic mutations, and history.
//
// domain imports Go standard library packages only. It has zero knowledge of
// terminal UIs, Mermaid syntax, codecs, or file I/O.
package domain

// Direction is the primary layout flow direction of a graph level.
type Direction string

const (
	DirTD Direction = "TD"
	DirLR Direction = "LR"
	DirBT Direction = "BT"
	DirRL Direction = "RL"
)

// PortSide indicates whether a boundary port enters or exits a zoomed level.
type PortSide string

const (
	PortIn  PortSide = "in"
	PortOut PortSide = "out"
)

// Severity classifies a diagram validation diagnostic.
type Severity string

const (
	SeverityError   Severity = "error"
	SeverityWarning Severity = "warning"
)

// --- Plain Serializable Data Structures (for codecs & construction) ---

// DiagramData is the plain, JSON-serializable data representation of a full
// multi-level diagram. Callers interact with the encapsulated Diagram value
// object; codecs serialize and deserialize DiagramData.
type DiagramData struct {
	Dialect   string                `json:"dialect"`
	Direction Direction             `json:"direction"`
	Root      GraphData             `json:"root"`
	Classes   map[string]StyleClass `json:"classes,omitempty"`
	Props     map[string]string     `json:"props,omitempty"`
}

// GraphData is the plain data for one level of the diagram hierarchy.
// Root and any composite node's Children share this exact structure.
type GraphData struct {
	Direction Direction           `json:"direction,omitempty"`
	Order     []string            `json:"order,omitempty"`
	Nodes     map[string]NodeData `json:"nodes,omitempty"`
	Edges     []EdgeData          `json:"edges,omitempty"`
	Groups    []GroupData         `json:"groups,omitempty"`
}

// NodeData is the plain data for one node/rectangle.
// A node with non-nil Children or non-empty ChildLink is zoomable (C4 composite).
type NodeData struct {
	ID        string            `json:"id"`
	Label     string            `json:"label"`
	Shape     string            `json:"shape,omitempty"`
	Class     string            `json:"class,omitempty"`
	ChildLink string            `json:"childLink,omitempty"`
	Props     map[string]string `json:"props,omitempty"`
	Children  *GraphData        `json:"children,omitempty"`
}

// EdgeData is the plain data for one connection between two nodes in a level.
type EdgeData struct {
	ID    string            `json:"id,omitempty"`
	From  string            `json:"from"`
	To    string            `json:"to"`
	Label string            `json:"label,omitempty"`
	Kind  string            `json:"kind,omitempty"`
	Props map[string]string `json:"props,omitempty"`
}

// GroupData is the plain data for an intra-level visual grouping (subgraph).
type GroupData struct {
	ID        string            `json:"id"`
	Label     string            `json:"label"`
	NodeIDs   []string          `json:"nodeIDs,omitempty"`
	Direction Direction         `json:"direction,omitempty"`
	Props     map[string]string `json:"props,omitempty"`
}

// StyleClass is a declarative visual class definition (e.g. C4 app/biz/dat).
type StyleClass struct {
	Name         string `json:"name"`
	Description  string `json:"description,omitempty"`
	DefaultShape string `json:"defaultShape,omitempty"`
	Fill         string `json:"fill,omitempty"`
	Stroke       string `json:"stroke,omitempty"`
	StrokeWidth  string `json:"strokeWidth,omitempty"`
	DashArray    string `json:"dashArray,omitempty"`
	Color        string `json:"color,omitempty"`
	Tone         string `json:"tone,omitempty"`
}

// --- Declarative Registry Specs (loaded from domain/data/*.json) ---

// ShapeSpec declares one node shape in data.
type ShapeSpec struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Open  string `json:"open"`
	Close string `json:"close"`
	Frame string `json:"frame"`
}

// EdgeSpec declares one edge style in data.
type EdgeSpec struct {
	ID            string `json:"id"`
	Label         string `json:"label"`
	Token         string `json:"token"`
	LabeledPrefix string `json:"labeledPrefix"`
	LabeledSuffix string `json:"labeledSuffix"`
	LinkStyle     string `json:"linkStyle"`
}

// DialectSpec declares one diagram dialect in data.
type DialectSpec struct {
	ID               string      `json:"id"`
	Label            string      `json:"label"`
	Header           string      `json:"header"`
	Aliases          []string    `json:"aliases,omitempty"`
	Directions       []Direction `json:"directions"`
	DefaultDirection Direction   `json:"defaultDirection"`
}

// --- Derived Value Objects (Answers Are Data) ---

// Property is one uniformly inspectable and editable property on any entity.
// There are zero hidden or immutable/read-only categories.
type Property struct {
	Key     string
	Label   string
	Value   string
	Kind    string   // "text", "enum", "path"
	Choices []string // populated for enum properties (e.g. shape, class, edge kind)
}

// Breadcrumb represents one step along a ZoomPath from Root to a zoomed Level.
type Breadcrumb struct {
	NodeID string // empty for Root
	Label  string
	Path   ZoomPath
}

// Diagnostic is a non-mutating validation finding on a Diagram or Level.
type Diagnostic struct {
	Severity Severity
	Code     string
	Message  string
	Path     ZoomPath
	TargetID string
}

// OutlineEntry represents one node in the hierarchical C4 architecture tree.
type OutlineEntry struct {
	Path       ZoomPath
	ParentPath ZoomPath
	NodeID     string
	Label      string
	Class      string
	Depth      int
	ChildCount int
	Zoomable   bool
	Linked     bool
}

// ChangeSet describes one atomic, immutable diagram transition.
type ChangeSet struct {
	Op      string
	Summary string
	Path    ZoomPath
	Target  string
}

// --- Encapsulated Blackbox Value Objects ---

// ZoomPath addresses a level inside a Diagram hierarchy (empty = Root).
type ZoomPath struct {
	segments []string
}

// Diagram is the immutable root value object owning a multi-level diagram.
// Construct once (New, FromData, SampleC4), query freely, and produce new
// snapshots via atomic copy-on-write transitions.
type Diagram struct {
	data DiagramData
}

// Level is an immutable blackbox view of one C4 zoom level inside a Diagram.
type Level struct {
	diagram Diagram
	path    ZoomPath
	graph   GraphData
}

// Node is an immutable blackbox view of one node within its Level context.
type Node struct {
	level Level
	data  NodeData
}

// Edge is an immutable blackbox view of one edge within its Level context.
type Edge struct {
	level Level
	data  EdgeData
}

// Group is an immutable blackbox view of one intra-level grouping.
type Group struct {
	level Level
	data  GroupData
}

// BoundaryPort is a derived incoming or outgoing connection crossing between
// a zoomed-in Level and its parent Level.
type BoundaryPort struct {
	id           string
	side         PortSide
	externalNode Node
	edge         Edge
}

// Registry holds the declarative shape, edge, preset, and dialect specs
// loaded from embedded JSON data.
type Registry struct {
	shapes   []ShapeSpec
	edges    []EdgeSpec
	presets  []StyleClass
	dialects []DialectSpec
}

// History is an immutable undo/redo timeline over Diagram snapshots.
type History struct {
	states  []Diagram
	changes []ChangeSet
	cursor  int
}
