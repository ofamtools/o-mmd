package catalog

import (
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"reflect"
	"slices"
	"strings"

	"ofam.dev/o-mmd/subsystems/values"
	"ofam.dev/ochazuke/core"
)

// A field row is declarative metadata. Its type and relation constraints are
// shared by edit validation and controls.
type fieldData struct {
	key        string
	label      string
	editor     string
	kind       string
	required   bool
	defaultVal any
	choices    []string
	choiceKind string
	refKind    string
	refKinds   []string
	repeatable bool
}

func newFieldData(key, label, editor string) fieldData {
	return fieldData{key: key, label: label, editor: editor}
}

func fieldFromMap(key string, raw map[string]any) (fieldData, error) {
	if text, ok := raw["key"].(string); ok && text != "" {
		key = text
	}
	label, _ := raw["label"].(string)
	editor, _ := raw["editor"].(string)
	kind, _ := raw["type"].(string)
	required, _ := raw["required"].(bool)
	choiceKind, _ := raw["choiceKind"].(string)
	refKind, _ := raw["refKind"].(string)
	repeatable, _ := raw["repeatable"].(bool)
	var choices, refKinds []string
	if v, ok := raw["choices"]; ok && v != nil {
		if err := decodeValue(rootRef("property", key), v, &choices); err != nil {
			return fieldData{}, err
		}
	}
	if v, ok := raw["refKinds"]; ok && v != nil {
		if err := decodeValue(rootRef("property", key), v, &refKinds); err != nil {
			return fieldData{}, err
		}
	}
	return fieldData{
		key: key, label: label, editor: editor, kind: kind, required: required,
		defaultVal: raw["default"], choices: choices, choiceKind: choiceKind,
		refKind: refKind, refKinds: refKinds, repeatable: repeatable,
	}, nil
}

func (f fieldData) name() string          { return f.key }
func (f fieldData) caption() string       { return f.label }
func (f fieldData) editorName() string    { return f.editor }
func (f fieldData) defaultValOf() any     { return f.defaultVal }
func (f fieldData) isRequired() bool      { return f.required }
func (f fieldData) choiceList() []string  { return f.choices }
func (f fieldData) choiceSource() string  { return f.choiceKind }
func (f fieldData) refKindList() []string { return f.refKinds }
func (f fieldData) isRepeatable() bool    { return f.repeatable }
func (f fieldData) withKey(key string) fieldData {
	f.key = key
	return f
}

func fieldFromParam(param core.ParamSpec) fieldData {
	return fieldData{key: param.Name, kind: string(param.Type), required: param.Required, choices: param.Enum}
}

func propertyOwner(ref values.Ref) string {
	if ref.Kind() != "property" {
		return ""
	}
	if path := ref.Path().Segments(); len(path) == 1 {
		return path[0].Ref().Kind()
	}
	return ""
}

type propertySchemas struct {
	byKind map[string][]fieldData
}

func compileSchemas(d Definitions) (propertySchemas, error) {
	result := propertySchemas{byKind: make(map[string][]fieldData)}
	for _, entry := range d.ByKind("property") {
		owner := propertyOwner(entry.Ref())
		if owner == "" {
			return propertySchemas{}, fmt.Errorf("property schema %q needs an owning kind", entry.Ref().ID())
		}
		field, err := fieldFromMap(entry.Ref().ID(), propertyMap(entry))
		if err != nil {
			return propertySchemas{}, err
		}
		result.add(owner, field)
	}
	return result, nil
}

func (s *propertySchemas) add(owner string, field fieldData) {
	s.byKind[owner] = append(s.byKind[owner], field)
}

func (s propertySchemas) forKind(kind string) []fieldData {
	return slices.Clone(s.byKind[kind])
}

func (s propertySchemas) validate(d Definitions) error {
	for _, kind := range slices.Sorted(maps.Keys(s.byKind)) {
		if err := d.checkFields(kind, s.byKind[kind]); err != nil {
			return err
		}
	}
	return nil
}

func (d Definitions) fieldsFor(ref values.Ref, entry values.Definition) ([]fieldData, error) {
	fields := d.schemas.forKind(ref.Kind())
	value, ok := findProperty(entry, "controls")
	if !ok {
		return fields, nil
	}
	raw, err := json.Marshal(value.Value())
	if err != nil {
		return nil, err
	}
	var controls map[string]map[string]any
	if err := json.Unmarshal(raw, &controls); err != nil {
		return nil, fmt.Errorf("%s controls: %w", displayRef(ref), err)
	}
	for i, field := range fields {
		if rawOverride, ok := controls[field.name()]; ok {
			override, err := fieldFromMap(field.name(), rawOverride)
			if err != nil {
				return nil, err
			}
			fields[i] = override.withKey(field.name())
			delete(controls, field.name())
		}
	}
	for _, key := range slices.Sorted(maps.Keys(controls)) {
		field, err := fieldFromMap(key, controls[key])
		if err != nil {
			return nil, err
		}
		fields = append(fields, field.withKey(key))
	}
	return fields, nil
}

func (d Definitions) validateSchema(entry values.Definition) error {
	ref := entry.Ref()
	fields, err := d.fieldsFor(ref, entry)
	if err != nil {
		return err
	}
	if err := d.checkFields(ref.Kind(), fields); err != nil {
		return err
	}
	if len(fields) == 0 {
		return nil
	}
	raw := propertyMap(entry)
	for _, field := range fields {
		if err := field.check(d, raw[field.name()]); err != nil {
			return fmt.Errorf("%s property %q: %w", displayRef(ref), field.name(), err)
		}
	}
	return nil
}

func (d Definitions) checkFields(kind string, fields []fieldData) error {
	seen := make(map[string]bool)
	for _, field := range fields {
		if strings.TrimSpace(field.name()) == "" || seen[field.name()] {
			return fmt.Errorf("%s schema has duplicate or empty field %q", kind, field.name())
		}
		seen[field.name()] = true
		if _, ok := d.adapterFor("editor", field.editorName()); !ok {
			return fmt.Errorf("%s field %q has unknown editor %q", kind, field.name(), field.editorName())
		}
	}
	return nil
}

func (f fieldData) check(d Definitions, value any) error {
	if value == nil {
		if f.required {
			return fmt.Errorf("value is required")
		}
		return nil
	}
	if !matchesType(f.kind, value) {
		return fmt.Errorf("expected %s", f.kind)
	}
	if len(f.choices) != 0 {
		text, ok := value.(string)
		if !ok || !slices.Contains(f.choices, text) {
			return fmt.Errorf("expected one of %v", f.choices)
		}
	}
	if f.refKind != "" {
		id, _ := value.(string)
		if !d.hasReference(rootRef(f.refKind, id)) {
			return fmt.Errorf("unknown %s %q", f.refKind, id)
		}
	}
	return nil
}

func (d Definitions) hasReference(ref values.Ref) bool {
	if ref.Kind() == "capability" {
		_, ok := d.adapters.ByKey(ref.ID())
		return ok
	}
	_, ok := d.Lookup(ref)
	return ok
}

func defaultEditor(value any) string {
	switch {
	case matchesType("bool", value):
		return "bool"
	case matchesType("string", value):
		return "text"
	case matchesType("number", value):
		return "number"
	default:
		return "json"
	}
}

func matchesType(kind string, value any) bool {
	if kind == "" || kind == "any" {
		return true
	}
	if value == nil {
		return false
	}
	switch kind {
	case "path", "duration", "string":
		_, ok := value.(string)
		return ok
	case "bool":
		_, ok := value.(bool)
		return ok
	case "int", "number", "float":
		return matchesNumber(kind, value)
	case "list":
		return reflect.TypeOf(value).Kind() == reflect.Slice
	case "object":
		return reflect.TypeOf(value).Kind() == reflect.Map
	case "ref":
		_, typed := value.(values.Ref)
		return typed || matchesType("string", value) || matchesType("object", value)
	default:
		return false
	}
}

func matchesNumber(kind string, value any) bool {
	switch val := value.(type) {
	case int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64:
		return true
	case json.Number:
		number, err := val.Float64()
		return err == nil && matchesNumber(kind, number)
	case float64:
		return !math.IsNaN(val) && !math.IsInf(val, 0) && (kind != "int" || math.Trunc(val) == val)
	case float32:
		return matchesNumber(kind, float64(val))
	default:
		return false
	}
}

func (d Definitions) checkInvocation(event values.Event, adapter values.Adapter) error {
	schema := adapter.Schema()
	if schema.Kind() == "" {
		schema = rootRef("verb", event.Verb())
	}
	entry, ok := d.Lookup(schema)
	if !ok {
		return nil
	}
	var scopeKinds []string
	if raw, ok := findProperty(entry, "scopeKinds"); ok {
		if err := decodeValue(entry.Ref(), raw.Value(), &scopeKinds); err != nil {
			return err
		}
	}
	var params []core.ParamSpec
	if raw, ok := findProperty(entry, "params"); ok {
		if err := decodeValue(entry.Ref(), raw.Value(), &params); err != nil {
			return err
		}
	}
	if len(scopeKinds) > 0 && !slices.Contains(scopeKinds, event.Scope().Kind()) {
		return fmt.Errorf("action %q requires scope %v", event.Verb(), scopeKinds)
	}
	args := propertyMap(values.NewDefinition(event.Scope(), event.Arguments()))
	for _, param := range params {
		field := fieldFromParam(param)
		if err := field.check(d, args[param.Name]); err != nil {
			return fmt.Errorf("action %q argument %q: %w", event.Verb(), param.Name, err)
		}
	}
	return nil
}
