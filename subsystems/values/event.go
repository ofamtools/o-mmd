package values

import "slices"

// Event is an input or action invocation and its scoped arguments.
type Event struct {
	verb      string
	scope     Ref
	arguments []Property
}

func NewEvent(verb string, scope Ref, arguments []Property) Event {
	return Event{verb: verb, scope: scope, arguments: slices.Clone(arguments)}
}

func (e Event) Verb() string          { return e.verb }
func (e Event) Scope() Ref            { return e.scope }
func (e Event) Arguments() []Property { return slices.Clone(e.arguments) }

// Page describes the immutable state projected by a page or overlay.
type Page struct {
	selection Selection
	geometry  Geometry
	focused   Ref
	layout    Ref
	overlay   Ref
	notice    Notice
}

func NewPage(selection Selection, geometry Geometry, focused, layout, overlay Ref, notice Notice) Page {
	return Page{
		selection: selection,
		geometry:  geometry,
		focused:   focused,
		layout:    layout,
		overlay:   overlay,
		notice:    notice,
	}
}

func (p Page) Selection() Selection { return p.selection }
func (p Page) Geometry() Geometry   { return p.geometry }
func (p Page) Focused() Ref         { return p.focused }
func (p Page) Layout() Ref          { return p.layout }
func (p Page) Overlay() Ref         { return p.overlay }
func (p Page) Notice() Notice       { return p.notice }

// Notice is transient text with a semantic tone.
type Notice struct {
	text string
	tone string
}

func NewNotice(text, tone string) Notice {
	return Notice{text: text, tone: tone}
}

func (n Notice) Text() string { return n.text }
func (n Notice) Tone() string { return n.tone }
