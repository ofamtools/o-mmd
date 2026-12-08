package presentation

import (
	"ofam.dev/o-mmd/subsystems/values"
	"ofam.dev/ochazuke/ui"
)

func View(snapshot Snapshot) ui.ViewNode { return NewPage(snapshot).View() }

func PropertiesFor(snapshot Snapshot, ref values.Ref) Properties {
	return NewProperties(snapshot, ref)
}
