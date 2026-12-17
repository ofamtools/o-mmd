package workspace

import (
	"maps"
	"strings"

	"ofam.dev/o-mmd/subsystems/catalog"
	"ofam.dev/o-mmd/subsystems/presentation"
	"ofam.dev/o-mmd/subsystems/values"
	"ofam.dev/ochazuke/core"
	"ofam.dev/ochazuke/ui"
	"ofam.dev/ochazuke/widgets/bindings"
	"ofam.dev/ochazuke/widgets/input"
	"ofam.dev/ochazuke/widgets/picker"
)

// overlayWidget is a native widget that an overlay hosts. Handle returns the
// command the user chose to run, if any.
type overlayWidget interface {
	view(id string) []ui.ViewNode
	focusID(id string) string
	focused(id, node string)
	measure(id string, geometry values.Geometry)
	handle(core.Command) (core.Command, bool)
	fact(name string) any
}

type bindingContext struct {
	keymap *core.Keymap
	focus  string
	query  core.KeyQuery
}

func newBindingContext(keymap *core.Keymap, focus string, query core.KeyQuery) bindingContext {
	return bindingContext{keymap: keymap, focus: focus, query: query}
}

func (c bindingContext) help(s Session) (*bindingsHelp, error) {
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
	return newBindingsHelp(c.keymap, c.query, s.configuration())
}

// bindingsHelp keeps the native bindings help together with the line that
// edits its filter.
type bindingsHelp struct {
	model     *bindings.Help
	line      input.Line
	filtering bool
}

func newBindingsHelp(keymap *core.Keymap, query core.KeyQuery, defs catalog.Definitions) (*bindingsHelp, error) {
	var labels bindings.HelpLabels
	if err := defs.Decode(rootRef("help-labels", "workspace"), &labels); err != nil {
		return nil, err
	}
	settings := defs.Settings()
	fallback := bindings.DefaultHelpOptions()
	options := bindings.HelpOptions{
		GroupByVerb:    settings.Bool("help.groupByVerb", fallback.GroupByVerb),
		Order:          settings.String("help.order", fallback.Order),
		ShowOverridden: settings.Bool("help.showOverridden", fallback.ShowOverridden),
	}
	model := bindings.NewHelp(keymap, []bindings.HelpSource{{Query: query}},
		bindings.DefaultHelpLabels().Merge(labels), options)
	return &bindingsHelp{model: model}, nil
}

func (h *bindingsHelp) focusID(id string) string { return id }

func (h *bindingsHelp) focused(string, string) {}

func (h *bindingsHelp) measure(id string, geometry values.Geometry) {
	if rect, ok := geometry.Bounds(pane(id)); ok {
		h.model.Tree.SetViewportHeight(rect.Size().Height)
	}
}

func (h *bindingsHelp) view(id string) []ui.ViewNode {
	outline := h.model.View(id)
	// The outline reports its own inline row edits; here the filter line is
	// what takes typed text.
	outline.Facts = maps.Clone(outline.Facts)
	outline.Facts["editing"] = h.filtering
	return []ui.ViewNode{h.prompt(id + ".filter"), outline}
}

// prompt projects the filter line. The outline keeps the native focus, so the
// prompt draws its own cursor.
func (h *bindingsHelp) prompt(id string) ui.ViewNode {
	node := ui.ViewNode{ID: id, Kind: ui.KindInput}
	if h.filtering {
		node.Title = "/ " + string(h.model.Tree.MatchMode)
		node.Props = map[string]any{"value": withCaret(h.line)}
	}
	return node
}

// withCaret is the text of a line with its cursor drawn in place.
func withCaret(line input.Line) string {
	before := string([]rune(line.Value())[:line.Cursor])
	return before + "▏" + strings.TrimPrefix(line.Value(), before)
}

func (h *bindingsHelp) handle(command core.Command) (core.Command, bool) {
	switch command.ID {
	case picker.CmdConfirm:
		return h.choice()
	case picker.CmdFilterStart:
		h.filtering = true
	case picker.CmdFilterClear:
		h.filtering = false
		h.filter("")
	case picker.CmdModeCycle:
		h.model.Tree.CycleMatchMode()
	default:
		h.edit(command)
	}
	return core.Command{}, false
}

func (h *bindingsHelp) edit(command core.Command) {
	if !picker.EditsQuery(command.ID) {
		h.model.Tree.HandleCommand(command)
		return
	}
	if !h.filtering {
		return
	}
	if changed, _ := h.line.HandleCommand(command); changed {
		h.filter(h.line.Value())
	}
}

func (h *bindingsHelp) filter(query string) {
	h.line.Sync(query)
	h.model.Tree.Filter(query, "")
}

// choice is the command on the focused row. Headings, aliases and pushed
// layers have none.
func (h *bindingsHelp) choice() (core.Command, bool) {
	entry, ok := h.model.Focused()
	if !ok || entry.Binding.Command == "" {
		return core.Command{}, false
	}
	return core.Command{ID: entry.Binding.Command, Args: staticArgs(entry.Binding.Args), Source: "help"}, true
}

func (h *bindingsHelp) fact(name string) any {
	switch name {
	case "editing":
		return h.filtering
	case "overlayQuery":
		return h.filtering || h.model.Tree.IsFiltered()
	case "overlayChoice":
		_, ok := h.choice()
		return ok
	default:
		return nil
	}
}

// staticArgs drops the arguments a key press would interpolate.
func staticArgs(args map[string]any) map[string]any {
	out := make(map[string]any, len(args))
	for key, value := range args {
		if reference, ok := value.(string); !ok || !strings.HasPrefix(reference, "$") {
			out[key] = value
		}
	}
	return out
}
