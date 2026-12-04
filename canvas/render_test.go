package canvas

import (
	"strings"
	"testing"

	"ofam.dev/ochazuke/buffer"
	"ofam.dev/ochazuke/ui"
)

func TestTextWrappingUsesGraphemeWidths(t *testing.T) {
	for _, input := range []string{"界界界", "👩‍💻 é 🇺🇸", "a  b  ", "\u0301A", "\u200dA", "\u200bA", "\u0301", "a\t\x1b[31mb"} {
		lines := wrappedLines(input, 4)
		for _, line := range lines {
			if lineWidth(line) > 4 {
				t.Fatalf("overwide %q", line)
			}
		}
		want := canonicalLine(plainText(input))
		if strings.Join(lines, "") != want {
			t.Fatalf("wrapping lost visible text: %q => %q; want %q", input, lines, want)
		}
	}
	if lineWidth("界👩‍💻é") != 5 {
		t.Fatal("display width")
	}
}

func TestRenderFramesBadgesPortsAndTheme(t *testing.T) {
	g := chainGraph("LR")
	g.Items[0].Nested = true
	g.Items[0].Badge = "⊞ 4"
	g.Items[1].Accent = "box.color"
	g.Ports = []Port{{ID: "port", Side: "in", PeerLabel: "Outside", EdgeLabel: "event"}}
	g.Clusters = []Cluster{{ID: "cluster", Label: "Cluster", ItemIDs: []string{"a", "b"}}}
	s := Layout(g, LayoutConfig{})
	theme := ui.Theme{Roles: map[string]string{"accent": "#123456", "focusFg": "15", "focusBg": "4"}, Tones: map[string]ui.ToneStyle{"box.color": {Fg: "#abcdef"}, "canvas.edge": {Fg: "3"}, "canvas.port": {Fg: "5"}, "canvas.cluster": {Fg: "6"}}}
	f := s.Render(RenderOptions{Theme: theme, ShowPorts: true, ShowBadges: true, SelectedID: "c", ConnectFromID: "a"})
	out := strings.Join(f.Lines, "\n")
	for _, want := range []string{"╔", "╚", "⊞ 4", "Outside", "event", "Cluster", "38;2;18;52;86", "38;2;171;205;239", "38;5;15", "48;5;4", "38;5;3", "38;5;5", "38;5;6"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in\n%s", want, out)
		}
	}
	plain := strings.Join(s.Render(RenderOptions{}).Lines, "\n")
	if strings.Contains(plain, "⊞ 4") || strings.Contains(plain, "Outside") {
		t.Fatal("visibility options ignored")
	}
	for name, f := range glyphs.Frames {
		one := Layout(Graph{Items: []Item{{ID: "x", Label: "X", Frame: name}}}, LayoutConfig{}).Render(RenderOptions{})
		if !strings.Contains(strings.Join(one.Lines, "\n"), f.TL) {
			t.Fatal("frame registry not used", name)
		}
	}
	selected := s.Render(RenderOptions{SelectedID: "a", Theme: ui.Theme{Tones: map[string]ui.ToneStyle{"selected": {Fg: "1", Bg: "2", Bold: true, Italic: true, Underline: true, Strikethrough: true, Reverse: true}}}})
	if !strings.Contains(strings.Join(selected.Lines, "\n"), "38;5;1") {
		t.Fatal("selected tone")
	}
}

func TestViewportClipsBothHalvesOfWideGraphemes(t *testing.T) {
	s := Scene{bounds: Rect{W: 12, H: 4}, boxes: []Box{{Item: Item{ID: "x", Label: "界👩‍💻é"}, Rect: Rect{0, 0, 11, 3}}}}
	full := s.Render(RenderOptions{Width: 12, Height: 4})
	for _, v := range []Rect{{0, 0, 12, 4}, {4, 1, 3, 1}, {3, 1, 1, 1}, {-2, -1, 8, 6}, {50, 50, 3, 2}} {
		f := s.Render(RenderOptions{ViewportX: v.X, ViewportY: v.Y, Width: v.W, Height: v.H})
		if len(f.Lines) != v.H || f.Viewport != v || f.Bounds != s.bounds {
			t.Fatal(f)
		}
		for _, line := range f.Lines {
			if lineWidth(line) != v.W {
				t.Fatalf("bad display width: %q = %d want %d", line, lineWidth(line), v.W)
			}
		}
		// Independent buffer crop of the unpanned frame must exactly match.
		source := buffer.New(12, 4)
		for y, line := range full.Lines {
			source.SetLine(y, line)
		}
		expect := buffer.New(v.W, v.H)
		expect.Blit(source, struct{ X, Y, W, H int }{-v.X, -v.Y, 12, 4})
		if strings.Join(f.Lines, "\n") != expect.String() {
			t.Fatalf("clipping mismatch %+v\ngot %q\nwant %q", v, f.Lines, expect.String())
		}
	}
	f := (Scene{}).Render(RenderOptions{Width: 0, Height: 3})
	if len(f.Lines) != 3 || f.Viewport.W != 0 {
		t.Fatal("zero-width explicit-height frame", f)
	}
}

func TestConnectorJunctionsCornersAndArrowStyles(t *testing.T) {
	s := Scene{direction: "LR", bounds: Rect{W: 12, H: 7}, routes: []Route{{Link: Link{Style: "open"}, Points: []Point{{1, 3}, {9, 3}}}, {Link: Link{Style: "open"}, Points: []Point{{5, 0}, {5, 6}}}, {Link: Link{Style: "open"}, Points: []Point{{0, 1}, {3, 1}, {3, 5}, {10, 5}}}}}
	out := strings.Join(s.Render(RenderOptions{}).Lines, "\n")
	for _, want := range []string{"┼", "┐", "└"} {
		if !strings.Contains(out, want) {
			t.Fatal("junction missing", want, out)
		}
	}
	for _, style := range []string{"solid", "dotted", "thick", "open", "both"} {
		s.routes = []Route{{Link: Link{Style: style}, Points: []Point{{1, 3}, {9, 3}}}}
		out = strings.Join(s.Render(RenderOptions{}).Lines, "\n")
		f := linkStyle(style)
		if !strings.Contains(out, f.H) {
			t.Fatal("line style", style, out)
		}
		if style == "open" {
			if strings.Contains(out, "▶") {
				t.Fatal("open arrow")
			}
		} else if !strings.Contains(out, "▶") {
			t.Fatal("missing arrow", style)
		}
		if style == "both" && !strings.Contains(out, "◀") {
			t.Fatal("bidirectional arrow")
		}
	}
}
