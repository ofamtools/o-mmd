package catalog

import (
	"fmt"
	"maps"
	"slices"

	"ofam.dev/o-mmd/subsystems/values"
)

func prepare(data layers, incoming *values.Definition, adapters Adapters) (Definitions, []values.Definition, []byte, error) {
	var persisted []byte
	if incoming != nil {
		var err error
		data, persisted, err = data.stage(*incoming)
		if err != nil {
			return Definitions{}, nil, nil, err
		}
	}
	snapshot, err := data.snapshot(adapters)
	return snapshot, data.pending(), persisted, err
}

func (l layers) stage(incoming values.Definition) (layers, []byte, error) {
	encoded, err := encodeEdit(incoming)
	if err != nil {
		return layers{}, nil, err
	}
	source := values.NewSource(values.NewLocation("catalog", "pending edit", ""), values.Format{}, encoded)
	normalized, err := decodeEdits([]values.Source{source})
	if err != nil {
		return layers{}, nil, err
	}
	next, merged := l.replaceEdit(normalized[0])
	encoded, err = encodeEdit(merged)
	return next, encoded, err
}

func (l layers) pending() []values.Definition { return l.edits }

func (l layers) snapshot(adapters Adapters) (Definitions, error) {
	entries, err := l.merge()
	if err != nil {
		return Definitions{}, err
	}
	for _, entry := range entries.all() {
		if entry.Ref().Kind() == "capability" {
			adapters, err = adapters.declared(entry)
			if err != nil {
				return Definitions{}, err
			}
		}
	}
	draft, err := newDefinitions(entries.all(), entries.ranks(), adapters)
	if err != nil {
		return Definitions{}, err
	}
	return draft.compile()
}

func (d Definitions) validate() error {
	if err := d.schemas.validate(d); err != nil {
		return err
	}
	for _, entry := range d.Entries() {
		if err := d.validateRecord(entry); err != nil {
			return err
		}
	}
	for _, key := range d.adapters.Keys() {
		adapter, _ := d.adapters.ByKey(key)
		ref := adapter.Schema()
		if _, ok := d.Lookup(ref); ref.Kind() != "" && !ok {
			return fmt.Errorf("capability %q references unknown schema %s", key, displayRef(ref))
		}
	}
	return nil
}

func (d Definitions) validateRecord(entry values.Definition) error {
	if err := d.validateSchema(entry); err != nil {
		return err
	}
	for _, property := range entry.Properties() {
		if _, ok := d.Editor(property); !ok {
			return fmt.Errorf("%s property %q has unknown editor %q", displayRef(entry.Ref()), property.Key(), property.Editor())
		}
	}
	return d.validateComposition(entry)
}

func (d Definitions) compile() (Definitions, error) {
	if err := d.validate(); err != nil {
		return Definitions{}, err
	}
	return d.prepareNative()
}

// WithSettings applies session overrides through the same immutable admission
// pipeline. Other instances and the configured files are unaffected.
func (d Definitions) WithSettings(settings map[string]any) (Definitions, error) {
	var entries definitionOrder
	for _, entry := range d.Entries() {
		entries.add(entry)
	}
	for _, key := range slices.Sorted(maps.Keys(settings)) {
		property := values.NewProperty("value", settings[key], "")
		entries.add(values.NewDefinition(rootRef("setting", key), []values.Property{property}))
	}
	draft, err := newDefinitions(entries.all(), d.precedence, d.adapters)
	if err != nil {
		return d, err
	}
	next, err := draft.compile()
	if err != nil {
		return d, err
	}
	return next, nil
}
