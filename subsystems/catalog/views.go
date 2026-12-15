package catalog

import (
	"encoding/json"
	"fmt"

	"ofam.dev/o-mmd/subsystems/values"
	"ofam.dev/ochazuke/config"
	"ofam.dev/ochazuke/core"
	"ofam.dev/ochazuke/ui"
)

type viewTemplate struct {
	raw      []byte
	children []refData
}

func newViewTemplate(raw []byte, children []refData) viewTemplate {
	return viewTemplate{raw: raw, children: children}
}

type viewTemplates map[values.Ref]viewTemplate

// prepareViews compiles native templates and resolves reusable children before
// publishing the snapshot, including extension-defined pages and overlays.
func (n *nativeConfig) prepareViews(d Definitions) error {
	templates, err := collectViews(d.Entries())
	if err != nil {
		return err
	}
	n.views = make(map[values.Ref][]byte, len(templates))
	for _, entry := range d.Entries() {
		ref := entry.Ref()
		if _, ok := templates[ref]; !ok {
			continue
		}
		node, err := templates.resolve(ref, make(map[values.Ref]bool))
		if err != nil {
			return err
		}
		n.views[ref], err = json.Marshal(node)
		if err != nil {
			return err
		}
	}
	return nil
}

func collectViews(entries []values.Definition) (viewTemplates, error) {
	templates := make(viewTemplates)
	for _, entry := range entries {
		view, present := findProperty(entry, "view")
		if !present {
			continue
		}
		raw, err := json.Marshal(view.Value())
		if err != nil {
			return nil, err
		}
		var children []refData
		if rawChildren, ok := findProperty(entry, "viewChildren"); ok {
			if err := decodeValue(entry.Ref(), rawChildren.Value(), &children); err != nil {
				return nil, err
			}
		}
		templates[entry.Ref()] = newViewTemplate(raw, children)
	}
	return templates, nil
}

func (t viewTemplates) resolve(ref values.Ref, active map[values.Ref]bool) (ui.ViewNode, error) {
	template, ok := t[ref]
	if !ok {
		return ui.ViewNode{}, fmt.Errorf("unknown view %s", displayRef(ref))
	}
	if active[ref] {
		return ui.ViewNode{}, fmt.Errorf("cyclic view composition at %s", displayRef(ref))
	}
	active[ref] = true
	defer delete(active, ref)
	node, err := template.compose(func(child values.Ref) (ui.ViewNode, error) {
		return t.resolve(child, active)
	})
	if err != nil {
		return ui.ViewNode{}, fmt.Errorf("%s: %w", displayRef(ref), err)
	}
	return node, nil
}

func (t viewTemplate) compose(resolve func(values.Ref) (ui.ViewNode, error)) (ui.ViewNode, error) {
	node, err := config.LoadView(t.raw)
	if err != nil {
		return ui.ViewNode{}, err
	}
	for _, ref := range t.children {
		child, err := resolve(ref.ref())
		if err != nil {
			return ui.ViewNode{}, err
		}
		node.Children = append(node.Children, child)
	}
	return node, nil
}

// View returns an independent copy of the native node declared on a record.
func (d Definitions) View(ref values.Ref) (ui.ViewNode, error) {
	return d.native.view(ref)
}

func (n nativeConfig) view(ref values.Ref) (ui.ViewNode, error) {
	data, ok := n.views[ref]
	if !ok {
		return ui.ViewNode{}, fmt.Errorf("%s has no view", displayRef(ref))
	}
	return config.LoadView(data)
}

// Overlay composes ordinary children in the same native overlay described in JSON.
// With no dynamic children, the declared child nodes are used verbatim.
func (d Definitions) Overlay(ref values.Ref, children ...ui.ViewNode) (ui.ViewNode, error) {
	node, err := d.View(ref)
	if err != nil {
		return ui.ViewNode{}, err
	}
	if node.Kind != ui.KindOverlay {
		return ui.ViewNode{}, fmt.Errorf("%s view is %q, expected overlay", displayRef(ref), node.Kind)
	}
	if len(children) > 0 {
		node.Children = append([]ui.ViewNode(nil), children...)
	}
	return node, nil
}

// Form returns the declarative field specs and initial values used by a native form.
func (d Definitions) Form(ref values.Ref) ([]core.ParamSpec, map[string]any, error) {
	entry, ok := d.Lookup(ref)
	if !ok {
		return nil, nil, fmt.Errorf("unknown catalog record %s", displayRef(ref))
	}
	var params []core.ParamSpec
	if raw, ok := findProperty(entry, "params"); ok {
		if err := decodeValue(entry.Ref(), raw.Value(), &params); err != nil {
			return nil, nil, err
		}
	}
	initial := make(map[string]any)
	if raw, ok := findProperty(entry, "initial"); ok {
		if err := decodeValue(entry.Ref(), raw.Value(), &initial); err != nil {
			return nil, nil, err
		}
		if initial == nil {
			initial = make(map[string]any)
		}
	}
	return params, initial, nil
}

// Control projects an ordinary property and its declared editor onto a
// native form parameter. Choices from another catalog kind stay live.
func (d Definitions) Control(ref values.Ref, property values.Property) (core.ParamSpec, error) {
	field := d.fieldFor(ref, property)
	editorEntry, ok := d.Lookup(rootRef("editor", field.editorName()))
	if !ok {
		return core.ParamSpec{}, fmt.Errorf("unknown catalog record editor:%s", field.editorName())
	}
	var paramType core.ParamType
	if raw, ok := findProperty(editorEntry, "type"); ok {
		if err := decodeValue(editorEntry.Ref(), raw.Value(), &paramType); err != nil {
			return core.ParamSpec{}, err
		}
	}
	choices := append([]string(nil), field.choiceList()...)
	for _, choice := range d.ByKind(field.choiceSource()) {
		choices = append(choices, choice.Ref().ID())
	}
	return core.ParamSpec{
		Name: field.name(), Description: field.caption(), Type: paramType,
		Required: field.isRequired(), Enum: choices, Default: field.defaultValOf(),
		RefKinds: field.refKindList(), Repeatable: field.isRepeatable(),
	}, nil
}

func (d Definitions) fieldFor(ref values.Ref, property values.Property) fieldData {
	entry, _ := d.Lookup(ref)
	fields, _ := d.fieldsFor(ref, entry)
	for _, field := range fields {
		if field.name() == property.Key() {
			return field
		}
	}
	editor := property.Editor()
	if editor == "" {
		editor = defaultEditor(property.Value())
	}
	return newFieldData(property.Key(), property.Key(), editor)
}
