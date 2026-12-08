package values

import "slices"

// Definition is an instance row from any admitted data source.
type Definition struct {
	ref        Ref
	properties []Property
}

func NewDefinition(ref Ref, properties []Property) Definition {
	return Definition{ref: ref, properties: slices.Clone(properties)}
}

func (d Definition) Ref() Ref               { return d.ref }
func (d Definition) Properties() []Property { return slices.Clone(d.properties) }

// Definitions is an immutable ordered map of definitions keyed by typed ref.
type Definitions struct {
	entries []Definition
	index   map[Ref]int
}

// NewDefinitions preserves first insertion order. Later rows for the same ref
// replace the earlier row in place.
func NewDefinitions(entries []Definition) Definitions {
	if len(entries) == 0 {
		return Definitions{entries: slices.Clone(entries)}
	}
	ordered := make([]Definition, 0, len(entries))
	index := make(map[Ref]int, len(entries))
	for _, entry := range entries {
		ref := entry.Ref()
		if position, exists := index[ref]; exists {
			ordered[position] = entry
			continue
		}
		index[ref] = len(ordered)
		ordered = append(ordered, entry)
	}
	return Definitions{entries: ordered, index: index}
}

func (d Definitions) Get(ref Ref) (Definition, bool) {
	index, ok := d.index[ref]
	if !ok {
		return Definition{}, false
	}
	return d.entries[index], true
}

func (d Definitions) Entries() []Definition { return slices.Clone(d.entries) }

// Adapter describes an atomic capability and its schema.
type Adapter struct {
	key    string
	schema Ref
}

func NewAdapter(key string, schema Ref) Adapter {
	return Adapter{key: key, schema: schema}
}

func (a Adapter) Key() string { return a.key }
func (a Adapter) Schema() Ref { return a.schema }

// Format describes a resolved codec.
type Format struct {
	key        string
	definition Definition
}

func NewFormat(key string, definition Definition) Format {
	return Format{key: key, definition: definition}
}

func (f Format) Key() string            { return f.key }
func (f Format) Definition() Definition { return f.definition }

// Export describes a projection and its intended destination.
type Export struct {
	driver      string
	path        Path
	destination Location
	definition  Definition
}

func NewExport(driver string, path Path, destination Location, definition Definition) Export {
	return Export{driver: driver, path: path, destination: destination, definition: definition}
}

func (e Export) Driver() string         { return e.driver }
func (e Export) Path() Path             { return e.path }
func (e Export) Destination() Location  { return e.destination }
func (e Export) Definition() Definition { return e.definition }

// Delivery describes the actual output and diagnostics of an export.
type Delivery struct {
	location    Location
	format      Format
	diagnostics []Diagnostic
	byteCount   int64
}

func NewDelivery(location Location, format Format, diagnostics []Diagnostic) Delivery {
	return Delivery{location: location, format: format, diagnostics: slices.Clone(diagnostics)}
}

func (d Delivery) Location() Location        { return d.location }
func (d Delivery) Format() Format            { return d.format }
func (d Delivery) Diagnostics() []Diagnostic { return slices.Clone(d.diagnostics) }

// WithByteCount returns a copy with the supplied output byte count.
func (d Delivery) WithByteCount(count int64) Delivery {
	d.byteCount = count
	return d
}

// ByteCount returns the output byte count, which defaults to zero.
func (d Delivery) ByteCount() int64 { return d.byteCount }
