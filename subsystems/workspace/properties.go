package workspace

import (
	"ofam.dev/o-mmd/subsystems/values"
	"ofam.dev/ochazuke/core"
)

type propertyPane struct {
	target values.Ref
	form   *draftForm
	stale  bool
}

func (p Page) propertiesEditing() bool {
	return p.properties.form != nil && p.properties.form.editing()
}

func (s *Session) syncProperties(rebuild bool) {
	if !s.definitions.Settings().Bool("showProperties", false) {
		s.page.properties = propertyPane{}
		return
	}
	snapshot := s.project()
	target := snapshot.PropertyTarget()
	current := s.page.properties
	if !rebuild && !current.stale && current.target == target && current.form != nil {
		return
	}
	ref := rootRef("page", "properties")
	config, err := loadOverlayDefinition(s.definitions, ref)
	if err != nil {
		s.page = s.page.withError(err)
		return
	}
	form, err := newDraftForm(config, snapshot, target)
	if err != nil {
		s.page = s.page.withError(err)
		return
	}
	if current.target == target && current.form != nil {
		if field, ok := current.form.model.ActiveField(); ok {
			form.model.FocusField(field.Name)
		}
	}
	s.page.properties = propertyPane{target: target, form: form}
}

func (s *Session) handlePropertyWidget(command core.Command) error {
	if f := s.page.properties.form; f != nil {
		f.handle(command)
	}
	return nil
}

func (s *Session) applyProperties(invocation) error {
	current := s.page.properties
	if current.form == nil {
		return nil
	}
	change, err := current.form.change(current.target)
	if err != nil {
		return err
	}
	if len(change.Properties()) == 0 {
		return nil
	}
	if err := s.commit(change); err != nil {
		return err
	}
	s.page.properties.stale = true
	return nil
}

func (s *Session) cancelProperties(invocation) error {
	s.page.properties.stale = true
	return nil
}
