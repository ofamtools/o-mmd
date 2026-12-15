package workspace

import (
	"fmt"
	"slices"

	"ofam.dev/o-mmd/subsystems/catalog"
	"ofam.dev/o-mmd/subsystems/diagrams"
	"ofam.dev/o-mmd/subsystems/values"
	"ofam.dev/ochazuke/core"
	"ofam.dev/ochazuke/ui"
)

type overlayDefinition struct {
	widget      string
	source      string
	focus       string
	mode        string
	form        string
	submit      string
	submitLabel string
	submitRow   bool
	editing     bool
	extra       string
}

func loadOverlayDefinition(defs catalog.Definitions, ref values.Ref) (overlayDefinition, error) {
	entry, ok := defs.Lookup(ref)
	if !ok {
		return overlayDefinition{}, fmt.Errorf("unknown catalog record %s:%s", ref.Kind(), ref.ID())
	}
	props := entry.Properties()
	boolProp := func(key string) bool {
		val, _ := property(props, key)
		b, _ := val.(bool)
		return b
	}
	strProp := func(key string) string {
		val, _ := property(props, key)
		return text(val)
	}
	return overlayDefinition{
		widget: strProp("widget"), source: strProp("source"), focus: strProp("focus"), mode: strProp("mode"),
		form: strProp("form"), submit: strProp("submit"), submitLabel: strProp("submitLabel"),
		submitRow: boolProp("submitRow"), editing: boolProp("editing"), extra: strProp("extra"),
	}, nil
}

func (d overlayDefinition) widgetKind() string  { return d.widget }
func (d overlayDefinition) sourceName() string  { return d.source }
func (d overlayDefinition) focusTarget() string { return d.focus }
func (d overlayDefinition) modeName() string    { return d.mode }
func (d overlayDefinition) formName() string    { return d.form }
func (d overlayDefinition) submitName() string  { return d.submit }
func (d overlayDefinition) submitText() string  { return d.submitLabel }
func (d overlayDefinition) hasSubmitRow() bool  { return d.submitRow }
func (d overlayDefinition) startsEditing() bool { return d.editing }
func (d overlayDefinition) extraKey() string    { return d.extra }

type overlayPage struct {
	ref        values.Ref
	target     values.Ref
	definition overlayDefinition
	form       *draftForm
	picker     *commandPicker
	widget     overlayWidget
	notice     values.Notice
}

func newOverlayRef(ref values.Ref) overlayPage { return overlayPage{ref: ref} }

func (p overlayPage) reference() values.Ref     { return p.ref }
func (p overlayPage) scope() values.Ref         { return p.target }
func (p overlayPage) config() overlayDefinition { return p.definition }
func (p overlayPage) focusID() string           { return p.definition.focusTarget() }
func (p overlayPage) modeID() string            { return p.definition.modeName() }
func (p overlayPage) submitVerb() string        { return p.definition.submitName() }
func (p overlayPage) withForm(f *draftForm) overlayPage {
	p.form = f
	return p
}
func (p overlayPage) withPicker(pk *commandPicker) overlayPage {
	p.picker = pk
	return p
}
func (p overlayPage) submitChange(target values.Ref) (values.Change, error) {
	if p.form == nil {
		return values.Change{}, fmt.Errorf("no property form is active")
	}
	return p.form.change(target)
}
func (p overlayPage) editing() bool {
	return p.form != nil && p.form.editing() || p.picker != nil && p.picker.filtering()
}

func (p overlayPage) fact(name string) any {
	switch name {
	case "overlay":
		return p.ref.ID()
	case "overlayWidget":
		return p.definition.widgetKind()
	case "editing":
		return p.editing()
	case "overlayQuery":
		return p.picker != nil && p.picker.hasQuery()
	case "submitRow":
		return p.form != nil && p.form.onSubmitRow()
	case "fieldEditable":
		return p.form != nil && p.form.editable()
	default:
		return nil
	}
}

func (p overlayPage) view() []ui.ViewNode {
	if p.form != nil {
		return p.withNotice(p.form.view(p.focusID()))
	}
	if p.picker != nil {
		return p.withNotice(p.picker.view(p.focusID()))
	}
	if p.widget != nil {
		return p.withNotice(p.widget.View(p.focusID()))
	}
	return nil
}

func (p overlayPage) withNotice(node ui.ViewNode) []ui.ViewNode {
	if p.notice.Text() == "" {
		return []ui.ViewNode{node}
	}
	return []ui.ViewNode{node, ui.ViewNode{ID: "modal.notice", Kind: ui.KindText, Tone: p.notice.Tone(), Props: map[string]any{"text": p.notice.Text()}}}
}

func (p overlayPage) measure(geometry values.Geometry) {
	rect, ok := geometry.Bounds(pane(p.focusID()))
	if !ok {
		return
	}
	if p.form != nil {
		p.form.resize(rect.Size().Height)
	}
	if p.picker != nil {
		p.picker.resize(rect.Size().Height)
	}
	if p.widget != nil {
		p.widget.SetViewportHeight(rect.Size().Height)
	}
}

func (p overlayPage) withNoticeText(text string) overlayPage {
	p.notice = values.NewNotice(text, "error")
	return p
}

// Page owns native widget interaction and the active catalog overlay draft.
type Page struct {
	outline    *outline
	raw        *rawInput
	overlays   []overlayPage
	properties propertyPane
	status     values.Notice
}

func newPage() Page {
	return Page{outline: &outline{}, raw: &rawInput{}}
}

func (p Page) Open(ref values.Ref) Page {
	p.overlays = append(slices.Clone(p.overlays), newOverlayRef(ref))
	return p
}

func (p Page) Close() Page {
	if p.HasOverlay() {
		p.overlays = p.overlays[:len(p.overlays)-1]
	}
	return p
}

func (p Page) Overlay() values.Ref   { return p.current().reference() }
func (p Page) HasOverlay() bool      { return len(p.overlays) > 0 }
func (p Page) Notice() values.Notice { return p.status }

func (p Page) withStatus(text, tone string) Page {
	p.status = values.NewNotice(text, tone)
	return p
}

func (p Page) withOverlay(layer overlayPage) Page {
	p.overlays = append(slices.Clone(p.overlays), layer)
	return p
}

func (p Page) withError(err error) Page {
	if !p.HasOverlay() {
		return p.withStatus(err.Error(), "error")
	}
	return p.Close().withOverlay(p.current().withNoticeText(err.Error()))
}

func (p Page) current() overlayPage {
	if !p.HasOverlay() {
		return overlayPage{}
	}
	return p.overlays[len(p.overlays)-1]
}

func (p Page) Submit(target values.Ref) (values.Change, error) {
	return p.current().submitChange(target)
}

func (p Page) sync(graph diagrams.Diagram, source values.Source, rebuild bool) {
	p.raw.sync(source)
	if rebuild {
		p.outline.replace(graph)
	}
}

func (p Page) withGeometry(g values.Geometry, reveal bool, pair LocationPair) {
	if bounds, ok := g.Bounds(pane("outline")); ok {
		p.outline.resize(bounds.Size().Height)
	}
	if reveal {
		p.outline.reveal(pair.Location(), pair.ActiveLevel())
	}
	p.current().measure(g)
	p.properties.measure(g)
}

func (p Page) widgets() []ui.ViewNode {
	widgets := []ui.ViewNode{p.raw.view(), p.outline.view()}
	if node := p.properties.view(); node.Kind != "" {
		widgets = append(widgets, node)
	}
	return append(widgets, p.current().view()...)
}

func newOverlay(ref, target values.Ref, s Session, keys bindingContext) (overlayPage, error) {
	defs := s.configuration()
	declaration, err := loadOverlayDefinition(defs, ref)
	if err != nil {
		return overlayPage{}, err
	}
	layer := overlayPage{ref: ref, target: target, definition: declaration}
	if declaration.sourceName() == "bindings" {
		widget, err := keys.widget(s)
		return layer.withWidget(widget), err
	}
	switch declaration.widgetKind() {
	case "form":
		form, err := newDraftForm(declaration, s.Snapshot(), target)
		if err != nil {
			return overlayPage{}, err
		}
		layer = layer.withForm(form)
	case "picker":
		layer = layer.withPicker(newCommandPicker(defs.Commands()))
	}
	return layer, nil
}

func (p overlayPage) withWidget(widget overlayWidget) overlayPage {
	p.widget = widget
	return p
}

func (p Page) passCommand(defs catalog.Definitions, event core.PassToWidgetEffect) core.Command {
	command := definitionText(defs, rootRef("passthrough", event.NodeID), "command")
	if command == "" || event.Mouse != nil {
		return core.Command{}
	}
	return core.Command{ID: command, Args: map[string]any{"key": event.Key, "text": event.Text}}
}

func rootRef(kind, id string) values.Ref { return values.NewRef(kind, id, values.Path{}) }

func (p overlayPage) noticeText() string                          { return p.notice.Text() }
func (p Page) outlineOffset() int                                 { return p.outline.offset() }
func (p Page) rawMode() string                                    { return string(p.raw.mode()) }
func (p Page) rawNormal() bool                                    { return p.raw.normal() }
func (p Page) rawCommand(cmd core.Command) (values.Source, bool)  { return p.raw.handle(cmd) }
func (p Page) outlineCommand(cmd core.Command) (values.Ref, bool) { return p.outline.handle(cmd) }

func (p Page) outlineSelection() (values.Ref, bool) { return p.outline.selected() }
