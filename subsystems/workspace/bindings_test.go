package workspace

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"ofam.dev/o-mmd/ext/terminal"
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

// focusHelpBinding filters the open help down to one verb and stops on its row.
func focusHelpBinding(t *testing.T, eng *engine, script *terminal.Script, query string) {
	t.Helper()
	script.Keys("/", query)
	if eng.session.page.current().fact("overlayChoice") != true {
		t.Fatalf("filter %q did not land on a binding", query)
	}
}

func TestBindingsHelpRunsFocusedBinding(t *testing.T) {
	for _, tt := range []struct {
		mode  string
		keys  []string
		query string
		check func(*engine) bool
	}{
		{"normal", nil, "verb:canvas.pan key:L", func(eng *engine) bool { return eng.session.focusMode() == "normal" }},
		{"normal", nil, "verb:view.split.toggle", func(eng *engine) bool {
			return eng.session.configuration().Settings().Bool("splitView", false)
		}},
		{"structured", []string{"v"}, "verb:mode.visual", func(eng *engine) bool {
			return eng.session.focusMode() == "normal" && eng.session.Snapshot().Page().Focused().ID() == "canvas"
		}},
		{"raw", []string{"v", "g", "r"}, "verb:mode.visual", func(eng *engine) bool {
			return eng.session.focusMode() == "normal" && eng.session.Snapshot().Page().Focused().ID() == "canvas"
		}},
	} {
		t.Run(tt.mode+" "+tt.query, func(t *testing.T) {
			eng, script := openScriptedSession(t)
			script.Keys(tt.keys...)
			before := eng.session.viewport.Position()
			script.Keys("?")
			focusHelpBinding(t, eng, script, tt.query)
			script.Keys("enter")
			expectClosed(t, eng)
			if !tt.check(eng) {
				t.Fatalf("enter did not run %s: mode=%s focus=%s", tt.query, eng.session.focusMode(), eng.session.Snapshot().Page().Focused().ID())
			}
			// The binding's own arguments reach the verb.
			if after := eng.session.viewport.Position(); strings.Contains(tt.query, "canvas.pan") && after.X != before.X+4 {
				t.Fatalf("viewport moved from %v to %v, want 4 columns right", before, after)
			}
		})
	}
}

func TestBindingsHelpFilter(t *testing.T) {
	eng, script := openScriptedSession(t)
	script.Keys("?")
	// Every key that navigates the outline is typed into the filter.
	script.Keys("/", "j", "k", "h", "l", "q", "?")
	prompt := func() string {
		view := eng.view()
		return stripANSI(text(view.ByID("modal.help.filter").Props["value"]))
	}
	if got := prompt(); got != "jkhlq?▏" || !strings.Contains(stripANSI(script.Frame()), got) {
		t.Fatalf("filter prompt = %q", got)
	}
	script.Keys("ctrl+u", "verb:node.delete xy", "ctrl+w", "backspace")
	shown := bindingsHelpNode(t, eng)
	if !hasHelpBinding(shown, "x", "node.delete") || hasHelpBinding(shown, "V", "view.split.toggle") {
		t.Fatalf("filter %q did not narrow the outline", prompt())
	}
	mode := shown.Facts["matchMode"]
	script.Keys("tab")
	if next := bindingsHelpNode(t, eng); next.Facts["matchMode"] == mode {
		t.Fatalf("tab kept match mode %v", mode)
	}
	expectFocus(t, eng, "modal.help")

	script.Keys("esc")
	if shown := bindingsHelpNode(t, eng); !hasHelpBinding(shown, "V", "view.split.toggle") || eng.session.page.current().editing() {
		t.Fatal("first escape did not clear the filter")
	}
	script.Keys("esc")
	expectClosed(t, eng)
}

func TestBindingsHelpSettings(t *testing.T) {
	sections := func(settings map[string]any) []ui.TreeNode {
		eng, script := openScriptedSession(t)
		if err := eng.session.configure(settings); err != nil {
			t.Fatal(err)
		}
		script.Keys("?")
		rows, _ := bindingsHelpNode(t, eng).Props["nodes"].([]ui.TreeNode)
		return rows
	}
	overridden := func(rows []ui.TreeNode) bool {
		var found bool
		var walk func([]ui.TreeNode)
		walk = func(rows []ui.TreeNode) {
			for _, row := range rows {
				found = found || row.Fields["status"] != nil && row.Fields["status"] != ""
				walk(row.Children)
			}
		}
		walk(rows)
		return found
	}
	byDefault := sections(nil)
	if !strings.Contains(byDefault[0].Label, "Canvas") || len(byDefault[0].Children[0].Children) == 0 || !overridden(byDefault) {
		t.Fatalf("default help starts with %q", byDefault[0].Label)
	}
	if reversed := sections(map[string]any{"help.order": "general-first"}); strings.Contains(reversed[0].Label, "Canvas") {
		t.Fatal("help.order did not reverse the sections")
	}
	if flat := sections(map[string]any{"help.groupByVerb": false}); len(flat[0].Children[0].Children) != 0 {
		t.Fatal("help.groupByVerb did not flatten the rows")
	}
	if overridden(sections(map[string]any{"help.showOverridden": false})) {
		t.Fatal("help.showOverridden kept overridden rows")
	}
}
