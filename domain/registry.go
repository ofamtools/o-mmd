package domain

import (
	"embed"
	"encoding/json"
	"slices"
)

//go:embed data/shapes.json data/edges.json data/presets.json data/dialects.json
var registryFiles embed.FS

var defaultRegistry = Registry{
	shapes:   registryRows[ShapeSpec]("data/shapes.json"),
	edges:    registryRows[EdgeSpec]("data/edges.json"),
	presets:  registryRows[StyleClass]("data/presets.json"),
	dialects: registryRows[DialectSpec]("data/dialects.json"),
}

func registryRows[T any](file string) []T {
	raw, err := registryFiles.ReadFile(file)
	if err != nil {
		panic(err)
	}
	var rows []T
	if err := json.Unmarshal(raw, &rows); err != nil {
		panic(file + ": " + err.Error())
	}
	if len(rows) == 0 {
		panic(file + ": empty registry")
	}
	return rows
}

func DefaultRegistry() Registry { return defaultRegistry }

func shapeID(row ShapeSpec) string     { return row.ID }
func edgeKindID(row EdgeSpec) string   { return row.ID }
func presetID(row StyleClass) string   { return row.Name }
func dialectID(row DialectSpec) string { return row.ID }

func registryIDs[T any](rows []T, id func(T) string) []string {
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, id(row))
	}
	return ids
}

func registryRow[T any](rows []T, id func(T) string, key string) (T, bool) {
	for _, row := range rows {
		if id(row) == key {
			return row, true
		}
	}
	var zero T
	return zero, false
}

func nextRegistryID[T any](rows []T, id func(T) string, current string) string {
	if len(rows) == 0 {
		return ""
	}
	for index, row := range rows {
		if id(row) == current {
			return id(rows[(index+1)%len(rows)])
		}
	}
	return id(rows[0])
}

func (r Registry) Shape(id string) (ShapeSpec, bool) {
	return registryRow(r.shapes, shapeID, id)
}

func (r Registry) Shapes() []ShapeSpec { return slices.Clone(r.shapes) }

func (r Registry) NextShape(id string) string {
	return nextRegistryID(r.shapes, shapeID, id)
}

func (r Registry) EdgeKind(id string) (EdgeSpec, bool) {
	return registryRow(r.edges, edgeKindID, id)
}

func (r Registry) EdgeKinds() []EdgeSpec { return slices.Clone(r.edges) }

func (r Registry) NextEdgeKind(id string) string {
	return nextRegistryID(r.edges, edgeKindID, id)
}

func (r Registry) Preset(name string) (StyleClass, bool) {
	return registryRow(r.presets, presetID, name)
}

func (r Registry) Presets() []StyleClass { return slices.Clone(r.presets) }

func (r Registry) NextPreset(name string) string {
	return nextRegistryID(r.presets, presetID, name)
}

func (r Registry) Dialect(id string) (DialectSpec, bool) {
	row, ok := r.dialect(id)
	return row.clone(), ok
}

func (r Registry) dialect(id string) (DialectSpec, bool) {
	if row, ok := registryRow(r.dialects, dialectID, id); ok {
		return row, true
	}
	for _, row := range r.dialects {
		if slices.Contains(row.Aliases, id) {
			return row, true
		}
	}
	return DialectSpec{}, false
}

func (r Registry) Dialects() []DialectSpec {
	rows := slices.Clone(r.dialects)
	for i, row := range rows {
		rows[i] = row.clone()
	}
	return rows
}

func (d DialectSpec) clone() DialectSpec {
	d.Aliases = slices.Clone(d.Aliases)
	d.Directions = slices.Clone(d.Directions)
	return d
}
