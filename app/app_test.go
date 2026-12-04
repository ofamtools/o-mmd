package app

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"ofam.dev/o-mmd/domain"
	"ofam.dev/ochazuke/config"
	"ofam.dev/ochazuke/traits"
	"ofam.dev/ochazuke/ui"
)

func TestCheckBindingsClean(t *testing.T) {
	cfg, err := LoadConfig()
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	diags := config.CheckBindings(cfg.Modes, cfg.Bindings, CommandSpecs()...)
	for _, d := range diags {
		t.Errorf("binding[%d] (%s): %s", d.Index, d.Severity, d.Message)
	}
}

func TestUniversalPropertyParity(t *testing.T) {
	d := domain.SampleC4()
	// Add a custom property to ensure custom + built-in properties all appear uniformly.
	d, _, err := d.SetNodeProp(domain.RootPath(), "orders", "tech", "Go + SQLite")
	if err != nil {
		t.Fatalf("SetNodeProp tech: %v", err)
	}
	sess, err := NewSession(Options{Diagram: &d})
	if err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	dr := newSmokeDriver(sess, nil)
	dr.send(tea.WindowSizeMsg{Width: 120, Height: 36})

	sess.State.SelectedID = "orders"
	nv, ok := sess.State.SelectedNode()
	if !ok {
		t.Fatalf("orders node not found")
	}
	expectedProps := nv.Properties()

	dr.key("E")
	if sess.State.ModalKind != ModalProps || sess.State.ModalForm == nil {
		t.Fatalf("expected Property Inspector modal open, got kind=%q", sess.State.ModalKind)
	}

	// Every property returned by nv.Properties() MUST appear as a field on the form (zero omissions).
	specNames := make(map[string]bool, len(sess.State.ModalForm.Specs))
	for _, sp := range sess.State.ModalForm.Specs {
		specNames[sp.Name] = true
	}
	for _, p := range expectedProps {
		if !specNames[p.Key] {
			t.Errorf("property %q missing from Property Inspector form", p.Key)
		}
	}

	// Edit a built-in property (label), a custom property (tech), and add a brand-new property (owner=core).
	sess.State.ModalForm.SetValue("label", "Orders Core")
	sess.State.ModalForm.SetValue("tech", "Go + DuckDB")
	sess.State.ModalForm.SetValue("newProp", "owner=platform")
	dr.key("ctrl+s")

	if sess.State.ModalKind != ModalNone {
		t.Fatalf("expected modal closed after submit, notice=%q", sess.State.ModalNotice)
	}
	updated, ok := sess.State.ActiveLevel().Node("orders")
	if !ok {
		t.Fatalf("orders node missing after edit")
	}
	if got := updated.Label(); got != "Orders Core" {
		t.Errorf("label = %q, want %q", got, "Orders Core")
	}
	if got, _ := updated.Prop("tech"); got != "Go + DuckDB" {
		t.Errorf("tech = %q, want %q", got, "Go + DuckDB")
	}
	if got, _ := updated.Prop("owner"); got != "platform" {
		t.Errorf("owner = %q, want %q", got, "platform")
	}
}

func TestModalIsolationInvariant(t *testing.T) {
	sess, err := NewSession(Options{})
	if err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	dr := newSmokeDriver(sess, nil)
	dr.send(tea.WindowSizeMsg{Width: 120, Height: 36})

	sess.State.SelectedID = "shop"
	countBefore := sess.State.ActiveLevel().NodeCount()

	// Open Property Inspector modal.
	dr.key("E")
	if dr.mode() != "modal" {
		t.Fatalf("mode = %q, want modal", dr.mode())
	}

	// Verify rendered ViewNode uses ui.KindOverlay with isolation & focusTrap.
	view := Render(sess.State, sess.Engine, sess.Config.Bindings, sess.Shell.State)
	overlay := view.ByID("modal")
	if overlay == nil || overlay.Kind != ui.KindOverlay {
		t.Fatalf("expected ui.KindOverlay with ID 'modal', got %#v", overlay)
	}
	if !overlay.Isolates() {
		t.Errorf("modal overlay must isolate ContextChain")
	}
	if trap, _ := overlay.Props["focusTrap"].(bool); !trap {
		t.Errorf("modal overlay must set focusTrap=true")
	}

	// Background canvas keys (h/j/k/l/a/x) must NEVER mutate canvas selection or node count while modal is open.
	dr.key("l", "h", "j", "k", "a", "x")
	if sess.State.SelectedID != "shop" {
		t.Errorf("canvas selection leaked through modal: got %q, want %q", sess.State.SelectedID, "shop")
	}
	if sess.State.ActiveLevel().NodeCount() != countBefore {
		t.Errorf("canvas node count changed while modal open: got %d, want %d", sess.State.ActiveLevel().NodeCount(), countBefore)
	}
}

func TestCollectionTraitDeclarations(t *testing.T) {
	sess, err := NewSession(Options{Outline: true})
	if err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	dr := newSmokeDriver(sess, nil)
	dr.send(tea.WindowSizeMsg{Width: 120, Height: 36})

	required := []string{traits.TraitNav, traits.TraitScroll, traits.TraitFilter, traits.TraitSelect}

	view := Render(sess.State, sess.Engine, sess.Config.Bindings, sess.Shell.State)
	outline := view.ByID("outline")
	if outline == nil || outline.Kind != ui.KindTree {
		t.Fatalf("expected outline KindTree node")
	}
	for _, tr := range required {
		if !slices.Contains(outline.Traits, tr) {
			t.Errorf("outline KindTree missing required trait %q (got %v)", tr, outline.Traits)
		}
	}

	// Open Command Palette and verify KindPicker declares all 4 required collection traits.
	dr.key(":")
	view = Render(sess.State, sess.Engine, sess.Config.Bindings, sess.Shell.State)
	pal := view.ByID("modal.palette")
	if pal == nil || pal.Kind != ui.KindPicker {
		t.Fatalf("expected modal.palette KindPicker node")
	}
	for _, tr := range required {
		if !slices.Contains(pal.Traits, tr) {
			t.Errorf("palette KindPicker missing required trait %q (got %v)", tr, pal.Traits)
		}
	}
}

func TestBidirectionalSyncAndNonDestructiveDiagnostics(t *testing.T) {
	sess, err := NewSession(Options{})
	if err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	dr := newSmokeDriver(sess, nil)
	dr.send(tea.WindowSizeMsg{Width: 120, Height: 36})

	origNodes := sess.State.Diagram().Root().NodeCount()

	// Visual edit -> Raw buffer updates automatically.
	dr.key("a")
	if !strings.Contains(sess.State.Raw.Value(), sess.State.SelectedID) {
		t.Fatalf("expected raw buffer to contain newly added node %q", sess.State.SelectedID)
	}
	if sess.State.Diagram().Root().NodeCount() != origNodes+1 {
		t.Fatalf("expected node count %d, got %d", origNodes+1, sess.State.Diagram().Root().NodeCount())
	}

	// Switch to Raw mode, introduce invalid Mermaid syntax -> must keep last valid diagram & record diagnostics.
	dr.key("v")
	// Inject malformed syntax starting with an invalid token so no intermediate valid node is committed.
	dr.key("o", "  [broken", "esc")
	if len(sess.State.RawDiagnostics) == 0 {
		t.Fatalf("expected non-empty RawDiagnostics for malformed syntax")
	}
	if sess.State.Diagram().Root().NodeCount() != origNodes+1 {
		t.Errorf("syntax error clobbered last valid diagram: got %d nodes, want %d", sess.State.Diagram().Root().NodeCount(), origNodes+1)
	}

	// Undo inside Vim input restores valid Mermaid and clears diagnostics.
	dr.key("u")
	if len(sess.State.RawDiagnostics) != 0 {
		t.Errorf("expected diagnostics cleared after valid edit, got %v", sess.State.RawDiagnostics)
	}
}

func TestSmoke(t *testing.T) {
	var buf bytes.Buffer
	if err := RunSmoke(SmokeOptions{Width: 120, Height: 36, Out: &buf}); err != nil {
		t.Fatalf("RunSmoke failed:\n%s\nerr: %v", buf.String(), err)
	}
}
