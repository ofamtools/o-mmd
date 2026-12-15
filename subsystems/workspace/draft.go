package workspace

import (
	"fmt"
	"reflect"
	"strings"

	"ofam.dev/o-mmd/subsystems/diagrams"
	"ofam.dev/o-mmd/subsystems/presentation"
	"ofam.dev/o-mmd/subsystems/values"
	"ofam.dev/ochazuke/core"
	"ofam.dev/ochazuke/ui"
	"ofam.dev/ochazuke/widgets/form"
)

// draftForm adapts the generic native property controls to a single Change.
type draftForm struct {
	model   *form.Model
	initial map[string]any
	props   map[string]values.Property
	extra   string
	labels  map[string][]string
}

func newDraftForm(config overlayDefinition, snapshot presentation.Snapshot, target values.Ref) (*draftForm, error) {
	if config.formName() != "" {
		return parameterForm(config, snapshot, target)
	}
	node := ui.ViewNode{Kind: ui.KindForm, ID: config.focusTarget()}
	presenter := presentation.NewProperties(snapshot, target)
	configured := presenter.Compose(node)
	fields, _ := configured.Props["fields"].([]core.ParamSpec)
	initial, _ := configured.Props["values"].(map[string]any)
	labels, _ := configured.Props["valueLabels"].(map[string][]string)
	rows := presenter.Rows()
	props := make(map[string]values.Property, len(rows))
	for _, property := range rows {
		props[property.Key()] = property
	}
	return buildDraft(config, fields, initial, labels, props), nil
}

func parameterForm(config overlayDefinition, snapshot presentation.Snapshot, target values.Ref) (*draftForm, error) {
	fields, initial, err := snapshot.Definitions().Form(rootRef("form", config.formName()))
	if err != nil {
		return nil, err
	}
	if initial == nil {
		initial = make(map[string]any, len(fields))
	}
	rows := presentation.PropertiesFor(snapshot, target).Rows()
	props := make(map[string]values.Property, len(rows))
	for _, prop := range rows {
		props[prop.Key()] = prop
	}
	for _, field := range fields {
		if value, exists := property(rows, field.Name); exists {
			initial[field.Name] = value
		}
	}
	return buildDraft(config, fields, initial, nil, props), nil
}

func buildDraft(config overlayDefinition, fields []core.ParamSpec, initial map[string]any, labels map[string][]string, props map[string]values.Property) *draftForm {
	if initial == nil {
		initial = make(map[string]any)
	}
	extra := config.extraKey()
	if extra != "" {
		for {
			if _, exists := initial[extra]; !exists {
				break
			}
			extra += "."
		}
		fields = append(fields, core.ParamSpec{
			Name:        extra,
			Type:        core.ParamPair,
			Repeatable:  true,
			AddLabel:    "property",
			Description: "Custom properties",
		})
	}
	model := form.New("", fields, initial)
	model.SubmitLabel, model.SubmitRow = config.submitText(), config.hasSubmitRow()
	if config.startsEditing() {
		model.HandleCommand(core.Command{ID: form.CmdEdit})
	}
	return &draftForm{model: model, initial: model.TypedValues(), props: props, extra: extra, labels: labels}
}

func (f *draftForm) editing() bool     { return f.model.Editing }
func (f *draftForm) editable() bool    { return f.model.Editable() }
func (f *draftForm) onSubmitRow() bool { return f.model.OnSubmitRow() }
func (f *draftForm) resize(height int) { f.model.SetViewportHeight(height) }

func (f *draftForm) keepFocus(previous *draftForm) {
	if field, ok := previous.model.ActiveField(); ok {
		f.model.FocusField(field.Name)
	}
}

func (f *draftForm) view(id string) ui.ViewNode {
	node := f.model.View(id)
	if len(f.labels) > 0 {
		node.Props["valueLabels"] = f.labels
		node.Props["valueIds"] = true
	}
	return node
}

func (f *draftForm) handle(cmd core.Command) form.FormResult {
	result, _ := f.model.HandleCommand(cmd)
	return result
}

func (f *draftForm) submit() (map[string]any, error) {
	result := f.handle(core.Command{ID: form.CmdSubmit})
	if !result.Submitted {
		return nil, fmt.Errorf("check the form fields")
	}
	return result.Values, nil
}

func (f *draftForm) change(target values.Ref) (values.Change, error) {
	contents, err := f.submit()
	if err != nil {
		return values.Change{}, err
	}
	changes := make([]values.Property, 0, len(contents))
	for _, field := range f.model.Specs {
		after := contents[field.Name]
		if reflect.DeepEqual(f.initial[field.Name], after) {
			continue
		}
		if field.Name == f.extra {
			pairs, err := extraPropertyEdits(after)
			if err != nil {
				return values.Change{}, err
			}
			changes = append(changes, pairs...)
			continue
		}
		edit, err := f.edit(field, after, target.Path())
		if err != nil {
			return values.Change{}, err
		}
		changes = append(changes, edit)
	}
	return values.NewChange("edit", target, changes), nil
}

func extraPropertyEdits(value any) ([]values.Property, error) {
	pairs, ok := value.([]core.Pair)
	if !ok {
		return nil, nil
	}
	out := make([]values.Property, 0, len(pairs))
	for _, pair := range pairs {
		key := strings.TrimSpace(pair.Key)
		val := strings.TrimSpace(pair.Value)
		if key == "" && val == "" {
			continue
		}
		if key == "" {
			return nil, fmt.Errorf("custom property name is required")
		}
		out = append(out, values.NewProperty(key, val, "text"))
	}
	return out, nil
}

func (f *draftForm) edit(field core.ParamSpec, value any, path values.Path) (values.Property, error) {
	original := f.props[field.Name]
	return values.NewProperty(field.Name, scopedValue(value, original.Value(), path), original.Editor()), nil
}

func scopedValue(current, before any, path values.Path) any {
	switch current := current.(type) {
	case core.Ref:
		scope := path
		if old, ok := before.(values.Ref); ok && old.Kind() == current.Kind && old.ID() == current.ID {
			scope = old.Path()
		}
		if current.Kind == diagrams.KindStyle || current.Kind == diagrams.KindDiagram {
			scope = values.Path{}
		}
		return values.NewRef(current.Kind, current.ID, scope)
	case []any:
		out := make([]any, 0, len(current))
		for _, item := range current {
			out = append(out, scopedValue(item, nil, path))
		}
		return out
	case nil:
		return ""
	default:
		return current
	}
}
