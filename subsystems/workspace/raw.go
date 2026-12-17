package workspace

import (
	"ofam.dev/o-mmd/subsystems/values"
	"ofam.dev/ochazuke/core"
	"ofam.dev/ochazuke/ui"
	"ofam.dev/ochazuke/widgets/input"
)

type rawInput struct {
	model  *input.Model
	source values.Source
}

func (r *rawInput) sync(source values.Source) {
	text := string(source.Bytes())
	r.source = source
	if r.model != nil && r.model.Value() == text {
		return
	}
	r.model = input.New(text, true)
	r.model.SetWordScope("code")
}

func (r *rawInput) handle(cmd core.Command) (values.Source, bool) {
	before := r.model.Value()
	r.model.HandleCommand(cmd)
	after := r.model.Value()
	if before == after {
		return r.source, false
	}
	return values.NewSource(r.source.Location(), r.source.Format(), []byte(after)), true
}

func (r *rawInput) normal() bool     { return r.model.Mode() == input.ModeNormal }
func (r *rawInput) mode() input.Mode { return r.model.Mode() }
func (r *rawInput) view() ui.ViewNode {
	node := r.model.View("raw")
	node.Scope = "raw"
	return node
}
