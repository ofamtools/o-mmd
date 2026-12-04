package domain_test

import "ofam.dev/o-mmd/domain"

// Compile-time blackbox API contract for package domain.
// Do NOT alter these signatures without architect sign-off.
var (
	// Constructors
	_ func(domain.Direction) domain.Diagram   = domain.New
	_ func(domain.DiagramData) domain.Diagram = domain.FromData
	_ func() domain.Diagram                   = domain.SampleC4
	_ func() domain.ZoomPath                  = domain.RootPath
	_ func(...string) domain.ZoomPath         = domain.NewZoomPath
	_ func() domain.Registry                  = domain.DefaultRegistry
	_ func(domain.Diagram) domain.History     = domain.NewHistory

	// ZoomPath queries
	_ func(domain.ZoomPath) bool                    = domain.ZoomPath.IsRoot
	_ func(domain.ZoomPath) int                     = domain.ZoomPath.Depth
	_ func(domain.ZoomPath) string                  = domain.ZoomPath.CurrentID
	_ func(domain.ZoomPath) domain.ZoomPath         = domain.ZoomPath.Parent
	_ func(domain.ZoomPath, string) domain.ZoomPath = domain.ZoomPath.Child
	_ func(domain.ZoomPath) []string                = domain.ZoomPath.Segments
	_ func(domain.ZoomPath, domain.ZoomPath) bool   = domain.ZoomPath.Equal
	_ func(domain.ZoomPath) string                  = domain.ZoomPath.String

	// Diagram queries (derived answers are data — zero mutation)
	_ func(domain.Diagram) domain.DiagramData                     = domain.Diagram.Data
	_ func(domain.Diagram) string                                 = domain.Diagram.Dialect
	_ func(domain.Diagram) domain.Direction                       = domain.Diagram.Direction
	_ func(domain.Diagram) domain.Level                           = domain.Diagram.Root
	_ func(domain.Diagram, domain.ZoomPath) (domain.Level, error) = domain.Diagram.Level
	_ func(domain.Diagram, string) (domain.StyleClass, bool)      = domain.Diagram.Class
	_ func(domain.Diagram) []domain.StyleClass                    = domain.Diagram.Classes
	_ func(domain.Diagram, string) (string, bool)                 = domain.Diagram.Prop
	_ func(domain.Diagram) []domain.Property                      = domain.Diagram.Properties
	_ func(domain.Diagram) []domain.Diagnostic                    = domain.Diagram.Diagnostics
	_ func(domain.Diagram) bool                                   = domain.Diagram.Valid
	_ func(domain.Diagram) []domain.OutlineEntry                  = domain.Diagram.Outline

	// Diagram atomic copy-on-write mutations
	_ func(domain.Diagram, domain.ZoomPath, domain.NodeData) (domain.Diagram, domain.ChangeSet, error)        = domain.Diagram.AddNode
	_ func(domain.Diagram, domain.ZoomPath, string) (domain.Diagram, domain.ChangeSet, error)                 = domain.Diagram.DeleteNode
	_ func(domain.Diagram, domain.ZoomPath, string, string, string) (domain.Diagram, domain.ChangeSet, error) = domain.Diagram.SetNodeProp
	_ func(domain.Diagram, domain.ZoomPath, domain.EdgeData) (domain.Diagram, domain.ChangeSet, error)        = domain.Diagram.Connect
	_ func(domain.Diagram, domain.ZoomPath, string) (domain.Diagram, domain.ChangeSet, error)                 = domain.Diagram.Disconnect
	_ func(domain.Diagram, domain.ZoomPath, string, string, string) (domain.Diagram, domain.ChangeSet, error) = domain.Diagram.SetEdgeProp
	_ func(domain.Diagram, domain.ZoomPath, domain.GroupData) (domain.Diagram, domain.ChangeSet, error)       = domain.Diagram.GroupNodes
	_ func(domain.Diagram, domain.ZoomPath, string) (domain.Diagram, domain.ChangeSet, error)                 = domain.Diagram.Ungroup
	_ func(domain.Diagram, domain.ZoomPath, string) (domain.Diagram, domain.ChangeSet, error)                 = domain.Diagram.OpenChildGraph
	_ func(domain.Diagram, domain.ZoomPath, string, []string) (domain.Diagram, domain.ChangeSet, error)       = domain.Diagram.NestInto
	_ func(domain.Diagram, domain.ZoomPath, string) (domain.Diagram, domain.ChangeSet, error)                 = domain.Diagram.PromoteOut
	_ func(domain.Diagram, domain.ZoomPath, domain.Direction) (domain.Diagram, domain.ChangeSet, error)       = domain.Diagram.SetDirection
	_ func(domain.Diagram, domain.StyleClass) (domain.Diagram, domain.ChangeSet, error)                       = domain.Diagram.SetClass
	_ func(domain.Diagram, string) (domain.Diagram, domain.ChangeSet, error)                                  = domain.Diagram.DeleteClass
	_ func(domain.Diagram, string, string) (domain.Diagram, domain.ChangeSet, error)                          = domain.Diagram.SetProp

	// Level queries
	_ func(domain.Level) domain.ZoomPath              = domain.Level.Path
	_ func(domain.Level) int                          = domain.Level.Depth
	_ func(domain.Level) bool                         = domain.Level.IsRoot
	_ func(domain.Level) domain.Direction             = domain.Level.Direction
	_ func(domain.Level) (domain.Node, bool)          = domain.Level.ParentNode
	_ func(domain.Level) (domain.Level, bool)         = domain.Level.Parent
	_ func(domain.Level) []domain.Breadcrumb          = domain.Level.Breadcrumbs
	_ func(domain.Level) []domain.Node                = domain.Level.Nodes
	_ func(domain.Level, string) (domain.Node, bool)  = domain.Level.Node
	_ func(domain.Level) int                          = domain.Level.NodeCount
	_ func(domain.Level) []domain.Edge                = domain.Level.Edges
	_ func(domain.Level, string) (domain.Edge, bool)  = domain.Level.Edge
	_ func(domain.Level) int                          = domain.Level.EdgeCount
	_ func(domain.Level) []domain.Group               = domain.Level.Groups
	_ func(domain.Level, string) (domain.Group, bool) = domain.Level.Group
	_ func(domain.Level) []domain.BoundaryPort        = domain.Level.BoundaryPorts
	_ func(domain.Level) []domain.BoundaryPort        = domain.Level.IncomingPorts
	_ func(domain.Level) []domain.BoundaryPort        = domain.Level.OutgoingPorts
	_ func(domain.Level) []domain.Diagnostic          = domain.Level.Diagnostics
	_ func(domain.Level) bool                         = domain.Level.Valid

	// Node queries (one instance, many answers)
	_ func(domain.Node) string                 = domain.Node.ID
	_ func(domain.Node) string                 = domain.Node.Label
	_ func(domain.Node) string                 = domain.Node.Shape
	_ func(domain.Node) string                 = domain.Node.Class
	_ func(domain.Node) string                 = domain.Node.ChildLink
	_ func(domain.Node, string) (string, bool) = domain.Node.Prop
	_ func(domain.Node) []domain.Property      = domain.Node.Properties
	_ func(domain.Node) (int, int)             = domain.Node.Offset
	_ func(domain.Node) []domain.Edge          = domain.Node.Incoming
	_ func(domain.Node) []domain.Edge          = domain.Node.Outgoing
	_ func(domain.Node) []domain.Node          = domain.Node.Neighbors
	_ func(domain.Node) (domain.Group, bool)   = domain.Node.Group
	_ func(domain.Node) bool                   = domain.Node.HasChildren
	_ func(domain.Node) bool                   = domain.Node.IsLinked
	_ func(domain.Node) bool                   = domain.Node.CanZoomIn
	_ func(domain.Node) int                    = domain.Node.ChildCount
	_ func(domain.Node) domain.ZoomPath        = domain.Node.ChildPath
	_ func(domain.Node) (domain.Level, bool)   = domain.Node.ChildLevel
	_ func(domain.Node) domain.Level           = domain.Node.ParentLevel
	_ func(domain.Node) domain.NodeData        = domain.Node.Data

	// Edge queries
	_ func(domain.Edge) string                 = domain.Edge.ID
	_ func(domain.Edge) string                 = domain.Edge.FromID
	_ func(domain.Edge) string                 = domain.Edge.ToID
	_ func(domain.Edge) string                 = domain.Edge.Label
	_ func(domain.Edge) string                 = domain.Edge.Kind
	_ func(domain.Edge, string) (string, bool) = domain.Edge.Prop
	_ func(domain.Edge) []domain.Property      = domain.Edge.Properties
	_ func(domain.Edge) (domain.Node, bool)    = domain.Edge.Source
	_ func(domain.Edge) (domain.Node, bool)    = domain.Edge.Target
	_ func(domain.Edge) bool                   = domain.Edge.IsDangling
	_ func(domain.Edge) bool                   = domain.Edge.IsSelfLoop
	_ func(domain.Edge) domain.EdgeData        = domain.Edge.Data

	// Group queries
	_ func(domain.Group) string                 = domain.Group.ID
	_ func(domain.Group) string                 = domain.Group.Label
	_ func(domain.Group) domain.Direction       = domain.Group.Direction
	_ func(domain.Group, string) (string, bool) = domain.Group.Prop
	_ func(domain.Group) []domain.Property      = domain.Group.Properties
	_ func(domain.Group) []domain.Node          = domain.Group.Members
	_ func(domain.Group, string) bool           = domain.Group.Contains
	_ func(domain.Group) domain.GroupData       = domain.Group.Data

	// BoundaryPort queries
	_ func(domain.BoundaryPort) string          = domain.BoundaryPort.ID
	_ func(domain.BoundaryPort) domain.PortSide = domain.BoundaryPort.Side
	_ func(domain.BoundaryPort) domain.Node     = domain.BoundaryPort.ExternalNode
	_ func(domain.BoundaryPort) domain.Edge     = domain.BoundaryPort.Edge
	_ func(domain.BoundaryPort) string          = domain.BoundaryPort.Label

	// Registry queries
	_ func(domain.Registry, string) (domain.ShapeSpec, bool)   = domain.Registry.Shape
	_ func(domain.Registry) []domain.ShapeSpec                 = domain.Registry.Shapes
	_ func(domain.Registry, string) string                     = domain.Registry.NextShape
	_ func(domain.Registry, string) (domain.EdgeSpec, bool)    = domain.Registry.EdgeKind
	_ func(domain.Registry) []domain.EdgeSpec                  = domain.Registry.EdgeKinds
	_ func(domain.Registry, string) string                     = domain.Registry.NextEdgeKind
	_ func(domain.Registry, string) (domain.StyleClass, bool)  = domain.Registry.Preset
	_ func(domain.Registry) []domain.StyleClass                = domain.Registry.Presets
	_ func(domain.Registry, string) string                     = domain.Registry.NextPreset
	_ func(domain.Registry, string) (domain.DialectSpec, bool) = domain.Registry.Dialect
	_ func(domain.Registry) []domain.DialectSpec               = domain.Registry.Dialects

	// History queries & transitions
	_ func(domain.History) domain.Diagram                                   = domain.History.Current
	_ func(domain.History) bool                                             = domain.History.CanUndo
	_ func(domain.History) bool                                             = domain.History.CanRedo
	_ func(domain.History) int                                              = domain.History.UndoCount
	_ func(domain.History) int                                              = domain.History.RedoCount
	_ func(domain.History) []domain.ChangeSet                               = domain.History.Entries
	_ func(domain.History, domain.Diagram, domain.ChangeSet) domain.History = domain.History.Commit
	_ func(domain.History) (domain.History, domain.ChangeSet, bool)         = domain.History.Undo
	_ func(domain.History) (domain.History, domain.ChangeSet, bool)         = domain.History.Redo
)
