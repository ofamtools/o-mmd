package workspace

import (
	"ofam.dev/ochazuke/core"
	"ofam.dev/ochazuke/ui"
	"ofam.dev/ochazuke/widgets/picker"
)

type commandPicker struct{ model *picker.Model }

func newCommandPicker(commands []core.CommandSpec) *commandPicker {
	items := make([]picker.Item, 0, len(commands))
	for _, spec := range commands {
		items = append(items, picker.Item{ID: spec.ID, Title: spec.ID, Subtitle: spec.Description})
	}
	return &commandPicker{model: picker.New("", items)}
}

func (p *commandPicker) filtering() bool            { return p.model.Filtering }
func (p *commandPicker) hasQuery() bool             { return p.filtering() || p.model.Query != "" }
func (p *commandPicker) resize(height int)          { p.model.SetViewportHeight(height) }
func (p *commandPicker) view(id string) ui.ViewNode { return p.model.View(id) }

func (p *commandPicker) handle(command core.Command) string {
	item, _ := p.model.HandleCommand(command)
	if item == nil {
		return ""
	}
	return item.ID
}
