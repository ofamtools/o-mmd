package workspace

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"ofam.dev/ochazuke/ui"
)

func TestBindingsHelpInteraction(t *testing.T) {
	eng, script := openScriptedSession(t)
	script.Keys("V")
	before := eng.session.Snapshot()
	script.Keys("?")
	shown := bindingsHelpNode(t, eng)
	if got := eng.session.Snapshot().Page().Focused().ID(); got != shown.ID {
		t.Fatalf("focus = %q, want %q", got, shown.ID)
	}
	if !hasHelpBinding(shown, "?", "help.toggle") || !hasHelpBinding(shown, "x", "node.delete") {
		t.Fatal("bindings help did not list the opener and a canvas binding")
	}
	if hasHelpBinding(shown, "u", "history.undo") {
		t.Fatal("bindings help listed undo with no undo history")
	}
	if frame := ansi.Strip(script.Frame()); !strings.Contains(frame, "canvas.nav") {
		t.Fatalf("terminal did not render a canvas binding:\n%s", frame)
	}

	script.Keys("down")
	if moved := bindingsHelpNode(t, eng); moved.Props["selected"] == shown.Props["selected"] {
		t.Fatal("down did not move the bindings outline cursor")
	}
	script.Resize(120, 18)
	for range 20 {
		script.Keys("down")
	}
	if scrolled := bindingsHelpNode(t, eng); scrolled.Props["offset"] == 0 {
		t.Fatal("bindings outline did not scroll to keep the cursor visible")
	}
	script.Keys("tab", "shift+tab", "x", "V")
	trapped := eng.session.Snapshot()
	if got := trapped.Page().Focused().ID(); got != shown.ID {
		t.Fatalf("focus escaped the overlay to %q", got)
	}
	if trapped.Selection() != before.Selection() || eng.session.sourceBuffer().Dirty() ||
		!trapped.Definitions().Settings().Bool("splitView", false) {
		t.Fatal("keys reached the workspace behind the overlay")
	}

	script.Keys("esc")
	if after := eng.session.Snapshot(); eng.session.hasOverlay() || after.Page().Focused() != before.Page().Focused() {
		t.Fatalf("escape did not restore focus to %s", before.Page().Focused().ID())
	}
	script.Keys("?", "?")
	if after := eng.session.Snapshot(); eng.session.hasOverlay() || after.Page().Focused() != before.Page().Focused() {
		t.Fatal("second question mark did not close help and restore focus")
	}
	script.Keys("V")
	if eng.session.configuration().Settings().Bool("splitView", false) {
		t.Fatal("workspace bindings did not resume after help closed")
	}
}

func bindingsHelpNode(t *testing.T, eng *engine) *ui.ViewNode {
	t.Helper()
	view := eng.view()
	node := view.ByID("modal.help")
	if node == nil || node.Kind != ui.KindTree {
		t.Fatal("bindings outline is missing from the overlay")
	}
	return node
}

func hasHelpBinding(node *ui.ViewNode, key, verb string) bool {
	var includes func([]ui.TreeNode) bool
	includes = func(rows []ui.TreeNode) bool {
		for _, row := range rows {
			keys, _ := row.Fields["key"].(string)
			if row.Fields["verb"] == verb && row.Fields["status"] == "" {
				for k := range strings.SplitSeq(keys, ", ") {
					if k == key {
						return true
					}
				}
			}
			if includes(row.Children) {
				return true
			}
		}
		return false
	}
	rows, _ := node.Props["nodes"].([]ui.TreeNode)
	return includes(rows)
}
