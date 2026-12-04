package app

import (
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"ofam.dev/ochazuke/core"
	"ofam.dev/ochazuke/widgets/input"
)

// SmokeOptions configures the headless end-to-end smoke check.
type SmokeOptions struct {
	FilePath string
	Width    int
	Height   int
	Dump     bool
	Out      io.Writer
}

var ansiStripRe = regexp.MustCompile(`\x1b\[[0-9;:]*[a-zA-Z]|\x1b\]8;[^\a]*\a`)

type smokeDriver struct {
	sess  *Session
	out   io.Writer
	fails []string
}

func newSmokeDriver(sess *Session, out io.Writer) *smokeDriver {
	if out == nil {
		out = io.Discard
	}
	return &smokeDriver{sess: sess, out: out}
}

func (d *smokeDriver) send(msg tea.Msg) {
	_, cmd := d.sess.Shell.Update(msg)
	d.pump(cmd)
}

func (d *smokeDriver) pump(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	ch := make(chan tea.Msg, 1)
	go func() { ch <- cmd() }()
	select {
	case m := <-ch:
		switch m := m.(type) {
		case tea.BatchMsg:
			for _, sub := range m {
				d.pump(sub)
			}
		case tea.QuitMsg:
		default:
			d.send(m)
		}
	case <-time.After(40 * time.Millisecond):
	}
}

var smokeNamedKeys = map[string]tea.KeyPressMsg{
	"tab":       {Code: tea.KeyTab},
	"shift+tab": {Code: tea.KeyTab, Mod: tea.ModShift},
	"enter":     {Code: tea.KeyEnter},
	"esc":       {Code: tea.KeyEscape},
	"backspace": {Code: tea.KeyBackspace},
	"space":     {Code: tea.KeySpace, Text: " "},
	"left":      {Code: tea.KeyLeft},
	"right":     {Code: tea.KeyRight},
	"up":        {Code: tea.KeyUp},
	"down":      {Code: tea.KeyDown},
}

func (d *smokeDriver) key(names ...string) {
	for _, n := range names {
		switch {
		case smokeNamedKeys[n].Code != 0:
			d.send(smokeNamedKeys[n])
		case strings.HasPrefix(n, "ctrl+") && len(n) == len("ctrl+")+1:
			d.send(tea.KeyPressMsg{Code: rune(n[len("ctrl+")]), Mod: tea.ModCtrl})
		case strings.HasPrefix(n, "alt+") && len(n) == len("alt+")+1:
			d.send(tea.KeyPressMsg{Code: rune(n[len("alt+")]), Mod: tea.ModAlt})
		default:
			for _, r := range n {
				if r == ' ' {
					d.send(smokeNamedKeys["space"])
				} else {
					d.send(tea.KeyPressMsg{Code: r, Text: string(r)})
				}
			}
		}
	}
}

func (d *smokeDriver) plain() string {
	return ansiStripRe.ReplaceAllString(d.sess.Shell.View().Content, "")
}

func (d *smokeDriver) mode() string {
	return d.sess.Engine.Mode(d.sess.Shell.State)
}

func (d *smokeDriver) check(label string, ok bool) {
	status := "ok  "
	if !ok {
		status = "FAIL"
		d.fails = append(d.fails, label)
	}
	fmt.Fprintf(d.out, "%s %-56s mode=%-8s focus=%-12s sel=%s\n",
		status, label, d.mode(), d.sess.Shell.State.ActiveFrame().FocusID, d.sess.State.SelectedID)
}

// RunSmoke drives the real Ochazuke Shell end-to-end headlessly across Visual
// nav, C4 zoom in/out, add/undo/redo, universal Property Inspector isolation,
// Split View + Raw Vim bidirectional sync, and C4 Outline Tree jump.
func RunSmoke(opts SmokeOptions) error {
	w, h := opts.Width, opts.Height
	if w <= 0 {
		w = 120
	}
	if h <= 0 {
		h = 36
	}
	out := opts.Out
	if out == nil {
		out = os.Stdout
	}

	sess, err := NewSession(Options{FilePath: opts.FilePath})
	if err != nil {
		return err
	}
	d := newSmokeDriver(sess, out)
	st := sess.State

	// 1. Initial render at 120x36.
	d.send(tea.WindowSizeMsg{Width: w, Height: h})
	initial := d.plain()
	d.check("initial C4 sample renders boxes and header",
		strings.Contains(initial, "o-mmd") &&
			strings.Contains(initial, "Storefront") &&
			strings.Contains(initial, "Order Fulfillment") &&
			strings.Contains(initial, "Warehouse"))

	// 2. Spatial Vim nav moves selection across nodes.
	beforeSel := st.SelectedID
	d.key("l")
	d.check("spatial nav l moves selection to neighbor",
		st.SelectedID != "" && st.SelectedID != beforeSel)

	// Navigate to composite node "orders" if not already selected.
	for i := 0; i < 4 && st.SelectedID != "orders"; i++ {
		d.key("l")
	}
	if st.SelectedID != "orders" {
		st.SelectedID = "orders"
	}

	// 3. C4 Zoom In drills into composite node, shows breadcrumb & boundary ports; backspace zooms out.
	d.key("enter")
	zoomedPlain := d.plain()
	d.check("enter zooms into composite node with breadcrumb & ports",
		st.Path.String() == "/orders" &&
			strings.Contains(zoomedPlain, "Root › Order Fulfillment") &&
			strings.Contains(zoomedPlain, "Order Intake") &&
			(strings.Contains(zoomedPlain, "Storefront") || strings.Contains(zoomedPlain, "Warehouse")))

	d.key("backspace")
	d.check("backspace zooms back out and re-selects parent node",
		st.Path.IsRoot() && st.SelectedID == "orders")

	// 4. Add node + Undo + Redo round-trip.
	countBefore := st.ActiveLevel().NodeCount()
	d.key("a")
	addedID := st.SelectedID
	d.check("a adds a new node to active level",
		st.ActiveLevel().NodeCount() == countBefore+1 && addedID != "")
	d.key("u")
	d.check("u undoes node addition",
		st.ActiveLevel().NodeCount() == countBefore)
	d.key("ctrl+r")
	d.check("ctrl+r redoes node addition",
		st.ActiveLevel().NodeCount() == countBefore+1)

	// 5. Universal Property Inspector overlay: isolation + property edit + submit round-trip.
	targetBefore := st.SelectedID
	d.key("E")
	d.check("E opens universal Property Inspector overlay",
		d.mode() == "modal" && st.ModalKind == ModalProps && st.ModalForm != nil)
	// Move inside modal (j moves form field, h/l cycles enum or stays isolated; canvas selection MUST NOT move).
	d.key("j") // focus "label" field
	d.check("modal isolates background canvas selection on j",
		st.SelectedID == targetBefore && st.ModalForm.ActiveIdx == 1)
	d.key("enter", "ctrl+u", "Smoke Label", "enter")
	d.key("ctrl+s")
	nv, ok := st.ActiveLevel().Node(targetBefore)
	d.check("Property Inspector edit round-trips on submit",
		d.mode() == "normal" && st.ModalKind == ModalNone && ok && nv.Label() == "Smoke Label")

	// 6. Split View + Raw Source Vim editing + live bidirectional sync.
	d.key("V")
	d.check("V enables side-by-side Split View",
		st.Settings.SplitView && strings.Contains(d.plain(), "Raw Source"))
	d.key("v")
	d.check("v enters Raw Source Vim mode",
		d.mode() == "raw" && st.Raw.Mode() == input.ModeNormal)
	// Open a new line right beneath header ("flowchart LR"), insert a valid node, return to normal mode.
	d.key("o", "  smokeRaw[\"Smoke Raw\"]", "esc")
	_, hasSmokeRaw := st.Diagram().Root().Node("smokeRaw")
	d.check("raw Vim edit syncs bidirectionally into Diagram & Canvas",
		st.Raw.Mode() == input.ModeNormal && hasSmokeRaw && strings.Contains(d.plain(), "Smoke Raw"))
	d.key("tab")
	d.check("tab in raw normal mode returns to Visual Canvas mode",
		d.mode() == "normal" && sess.Shell.State.ActiveFrame().FocusID == "canvas")

	// 7. Toggle C4 Outline Tree, render and jump cleanly.
	d.key("z", "t")
	outlinePlain := d.plain()
	d.check("zt toggles C4 Outline tree and focuses it",
		st.Settings.ShowOutline && sess.Shell.State.ActiveFrame().FocusID == "outline" && strings.Contains(outlinePlain, "C4 Outline"))
	// Move down to "Order Fulfillment" composite entry and jump into it.
	for i := 0; i < 6; i++ {
		if row, ok := st.Outline.Focused(); ok && row.ID == "orders" {
			break
		}
		d.key("j")
	}
	d.key("enter")
	d.check("outline enter jumps canvas into composite level",
		sess.Shell.State.ActiveFrame().FocusID == "canvas" && st.Path.String() == "/orders")

	// Verify quit effect works cleanly at the end.
	d.key("q")
	hasQuit := false
	for _, eff := range sess.Shell.LastEffects {
		if _, ok := eff.(core.QuitEffect); ok {
			hasQuit = true
		}
	}
	d.check("q emits QuitEffect", hasQuit)

	if opts.Dump {
		fmt.Fprintln(out, "\n--- Final Frame ---")
		fmt.Fprintln(out, d.plain())
	}

	if len(d.fails) > 0 {
		return fmt.Errorf("%d smoke checks failed: %s", len(d.fails), strings.Join(d.fails, "; "))
	}
	fmt.Fprintln(out, "smoke: all checks passed")
	return nil
}
