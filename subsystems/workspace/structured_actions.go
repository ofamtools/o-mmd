package workspace

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"ofam.dev/o-mmd/subsystems/values"
	"ofam.dev/ochazuke/core"
	"ofam.dev/ochazuke/expr"
	"ofam.dev/ochazuke/ui"
	"ofam.dev/ochazuke/widgets/picker"
)

// structured reports whether the source pane edits slots rather than raw text.
func (s Session) structured() bool {
	page, _ := s.definitions.Lookup(rootRef("page", "raw"))
	return s.definitions.Settings().Bool("raw.structured", true) &&
		slices.Contains(recordStrings(page.Properties(), "structuredFormats"), s.revision.Format().Key())
}

func (s Session) selectReplace() bool {
	return s.definitions.Settings().Bool("structured.selectReplace", true)
}

// paneMode is the first mode in the pane's guarded "modes" that applies.
func (s Session) paneMode(ref values.Ref) string {
	page, _ := s.definitions.Lookup(ref)
	declared, _ := property(page.Properties(), "modes")
	rows, _ := declared.([]any)
	if len(rows) == 0 {
		return ""
	}
	env := map[string]any{"facts": s.facts()}
	for _, item := range rows {
		row, _ := item.(map[string]any)
		if guard, err := expr.Parse(text(row["when"])); err == nil && guard.Eval(env) {
			return text(row["mode"])
		}
	}
	return ""
}

// editLines runs one edit on the structured editor, publishes the source it
// leaves behind, and points the Canvas at the entity on the active line.
func (s *Session) editLines(edit func(*structuredEditor) error) error {
	if !s.structured() {
		return fmt.Errorf("the structured source editor is off: g r turns it on")
	}
	editor := s.page.structuredSource()
	before := editor.content()
	failure := edit(editor)
	if editor.content() != before {
		if _, err := s.buffer.EditSource(editor.document()); err != nil {
			return err
		}
	}
	if ref, ok := editor.target(s.buffer.Snapshot().Diagram()); ok {
		s.pair = s.pair.FromCanvas(ref)
	}
	return failure
}

func (s *Session) moveLine(a invocation) error {
	return s.editLines(func(e *structuredEditor) error {
		for range max(a.int("count"), 1) {
			if err := e.moveLine(a.text("direction")); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Session) openLine(a invocation) error {
	return s.editLines(func(e *structuredEditor) error { return e.openLine(a.text("direction")) })
}

func (s *Session) insertLine(a invocation) error {
	return s.editLines(func(e *structuredEditor) error {
		return e.insert(a.text("type"), a.text("value"), a.text("focus"), s.selectReplace())
	})
}

func (s *Session) deleteLine(invocation) error {
	return s.editLines(func(e *structuredEditor) error { e.deleteLine(); return nil })
}

func (s *Session) shiftLine(a invocation) error {
	return s.editLines(func(e *structuredEditor) error { return e.shiftLine(a.text("direction")) })
}

func (s *Session) revealLine(invocation) error {
	if ref, ok := s.pair.Location().Entity(); ok {
		s.page.structuredSource().reveal(ref, s.revision.Diagram())
	}
	return nil
}

func (s *Session) moveSlot(a invocation) error {
	return s.editLines(func(e *structuredEditor) error { e.settle(); return e.moveSlot(a.text("direction")) })
}

func (s *Session) cycleSlot(a invocation) error {
	return s.editLines(func(e *structuredEditor) error { return e.cycle(a.text("direction")) })
}

func (s *Session) setSlot(a invocation) error {
	return s.editLines(func(e *structuredEditor) error { return e.set(a.text("value")) })
}

func (s *Session) clearSlot(invocation) error { return s.editLines((*structuredEditor).clear) }

func (s *Session) editSlot(invocation) error {
	return s.editLines(func(e *structuredEditor) error { e.edit(); return nil })
}

func (s *Session) commitSlot(a invocation) error {
	return s.editLines(func(e *structuredEditor) error { return e.commit(a.text("direction")) })
}

func (s *Session) leaveSlot(invocation) error { return s.editLines((*structuredEditor).leave) }

func (s *Session) typeSlot(a invocation) error {
	return s.editLines(func(e *structuredEditor) error {
		if command := a.text("widgetCommand"); command != "" {
			e.widget(command)
			return nil
		}
		return e.typeKey(a.text("text"), s.selectReplace())
	})
}

// sourcePane is the one widget behind the Raw Source pane.
func (s Session) sourcePane() ui.ViewNode {
	if s.structured() {
		return s.page.structuredSource().view(s.activeTheme(), s.focus.Is(pane("raw")))
	}
	return s.page.rawView()
}

func (s Session) structuredSource() *structuredEditor { return s.page.structuredSource() }

// slotPicker lists what the selected slot, or a blank line, can become.
type slotPicker struct {
	model    *picker.Model
	commands []core.Command
}

func newSlotPicker(editor *structuredEditor) (*slotPicker, error) {
	p := &slotPicker{}
	return p, p.offer(editor)
}

func (p *slotPicker) offer(editor *structuredEditor) error {
	items := p.slotItems(editor)
	if editor.active().empty() {
		items = p.lineItems(editor)
	}
	if len(items) == 0 {
		return fmt.Errorf("select a blank line or a coded slot to pick from")
	}
	p.model = picker.New("", items)
	p.model.HandleCommand(core.Command{ID: picker.CmdFilterStart})
	return nil
}

func (p *slotPicker) item(code, label, syntax string, command core.Command) picker.Item {
	p.commands = append(p.commands, command)
	return picker.Item{ID: strconv.Itoa(len(p.commands) - 1), Title: fmt.Sprintf("[%s] %s", code, label), Subtitle: syntax}
}

func (p *slotPicker) slotItems(editor *structuredEditor) []picker.Item {
	var items []picker.Item
	for _, choice := range editor.choices() {
		command := core.Command{ID: "structured.set", Args: map[string]any{"value": choice.key()}, Source: "slot-picker"}
		items = append(items, p.item(choice.shortcut(), choice.caption(), choice.syntax()+choice.closer(), command))
	}
	return items
}

// lineItems lists the types that expand into choices, the boxes, first.
func (p *slotPicker) lineItems(editor *structuredEditor) []picker.Item {
	var items []picker.Item
	kinds := editor.lineTypes()
	slices.SortStableFunc(kinds, func(a, b lineType) int { return strings.Compare(b.expansionName(), a.expansionName()) })
	for _, kind := range kinds {
		if kind.shortcut() == "" {
			continue
		}
		insert := func(value string) core.Command {
			return core.Command{ID: "structured.insert", Args: map[string]any{"type": kind.name(), "value": value}, Source: "slot-picker"}
		}
		slot, expands := kind.expansion()
		if !expands {
			items = append(items, p.item(kind.shortcut(), kind.caption(), kind.preview(noChoice("")), insert("")))
			continue
		}
		for _, choice := range slot.catalogChoices() {
			items = append(items, p.item(choice.shortcut(), choice.caption(), kind.preview(choice), insert(choice.key())))
		}
	}
	return items
}

func (p *slotPicker) focusID(id string) string { return id }
func (p *slotPicker) focused(string, string)   {}

func (p *slotPicker) measure(id string, geometry values.Geometry) {
	if rect, ok := geometry.Bounds(pane(id)); ok {
		p.model.SetViewportHeight(rect.Size().Height)
	}
}

func (p *slotPicker) view(id string) []ui.ViewNode {
	node := p.model.View(id)
	node.Box.Flex = 1
	return []ui.ViewNode{node}
}

func (p *slotPicker) handle(command core.Command) (core.Command, bool) {
	picked, _ := p.model.HandleCommand(command)
	if picked == nil {
		return core.Command{}, false
	}
	index, err := strconv.Atoi(picked.ID)
	if err != nil || index >= len(p.commands) {
		return core.Command{}, false
	}
	return p.commands[index], true
}

func (p *slotPicker) fact(name string) any {
	switch name {
	case "editing":
		return true
	case "overlayQuery":
		return p.model.IsFiltered()
	case "overlayChoice":
		_, ok := p.model.Focused()
		return ok
	default:
		return nil
	}
}
