package app

import (
	"fmt"
	"path/filepath"
	"strings"

	"ofam.dev/o-mmd/canvas"
	"ofam.dev/o-mmd/codec"
	"ofam.dev/o-mmd/domain"
	"ofam.dev/ochazuke/ui"
	"ofam.dev/ochazuke/widgets/form"
	"ofam.dev/ochazuke/widgets/input"
	"ofam.dev/ochazuke/widgets/picker"
	"ofam.dev/ochazuke/widgets/tree"
)

// Modal kinds rendered through Ochazuke's single reusable ui.KindOverlay.
const (
	ModalNone    = ""
	ModalProps   = "props"
	ModalLabel   = "label"
	ModalExport  = "export"
	ModalHelp    = "help"
	ModalPalette = "palette"
)

// EditorState holds the live state of an o-mmd editing session.
type EditorState struct {
	History        domain.History
	Path           domain.ZoomPath
	SelectedID     string
	ConnectFromID  string
	ViewportX      int
	ViewportY      int
	FilePath       string
	Format         string // "mmd" or "ommd"
	Dirty          bool
	Raw            *input.Model
	RawDiagnostics []codec.Diagnostic
	Outline        *tree.Model

	ModalKind     string
	ModalForm     *form.Model
	ModalPalette  *picker.Model
	ModalTargetID string
	ModalNotice   string

	Settings   Settings
	Themes     []ui.Theme
	ThemeIdx   int
	Status     string
	StatusTone string
	Width      int
	Height     int
	CanvasW    int
	CanvasH    int
	Registry   domain.Registry
}

// NewEditorState constructs an EditorState from a diagram and loaded config bundle.
func NewEditorState(d domain.Diagram, filePath, format string, cfg ConfigBundle) *EditorState {
	if format == "" {
		if filePath != "" {
			format = codec.ForPath(filePath).Format()
		} else {
			format = "mmd"
		}
	}
	_, themeIdx := ThemeByName(cfg.Themes, cfg.Settings.Theme)
	st := &EditorState{
		History:    domain.NewHistory(d),
		Path:       domain.RootPath(),
		FilePath:   filePath,
		Format:     format,
		Settings:   cfg.Settings,
		Themes:     cfg.Themes,
		ThemeIdx:   themeIdx,
		Status:     "Ready · ? for help",
		StatusTone: "muted",
		Width:      120,
		Height:     36,
		CanvasW:    116,
		CanvasH:    28,
		Registry:   domain.DefaultRegistry(),
	}
	st.Outline = tree.New(ProjectOutline(d, st.Path))
	st.Outline.GapTopLevel = true
	st.Outline.Guides = true
	st.Outline.ShowFoldCount = true
	st.SyncRawFromDiagram()
	st.EnsureSelection()
	return st
}

// Diagram returns the current immutable Diagram snapshot.
func (st *EditorState) Diagram() domain.Diagram {
	return st.History.Current()
}

// ActiveTheme returns the currently selected ui.Theme with density applied.
func (st *EditorState) ActiveTheme() ui.Theme {
	var th ui.Theme
	if st.ThemeIdx >= 0 && st.ThemeIdx < len(st.Themes) {
		th = st.Themes[st.ThemeIdx]
	} else {
		th = ui.DefaultDarkTheme()
	}
	if st.Settings.Density != "" {
		th.Density = st.Settings.Density
	}
	return th
}

// ActiveLevel returns the active C4 zoom Level, reconciling Path upward if needed.
func (st *EditorState) ActiveLevel() domain.Level {
	d := st.Diagram()
	p := st.Path
	for {
		lv, err := d.Level(p)
		if err == nil {
			st.Path = p
			return lv
		}
		if p.IsRoot() {
			st.Path = domain.RootPath()
			return d.Root()
		}
		p = p.Parent()
	}
}

// SelectedNode returns the currently selected node in ActiveLevel, if any.
func (st *EditorState) SelectedNode() (domain.Node, bool) {
	if st.SelectedID == "" {
		return domain.Node{}, false
	}
	return st.ActiveLevel().Node(st.SelectedID)
}

// Scene projects ActiveLevel into a laid-out canvas.Scene.
func (st *EditorState) Scene() canvas.Scene {
	lv := st.ActiveLevel()
	g := ProjectCanvas(lv, st.Diagram(), st.Registry, st.Settings.ShowBoundaryPorts, st.Settings.ShowZoomBadges)
	return canvas.Layout(g, LayoutConfigForDensity(st.Settings.Density))
}

// EnsureSelection guarantees SelectedID references a node in ActiveLevel when non-empty.
func (st *EditorState) EnsureSelection() {
	lv := st.ActiveLevel()
	if st.SelectedID != "" {
		if _, ok := lv.Node(st.SelectedID); ok {
			return
		}
	}
	nodes := lv.Nodes()
	if len(nodes) > 0 {
		st.SelectedID = nodes[0].ID()
		return
	}
	st.SelectedID = ""
}

// FollowSelection adjusts ViewportX/ViewportY so SelectedID stays inside the visible canvas.
func (st *EditorState) FollowSelection() {
	if st.SelectedID == "" {
		return
	}
	sc := st.Scene()
	box, ok := sc.Box(st.SelectedID)
	if !ok {
		return
	}
	vw := max(st.CanvasW, 20)
	vh := max(st.CanvasH, 8)
	const padX, padY = 4, 2
	if box.Rect.X < st.ViewportX+padX {
		st.ViewportX = max(0, box.Rect.X-padX)
	} else if box.Rect.X+box.Rect.W > st.ViewportX+vw-padX {
		st.ViewportX = max(0, box.Rect.X+box.Rect.W-vw+padX)
	}
	if box.Rect.Y < st.ViewportY+padY {
		st.ViewportY = max(0, box.Rect.Y-padY)
	} else if box.Rect.Y+box.Rect.H > st.ViewportY+vh-padY {
		st.ViewportY = max(0, box.Rect.Y+box.Rect.H-vh+padY)
	}
}

// CenterViewport resets viewport pan to frame the scene cleanly.
func (st *EditorState) CenterViewport() {
	st.ViewportX = 0
	st.ViewportY = 0
	st.FollowSelection()
}

// Codec returns the active codec for st.Format.
func (st *EditorState) Codec() codec.Codec {
	if c, ok := codec.ForFormat(st.Format); ok {
		return c
	}
	return codec.Mermaid()
}

// SyncRawFromDiagram encodes the current Diagram into the Raw Vim editor buffer.
func (st *EditorState) SyncRawFromDiagram() {
	encoded, err := st.Codec().Encode(st.Diagram(), codec.DefaultEncodeOptions())
	if err != nil {
		st.SetStatus(fmt.Sprintf("encode error: %v", err), "error")
		return
	}
	text := string(encoded)
	st.Raw = input.New(text, true)
	st.Raw.SetWordScope("code")
	st.RawDiagnostics = nil
}

// SyncOutlineFromDiagram refreshes the C4 Outline tree nodes from the active Diagram.
func (st *EditorState) SyncOutlineFromDiagram() {
	if st.Outline == nil {
		st.Outline = tree.New(ProjectOutline(st.Diagram(), st.Path))
		st.Outline.GapTopLevel = true
		st.Outline.Guides = true
		st.Outline.ShowFoldCount = true
		return
	}
	st.Outline.SetNodes(ProjectOutline(st.Diagram(), st.Path))
}

// CommitDiagram pushes a new immutable Diagram snapshot onto History and updates projections.
func (st *EditorState) CommitDiagram(next domain.Diagram, cs domain.ChangeSet, syncRaw bool) {
	st.History = st.History.Commit(next, cs)
	st.Dirty = true
	st.ActiveLevel()
	st.EnsureSelection()
	st.SyncOutlineFromDiagram()
	if syncRaw {
		st.SyncRawFromDiagram()
	}
	st.FollowSelection()
	if cs.Summary != "" {
		st.SetStatus(cs.Summary, "accent")
	}
}

// ApplyRawText parses the Raw buffer non-destructively and commits valid edits to History.
func (st *EditorState) ApplyRawText() {
	if st.Raw == nil {
		return
	}
	baseDir := ""
	if st.FilePath != "" {
		baseDir = filepath.Dir(st.FilePath)
	}
	res := st.Codec().Decode([]byte(st.Raw.Value()), codec.DecodeOptions{
		BaseDir:  baseDir,
		FilePath: st.FilePath,
	})
	st.RawDiagnostics = res.Diagnostics()
	if !res.OK() {
		errs := res.Errors()
		if len(errs) > 0 {
			st.SetStatus(fmt.Sprintf("Parse L%d:%d: %s", errs[0].Line, errs[0].Column, errs[0].Message), "error")
		}
		return
	}
	next := res.Diagram()
	// Avoid duplicating history snapshots if canonical encoding did not change.
	curEnc, err1 := st.Codec().Encode(st.Diagram(), codec.DefaultEncodeOptions())
	nextEnc, err2 := st.Codec().Encode(next, codec.DefaultEncodeOptions())
	if err1 == nil && err2 == nil && string(curEnc) == string(nextEnc) {
		st.RawDiagnostics = nil
		return
	}
	st.History = st.History.Commit(next, domain.ChangeSet{
		Op:      "raw-edit",
		Summary: "updated from raw source",
		Path:    st.Path,
	})
	st.Dirty = true
	st.ActiveLevel()
	st.EnsureSelection()
	st.SyncOutlineFromDiagram()
	st.SetStatus("Synced from raw source", "accent")
}

// SetStatus updates the footer status message and tone.
func (st *EditorState) SetStatus(msg, tone string) {
	st.Status = msg
	if tone == "" {
		tone = "muted"
	}
	st.StatusTone = tone
}

// ClearModal resets all active modal state.
func (st *EditorState) ClearModal() {
	st.ModalKind = ModalNone
	st.ModalForm = nil
	st.ModalPalette = nil
	st.ModalTargetID = ""
	st.ModalNotice = ""
}

// NextNodeID allocates the next unused node ID (n1, n2, ...) at the active level.
func (st *EditorState) NextNodeID() string {
	lv := st.ActiveLevel()
	for i := 1; ; i++ {
		cand := fmt.Sprintf("n%d", i)
		if _, exists := lv.Node(cand); !exists {
			return cand
		}
	}
}

// BreadcrumbLine formats the active C4 zoom breadcrumb trail.
func (st *EditorState) BreadcrumbLine() string {
	crumbs := st.ActiveLevel().Breadcrumbs()
	if len(crumbs) == 0 {
		return "Root"
	}
	parts := make([]string, len(crumbs))
	for i, c := range crumbs {
		lbl := strings.TrimSpace(c.Label)
		if lbl == "" {
			if c.NodeID == "" {
				lbl = "Root"
			} else {
				lbl = c.NodeID
			}
		}
		parts[i] = lbl
	}
	return strings.Join(parts, " › ")
}
