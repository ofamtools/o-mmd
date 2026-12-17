package workspace

import (
	"fmt"
	"io"
	"strings"

	"ofam.dev/o-mmd/subsystems/diagrams"
	"ofam.dev/o-mmd/subsystems/values"
	"ofam.dev/ochazuke/core"
)

type smokeHarness interface {
	Keys(...string)
	Resize(int, int)
	Command(core.Command)
	Frame() string
	Quit() bool
}

type smokeWalk struct {
	harness smokeHarness
	read    func() Session
	out     io.Writer
	fails   []string
}

func newSmokeWalk(harness smokeHarness, read func() Session, out io.Writer) smokeWalk {
	return smokeWalk{harness: harness, read: read, out: out}
}

func (e *engine) smoke(harness smokeHarness, launch Launch) error {
	out := launch.Output()
	if out == nil {
		out = io.Discard
	}
	walk := newSmokeWalk(harness, func() Session { return e.session }, out)
	size := launch.Size()
	harness.Resize(size.Width, size.Height)
	walk.navigation()
	walk.history()
	walk.inspector()
	walk.raw()
	walk.outline()
	harness.Keys("q")
	walk.check("q emits QuitEffect", harness.Quit())
	return walk.finish(launch.Dump())
}

func (d *smokeWalk) navigation() {
	d.check("initial C4 sample renders boxes and header", d.contains("o-mmd", "Storefront", "Order Fulfillment", "Warehouse"))
	before := d.selected().ID()
	d.harness.Keys("l")
	d.check("spatial nav l moves selection to neighbor", d.selected().ID() != "" && d.selected().ID() != before)
	for attempt := 0; attempt < 4 && d.selected().ID() != "orders"; attempt++ {
		d.harness.Keys("l")
	}
	if d.selected().ID() != "orders" {
		orders := values.NewRef(diagrams.KindNode, "orders", values.Path{})
		d.harness.Command(toCommand(values.NewEvent("location.select", orders, nil)))
	}
	d.harness.Keys("enter")
	d.check("enter zooms into composite node with breadcrumb",
		d.path() == diagrams.Path("orders") && d.contains("Root", "Order Fulfillment", "Order Intake"))
	// The centered child scene exceeds the default smoke width. Use a larger
	// viewport to exercise the actual rendering of ports at both edges.
	size := d.read().Launch().Size()
	d.harness.Resize(max(size.Width, 180), size.Height)
	d.harness.Keys("0")
	d.check("zoomed canvas renders incoming and outgoing boundary ports",
		d.contains("Storefront", "Warehouse"))
	d.harness.Resize(size.Width, size.Height)
	d.harness.Keys("backspace")
	d.check("backspace zooms back out and re-selects parent node", d.path().IsRoot() && d.selected().ID() == "orders")
}

func (d *smokeWalk) history() {
	count := len(d.read().ActiveLevel().Nodes())
	d.harness.Keys("a")
	d.check("a adds a new node to active level", len(d.read().ActiveLevel().Nodes()) == count+1 && d.selected().ID() != "")
	d.harness.Keys("u")
	d.check("u undoes node addition", len(d.read().ActiveLevel().Nodes()) == count)
	d.harness.Keys("ctrl+r")
	d.check("ctrl+r redoes node addition", len(d.read().ActiveLevel().Nodes()) == count+1)
}

func (d *smokeWalk) inspector() {
	target := d.selected()
	d.harness.Keys("E")
	d.check("E opens universal Property Inspector overlay",
		d.mode() == "modal" && d.read().Snapshot().Page().Overlay().ID() == "props")
	d.harness.Keys("j")
	d.check("modal isolates background canvas selection on j", d.selected() == target && d.focused() == "modal.form")
	d.harness.Keys("enter", "ctrl+u", "Smoke Label", "enter")
	d.harness.Keys("ctrl+s")
	entity, ok := diagrams.Inspect(d.read().Snapshot().Graph(), target)
	d.check("Property Inspector edit round-trips on submit",
		d.mode() == "normal" && !d.read().hasOverlay() && ok && entity.Label() == "Smoke Label")
}

func (d *smokeWalk) raw() {
	d.harness.Keys("V")
	d.check("V enables side-by-side Split View", d.read().configuration().Settings().Bool("splitView", false) && d.contains("Raw Source"))
	d.structured()
	d.harness.Keys("g", "r")
	d.check("g r switches to classic Raw Source Vim mode", d.mode() == "raw" && d.read().rawNormal())
	d.harness.Keys("o", "  smokeRaw[\"Smoke Raw\"]", "esc")
	_, has := d.read().Snapshot().Graph().Root().Node("smokeRaw")
	d.check("raw Vim edit syncs bidirectionally into Diagram & Canvas", d.read().rawNormal() && has && d.contains("Smoke Raw"))
	d.harness.Keys("g", "r")
	d.check("g r switches back to the structured editor", d.mode() == "structured" && d.focused() == "raw")
	d.harness.Keys("g", "r", "tab")
	d.check("tab in raw normal mode returns to Visual Canvas mode", d.mode() == "normal" && d.focused() == "canvas")
}

func (d *smokeWalk) structured() {
	d.harness.Keys("v")
	d.check("v enters the structured source editor", d.mode() == "structured" && d.focused() == "raw" && d.contains("Raw Source", "▸"))
	d.harness.Keys("o", "r", "smokeBox", "tab", "s", "tab", "Smoke Slot", "enter", "esc")
	node, has := d.read().Snapshot().Graph().Root().Node("smokeBox")
	d.check("direct key, shape code and typed label build a box on Canvas",
		d.mode() == "structured" && has && node.Shape() == "stadium" && node.Label() == "Smoke Slot" && d.contains("Smoke Slot"))
	d.harness.Keys("d", "d")
	_, has = d.read().Snapshot().Graph().Root().Node("smokeBox")
	d.check("dd deletes the structured line and its box", !has)
}

func (d *smokeWalk) outline() {
	d.harness.Keys("z", "t")
	d.check("zt toggles C4 Outline tree and focuses it",
		d.read().configuration().Settings().Bool("showOutline", false) && d.focused() == "outline" && d.contains("C4 Outline"))
	for i := 0; i < 20 && d.selected().ID() != "orders"; i++ {
		d.harness.Keys("j")
	}
	d.harness.Keys("enter")
	d.check("outline enter jumps canvas into composite level", d.focused() == "canvas" && d.path() == diagrams.Path("orders"))
}

func (d smokeWalk) selected() values.Ref {
	ref, _ := d.read().Snapshot().Selection().Entity()
	return ref
}

func (d smokeWalk) path() values.Path { return d.read().Snapshot().Selection().Path() }
func (d smokeWalk) mode() string      { return d.read().focusMode() }
func (d smokeWalk) focused() string   { return d.read().Snapshot().Page().Focused().ID() }
func (d smokeWalk) plain() string     { return stripANSI(d.harness.Frame()) }

func stripANSI(text string) string {
	var out strings.Builder
	out.Grow(len(text))
	for i := 0; i < len(text); {
		if text[i] == 0x1b && i+1 < len(text) {
			i = skipEscape(text, i+1)
			continue
		}
		out.WriteByte(text[i])
		i++
	}
	return out.String()
}

func skipEscape(text string, i int) int {
	switch text[i] {
	case '[':
		for i++; i < len(text); i++ {
			if text[i] >= 0x40 && text[i] <= 0x7e {
				return i + 1
			}
		}
		return len(text)
	case ']':
		for i++; i < len(text); i++ {
			if text[i] == 0x07 {
				return i + 1
			}
			if text[i] == 0x1b && i+1 < len(text) && text[i+1] == '\\' {
				return i + 2
			}
		}
		return len(text)
	default:
		return i + 1
	}
}

func (d smokeWalk) contains(texts ...string) bool {
	plain := d.plain()
	for _, text := range texts {
		if !strings.Contains(plain, text) {
			return false
		}
	}
	return true
}

func (d *smokeWalk) check(label string, ok bool) {
	status := "ok  "
	if !ok {
		status = "FAIL"
		d.fails = append(d.fails, label)
	}
	fmt.Fprintf(d.out, "%s %-56s mode=%-8s focus=%-12s sel=%s\n", status, label, d.mode(), d.focused(), d.selected().ID())
}

func (d smokeWalk) finish(dump bool) error {
	if dump {
		fmt.Fprintln(d.out, "\n--- Final Frame ---")
		fmt.Fprintln(d.out, d.plain())
	}
	if len(d.fails) != 0 {
		return fmt.Errorf("%d smoke checks failed: %s", len(d.fails), strings.Join(d.fails, "; "))
	}
	fmt.Fprintln(d.out, "smoke: all checks passed")
	return nil
}
