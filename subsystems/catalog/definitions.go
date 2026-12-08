package catalog

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"

	"ofam.dev/o-mmd/subsystems/values"
)

// Definitions is the immutable effective catalog, including native projections.
type Definitions struct {
	records    values.Definitions
	adapters   Adapters
	native     nativeConfig
	schemas    propertySchemas
	precedence map[values.Ref]int
}

func newDefinitions(records []values.Definition, ranks map[values.Ref]int, adapters Adapters) (Definitions, error) {
	draft := Definitions{records: values.NewDefinitions(records), adapters: adapters, precedence: ranks}
	schemas, err := compileSchemas(draft)
	if err != nil {
		return Definitions{}, err
	}
	return draft.withSchemas(schemas), nil
}

func (d Definitions) withSchemas(schemas propertySchemas) Definitions {
	d.schemas = schemas
	return d
}

func (d Definitions) Lookup(ref values.Ref) (values.Definition, bool) { return d.records.Get(ref) }
func (d Definitions) Entries() []values.Definition                    { return d.records.Entries() }

// Values supplies the same immutable descriptors to pure peers.
func (d Definitions) Values() values.Definitions { return d.records }

// ByKind retains declaration order, including entries introduced by overlays.
func (d Definitions) ByKind(kind string) []values.Definition {
	var entries []values.Definition
	for _, entry := range d.Entries() {
		if entry.Ref().Kind() == kind {
			entries = append(entries, entry)
		}
	}
	return entries
}

// Decode maps a record's properties into a caller-owned descriptor.
func (d Definitions) Decode(ref values.Ref, into any) error {
	entry, ok := d.Lookup(ref)
	if !ok {
		return fmt.Errorf("unknown catalog record %s", displayRef(ref))
	}
	return decode(entry, into)
}

// DecodeKind maps the ordered properties of every entry of a kind into a slice.
func (d Definitions) DecodeKind(kind string, into any) error {
	data, err := d.marshalKind(kind)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, into)
}

func (d Definitions) marshalKind(kind string) ([]byte, error) {
	entries := d.ByKind(kind)
	return marshalEntries(entries)
}

func (d Definitions) priorityOrder(kind string) []values.Definition {
	entries := d.ByKind(kind)
	slices.SortStableFunc(entries, func(a, b values.Definition) int {
		return cmp.Compare(d.precedence[b.Ref()], d.precedence[a.Ref()])
	})
	return entries
}

func marshalEntries(entries []values.Definition) ([]byte, error) {
	out := make([]map[string]any, 0, len(entries))
	for _, entry := range entries {
		out = append(out, propertyMap(entry))
	}
	return json.Marshal(out)
}

func decode(entry values.Definition, into any) error {
	return decodeValue(entry.Ref(), propertyMap(entry), into)
}

func decodeValue(ref values.Ref, value any, into any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, into); err != nil {
		return fmt.Errorf("%s: %w", displayRef(ref), err)
	}
	return nil
}

func rootRef(kind, key string) values.Ref { return values.NewRef(kind, key, values.Path{}) }

func (d Definitions) adapterFor(kind, key string) (values.Adapter, bool) {
	entry, ok := d.Lookup(rootRef(kind, key))
	if !ok {
		return d.adapters.ByKey(key)
	}
	capability, _ := propertyMap(entry)["adapter"].(string)
	return d.adapters.ByKey(capability)
}

func (d Definitions) Action(key string) (values.Adapter, bool) { return d.adapterFor("verb", key) }

func (d Definitions) Editor(property values.Property) (values.Adapter, bool) {
	editor := property.Editor()
	if editor == "" {
		editor = defaultEditor(property.Value())
	}
	return d.adapterFor("editor", editor)
}

func (d Definitions) Invoke(event values.Event) (values.Change, error) {
	adapter, ok := d.Action(event.Verb())
	if !ok {
		return values.Change{}, fmt.Errorf("unknown action %q", event.Verb())
	}
	if err := d.checkInvocation(event, adapter); err != nil {
		return values.Change{}, err
	}
	return d.adapters.Invoke(values.NewEvent(adapter.Key(), event.Scope(), event.Arguments()))
}

// Properties enumerates actual and declared-default values in schema order,
// followed by undeclared properties. Control supplies their presentation metadata.
func (d Definitions) Properties(ref values.Ref) []values.Property {
	entry, _ := d.Lookup(ref)
	fields, _ := d.fieldsFor(ref, entry)
	actual := make(map[string]values.Property)
	for _, property := range entry.Properties() {
		actual[property.Key()] = property
	}
	properties := make([]values.Property, 0, len(fields)+len(actual))
	for _, field := range fields {
		value := field.defaultValOf()
		if property, ok := actual[field.name()]; ok {
			value = property.Value()
		}
		properties = append(properties, values.NewProperty(field.name(), value, field.editorName()))
		delete(actual, field.name())
	}
	for _, property := range entry.Properties() {
		if _, ok := actual[property.Key()]; ok {
			properties = append(properties, property)
		}
	}
	return properties
}
