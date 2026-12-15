package canvas

import (
	"reflect"
	"strings"
	"testing"

	"ofam.dev/o-mmd/subsystems/values"
	"ofam.dev/ochazuke/buffer"
)

func TestTextWrappingUsesGraphemeWidths(t *testing.T) {
	metrics := fixtureMetrics{}
	for _, input := range []string{"界界界", "👩‍💻 é 🇺🇸", "a  b  ", "\u0301A", "\u200dA", "\u200bA", "\u0301", "a\t\x1b[31mb"} {
		lines := wrappedLines(metrics, input, 4)
		for _, line := range lines {
			if metrics.Width(line) > 4 {
				t.Fatalf("overwide %q", line)
			}
		}
		if got, want := strings.Join(lines, ""), plainText(input); got != want {
			t.Fatalf("wrapping changed text: %q => %q; want %q", input, got, want)
		}
	}
	if metrics.Width("界👩‍💻é") != 5 {
		t.Fatal("display width")
	}
}

func TestPaintFramesBadgesPortsPaletteAndVisibility(t *testing.T) {
	chain := fixtureChain(right)
	a, b := itemRef("a"), itemRef("b")
	items := chain.Items()
	items[0] = values.NewItem(a, "Alpha", "double")
	cluster := values.NewCluster([]values.Ref{a, b}, "rounded")
	g := fixtureGraph(items, chain.Links(), []values.Cluster{cluster}, right)
	itemRows := values.NewDefinitions([]values.Definition{row(a, prop("badge", "⊞ 4")), row(b, prop("tone", "box.color"))})
	clusterRows := []values.Definition{row(ref("cluster", "group"), prop("label", "Cluster"))}
	portRows := []values.Definition{row(ref("port", "in"), prop("side", "in"), prop("label", "Outside"), prop("detail", "event"))}
	scene := Layout(g.WithAnnotations(NewAnnotations(itemRows, nil, clusterRows, portRows)))
	palette := map[string]string{
		"accent": "\x1b[38;2;18;52;86m", "box.color": "\x1b[38;2;171;205;239m",
		"canvas.edge": "\x1b[38;5;3m", "canvas.port": "\x1b[38;5;5m", "canvas.cluster": "\x1b[38;5;6m",
	}
	window := NewWindow(scene.Bounds(), values.Ref{}, palette, fixtureMetrics{}).MarkConnection(a)
	palette["accent"] = "changed"
	out := strings.Join(Paint(scene, window, true).Lines(), "\n")
	for _, want := range []string{"╔", "╚", "⊞ 4", "Outside", "event", "Cluster", "38;2;18;52;86", "38;2;171;205;239", "38;5;3", "38;5;5", "38;5;6"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in\n%s", want, out)
		}
	}
	plain := strings.Join(Paint(Layout(g), Window{}, false).Lines(), "\n")
	if strings.Contains(plain, "⊞ 4") || strings.Contains(plain, "Outside") {
		t.Fatal("unprovided decorations painted")
	}
	for name, glyph := range map[string]string{"rect": "┌", "rounded": "╭", "double": "╔", "custom": "1", "unregistered": "┌"} {
		g := fixtureGraph([]values.Item{values.NewItem(a, "X", name)}, nil, nil, down)
		if out := strings.Join(Paint(Layout(g), Window{}, false).Lines(), "\n"); !strings.Contains(out, glyph) {
			t.Fatalf("frame definitions ignored for %s:\n%s", name, out)
		}
	}
}

func TestPaintFocusStylesAreExclusiveAndPaired(t *testing.T) {
	const (
		golden   = "\x1b[38;2;245;158;11m"
		selected = "\x1b[1;38;2;245;158;11;48;5;4m"
		inactive = "\x1b[48;5;236m"
		ordinary = "\x1b[38;5;7m"
	)
	// Identical leaf IDs in different paths must retain distinct styling.
	otherPath := values.NewPath(values.NewSegment(itemRef("parent")))
	paired := values.NewRef("item", "x", otherPath)
	scene := Layout(fixtureGraph([]values.Item{
		values.NewItem(itemRef("x"), "Ordinary", "rect"),
		values.NewItem(paired, "Paired", "rect"),
	}, nil, nil, down))
	palette := map[string]string{
		"focus.border": golden, "selected": selected,
		"selected.inactive": inactive, "text": ordinary,
		"accent": "\x1b[1;38;5;61m",
	}
	window := NewWindow(scene.Bounds(), paired, palette, fixtureMetrics{}).MarkConnection(paired)
	focused := Paint(scene, window, true)
	unfocused := NewPainter(scene).Frame(window, false)
	active, passive := strings.Join(focused.Lines(), "\n"), strings.Join(unfocused.Lines(), "\n")
	assertStyledBox(t, active, golden, selected+" Paired ")
	assertStyledBox(t, passive, inactive, inactive+"│ Paired │")
	if strings.Contains(active, inactive) || strings.Contains(passive, "245;158;11") || strings.Contains(passive, "\x1b[1") {
		t.Fatalf("focus style leaked\nfocused: %q\ninactive: %q", active, passive)
	}
	for _, out := range []string{active, passive} {
		if !strings.Contains(out, ordinary+"┌") || !strings.Contains(out, ordinary+"│ Ordinary │") {
			t.Fatalf("unpaired item did not keep its normal style: %q", out)
		}
	}
	if !reflect.DeepEqual(focused, New().Paint(scene, window, true)) || !reflect.DeepEqual(unfocused, Paint(scene, window, false)) {
		t.Fatal("entry points disagree or painting changed the scene/window")
	}
	lines := focused.Lines()
	lines[0] = "changed"
	if focused.Lines()[0] == lines[0] {
		t.Fatal("frame aliases its lines")
	}
}

func assertStyledBox(t *testing.T, output, border, fill string) {
	t.Helper()
	if !strings.Contains(output, border+"┌") || !strings.Contains(output, fill) {
		t.Fatalf("missing paired border %q or label fill %q in %q", border, fill, output)
	}
}

func TestViewportClipsBothHalvesOfWideGraphemes(t *testing.T) {
	metrics := fixtureMetrics{}
	shape := placedShape{box: values.NewBox(itemRef("x"), rect(0, 0, 11, 3)), label: "界👩‍💻é", style: "rect"}
	scene := newScene(down, []placedShape{shape}, nil, nil, fixtureDefinitions(), metrics)
	scene.bounds = rect(0, 0, 12, 4)
	full := Paint(scene, NewWindow(scene.Bounds(), values.Ref{}, nil, metrics), false)
	source := buffer.New(12, 4)
	for y, line := range full.Lines() {
		source.SetLine(y, line)
	}
	for _, view := range []values.Rect{rect(0, 0, 12, 4), rect(4, 1, 3, 1), rect(3, 1, 1, 1), rect(-2, -1, 8, 6), rect(50, 50, 3, 2)} {
		frame := Paint(scene, NewWindow(view, values.Ref{}, nil, metrics), false)
		size := frame.Size()
		if len(frame.Lines()) != size.Height || size != view.Size() {
			t.Fatal(frame)
		}
		for _, line := range frame.Lines() {
			if got := metrics.Width(line); got != size.Width {
				t.Fatalf("display width for %q = %d want %d", line, got, size.Width)
			}
		}
		// The upstream buffer crops the whole painted scene independently.
		expect := buffer.New(size.Width, size.Height)
		origin := view.Origin()
		expect.Blit(source, struct{ X, Y, W, H int }{-origin.X, -origin.Y, 12, 4})
		if got := strings.Join(frame.Lines(), "\n"); got != expect.String() {
			t.Fatalf("clipping mismatch %v\ngot %q\nwant %q", view, got, expect.String())
		}
	}
	frame := Paint(Scene{}, NewWindow(rect(0, 0, 0, 3), values.Ref{}, nil, nil), false)
	if len(frame.Lines()) != 3 || frame.Size().Width != 0 {
		t.Fatal("zero-width explicit-height frame", frame)
	}
}

func TestConnectorJunctionsCornersAndArrowStyles(t *testing.T) {
	scene := newScene(right, nil, nil, nil, fixtureDefinitions(), fixtureMetrics{})
	scene.bounds = rect(0, 0, 12, 7)
	scene.routes = []Route{
		{glyph: "open", points: []values.Point{{X: 1, Y: 3}, {X: 9, Y: 3}}},
		{glyph: "open", points: []values.Point{{X: 5, Y: 0}, {X: 5, Y: 6}}},
		{glyph: "open", points: []values.Point{{X: 0, Y: 1}, {X: 3, Y: 1}, {X: 3, Y: 5}, {X: 10, Y: 5}}},
	}
	out := strings.Join(Paint(scene, Window{}, false).Lines(), "\n")
	for _, want := range []string{"┼", "┐", "└"} {
		if !strings.Contains(out, want) {
			t.Fatal("junction missing", want, out)
		}
	}
	for style, line := range map[string]string{"solid": "─", "dotted": "┄", "thick": "━", "open": "─", "both": "─"} {
		scene.routes = []Route{{glyph: style, points: []values.Point{{X: 1, Y: 3}, {X: 9, Y: 3}}}}
		out = strings.Join(Paint(scene, Window{}, false).Lines(), "\n")
		if !strings.Contains(out, line) || strings.Contains(out, "▶") != (style != "open") || strings.Contains(out, "◀") != (style == "both") {
			t.Fatalf("glyph definitions ignored for %s:\n%s", style, out)
		}
	}
}

func TestSelectedLinkPaintsAboveOrdinaryStrokesArrowsAndLabels(t *testing.T) {
	const focus, inactive, normal = "\x1b[33m", "\x1b[44m", "\x1b[37m"
	selectedID := ref("link", "selected")
	scene := newScene(right, nil, nil, nil, fixtureDefinitions(), fixtureMetrics{})
	scene.bounds = rect(0, 0, 14, 7)
	scene.routes = []Route{
		{ref: selectedID, glyph: "thick", arrows: "both", text: "selected", label: values.Point{X: 3, Y: 2}, points: []values.Point{{X: 1, Y: 3}, {X: 9, Y: 3}}},
		{glyph: "dotted", arrows: "none", text: "ordinary", label: values.Point{X: 3, Y: 2}, points: []values.Point{{X: 1, Y: 3}, {X: 9, Y: 3}, {X: 9, Y: 6}}},
	}
	window := NewWindow(scene.Bounds(), selectedID, map[string]string{"focus.border": focus, "selected.inactive": inactive, "canvas.edge": normal}, nil)
	for _, test := range []struct {
		focused bool
		role    string
	}{{true, focus}, {false, inactive}} {
		view := strings.Join(Paint(scene, window, test.focused).Lines(), "\n")
		for _, expected := range []string{test.role + "selected", test.role + "◀━━━━━━━▶", normal + "┆"} {
			if !strings.Contains(view, expected) {
				t.Fatalf("render missing %q: %q", expected, view)
			}
		}
	}
	for arrow, want := range map[string]string{"none": "━━━━━━━━━", "start": "◀━━━━━━━━", "end": "━━━━━━━━▶", "both": "◀━━━━━━━▶"} {
		scene.routes[0].arrows = arrow
		frame := Paint(scene, window, true)
		if !strings.Contains(frame.Lines()[3], focus+want) {
			t.Errorf("%s arrow placement: %q, want %q", arrow, frame.Lines()[3], want)
		}
	}
}
