package documents

import (
	"bytes"
	"sync"

	"ofam.dev/o-mmd/subsystems/diagrams"
	"ofam.dev/o-mmd/subsystems/values"
)

// Buffer publishes complete revisions and keeps save state independent of graph history.
type Buffer struct {
	mu        sync.RWMutex
	history   History
	revision  Revision
	savepoint Savepoint
	core      *engine
}

func newBuffer(core *engine, revision Revision) *Buffer {
	return &Buffer{
		history: newHistory(revision.Diagram()), revision: revision, core: core,
		savepoint: savedPayload(revision.ID(), revision.Source(), revision.Location()),
	}
}

func (b *Buffer) Snapshot() Revision {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.revision
}

func (b *Buffer) Dirty() bool {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return !b.savepoint.Matches(b.revision.Writable(), b.revision.Location())
}

func (b *Buffer) Apply(change values.Change) (Revision, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	graph, transfer, err := diagrams.NewTransaction(b.history.Current()).CommitWithTransfer(change)
	if err != nil {
		return b.revision, err
	}
	content, err := b.core.encode(graph, b.revision.Format())
	if err != nil {
		return b.revision, err
	}
	b.history = b.history.Commit(graph, change)
	b.revision = b.revision.withGraph(graph, content, transfer)
	return b.revision, nil
}

func (b *Buffer) EditSource(source values.Source) (Revision, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	draft := values.NewSource(b.revision.Source().Location(), b.revision.Format(), source.Bytes())
	result, err := b.core.decode(draft)
	if err != nil {
		return b.revision, err
	}
	next := b.revision.withDraft(draft, result.Diagnostics())
	if result.OK() {
		next, err = b.acceptParsedGraph(next, result.Diagram())
		if err != nil {
			return b.revision, err
		}
	}
	b.revision = next
	return next, nil
}

func (b *Buffer) acceptParsedGraph(next Revision, graph diagrams.Diagram) (Revision, error) {
	canonical, err := b.core.encode(graph, next.Format())
	if err != nil {
		return b.revision, err
	}
	if bytes.Equal(canonical, b.revision.canonicalBytes()) {
		return next, nil
	}
	b.history = b.history.Commit(graph, values.NewChange("raw-edit", graph.Ref(), nil))
	return next.withParsedGraph(graph, canonical), nil
}

func (b *Buffer) Undo() (Revision, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.move(b.history.Undo())
}

func (b *Buffer) Redo() (Revision, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.move(b.history.Redo())
}

func (b *Buffer) move(history History, available bool) (Revision, bool) {
	if !available {
		return b.revision, false
	}
	graph := history.Current()
	content, err := b.core.encode(graph, b.revision.Format())
	if err != nil {
		return b.revision, false
	}
	b.revision = b.revision.withGraph(graph, content, diagrams.Transfer{})
	b.history = history
	return b.revision, true
}

func (b *Buffer) CanUndo() bool {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.history.CanUndo()
}

func (b *Buffer) CanRedo() bool {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.history.CanRedo()
}

func (b *Buffer) markSaved(revision Revision, destination values.Location) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.savepoint = b.savepoint.Confirm(revision, destination)
	b.revision = b.revision.atDestination(destination)
}
