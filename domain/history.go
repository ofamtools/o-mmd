package domain

import "slices"

func NewHistory(initial Diagram) History { return History{states: []Diagram{initial}} }

func (h History) Current() Diagram {
	if len(h.states) == 0 {
		return Diagram{}
	}
	return h.states[h.cursor]
}

func (h History) CanUndo() bool  { return h.UndoCount() > 0 }
func (h History) CanRedo() bool  { return h.RedoCount() > 0 }
func (h History) UndoCount() int { return h.cursor }

func (h History) RedoCount() int { return len(h.changes) - h.cursor }

func (h History) Entries() []ChangeSet { return slices.Clone(h.changes) }

func (h History) Commit(diagram Diagram, change ChangeSet) History {
	if len(h.states) == 0 {
		h = NewHistory(h.Current())
	}
	h.states = append(slices.Clone(h.states[:h.cursor+1]), diagram)
	h.changes = append(slices.Clone(h.changes[:h.cursor]), change)
	h.cursor++
	return h
}

func (h History) Undo() (History, ChangeSet, bool) {
	if !h.CanUndo() {
		return h, ChangeSet{}, false
	}
	h.cursor--
	return h, h.changes[h.cursor], true
}

func (h History) Redo() (History, ChangeSet, bool) {
	if !h.CanRedo() {
		return h, ChangeSet{}, false
	}
	change := h.changes[h.cursor]
	h.cursor++
	return h, change, true
}
