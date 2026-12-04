package domain_test

import (
	"testing"

	"ofam.dev/o-mmd/domain"
)

func TestHistoryBranchesIndependently(t *testing.T) {
	root := domain.RootPath()
	initial := domain.New(domain.DirTD)
	first := result(initial.AddNode(root, domain.NodeData{ID: "a", Label: "A"}))
	second := result(applied(t, first).AddNode(root, domain.NodeData{ID: "b", Label: "B"}))
	timeline := domain.NewHistory(initial).Commit(first.diagram, first.change).Commit(applied(t, second), second.change)

	undone, change, ok := timeline.Undo()
	if !ok || change.Target != "b" || undone.Current().Root().NodeCount() != 1 ||
		undone.UndoCount() != 1 || undone.RedoCount() != 1 {
		t.Fatal("undo did not move the cursor one change")
	}
	alternate := result(undone.Current().AddNode(root, domain.NodeData{ID: "c", Label: "C"}))
	fork := undone.Commit(applied(t, alternate), alternate.change)
	if fork.CanRedo() || fork.Entries()[1].Target != "c" {
		t.Fatal("commit after undo did not replace the redo branch")
	}
	undone.Entries()[1].Target = "changed by caller"
	redone, change, ok := undone.Redo()
	if !ok || change.Target != "b" || redone.Current().Root().NodeCount() != 2 ||
		timeline.Entries()[1].Target != "b" || !timeline.CanUndo() {
		t.Fatal("forking or querying history affected an earlier timeline")
	}
}
