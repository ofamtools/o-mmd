package catalog

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	"ofam.dev/o-mmd/subsystems/values"
	"ofam.dev/ochazuke/config"
)

// These descriptors are the single JSON/JSONC representation for all sources.
type refData struct {
	Kind string    `json:"kind"`
	ID   string    `json:"id"`
	Path []refData `json:"path,omitempty"`
}

type rowData struct {
	Ref        refData           `json:"ref"`
	Properties map[string]any    `json:"properties"`
	Editors    map[string]string `json:"editors,omitempty"`
}

type layerData struct {
	Name     string    `json:"name"`
	Priority int       `json:"priority"`
	Entries  []rowData `json:"entries"`
}

func (r refData) ref() values.Ref {
	segments := make([]values.Segment, 0, len(r.Path))
	for _, segment := range r.Path {
		segments = append(segments, values.NewSegment(segment.ref()))
	}
	return values.NewRef(r.Kind, r.ID, values.NewPath(segments...))
}

func encodeRef(ref values.Ref) refData {
	row := refData{Kind: ref.Kind(), ID: ref.ID()}
	for _, segment := range ref.Path().Segments() {
		row.Path = append(row.Path, encodeRef(segment.Ref()))
	}
	return row
}

func (r rowData) definition() (values.Definition, error) {
	ref := r.Ref.ref()
	if err := checkRef(ref); err != nil {
		return values.Definition{}, err
	}
	properties := make([]values.Property, 0, len(r.Properties))
	for _, key := range slices.Sorted(maps.Keys(r.Properties)) {
		if strings.TrimSpace(key) == "" {
			return values.Definition{}, errors.New("empty property key")
		}
		properties = append(properties, values.NewProperty(key, r.Properties[key], r.Editors[key]))
	}
	for key := range r.Editors {
		if _, ok := r.Properties[key]; !ok {
			return values.Definition{}, fmt.Errorf("editor declared for absent property %q", key)
		}
	}
	return values.NewDefinition(ref, properties), nil
}

func checkRef(ref values.Ref) error {
	if strings.TrimSpace(ref.Kind()) == "" || strings.TrimSpace(ref.ID()) == "" {
		return fmt.Errorf("definition reference needs both kind and id: %q / %q", ref.Kind(), ref.ID())
	}
	for _, segment := range ref.Path().Segments() {
		if err := checkRef(segment.Ref()); err != nil {
			return err
		}
	}
	return nil
}

func findProperty(entry values.Definition, key string) (values.Property, bool) {
	for _, p := range entry.Properties() {
		if p.Key() == key {
			return p, true
		}
	}
	return values.Property{}, false
}

func propertyMap(entry values.Definition) map[string]any {
	out := make(map[string]any)
	for _, p := range entry.Properties() {
		out[p.Key()] = p.Value()
	}
	return out
}

func encodeEdit(entry values.Definition) ([]byte, error) {
	row := rowData{Ref: encodeRef(entry.Ref()), Properties: map[string]any{}, Editors: map[string]string{}}
	for _, p := range entry.Properties() {
		if _, exists := row.Properties[p.Key()]; exists {
			return nil, fmt.Errorf("duplicate property %q", p.Key())
		}
		value := p.Value()
		if _, err := json.Marshal(value); err != nil {
			return nil, fmt.Errorf("property %q: %w", p.Key(), err)
		}
		row.Properties[p.Key()] = jsonValue(value)
		if p.Editor() != "" {
			row.Editors[p.Key()] = p.Editor()
		}
	}
	return json.MarshalIndent(layerData{Name: "edit", Entries: []rowData{row}}, "", "  ")
}

func jsonValue(value any) any {
	switch value := value.(type) {
	case values.Ref:
		return encodeRef(value)
	case []values.Ref:
		refs := make([]refData, 0, len(value))
		for _, ref := range value {
			refs = append(refs, encodeRef(ref))
		}
		return refs
	case []any:
		items := make([]any, 0, len(value))
		for _, item := range value {
			items = append(items, jsonValue(item))
		}
		return items
	case map[string]any:
		properties := make(map[string]any, len(value))
		for key, property := range value {
			properties[key] = jsonValue(property)
		}
		return properties
	default:
		return value
	}
}

func parseLayer(raw []byte) (layerData, error) {
	var layer layerData
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&layer); err != nil {
		return layerData{}, err
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return layerData{}, errors.New("expected a single catalog layer")
	}
	if strings.TrimSpace(layer.Name) == "" || layer.Entries == nil {
		return layerData{}, errors.New("catalog layer needs a name and entries")
	}
	return layer, nil
}

type layers struct {
	sources []layerData
	edits   []values.Definition
}

func decodeLayers(sources, edits []values.Source) (layers, error) {
	parsedSources := make([]layerData, 0, len(sources))
	for _, source := range sources {
		layer, err := parseSource(source)
		if err != nil {
			return layers{}, err
		}
		parsedSources = append(parsedSources, layer)
	}
	entries, err := decodeEdits(edits)
	return layers{sources: parsedSources, edits: entries}, err
}

func parseSource(source values.Source) (layerData, error) {
	layer, err := parseLayer(config.StripJSONC(source.Bytes()))
	if err != nil {
		return layerData{}, fmt.Errorf("%s: %w", source.Location().Key(), err)
	}
	return layer, nil
}

func decodeEdits(documents []values.Source) ([]values.Definition, error) {
	var edits []values.Definition
	seen := make(map[values.Ref]bool)
	for _, source := range documents {
		layer, err := parseSource(source)
		if err != nil {
			return nil, err
		}
		for _, row := range layer.Entries {
			entry, err := row.definition()
			if err != nil {
				return nil, err
			}
			if seen[entry.Ref()] {
				return nil, fmt.Errorf("duplicate persisted edit for %s", displayRef(entry.Ref()))
			}
			seen[entry.Ref()] = true
			edits = append(edits, entry)
		}
	}
	return edits, nil
}

func displayRef(ref values.Ref) string { return ref.Kind() + ":" + ref.ID() }

func (l layers) replaceEdit(incoming values.Definition) (layers, values.Definition) {
	l.edits = slices.Clone(l.edits)
	index := slices.IndexFunc(l.edits, func(entry values.Definition) bool { return entry.Ref() == incoming.Ref() })
	if index < 0 {
		l.edits = append(l.edits, incoming)
		return l, incoming
	}
	l.edits[index] = overlay(l.edits[index], incoming)
	return l, l.edits[index]
}

func (l layers) merge() (definitionOrder, error) {
	sorted := slices.Clone(l.sources)
	slices.SortStableFunc(sorted, func(a, b layerData) int {
		if a.Priority < b.Priority {
			return -1
		}
		if a.Priority > b.Priority {
			return 1
		}
		return 0
	})
	result := newDefinitionOrder()
	priorityIndex := make(map[values.Ref]int)
	for i, layer := range sorted {
		if err := result.admitLayer(layer, priorityIndex, i); err != nil {
			return definitionOrder{}, err
		}
	}
	for _, edit := range l.edits {
		result.add(edit)
		result.mark(edit.Ref(), len(sorted))
	}
	return result, nil
}

type definitionOrder struct {
	precedence map[values.Ref]int
	index      map[values.Ref]int
	entries    []values.Definition
}

func newDefinitionOrder() definitionOrder {
	return definitionOrder{precedence: make(map[values.Ref]int)}
}

func (o *definitionOrder) admitLayer(layer layerData, lastPriority map[values.Ref]int, rank int) error {
	for _, row := range layer.Entries {
		entry, err := row.definition()
		if err != nil {
			return fmt.Errorf("layer %s: %w", layer.Name, err)
		}
		ref := entry.Ref()
		if priority, exists := lastPriority[ref]; exists && priority == layer.Priority {
			return fmt.Errorf("layer %s: duplicate %s at priority %d", layer.Name, displayRef(ref), priority)
		}
		lastPriority[ref] = layer.Priority
		o.add(entry)
		o.mark(ref, rank)
	}
	return nil
}

func (o definitionOrder) all() []values.Definition       { return o.entries }
func (o definitionOrder) ranks() map[values.Ref]int      { return o.precedence }
func (o *definitionOrder) mark(ref values.Ref, rank int) { o.precedence[ref] = rank }

func (o *definitionOrder) add(entry values.Definition) {
	if o.index == nil {
		o.index = make(map[values.Ref]int)
	}
	ref := entry.Ref()
	if index, found := o.index[ref]; found {
		o.entries[index] = overlay(o.entries[index], entry)
		return
	}
	o.index[ref] = len(o.entries)
	o.entries = append(o.entries, entry)
}

func overlay(base, head values.Definition) values.Definition {
	properties := make(map[string]values.Property)
	for _, p := range base.Properties() {
		properties[p.Key()] = p
	}
	for _, p := range head.Properties() {
		if p.Editor() == "" {
			p = values.NewProperty(p.Key(), p.Value(), properties[p.Key()].Editor())
		}
		properties[p.Key()] = p
	}
	merged := make([]values.Property, 0, len(properties))
	for _, key := range slices.Sorted(maps.Keys(properties)) {
		merged = append(merged, properties[key])
	}
	return values.NewDefinition(head.Ref(), merged)
}
