package workspace

import (
	"ofam.dev/o-mmd/subsystems/presentation"
	"ofam.dev/o-mmd/subsystems/values"
	"ofam.dev/ochazuke/core"
	"ofam.dev/ochazuke/ui"
)

type propertyPane struct {
	target values.Ref
	form   *draftForm
	stale  bool
}

func (p propertyPane) sync(snapshot presentation.Snapshot, rebuild bool) (propertyPane, error) {
	definitions := snapshot.Definitions()
	if !definitions.Settings().Bool("showProperties", false) {
		return propertyPane{}, nil
	}
	target := snapshot.PropertyTarget()
	if !rebuild && !p.stale && p.target == target && p.form != nil {
		return p, nil
	}
	config, err := loadOverlayDefinition(definitions, rootRef("page", "properties"))
	if err != nil {
		return p, err
	}
	form, err := newDraftForm(config, snapshot, target)
	if err != nil {
		return p, err
	}
	if p.target == target && p.form != nil {
		form.keepFocus(p.form)
	}
	return propertyPane{target: target, form: form}, nil
}

func (p propertyPane) editing() bool {
	return p.form != nil && p.form.editing()
}

func (p propertyPane) handle(command core.Command) {
	if p.form != nil {
		p.form.handle(command)
	}
}

func (p propertyPane) measure(geometry values.Geometry) {
	if bounds, ok := geometry.Bounds(pane("properties")); ok && p.form != nil {
		p.form.resize(bounds.Size().Height)
	}
}

func (p propertyPane) view() ui.ViewNode {
	if p.form != nil {
		return p.form.view("properties")
	}
	return ui.ViewNode{}
}

func (p propertyPane) change() (values.Change, error) {
	if p.form == nil {
		return values.Change{}, nil
	}
	return p.form.change(p.target)
}

func (p *propertyPane) invalidate() { p.stale = true }

func (p *Page) syncProperties(snapshot presentation.Snapshot, rebuild bool) {
	next, err := p.properties.sync(snapshot, rebuild)
	if err != nil {
		*p = p.withError(err)
		return
	}
	p.properties = next
}

func (p Page) propertiesEditing() bool {
	return p.properties.editing()
}

func (p Page) propertyWidget(command core.Command) {
	p.properties.handle(command)
}

func (p Page) propertyChange() (values.Change, error) {
	return p.properties.change()
}

func (p *Page) invalidateProperties() { p.properties.invalidate() }

func (s *Session) handlePropertyWidget(command core.Command) error {
	s.page.propertyWidget(command)
	return nil
}

func (s *Session) applyProperties(invocation) error {
	change, err := s.page.propertyChange()
	if err != nil || len(change.Properties()) == 0 {
		return err
	}
	if err := s.commit(change); err != nil {
		return err
	}
	s.page.invalidateProperties()
	return nil
}

func (s *Session) cancelProperties(invocation) error {
	s.page.invalidateProperties()
	return nil
}
