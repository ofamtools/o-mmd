package documents

import (
	"slices"

	"ofam.dev/o-mmd/subsystems/diagrams"
	"ofam.dev/o-mmd/subsystems/values"
)

// History is a persistent sequence of graph snapshots with a movable cursor.
type History struct {
	states  []diagrams.Diagram
	changes []values.Change
	cursor  int
}

func newHistory(graph diagrams.Diagram) History {
	return History{states: []diagrams.Diagram{graph}}
}

func (h History) Current() diagrams.Diagram {
	if len(h.states) == 0 {
		return diagrams.Diagram{}
	}
	return h.states[h.cursor]
}

func (h History) Commit(graph diagrams.Diagram, change values.Change) History {
	if len(h.states) == 0 {
		h = newHistory(h.Current())
	}
	h.states = append(slices.Clone(h.states[:h.cursor+1]), graph)
	h.changes = append(slices.Clone(h.changes[:h.cursor]), change)
	h.cursor++
	return h
}

func (h History) Undo() (History, bool) {
	if !h.CanUndo() {
		return h, false
	}
	h.cursor--
	return h, true
}

func (h History) Redo() (History, bool) {
	if !h.CanRedo() {
		return h, false
	}
	h.cursor++
	return h, true
}

func (h History) CanUndo() bool { return h.cursor > 0 }
func (h History) CanRedo() bool { return h.cursor+1 < len(h.states) }

func (h History) Entries() []values.Change { return slices.Clone(h.changes) }
