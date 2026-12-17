package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ofam.dev/o-mmd/subsystems/catalog"
	"ofam.dev/o-mmd/subsystems/values"
)

func TestReloadCatalogThroughTerminal(t *testing.T) {
	dir := t.TempDir()
	source := catalog.New(values.NewLocation("dir", dir, ""))
	eng, script := openConfiguredScript(t, source)
	script.Keys("enter")
	before := eng.session.Snapshot()
	path := filepath.Join(dir, "keys.jsonc")
	write := func(contents string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(`{
		// Load a replacement key and theme into the current session.
		"name":"user","priority":10,"entries":[
			{"ref":{"kind":"binding","id":"normal/app/?"},"properties":{"keys":["~"]}},
			{"ref":{"kind":"setting","id":"theme"},"properties":{"value":"c4-paper"}}
		]
	}`)
	// A distinct instance of the same catalog writes a persisted edit.
	editor := catalog.New(values.NewLocation("dir", dir, ""))
	ref := rootRef("setting", "showOutline")
	if _, err := editor.Publish(values.NewDefinition(ref, []values.Property{
		values.NewProperty("value", true, ""),
	})); err != nil {
		t.Fatal(err)
	}

	script.Keys("g", "B")
	if got := eng.session.Snapshot().Page().Notice().Text(); got != "Reloaded config" {
		t.Fatalf("reload notice = %q", got)
	}
	if got := eng.session.activeTheme().Name; got != "c4-paper" {
		t.Fatalf("active theme after reload = %q", got)
	}
	if !strings.Contains(script.Frame(), "Outline") {
		t.Fatal("persisted showOutline setting did not reach the terminal")
	}
	if got := eng.session.Snapshot().Selection(); got != before.Selection() {
		t.Fatalf("reload changed the diagram selection from %v to %v", before.Selection(), got)
	}
	checkBinding := func() {
		t.Helper()
		script.Keys("?")
		if eng.session.hasOverlay() {
			t.Fatal("replaced Help key still opens Help")
		}
		script.Keys("~")
		if got := eng.session.Snapshot().Page().Overlay().ID(); got != "help" {
			t.Fatalf("replacement key opened %q, want help", got)
		}
		shown := bindingsHelpNode(t, eng)
		if !hasHelpBinding(shown, "~", "help.toggle") || hasHelpBinding(shown, "?", "help.toggle") {
			t.Fatal("help did not reflect the reloaded keymap")
		}
		script.Keys("?")
		if eng.session.hasOverlay() {
			t.Fatal("modal Help binding did not close Help")
		}
	}
	checkBinding()

	validEngine := eng.keymap
	write(`{"name":"broken","entries":[}`)
	script.Keys("g", "B")
	notice := eng.session.Snapshot().Page().Notice()
	if notice.Tone() != "error" || !strings.Contains(notice.Text(), path) {
		t.Fatalf("invalid JSON notice = %q (%s)", notice.Text(), notice.Tone())
	}
	if eng.keymap != validEngine || eng.session.activeTheme().Name != "c4-paper" ||
		!eng.session.configuration().Settings().Bool("showOutline", false) {
		t.Fatal("failed reload changed the active configuration")
	}
	checkBinding()

	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	script.Keys("g", "B", "?")
	if got := eng.session.Snapshot().Page().Overlay().ID(); got != "help" {
		t.Fatalf("reload after removing override opened %q, want help", got)
	}
}

func TestHelpKeysInInteractiveModes(t *testing.T) {
	for _, tt := range []struct {
		mode string
		keys []string
		key  string
		verb string
	}{
		{"normal", nil, "v", "mode.raw"},
		{"nudge", []string{"m"}, "0", "selection.nudge.reset"},
		{"pan", []string{"g", "p"}, "0", "canvas.center"},
		{"connect", []string{"c"}, "esc", "edge.connect.cancel"},
		{"structured", []string{"v"}, "q", "mode.visual"},
		{"raw", []string{"v", "g", "r"}, "q", "mode.visual"},
	} {
		t.Run(tt.mode, func(t *testing.T) {
			eng, script := openScriptedSession(t)
			script.Keys(tt.keys...)
			if got := eng.session.focusMode(); got != tt.mode {
				t.Fatalf("starting mode = %q, want %s", got, tt.mode)
			}
			script.Keys("?")
			if got := eng.session.Snapshot().Page().Overlay().ID(); got != "help" {
				t.Fatalf("opened overlay = %q, want help", got)
			}
			if !hasHelpBinding(bindingsHelpNode(t, eng), tt.key, tt.verb) {
				t.Fatalf("help for %s is missing %s on %q", tt.mode, tt.verb, tt.key)
			}
			script.Keys("?")
			if got := eng.session.focusMode(); eng.session.hasOverlay() || got != tt.mode {
				t.Fatalf("after close, mode = %q, overlay active = %t", got, eng.session.hasOverlay())
			}
		})
	}

	t.Run("raw inserts question mark", func(t *testing.T) {
		eng, script := openScriptedSession(t)
		script.Keys("V", "v", "g", "r", "o", "%% ", "?", "esc")
		if eng.session.hasOverlay() || !strings.Contains(string(eng.session.Snapshot().Source().Bytes()), "%% ?") {
			t.Fatal("raw mode did not insert ? into the source")
		}
	})
}
