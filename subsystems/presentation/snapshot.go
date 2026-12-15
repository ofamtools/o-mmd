package presentation

import (
	"slices"

	"ofam.dev/o-mmd/subsystems/catalog"
	"ofam.dev/o-mmd/subsystems/diagrams"
	"ofam.dev/o-mmd/subsystems/values"
	"ofam.dev/ochazuke/ui"
)

// Snapshot is a settled document revision and interaction generation.
type Snapshot struct {
	graph       diagrams.Diagram
	level       diagrams.Level
	page        values.Page
	definitions catalog.Definitions
	source      values.Source
	diagnostics []values.Diagnostic
	native      NativeFrame
}

func NewSnapshot(graph diagrams.Diagram, level diagrams.Level, interaction values.Page, definitions catalog.Definitions, source values.Source, diagnostics []values.Diagnostic) Snapshot {
	return Snapshot{
		graph: graph, level: level, page: interaction, definitions: definitions,
		source: source, diagnostics: slices.Clone(diagnostics),
	}
}

// WithNative associates the theme and detached subwidget state captured at the
// same transition as the interaction value.
func (s Snapshot) WithNative(native NativeFrame) Snapshot {
	s.native = native
	return s
}

func (s Snapshot) ActiveLevel() diagrams.Level      { return s.level }
func (s Snapshot) Graph() diagrams.Diagram          { return s.graph }
func (s Snapshot) Selection() values.Selection      { return s.page.Selection() }
func (s Snapshot) Geometry() values.Geometry        { return s.page.Geometry() }
func (s Snapshot) Page() values.Page                { return s.page }
func (s Snapshot) Definitions() catalog.Definitions { return s.definitions }
func (s Snapshot) Source() values.Source            { return s.source }
func (s Snapshot) Diagnostics() []values.Diagnostic { return slices.Clone(s.diagnostics) }
func (s Snapshot) Native() NativeFrame              { return s.native }

// PropertyTarget is the current entity, or the active level when empty.
func (s Snapshot) PropertyTarget() values.Ref {
	if ref, ok := s.Selection().Entity(); ok {
		return ref
	}
	return s.level.Ref()
}

// NativeFrame freezes native widget projections, a theme and contextual facts
// without retaining live widget models or an Ochazuke runtime.
type NativeFrame struct {
	theme   values.Property
	widgets map[string]values.Property
	facts   values.Property
}

func NewNativeFrame(theme ui.Theme, widgets []ui.ViewNode, facts map[string]any) NativeFrame {
	frozen := make(map[string]values.Property, len(widgets))
	for _, widget := range widgets {
		frozen[widget.ID] = values.NewProperty(widget.ID, widget, "")
	}
	return NativeFrame{
		theme: values.NewProperty("theme", theme, ""), widgets: frozen,
		facts: values.NewProperty("facts", facts, ""),
	}
}

func (n NativeFrame) Theme() ui.Theme {
	if theme, ok := n.theme.Value().(ui.Theme); ok {
		return theme
	}
	return ui.DefaultDarkTheme()
}

func (n NativeFrame) Widget(id string) (ui.ViewNode, bool) {
	node, ok := n.widgets[id].Value().(ui.ViewNode)
	return node, ok
}

func (n NativeFrame) Facts() map[string]any {
	facts, _ := n.facts.Value().(map[string]any)
	if facts == nil {
		return make(map[string]any)
	}
	return facts
}
