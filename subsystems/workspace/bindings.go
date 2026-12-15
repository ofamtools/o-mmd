package workspace

import (
	"ofam.dev/o-mmd/subsystems/presentation"
	"ofam.dev/ochazuke/core"
	"ofam.dev/ochazuke/ui"
	"ofam.dev/ochazuke/widgets/bindings"
)

type overlayWidget interface {
	View(string) ui.ViewNode
	SetViewportHeight(int)
	HandleCommand(core.Command) bool
}

type bindingContext struct {
	keymap *core.Keymap
	focus  string
	query  core.KeyQuery
}

func newBindingContext(keymap *core.Keymap, focus string, query core.KeyQuery) bindingContext {
	return bindingContext{keymap: keymap, focus: focus, query: query}
}

func (c bindingContext) widget(s Session) (overlayWidget, error) {
	// A direct Session transition uses the same catalog as the terminal engine.
	if c.keymap == nil {
		keymap, err := compile(s)
		if err != nil {
			return nil, err
		}
		c.keymap = keymap
	}
	page := presentation.NewPage(s.Snapshot())
	c.query.Chain = ui.ContextChain(page.View(), c.focus, page.Facts())
	outline := bindings.NewHelp(c.keymap, []bindings.HelpSource{{Query: c.query}},
		bindings.DefaultHelpLabels(), bindings.DefaultHelpOptions())
	return outline.Tree, nil
}
