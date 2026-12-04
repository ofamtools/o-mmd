package app

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"ofam.dev/o-mmd/canvas"
	"ofam.dev/o-mmd/domain"
	"ofam.dev/ochazuke/core"
	"ofam.dev/ochazuke/layout"
	"ofam.dev/ochazuke/ui"
)

var flex1 = layout.Constraints{Flex: 1}

// Render is the pure Presenter projecting EditorState + core.State into a ui.ViewNode tree.
func Render(st *EditorState, eng *core.Engine, bindings []core.Binding, s core.State) ui.ViewNode {
	w := max(s.Width, st.Width)
	h := max(s.Height, st.Height)
	if w <= 0 {
		w = 120
	}
	if h <= 0 {
		h = 36
	}

	mode := eng.Mode(s)
	canvasW, canvasH := estimateCanvasSize(w, h, st.Settings)

	header := renderHeader(st, mode, w)
	body := renderBody(st, mode, canvasW, canvasH)
	infoStrip := renderInfoStrip(st, w)

	root := ui.ViewNode{
		ID:       "root",
		Kind:     ui.KindVStack,
		Children: []ui.ViewNode{header, body, infoStrip},
	}

	if st.ModalKind != ModalNone {
		root.Children = append(root.Children, renderModalOverlay(st))
	}

	chain := ui.ContextChain(root, s.ActiveFrame().FocusID, Facts(st))
	root.Children = append(root.Children, renderFooter(st, eng, bindings, s, chain, w)...)
	return root
}

func estimateCanvasSize(totalW, totalH int, cfg Settings) (int, int) {
	bodyW := totalW
	if cfg.ShowOutline {
		outlineW := int(float64(max(totalW-1, 0)) * cfg.OutlineRatio)
		bodyW = max(12, totalW-outlineW-1)
	}
	if cfg.SplitView {
		bodyW = max(12, int(float64(max(bodyW-1, 0))*cfg.SplitRatio))
	}
	// Subtract panel border (2 cols, 2 rows) and chrome rows (header 1 + info 1 + footer 2 = 4).
	innerW := max(12, bodyW-2)
	innerH := max(6, totalH-6)
	return innerW, innerH
}

func renderHeader(st *EditorState, mode string, w int) ui.ViewNode {
	modeLabel := strings.ToUpper(mode)
	modeTone := "accent"
	switch mode {
	case "normal":
		modeLabel = "VISUAL"
	case "raw":
		if st.Raw != nil {
			modeLabel = fmt.Sprintf("RAW [%s]", strings.ToUpper(string(st.Raw.Mode())))
		} else {
			modeLabel = "RAW"
		}
		modeTone = "class.biz"
	case "connect":
		modeLabel = "CONNECT"
		modeTone = "canvas.connect"
	case "modal":
		modeLabel = "MODAL"
		modeTone = "class.app"
	}

	fileLabel := "sample-c4.mmd"
	if st.FilePath != "" {
		fileLabel = filepath.Base(st.FilePath)
	}
	if st.Dirty {
		fileLabel += " ●"
	}

	dir := string(st.ActiveLevel().Direction())
	if dir == "" {
		dir = string(st.Diagram().Direction())
	}

	validLabel := "✓ valid"
	validTone := "class.dat"
	if len(st.RawDiagnostics) > 0 {
		validLabel = fmt.Sprintf("✗ %d err", len(st.RawDiagnostics))
		validTone = "error"
	} else if diags := st.Diagram().Diagnostics(); len(diags) > 0 {
		validLabel = fmt.Sprintf("! %d diag", len(diags))
		validTone = "class.biz"
	}

	crumbs := st.BreadcrumbLine()
	left := fmt.Sprintf(" o-mmd  [%s]  %s  ·  %s", modeLabel, fileLabel, crumbs)
	right := fmt.Sprintf("[%s]  %s ", dir, validLabel)

	line := left
	pad := w - len([]rune(left)) - len([]rune(right))
	if pad >= 2 {
		line = left + strings.Repeat(" ", pad) + right
	} else {
		line = clipRunes(left+"  "+right, w)
	}

	spans := []ui.ToneSpan{
		{From: 0, To: 7, Tone: "accent"},
	}
	modeStart := 8
	modeEnd := modeStart + len([]rune("["+modeLabel+"]"))
	spans = append(spans, ui.ToneSpan{From: modeStart, To: modeEnd, Tone: modeTone})
	if idx := runeIndex(line, validLabel); idx >= 0 {
		spans = append(spans, ui.ToneSpan{From: idx, To: idx + len([]rune(validLabel)), Tone: validTone})
	}

	return ui.ViewNode{
		ID:   "header",
		Kind: ui.KindText,
		Tone: "text",
		Box:  layout.Constraints{FixedH: 1},
		Props: map[string]any{
			"text":  line,
			"spans": spans,
		},
	}
}

func renderBody(st *EditorState, mode string, canvasW, canvasH int) ui.ViewNode {
	canvasNode := renderCanvasPane(st, canvasW, canvasH)
	rawNode := renderRawPane(st)

	var center ui.ViewNode
	switch {
	case st.Settings.SplitView:
		center = ui.ViewNode{
			ID:       "workspace.split",
			Kind:     ui.KindSplit,
			Ratio:    st.Settings.SplitRatio,
			Gap:      1,
			Box:      flex1,
			Children: []ui.ViewNode{canvasNode, rawNode},
		}
	case mode == "raw":
		center = rawNode
	default:
		center = canvasNode
	}

	if !st.Settings.ShowOutline {
		return center
	}

	outlineNode := st.Outline.View("outline")
	outlineNode.Scope = "outline"
	outlineNode.Title = "C4 Outline"
	outlineNode.Border = true
	outlineNode.Box = flex1

	return ui.ViewNode{
		ID:       "main.split",
		Kind:     ui.KindSplit,
		Ratio:    st.Settings.OutlineRatio,
		Gap:      1,
		Box:      flex1,
		Children: []ui.ViewNode{outlineNode, center},
	}
}

func renderCanvasPane(st *EditorState, canvasW, canvasH int) ui.ViewNode {
	sc := st.Scene()
	frame := sc.Render(canvas.RenderOptions{
		Theme:         st.ActiveTheme(),
		SelectedID:    st.SelectedID,
		ConnectFromID: st.ConnectFromID,
		ViewportX:     st.ViewportX,
		ViewportY:     st.ViewportY,
		Width:         canvasW,
		Height:        canvasH,
		ShowPorts:     st.Settings.ShowBoundaryPorts,
		ShowBadges:    st.Settings.ShowZoomBadges,
	})

	lv := st.ActiveLevel()
	title := fmt.Sprintf("Canvas · %s", st.BreadcrumbLine())
	var badges []ui.Badge
	badges = append(badges, ui.Badge{Text: fmt.Sprintf("%d nodes", lv.NodeCount()), Tone: "muted"})
	if lv.EdgeCount() > 0 {
		badges = append(badges, ui.Badge{Text: fmt.Sprintf("%d edges", lv.EdgeCount()), Tone: "muted"})
	}
	if !st.Path.IsRoot() {
		badges = append(badges, ui.Badge{Text: fmt.Sprintf("L%d", st.Path.Depth()+1), Tone: "accent"})
	}
	if st.ConnectFromID != "" {
		badges = append(badges, ui.Badge{Text: "link from " + st.ConnectFromID, Tone: "canvas.connect"})
	}

	return ui.ViewNode{
		ID:        "canvas",
		Kind:      ui.KindRaw,
		Scope:     "canvas",
		Focusable: true,
		Title:     title,
		Badges:    badges,
		Border:    true,
		Box:       flex1,
		Props:     map[string]any{"lines": frame.Lines},
	}
}

func renderRawPane(st *EditorState) ui.ViewNode {
	rawNode := st.Raw.View("raw")
	rawNode.Scope = "raw"
	rawNode.Border = true
	rawNode.Box = flex1

	ext := "." + st.Format
	modeTag := strings.ToUpper(string(st.Raw.Mode()))
	rawNode.Title = fmt.Sprintf("Raw Source (%s) · %s", ext, modeTag)

	lines := strings.Count(st.Raw.Value(), "\n") + 1
	badges := []ui.Badge{{Text: fmt.Sprintf("%dL", lines), Tone: "muted"}}
	if len(st.RawDiagnostics) > 0 {
		badges = append(badges, ui.Badge{Text: fmt.Sprintf("%d err", len(st.RawDiagnostics)), Tone: "error"})
	} else {
		badges = append(badges, ui.Badge{Text: "synced", Tone: "class.dat"})
	}
	rawNode.Badges = badges
	return rawNode
}

func renderInfoStrip(st *EditorState, w int) ui.ViewNode {
	if len(st.RawDiagnostics) > 0 {
		d := st.RawDiagnostics[0]
		msg := fmt.Sprintf(" ✗ L%d:%d %s (keeping last valid diagram)", d.Line, d.Column, d.Message)
		return ui.ViewNode{
			ID:    "info",
			Kind:  ui.KindText,
			Tone:  "error",
			Box:   layout.Constraints{FixedH: 1},
			Props: map[string]any{"text": clipRunes(msg, w)},
		}
	}

	if st.ConnectFromID != "" {
		target := st.SelectedID
		if target == "" {
			target = "…"
		}
		msg := fmt.Sprintf(" ⇢ Connect %s → %s · h/j/k/l pick target · enter link · esc cancel", st.ConnectFromID, target)
		return ui.ViewNode{
			ID:    "info",
			Kind:  ui.KindText,
			Tone:  "canvas.connect",
			Box:   layout.Constraints{FixedH: 1},
			Props: map[string]any{"text": clipRunes(msg, w)},
		}
	}

	nv, ok := st.SelectedNode()
	if !ok {
		return ui.ViewNode{
			ID:    "info",
			Kind:  ui.KindText,
			Tone:  "muted",
			Box:   layout.Constraints{FixedH: 1},
			Props: map[string]any{"text": clipRunes(" (empty level · press a to add a node, backspace to zoom out)", w)},
		}
	}

	var parts []string
	parts = append(parts, fmt.Sprintf(" ● %s", nv.ID()))
	if nv.Label() != "" && nv.Label() != nv.ID() {
		parts = append(parts, fmt.Sprintf("%q", nv.Label()))
	}
	parts = append(parts, fmt.Sprintf("shape:%s", nv.Shape()))
	if nv.Class() != "" {
		parts = append(parts, fmt.Sprintf("class:%s", nv.Class()))
	}
	parts = append(parts, fmt.Sprintf("in:%d out:%d", len(nv.Incoming()), len(nv.Outgoing())))
	if nv.CanZoomIn() {
		if nv.IsLinked() && !nv.HasChildren() {
			parts = append(parts, fmt.Sprintf("⊞ → %s (enter zoom)", nv.ChildLink()))
		} else {
			parts = append(parts, fmt.Sprintf("⊞ %d children (enter zoom)", nv.ChildCount()))
		}
	} else {
		parts = append(parts, "enter zoom/create")
	}

	return ui.ViewNode{
		ID:    "info",
		Kind:  ui.KindText,
		Tone:  "muted",
		Box:   layout.Constraints{FixedH: 1},
		Props: map[string]any{"text": clipRunes(strings.Join(parts, " · "), w)},
	}
}

func renderFooter(st *EditorState, eng *core.Engine, bindings []core.Binding, s core.State, chain []core.ContextFrame, w int) []ui.ViewNode {
	scopes := make([]string, len(chain))
	for i, c := range chain {
		scopes[i] = c.Scope
	}
	mode := eng.Mode(s)
	activeModes := eng.Keymap.ModeChain(mode)

	var localHints, globalHints []string
	seen := make(map[string]bool)
	for _, b := range bindings {
		if b.Hint == "" || b.Unbind || len(b.Keys) == 0 {
			continue
		}
		if b.Mode != "" && !slices.Contains(activeModes, b.Mode) {
			continue
		}
		if b.Scope != "" && !slices.Contains(scopes, b.Scope) {
			continue
		}
		label := strings.Join(b.Keys, "") + " " + b.Hint
		if seen[label] {
			continue
		}
		seen[label] = true
		if b.Scope != "" {
			localHints = append(localHints, label)
		} else {
			globalHints = append(globalHints, label)
		}
	}

	hints := append(localHints, globalHints...)
	hintsLine := " " + strings.Join(hints, " · ")

	statusRight := fmt.Sprintf("theme:%s · undo:%d redo:%d ", st.ActiveTheme().Name, st.History.UndoCount(), st.History.RedoCount())
	statusLeft := " " + st.Status
	statusLine := statusLeft
	if pad := w - len([]rune(statusLeft)) - len([]rune(statusRight)); pad >= 2 {
		statusLine = statusLeft + strings.Repeat(" ", pad) + statusRight
	} else {
		statusLine = clipRunes(statusLeft+" · "+statusRight, w)
	}

	return []ui.ViewNode{
		{
			ID:    "footer.hints",
			Kind:  ui.KindText,
			Tone:  "muted",
			Box:   layout.Constraints{FixedH: 1},
			Props: map[string]any{"text": clipRunes(hintsLine, w)},
		},
		{
			ID:    "footer.status",
			Kind:  ui.KindText,
			Tone:  st.StatusTone,
			Box:   layout.Constraints{FixedH: 1},
			Props: map[string]any{"text": clipRunes(statusLine, w)},
		},
	}
}

func renderModalOverlay(st *EditorState) ui.ViewNode {
	var title string
	var widthPct, heightPct int
	var child ui.ViewNode

	switch st.ModalKind {
	case ModalProps:
		title = fmt.Sprintf("Property Inspector · %s · enter edit · ctrl+s apply · esc close", st.ModalTargetID)
		widthPct, heightPct = 70, 72
		child = st.ModalForm.View("modal.form")
		child.Scope = "modal"
		child.Box = flex1
	case ModalLabel:
		title = fmt.Sprintf("Edit Label · %s · enter save · esc cancel", st.ModalTargetID)
		widthPct, heightPct = 56, 30
		child = st.ModalForm.View("modal.form")
		child.Scope = "modal"
		child.Box = flex1
	case ModalExport:
		title = "Export Diagram · enter edit/cycle · ctrl+s export · esc close"
		widthPct, heightPct = 66, 60
		child = st.ModalForm.View("modal.form")
		child.Scope = "modal"
		child.Box = flex1
	case ModalPalette:
		title = "Command Palette · type to filter · enter run · esc close"
		widthPct, heightPct = 68, 68
		child = st.ModalPalette.View("modal.palette")
		child.Scope = "modal"
		child.Box = flex1
		if child.Facts == nil {
			child.Facts = map[string]any{}
		}
		child.Facts["editing"] = st.ModalPalette.Filtering
	case ModalHelp:
		title = "o-mmd Keybindings & C4 Workflow · esc/q/? closes"
		widthPct, heightPct = 76, 78
		child = ui.ViewNode{
			ID:        "modal.help",
			Kind:      ui.KindMarkdown,
			Scope:     "modal",
			Focusable: true,
			Box:       flex1,
			Props:     map[string]any{"markdown": helpMarkdown()},
		}
	default:
		title = "Modal"
		widthPct, heightPct = 60, 50
		child = ui.ViewNode{ID: "modal.empty", Kind: ui.KindText, Focusable: true, Props: map[string]any{"text": ""}}
	}

	children := []ui.ViewNode{child}
	if st.ModalNotice != "" {
		children = append(children, ui.ViewNode{
			ID:    "modal.notice",
			Kind:  ui.KindText,
			Tone:  "error",
			Box:   layout.Constraints{FixedH: 1},
			Props: map[string]any{"text": " " + st.ModalNotice},
		})
	}

	return ui.ViewNode{
		ID:    "modal",
		Kind:  ui.KindOverlay,
		Scope: "modal",
		Title: title,
		Facts: map[string]any{
			"isolate": true,
			"editing": Facts(st)["editing"],
		},
		Props: map[string]any{
			"focusTrap": true,
			"isolate":   true,
			"widthPct":  widthPct,
			"heightPct": heightPct,
		},
		Children: children,
	}
}

func helpMarkdown() string {
	return strings.TrimSpace(`
# o-mmd — Modal Mermaid & C4-Zoom Editor

## Spatial Navigation (Visual Canvas)
- **h / j / k / l** — Move selection geometrically to neighbor node
- **H / J / K / L** — Pan viewport; **0** re-centers diagram
- **Alt+h/j/k/l** — Nudge selected node manual layout offset

## C4 Hierarchical Zoom
- **Enter** or **z i** — Zoom into selected node (creates inner graph if leaf)
- **Backspace**, **z o**, or **-** — Zoom out to parent level
- **g g** or **z 0** — Jump to Root level
- **z p u** — Promote selected node up to parent level
- **z t** — Toggle C4 Outline tree (**Enter** jumps, **h/l** fold/unfold)
- **z p** / **z b** — Toggle boundary ports / child-count badges

## Editing & Universal Property Inspector
- **a** — Add node; **o** — Add node connected from selection
- **c** — Connect selected node to target (**Enter** link, **Esc** cancel)
- **C** — Cycle outgoing edge style (arrow, dotted, thick, open, bidirectional)
- **i** — Quick inline label edit
- **e / E** — Universal Property Inspector (every property editable, plus new custom props)
- **s** — Cycle shape; **t** — Cycle C4 class (app, biz, dat); **D** — Cycle flow direction
- **d d / x** — Delete node; **u / Ctrl+r** — Undo / Redo

## Dual Modes, Split View & Export
- **v** — Switch to Raw Source Vim editor (**Tab** / **g v** / **q** in Normal returns to Visual)
- **V** — Toggle side-by-side Split View (live bidirectional sync!)
- **T** — Cycle themes (c4-midnight, c4-paper, Ochazuke presets)
- **Ctrl+s / W** — Save file; **X** — Export overlay; **:** — Command Palette
`)
}

func clipRunes(s string, w int) string {
	if w <= 0 {
		return ""
	}
	rs := []rune(s)
	if len(rs) <= w {
		return s
	}
	if w == 1 {
		return "…"
	}
	return string(rs[:w-1]) + "…"
}

func runeIndex(s, sub string) int {
	bi := strings.Index(s, sub)
	if bi < 0 {
		return -1
	}
	return len([]rune(s[:bi]))
}

// ParseZoomPathString converts a slash-separated string like "orders/intake" into a domain.ZoomPath.
func ParseZoomPathString(s string) domain.ZoomPath {
	s = strings.Trim(strings.TrimSpace(s), "/")
	if s == "" || s == outlineRootID {
		return domain.RootPath()
	}
	parts := strings.Split(s, "/")
	clean := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			clean = append(clean, p)
		}
	}
	return domain.NewZoomPath(clean...)
}
