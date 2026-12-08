// Package presentation projects settled workspace state into native UI data.
package presentation

import (
	"ofam.dev/o-mmd/subsystems/values"
	"ofam.dev/ochazuke/ui"
)

// Presentation is the stateless entry point for pure projections.
type Presentation struct{}

func New() Presentation { return Presentation{} }

func (Presentation) View(snapshot Snapshot) ui.ViewNode { return NewPage(snapshot).View() }

func (Presentation) PropertiesFor(snapshot Snapshot, ref values.Ref) Properties {
	return NewProperties(snapshot, ref)
}
