package workspace

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ofam.dev/o-mmd/ext/terminal"
	"ofam.dev/o-mmd/subsystems/catalog"
	"ofam.dev/o-mmd/subsystems/diagrams"
	"ofam.dev/o-mmd/subsystems/documents"
	"ofam.dev/o-mmd/subsystems/values"
)

const structuredFixture = `flowchart LR
  %% keep this note
  alpha["Alpha Box"]:::app
  beta
  alpha --> beta

  %% @zoom-begin beta
  %% flowchart TD
  %%   inner[Inner]
  %%   %% @zoom-begin inner
  %%   %% deep(Deep)
  %%   %% @zoom-end inner
  %% @zoom-end beta
  classDef mine stroke-width:2px`

// openStructured opens source in the structured editor on its first line.
func openStructured(t *testing.T, source string) (*engine, *terminal.Script) {
	t.Helper()
	eng, script := openSource(t, "diagram.mmd", source)
	script.Keys("v")
	editorOf(eng).row, editorOf(eng).column = 0, 0
	return eng, script
}

func openSource(t *testing.T, name, source string) (*engine, *terminal.Script) {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	definitions := catalog.New(values.Location{})
	defs, err := definitions.Load()
	if err != nil {
		t.Fatal(err)
	}
	buffer, err := documents.New(values.Location{}).Open(values.NewLocation("file", path, ""), defs.Values())
	if err != nil {
		t.Fatal(err)
	}
	eng := newEngine(values.Location{})
	transport, err := eng.prepare(NewSession(buffer, defs).WithCatalog(definitions))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(eng.release)
	script := transport.Script()
	script.Resize(140, 36)
	return eng, script
}

func editorOf(eng *engine) *structuredEditor { return eng.session.page.structuredSource() }

func sourceOf(eng *engine) string { return string(eng.session.Snapshot().Source().Bytes()) }

func activeLine(eng *engine) string { return editorOf(eng).active().String() }

func rootNode(t *testing.T, eng *engine, id string) diagrams.Entity {
	t.Helper()
	node, ok := eng.session.Snapshot().Graph().Root().Node(id)
	if !ok {
		t.Fatalf("diagram has no node %q:\n%s", id, sourceOf(eng))
	}
	return node
}

func wantLine(t *testing.T, eng *engine, want string) {
	t.Helper()
	if got := activeLine(eng); got != want {
		t.Fatalf("active line = %q, want %q (status %q)", got, want, eng.session.page.Notice().Text())
	}
}

func wantSlot(t *testing.T, eng *engine, want string) {
	t.Helper()
	if got := eng.session.facts()["slot"]; got != want {
		t.Fatalf("selected slot = %v, want %s on %q", got, want, activeLine(eng))
	}
}

func TestStructuredSourceRoundTrips(t *testing.T) {
	defs, err := catalog.New(values.Location{}).Load()
	if err != nil {
		t.Fatal(err)
	}
	grammar, err := newLineGrammar(defs)
	if err != nil {
		t.Fatal(err)
	}
	example, err := os.ReadFile("../../examples/c4-architecture.mmd")
	if err != nil {
		t.Fatal(err)
	}
	odd := "graph TD;\r\n\ta-->|x|b;\n a & b --> c --> d\nx[[ \"a\\\"b\" ]]:::z ;\n  a -- text --> b\nstyle a fill:red\n%%{init: {}}%%\n%%\n; \nx(unclosed\n"
	for name, source := range map[string]string{"fixture": structuredFixture, "example": string(example), "odd": odd, "empty": ""} {
		var out []string
		for _, line := range grammar.parse(source) {
			out = append(out, line.String())
		}
		if got := strings.Join(out, "\n"); got != source {
			t.Errorf("%s changed:\n%q\nwant\n%q", name, got, source)
		}
	}
	for source, want := range map[string]string{
		"flowchart LR": "header", "graph TD;": "header", "end": "end", "direction TD": "direction", "subgraph g [Group]": "subgraph",
		"classDef a fill:red": "classDef", "class a,b app": "class", "%% @prop a k=v": "prop", "%% @zoom-file a x.mmd": "zoom",
		"%% note": "comment", "%%": "comment", "a-->b": "edge", "a -.->|label| b": "edge", "a ==>": "edge", "a-b": "node", "a((x)):::app": "node",
		"": "blank", "a & b --> c": "raw", "a[b[c]]": "raw",
	} {
		if got := grammar.parse(source)[0].schema().name(); got != want {
			t.Errorf("%q is %s, want %s", source, got, want)
		}
	}
}

func TestStructuredBlankLineDirectKeys(t *testing.T) {
	for key, shape := range map[string]string{
		"r": "rect", "(": "rounded", "s": "stadium", "d": "diamond", "c": "cylinder", "u": "subroutine", "0": "circle", "x": "hexagon",
	} {
		eng, script := openStructured(t, structuredFixture)
		// The next key settles one that also starts a chord, such as dd.
		script.Keys("o", key, "box", "tab")
		if node := rootNode(t, eng, "box"); node.Shape() != shape {
			t.Errorf("%s added a %s, want %s", key, node.Shape(), shape)
		}
		wantSlot(t, eng, "shape")
	}
	for key, want := range map[string]string{
		"e": "  node1 --> node1", "H": "  flowchart TD", "D": "  direction LR", "C": "  classDef style1 stroke-width:2px",
		"P": "  %% @prop node1 note=value", "Z": "  %% @zoom-begin node1", "#": "  %%",
	} {
		eng, script := openStructured(t, "flowchart LR")
		script.Keys("o", "r", "esc", "o", key)
		wantLine(t, eng, want)
	}
	eng, script := openStructured(t, "flowchart LR")
	script.Keys("o", "g", "tab")
	if got := sourceOf(eng); got != "flowchart LR\n  subgraph group1\n  end" {
		t.Fatalf("group source = %q", got)
	}
	if _, ok := eng.session.Snapshot().Graph().Root().Group("group1"); !ok {
		t.Fatal("the group did not reach the diagram")
	}
}

func TestStructuredAddThenPick(t *testing.T) {
	for _, open := range []string{"p", "enter"} {
		eng, script := openStructured(t, structuredFixture)
		script.Keys("o", open)
		if got := eng.session.Snapshot().Page().Overlay().ID(); got != "slot-picker" {
			t.Fatalf("%s opened %q", open, got)
		}
		frame := stripANSI(script.Frame())
		for _, row := range []string{"[r] Rectangle", "‹id›[‹label›]", "[ci] Circle", "[e] Edge", "[g] Group"} {
			if !strings.Contains(frame, row) {
				t.Errorf("picker lacks %q", row)
			}
		}
		script.Keys("Decision", "enter")
		expectClosed(t, eng)
		wantLine(t, eng, "  node1{}")
		wantSlot(t, eng, "id")
		if eng.session.focusMode() != "structured" || rootNode(t, eng, "node1").Shape() != "diamond" {
			t.Fatalf("picked box: mode=%s", eng.session.focusMode())
		}
	}
}

func TestStructuredAddThenCycle(t *testing.T) {
	for _, add := range []string{"a", "space"} {
		eng, script := openStructured(t, "flowchart LR")
		script.Keys("o", add)
		wantSlot(t, eng, "shape")
		var seen []string
		for range 8 {
			seen = append(seen, rootNode(t, eng, "node1").Shape())
			script.Keys("space")
		}
		if want := []string{"rect", "rounded", "stadium", "diamond", "cylinder", "subroutine", "circle", "hexagon"}; !slices.Equal(seen, want) {
			t.Fatalf("cycled %v, want %v", seen, want)
		}
		script.Keys("-")
		wantLine(t, eng, "  node1{{}}")
		script.Keys("ctrl+n", "+", "ctrl+p")
		wantLine(t, eng, "  node1[]")
		script.Keys("u")
		wantLine(t, eng, "  node1[[]]")
	}
}

func TestStructuredSlotsAndPlaceholders(t *testing.T) {
	eng, script := openStructured(t, structuredFixture)
	script.Keys("V", "j", "j", "j")
	wantLine(t, eng, "  beta")
	frame := stripANSI(script.Frame())
	for _, row := range []string{"beta‹shape›‹label›:::‹class›", "alpha -->|‹label›| beta", "▸"} {
		if !strings.Contains(frame, row) {
			t.Errorf("frame lacks %q", row)
		}
	}
	if selected, _ := eng.session.pair.Location().Entity(); selected.ID() != "beta" {
		t.Fatalf("canvas selection = %v, want beta", selected)
	}
	for _, want := range []string{"id", "shape", "label", "class", "class"} {
		wantSlot(t, eng, want)
		highlight := eng.session.activeTheme().SGR("canvas.focus")
		if cell, _ := editorOf(eng).cell(); !strings.Contains(strings.Join(sourceRows(eng), "\n"), highlight+editorOf(eng).cellText(cell, true)+"\x1b[0m") {
			t.Errorf("slot %s is not highlighted as a whole", want)
		}
		script.Keys("l")
	}
	script.Keys("shift+tab", "left", "h")
	wantSlot(t, eng, "id")
}

func sourceRows(eng *engine) []string {
	view := eng.view()
	rows, _ := view.ByID("raw").Props["lines"].([]string)
	return rows
}

func TestStructuredCodes(t *testing.T) {
	eng, script := openStructured(t, structuredFixture)
	script.Keys("j", "j", "l", "c")
	if eng.session.facts()["slotCode"] != "c" || !strings.Contains(stripANSI(script.Frame()), "c▏ [c] Database · [ci] Circle") {
		t.Fatal("a shared prefix must stay visible in the code buffer")
	}
	script.Keys("i")
	wantLine(t, eng, `  alpha(("Alpha Box")):::app`)
	script.Keys("c", "enter")
	wantLine(t, eng, `  alpha[("Alpha Box")]:::app`)
	script.Keys("c", "z", "esc", "d")
	wantLine(t, eng, `  alpha{"Alpha Box"}:::app`)
	script.Keys("l", "l", "t")
	wantLine(t, eng, `  alpha{"Alpha Box"}:::dat`)
	script.Keys("m")
	wantLine(t, eng, `  alpha{"Alpha Box"}:::dat`)
	script.Keys("tab")
	wantLine(t, eng, `  alpha{"Alpha Box"}:::mine`)
	script.Keys("-")
	wantLine(t, eng, `  alpha{"Alpha Box"}`)

	script.Keys("j", "j", "h", "h")
	wantSlot(t, eng, "kind")
	for _, kind := range [][2]string{{"d", "-.->"}, {"t", "==>"}, {"o", "---"}, {"b", "<-->"}, {"a", "-->"}, {"<-.->", "<-.->"}, {"-->", "-->"}} {
		script.Keys(kind[0])
		wantLine(t, eng, "  alpha "+kind[1]+" beta")
	}
	script.Keys("h", "b", "enter")
	wantLine(t, eng, "  beta --> beta")
	script.Keys("p", "alpha", "enter")
	wantLine(t, eng, "  alpha --> beta")
}

func TestStructuredTextSlots(t *testing.T) {
	eng, script := openStructured(t, structuredFixture)
	script.Keys("j", "j", "l", "l", "New", " ", "name")
	if eng.session.focusMode() != "structured-edit" || !strings.Contains(stripANSI(script.Frame()), "New name▏") {
		t.Fatalf("typing did not replace the label inline: mode=%s", eng.session.focusMode())
	}
	script.Keys("tab")
	wantLine(t, eng, `  alpha["New name"]:::app`)
	wantSlot(t, eng, "class")
	script.Keys("h", "i", "!", "shift+tab")
	wantLine(t, eng, `  alpha["New name!"]:::app`)
	wantSlot(t, eng, "shape")
	script.Keys("l", "enter", "ctrl+w", "ctrl+w", `"q"`, "esc")
	wantLine(t, eng, `  alpha["New \"q\""]:::app`)
	wantSlot(t, eng, "label")
	if got := rootNode(t, eng, "alpha").Label(); got != `New "q"` {
		t.Fatalf("diagram label = %q", got)
	}
	script.Keys("backspace")
	wantLine(t, eng, "  alpha[]:::app")
	script.Keys("l", "x")
	wantLine(t, eng, "  alpha[]")
}

func TestStructuredSelectReplaceOff(t *testing.T) {
	eng, script := openStructured(t, structuredFixture)
	if err := eng.session.configure(map[string]any{"structured.selectReplace": false}); err != nil {
		t.Fatal(err)
	}
	script.Keys("j", "j", "N")
	wantLine(t, eng, `  alpha["Alpha Box"]:::app`)
	if eng.session.focusMode() != "structured" {
		t.Fatal("typing started an edit with structured.selectReplace off")
	}
}

func TestStructuredLines(t *testing.T) {
	eng, script := openStructured(t, structuredFixture)
	count := len(editorOf(eng).lines)
	script.Keys("j", "j", "J")
	wantLine(t, eng, `  alpha["Alpha Box"]:::app`)
	if rows := strings.Split(sourceOf(eng), "\n"); rows[2] != "  beta" || rows[3] != activeLine(eng) {
		t.Fatalf("J moved to %q", rows[:5])
	}
	script.Keys("K", "O")
	wantLine(t, eng, "")
	if len(editorOf(eng).lines) != count+1 {
		t.Fatal("O did not open a line")
	}
	script.Keys("d", "d")
	if sourceOf(eng) != structuredFixture {
		t.Fatalf("O then dd changed the source:\n%s", sourceOf(eng))
	}
	script.Keys("x")
	if _, ok := eng.session.Snapshot().Graph().Root().Node("alpha"); !ok || strings.Contains(sourceOf(eng), "Alpha Box") {
		t.Fatal("x on a required slot must delete only its own line")
	}
}

func TestStructuredZoomLevels(t *testing.T) {
	eng, script := openStructured(t, structuredFixture)
	for !strings.Contains(activeLine(eng), "inner[") {
		script.Keys("j")
	}
	if got := eng.session.pair.Location().Path(); got != diagrams.Path("beta") {
		t.Fatalf("canvas level = %v, want beta", got)
	}
	script.Keys("o", "r", "nested", "esc")
	wantLine(t, eng, "  %%   nested[]")
	level, ok := eng.session.Snapshot().Graph().Level(diagrams.Path("beta"))
	if !ok {
		t.Fatal("zoom level is gone")
	}
	if _, ok := level.Node("nested"); !ok {
		t.Fatalf("nested box is not on the zoom level:\n%s", sourceOf(eng))
	}
	// Crossing into the deeper level adds its margin, and leaving takes it off.
	script.Keys("J")
	wantLine(t, eng, "  %%   %%   nested[]")
	script.Keys("K")
	wantLine(t, eng, "  %%   nested[]")
}

func TestStructuredToggleAndOverlays(t *testing.T) {
	eng, script := openStructured(t, structuredFixture)
	for _, overlay := range []struct{ key, id string }{{"?", "help"}, {":", "palette"}} {
		script.Keys(overlay.key)
		if got := eng.session.Snapshot().Page().Overlay().ID(); got != overlay.id {
			t.Fatalf("%s opened %q", overlay.key, got)
		}
		script.Keys("esc")
		expectClosed(t, eng)
	}
	script.Keys("g", "r")
	if eng.session.focusMode() != "raw" || !eng.session.rawNormal() {
		t.Fatalf("g r left mode %q", eng.session.focusMode())
	}
	script.Keys("g", "r")
	for _, leave := range [][]string{{"q"}, {"g", "v"}, {"esc"}} {
		script.Keys(leave...)
		if eng.session.focusMode() != "normal" {
			t.Fatalf("%v left mode %q", leave, eng.session.focusMode())
		}
		script.Keys("v")
	}
	if eng.session.focusMode() != "structured" || sourceOf(eng) != structuredFixture {
		t.Fatal("switching editors changed the source or the mode")
	}
}

func TestStructuredEditorKeepsJSONInClassicRaw(t *testing.T) {
	eng, script := openSource(t, "diagram.ommd", `{"root":{"nodes":{"a":{"label":"A","shape":"rect"}}}}`)
	script.Keys("v")
	if got := eng.session.focusMode(); got != "raw" {
		t.Fatalf(".ommd source opened in %q, want raw", got)
	}
}
