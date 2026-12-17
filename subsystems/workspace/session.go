package workspace

import (
	"fmt"
	"maps"

	"ofam.dev/o-mmd/subsystems/canvas"
	"ofam.dev/o-mmd/subsystems/catalog"
	"ofam.dev/o-mmd/subsystems/diagrams"
	"ofam.dev/o-mmd/subsystems/documents"
	"ofam.dev/o-mmd/subsystems/presentation"
	"ofam.dev/o-mmd/subsystems/values"
	"ofam.dev/ochazuke/core"
	"ofam.dev/ochazuke/ui"
)

// Session owns one editable document and one published interaction snapshot.
type Session struct {
	buffer       *documents.Buffer
	documents    *documents.Documents
	revision     documents.Revision
	definitions  catalog.Definitions
	catalog      *catalog.Catalog
	reloadKeymap *core.Keymap
	launch       Launch
	pair         LocationPair
	focus        Focus
	viewport     Viewport
	connection   Connection
	activeEdge   values.Ref
	edgeOrigin   values.Ref
	page         Page
	scene        canvas.Scene
	snapshot     presentation.Snapshot
	native       []core.Command
	initialized  bool
}

func NewSession(buffer *documents.Buffer, definitions catalog.Definitions) Session {
	return Session{buffer: buffer, definitions: definitions}
}

func (s Session) WithLaunch(launch Launch) Session {
	s.launch = launch
	return s
}

func (s Session) WithCatalog(source *catalog.Catalog) Session {
	s.catalog = source
	return s
}

func (s Session) Launch() Launch                     { return s.launch }
func (s Session) Snapshot() presentation.Snapshot    { return s.snapshot }
func (s Session) ActiveLevel() diagrams.Level        { return s.snapshot.ActiveLevel() }
func (s Session) sourceBuffer() *documents.Buffer    { return s.buffer }
func (s Session) configuration() catalog.Definitions { return s.definitions }
func (s Session) activeTheme() ui.Theme              { return theme(s.definitions) }
func (s Session) pendingNative() []core.Command      { return s.native }

func (s Session) start(origin values.Location) (Session, error) {
	if s.buffer == nil {
		return s, fmt.Errorf("workspace needs a document buffer")
	}
	if err := s.applyLaunchSettings(); err != nil {
		return s, err
	}
	s.documents = documents.NewWithStreams(origin, s.launch.Input(), s.launch.Output())
	s.page = newPage()
	if err := s.page.structuredSource().configure(s.definitions); err != nil {
		return s, err
	}
	s.focus = newFocus(canvasPane, "normal")
	s.viewport = s.viewport.Center()
	s.revision = s.buffer.Snapshot()
	s.pair = s.pair.Reconcile(s.revision.Diagram())
	s.page.sync(s.revision.Diagram(), s.revision.Source(), true)
	s.initialized = true
	s.initialNotice()
	return s.Reconcile().publish(), nil
}

func (s *Session) applyLaunchSettings() error {
	settings := make(map[string]any)
	if theme := s.launch.Theme(); theme != "" {
		settings["theme"] = theme
	}
	if s.launch.Split() {
		settings["splitView"] = true
	}
	if s.launch.Outline() {
		settings["showOutline"] = true
	}
	return s.configure(settings)
}

func (s *Session) initialNotice() {
	location := s.revision.Location()
	switch location.Kind() {
	case "sample":
		s.page = s.page.withStatus("Loaded starter C4 Order Fulfillment diagram · enter to zoom in", "class.biz")
	case "file":
		s.page = s.page.withStatus("Opened "+location.Key(), "accent")
	}
}

func (s Session) Transition(event values.Event) (Session, error) {
	return s.transition(event, newBindingContext(nil, s.focus.Active().ID(), core.KeyQuery{Mode: s.focus.Mode()}))
}

func (s Session) transition(event values.Event, keys bindingContext) (Session, error) {
	if !s.initialized {
		return s, fmt.Errorf("workspace session is not open")
	}
	before := s.pair.Location()
	s.native = nil
	s.reloadKeymap = nil
	err := s.apply(event, keys)
	if err != nil {
		s.page = s.page.withError(err)
	}
	return s.reconcile(before, false).publish(), err
}

func (s *Session) takeReloadKeymap() *core.Keymap {
	keymap := s.reloadKeymap
	s.reloadKeymap = nil
	return keymap
}

// Reconcile settles the path and graph before projecting any widget.
func (s Session) Reconcile() Session { return s.reconcile(s.pair.Location(), true) }

func (s Session) reconcile(before values.Selection, reveal bool) Session {
	rev := s.buffer.Snapshot()
	rebuild := rev.ID() != s.revision.ID()
	keepVisible := rebuild && s.viewport.measurable() &&
		s.viewport.Reveal(before, s.scene).Position() == s.viewport.Position()
	if rebuild {
		s.pair = s.pair.Transfer(rev.Transfer())
		s.connection = s.connection.Begin(rev.Transfer().Ref(s.connection.First()))
		s.activeEdge = rev.Transfer().Ref(s.activeEdge)
		s.edgeOrigin = rev.Transfer().Ref(s.edgeOrigin)
		s.page.sync(rev.Diagram(), rev.Source(), true)
		s.revision = rev
	}
	s.pair = s.pair.Reconcile(rev.Diagram())
	if before.Path() != s.pair.Location().Path() {
		s.viewport = s.viewport.Center()
	}
	if selected, ok := s.pair.Location().Entity(); ok && selected.Kind() == diagrams.KindEdge {
		s.activeEdge = selected
		if prior, ok := before.Entity(); ok && prior.Kind() == diagrams.KindNode {
			s.edgeOrigin = prior
		}
	}
	s.viewport = s.viewport.WithInfinitePan(s.definitions.Settings().Bool("canvas.infinitePan", true))
	s.scene = canvas.Layout(presentation.CanvasGraph(s.pair.ActiveLevel(), s.definitions))
	reveal = reveal || keepVisible || before != s.pair.Location()
	s.viewport = s.viewport.Reconcile(s.pair.Location(), s.scene, reveal)
	s.page.syncProperties(s.project(), rebuild)
	s.page.withGeometry(s.viewport.Bounds(), reveal || rebuild, s.pair)
	s.viewport = s.viewport.WithOutline(s.page.outlineOffset())
	return s
}

func (s Session) settle(focus Focus, geometry values.Geometry, screen values.Size) (Session, bool) {
	focusChanged := s.focus != focus
	resize := s.viewport.Screen() != screen || !s.viewport.SameCanvas(geometry)
	if !focusChanged && !resize && s.viewport.SameBounds(geometry) {
		return s, false
	}
	s.focus = focus
	s.page.current().focused(focus.Active().ID())
	// Resizing a visible selection can reveal it again. Preserve an intentional
	// pan away from the selection across focus and geometry changes.
	reveal := resize && s.viewport.measurable() &&
		s.viewport.Reveal(s.pair.Location(), s.scene).Position() == s.viewport.Position()
	s.viewport = s.viewport.Resize(geometry).WithScreen(screen)
	return s.reconcile(s.pair.Location(), reveal).publish(), true
}

func (s Session) refocus(focus Focus) Session {
	s.focus = focus
	return s.publish()
}

func (s Session) project() presentation.Snapshot {
	interaction := values.NewPage(s.pair.Location(), s.viewport.Bounds(), s.focus.Active(),
		rootRef("page", "workspace"), s.page.Overlay(), s.page.Notice())
	return presentation.NewSnapshot(s.revision.Diagram(), s.pair.ActiveLevel(), interaction,
		s.definitions, s.revision.Source(), s.revision.Diagnostics())
}

func (s Session) publish() Session {
	frame := presentation.NewNativeFrame(s.activeTheme(), s.page.widgets(s.sourcePane()), s.facts())
	s.snapshot = s.project().WithNative(frame)
	return s
}

func (s Session) facts() map[string]any {
	settings := s.definitions.Settings()
	screen := s.viewport.Screen()
	selected, _ := s.pair.Location().Entity()
	facts := map[string]any{
		"mode": s.focus.Mode(), "focusedId": s.focus.Active().ID(),
		"rawMode": string(s.page.rawMode()), "rawNormal": s.page.rawNormal(),
		"canUndo": s.buffer.CanUndo(), "canRedo": s.buffer.CanRedo(), "dirty": s.buffer.Dirty(),
		"splitView": settings.Bool("splitView", false), "showOutline": settings.Bool("showOutline", false),
		"showProperties": settings.Bool("showProperties", false), "selectedKind": selected.Kind(),
		"propertiesEditing": s.page.propertiesEditing(),
		"screenWidth":       screen.Width, "screenHeight": screen.Height,
		"connectFrom": s.connection.First(), "modalTarget": s.page.current().scope(),
		"modalNotice": s.page.current().noticeText(), "hasSelection": !s.pair.Empty(),
		"canZoomOut": !s.pair.AtRoot(), "parseError": len(s.revision.Diagnostics()) > 0,
	}
	facts["structured"] = s.structured()
	if s.structured() {
		maps.Copy(facts, s.page.structuredSource().facts())
	}
	for _, key := range []string{
		"overlay", "overlayWidget", "overlayQuery", "overlayChoice", "paletteHasArgs",
		"editing", "submitRow", "fieldEditable",
	} {
		facts[key] = s.page.current().fact(key)
	}
	return facts
}

func (s *Session) configure(settings map[string]any) error {
	if len(settings) == 0 {
		return nil
	}
	definitions, err := s.definitions.WithSettings(settings)
	if err == nil {
		s.definitions = definitions
	}
	return err
}

func (s Session) passCommand(effect core.PassToWidgetEffect) core.Command {
	return s.page.passCommand(s.definitions, effect)
}

func (s Session) propertiesEditing() bool { return s.page.propertiesEditing() }
func (s Session) focusMode() string       { return s.focus.Mode() }
func (s Session) hasOverlay() bool        { return s.page.HasOverlay() }
func (s Session) rawNormal() bool         { return s.page.rawNormal() }
