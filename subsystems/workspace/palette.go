package workspace

import (
	"strings"

	"ofam.dev/o-mmd/subsystems/catalog"
	"ofam.dev/o-mmd/subsystems/diagrams"
	"ofam.dev/o-mmd/subsystems/values"
	"ofam.dev/ochazuke/core"
	"ofam.dev/ochazuke/ui"
	"ofam.dev/ochazuke/widgets/palette"
	"ofam.dev/ochazuke/widgets/picker"
)

// commandPalette adapts the native command palette: the command list and the
// live argument form of the highlighted command.
type commandPalette struct {
	model   *palette.Model
	choices paletteChoices
}

func newCommandPalette(defs catalog.Definitions, level diagrams.Level) *commandPalette {
	commands := defs.Commands()
	entries := make([]palette.Entry, 0, len(commands))
	for _, spec := range commands {
		entries = append(entries, palette.Entry{
			Spec: spec,
			Item: picker.Item{ID: spec.ID, Title: spec.ID, Subtitle: spec.Description},
		})
	}
	model := palette.New("", entries)
	model.Placeholder = definitionText(defs, rootRef("palette", "commands"), "placeholder")
	p := &commandPalette{model: model, choices: newPaletteChoices(defs, level)}
	p.start()
	return p
}

// start opens the palette ready to filter.
func (p *commandPalette) start() {
	p.model.ChoiceResolver = p.choices.resolve
	p.handle(core.Command{ID: picker.CmdFilterStart})
}

// prepare gives each argument form its Run row. The model builds its first
// form before a resolver can be set, so that form gets the resolver here.
func (p *commandPalette) prepare() {
	if form := p.model.ActiveForm; form != nil {
		form.SubmitRow = true
		form.ChoiceResolver = p.choices.resolve
	}
}

func (p *commandPalette) focusID(id string) string { return p.model.FocusID(id) }

// focused follows a focus move made outside the palette, such as a click.
func (p *commandPalette) focused(id, node string) {
	switch node {
	case p.focusID(id):
	case id + ".form":
		p.handle(core.Command{ID: palette.CmdFocusForm})
	case id + ".picker":
		p.handle(core.Command{ID: palette.CmdFocusList})
	}
}

func (p *commandPalette) measure(id string, geometry values.Geometry) {
	if rect, ok := geometry.Bounds(pane(id + ".picker")); ok {
		p.model.Picker.SetViewportHeight(rect.Size().Height)
	}
	if rect, ok := geometry.Bounds(pane(id + ".form")); ok && p.model.ActiveForm != nil {
		p.model.ActiveForm.SetViewportHeight(rect.Size().Height)
	}
}

// view always publishes one node under id. A command with no parameters has
// only its list, so the list becomes the single child of a stack.
func (p *commandPalette) view(id string) []ui.ViewNode {
	node := p.model.View(id)
	if node.ID != id {
		node.Box.Flex = 1
		node = ui.ViewNode{ID: id, Kind: ui.KindVStack, Children: []ui.ViewNode{node}}
	}
	return []ui.ViewNode{node}
}

func (p *commandPalette) handle(command core.Command) (core.Command, bool) {
	result, _ := p.model.HandleCommand(command)
	p.prepare()
	if !result.Submitted {
		return core.Command{}, false
	}
	return core.Command{ID: result.Entry.Spec.ID, Args: result.Args, Source: "palette"}, true
}

func (p *commandPalette) inForm() bool { return p.model.FocusForm && p.model.ActiveForm != nil }

func (p *commandPalette) fact(name string) any {
	switch name {
	case "overlayChoice":
		return p.model.ActiveEntry != nil
	case "paletteHasArgs":
		return p.model.ActiveForm != nil
	}
	if p.inForm() {
		return p.formFact(name)
	}
	return p.listFact(name)
}

func (p *commandPalette) listFact(name string) any {
	switch name {
	case "overlayWidget":
		return "picker"
	case "editing":
		return p.model.Picker.Filtering
	case "overlayQuery":
		return p.model.IsFiltered()
	default:
		return nil
	}
}

func (p *commandPalette) formFact(name string) any {
	switch name {
	case "overlayWidget":
		return "form"
	case "editing":
		return p.model.EditingForm()
	case "submitRow":
		return p.model.ActiveForm.OnSubmitRow()
	case "fieldEditable":
		return p.model.ActiveForm.Editable()
	default:
		return nil
	}
}

// paletteChoices resolves a parameter's sourceQuery: a catalog kind such as
// "shape", or "level:" and an entity kind for the active level.
type paletteChoices struct {
	definitions catalog.Definitions
	level       diagrams.Level
}

func newPaletteChoices(defs catalog.Definitions, level diagrams.Level) paletteChoices {
	return paletteChoices{definitions: defs, level: level}
}

func (c paletteChoices) resolve(spec core.ParamSpec, _ map[string]any) []string {
	if spec.SourceQuery == "" {
		return nil
	}
	if kind, ok := strings.CutPrefix(spec.SourceQuery, "level:"); ok {
		return c.entities(kind)
	}
	return definitionIDs(c.definitions, spec.SourceQuery)
}

func (c paletteChoices) entities(kind string) []string {
	var ids []string
	for _, entity := range c.level.Entities() {
		if entity.Kind() == kind {
			ids = append(ids, entity.ID())
		}
	}
	return ids
}
