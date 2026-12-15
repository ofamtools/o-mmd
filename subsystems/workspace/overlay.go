package workspace

import (
	"fmt"

	"ofam.dev/o-mmd/subsystems/values"
	"ofam.dev/ochazuke/core"
	"ofam.dev/ochazuke/widgets/form"
	"ofam.dev/ochazuke/widgets/input"
	"ofam.dev/ochazuke/widgets/picker"
)

func (s *Session) openOverlay(a invocation) error {
	ref := rootRef("overlay", a.text("overlay"))
	layer, err := newOverlay(ref, s.target(a), *s, a.bindingContext())
	if err != nil {
		return err
	}
	s.page = s.page.withOverlay(layer)
	node, err := s.definitions.View(ref)
	if err != nil {
		return err
	}
	s.native = append(s.native, core.Command{ID: core.CmdModalOpen, Args: map[string]any{
		"id": node.ID, "mode": layer.modeID(), "focus": layer.focusID(),
	}})
	return nil
}

func (s *Session) closeOverlay(invocation) error {
	if s.page.HasOverlay() {
		s.page = s.page.Close()
		s.native = append(s.native, core.Command{ID: core.CmdModalClose})
	}
	return nil
}

func (s *Session) submitOverlay(invocation) error {
	active := s.page.current()
	var err error
	switch active.submitVerb() {
	case "property.edit":
		err = s.commitDraft(active.scope())
	case "document.export":
		err = s.exportDraft(active)
	default:
		return fmt.Errorf("unknown overlay submission %q", active.submitVerb())
	}
	if err != nil {
		return err
	}
	return s.closeOverlay(invocation{})
}

func (s *Session) commitDraft(target values.Ref) error {
	change, err := s.page.Submit(target)
	if err != nil {
		return err
	}
	if len(change.Properties()) == 0 {
		s.page = s.page.withStatus("No property changes", "muted")
		return nil
	}
	return s.commit(change)
}

func (s *Session) exportDraft(page overlayPage) error {
	data, err := page.submitValues()
	if err != nil {
		return err
	}
	kind := text(data["kind"])
	definition, ok := s.definitions.Lookup(rootRef("delivery", kind))
	if !ok {
		return fmt.Errorf("unknown export kind %q", kind)
	}
	properties := append(definition.Properties(),
		values.NewProperty("depth", number(data["depth"]), "number"),
		values.NewProperty("theme", text(data["theme"]), "text"))
	driver, _ := property(properties, "driver")
	target := values.NewExport(text(driver), s.pair.Location().Path(),
		values.NewLocation("file", text(data["output"]), ""), values.NewDefinition(definition.Ref(), properties))
	output, err := s.documents.Export(s.buffer, target)
	if err == nil {
		s.page = s.page.withStatus(fmt.Sprintf("Exported %s (%d bytes) · %s", output.Format().Key(), output.ByteCount(), output.Location().Key()), "accent")
	}
	return err
}

func (p overlayPage) submitValues() (map[string]any, error) {
	if p.form == nil {
		return nil, fmt.Errorf("no form is active")
	}
	return p.form.submit()
}

func (s *Session) pickOverlay(invocation) error {
	selected := s.page.current().handlePicker(core.Command{ID: picker.CmdConfirm})
	if err := s.closeOverlay(invocation{}); err != nil {
		return err
	}
	if selected != "" {
		s.native = append(s.native, core.Command{ID: selected, Source: "palette"})
	}
	return nil
}

func (p overlayPage) handlePicker(command core.Command) string {
	if p.picker == nil {
		return ""
	}
	return p.picker.handle(command)
}

func (s *Session) handleWidget(a invocation) error {
	return s.handleNativeWidget(a.native(a.text("command")))
}

func (s *Session) handleNativeWidget(command core.Command) error {
	if s.page.HasOverlay() {
		return s.handleOverlayWidget(command)
	}
	if s.focus.Is(pane("properties")) {
		return s.handlePropertyWidget(command)
	}
	if s.focus.Is(pane("outline")) {
		if next, changed := s.page.outlineCommand(command); changed {
			s.pair = s.pair.FromOutline(next)
		}
		return nil
	}
	if s.focus.Is(pane("raw")) {
		if source, changed := s.page.rawCommand(command); changed {
			_, err := s.buffer.EditSource(source)
			return err
		}
	}
	return nil
}

func (s *Session) handleOverlayWidget(command core.Command) error {
	current := s.page.current()
	if current.handleForm(command) {
		return s.submitOverlay(invocation{})
	}
	current.handlePicker(command)
	current.handleWidget(command)
	return nil
}

func (p overlayPage) handleWidget(command core.Command) {
	if p.widget != nil {
		p.widget.HandleCommand(command)
	}
}

func (p overlayPage) handleForm(command core.Command) bool {
	if p.form == nil {
		return false
	}
	return p.form.handle(command).Submitted
}

func (s *Session) handleWidgetText(a invocation) error {
	if id := a.text("widgetCommand"); id != "" {
		return s.handleNativeWidget(a.native(id))
	}
	inputText := a.text("text")
	if s.page.HasOverlay() {
		return s.page.current().insertText(inputText)
	}
	if s.focus.Is(pane("properties")) && s.page.propertiesEditing() && inputText != "" {
		return s.handlePropertyWidget(core.Command{ID: form.CmdInsert, Args: map[string]any{"text": inputText}})
	}
	return nil
}

func (p overlayPage) insertText(text string) error {
	if text == "" {
		return nil
	}
	command := core.Command{ID: input.CmdInsert, Args: map[string]any{"text": text}}
	if p.form != nil {
		if p.form.editing() {
			p.form.handle(formInsert(command))
		}
	} else if p.picker != nil {
		p.picker.handle(core.Command{ID: picker.CmdFilterStart})
		p.picker.handle(command)
	}
	return nil
}

func formInsert(command core.Command) core.Command {
	command.ID = form.CmdInsert
	return command
}
