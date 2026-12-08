package diagrams_test

import (
	"ofam.dev/o-mmd/subsystems/diagrams"
	"ofam.dev/o-mmd/subsystems/values"
)

// Preserve the peer's published signatures at each integration boundary.
var (
	_ func() diagrams.Diagrams                                                               = diagrams.New
	_ func(diagrams.Diagram, values.Ref) (diagrams.Entity, bool)                             = diagrams.Inspect
	_ func(diagrams.Diagram, values.Change) (diagrams.Diagram, error)                        = diagrams.Apply
	_ func(diagrams.Diagram) []values.Diagnostic                                             = diagrams.Validate
	_ func(diagrams.Level, []values.Property) diagrams.Diagram                               = diagrams.NewDiagram
	_ func(values.Path, []diagrams.Entity) diagrams.Level                                    = diagrams.NewLevel
	_ func(values.Ref, []values.Property, *diagrams.Level, values.Lineage) diagrams.Entity   = diagrams.NewEntity
	_ func(diagrams.Diagram, values.Path) (diagrams.Level, bool)                             = diagrams.Diagram.Level
	_ func(diagrams.Diagram, values.Path) diagrams.Level                                     = diagrams.Diagram.ClosestLevel
	_ func(diagrams.Transaction, values.Change) (diagrams.Diagram, diagrams.Transfer, error) = diagrams.Transaction.CommitWithTransfer
	_ func(diagrams.Transfer, values.Selection) values.Selection                             = diagrams.Transfer.Selection
)
