package values

import (
	"fmt"
	"maps"
	"slices"
)

// Source is an immutable copy of input bytes with format and provenance.
type Source struct {
	location Location
	format   Format
	bytes    []byte
}

func NewSource(location Location, format Format, content []byte) Source {
	return Source{location: location, format: format, bytes: slices.Clone(content)}
}

func (s Source) Location() Location { return s.location }
func (s Source) Format() Format     { return s.format }
func (s Source) Bytes() []byte      { return slices.Clone(s.bytes) }

// Sources holds a root and its loaded source units, indexed by canonical
// identity and lexical aliases. Diagnostics describe source loading and includes.
type Sources struct {
	root        Source
	inputs      map[locationIdentity]Source
	diagnostics []Diagnostic
}

func NewSources(root Source, inputs []Source, diagnostics []Diagnostic) Sources {
	index := make(map[locationIdentity]Source, len(inputs)+1)
	for _, input := range inputs {
		index[input.Location().identity()] = input
	}
	index[root.Location().identity()] = root
	return Sources{root: root, inputs: index, diagnostics: slices.Clone(diagnostics)}
}

func (s Sources) Root() Source { return s.root }

func (s Sources) Get(location Location) (Source, bool) {
	source, ok := s.inputs[location.identity()]
	return source, ok
}

// Put publishes a source in a new snapshot. Replacing the root's canonical
// identity also updates Root.
func (s Sources) Put(source Source) Sources {
	key := source.Location().identity()
	s.inputs = s.cloneInputs(1)
	s.inputs[key] = source
	if key == s.root.Location().identity() {
		s.root = source
	}
	return s
}

// WithAlias adds a lexical lookup for a loaded source in a new snapshot.
// Canonical lookups take precedence over aliases at the same location.
func (s Sources) WithAlias(alias Location, source Source) Sources {
	return s.WithAliases(map[Location]Source{alias: source})
}

// WithAliases adds lexical lookups in a new snapshot. Existing canonical
// lookups take precedence. For duplicate alias identities, prefer a source
// at that identity, then the alias with the lexicographically smallest origin.
func (s Sources) WithAliases(aliases map[Location]Source) Sources {
	selected := make(map[locationIdentity]Location, len(aliases))
	for alias, source := range aliases {
		key := alias.identity()
		if current, ok := s.inputs[key]; ok && current.Location().identity() == key {
			continue
		}
		if previous, ok := selected[key]; !ok || preferAlias(key, alias, source, previous, aliases[previous]) {
			selected[key] = alias
		}
	}
	if len(selected) == 0 {
		return s
	}
	s.inputs = s.cloneInputs(len(selected))
	for key, alias := range selected {
		s.inputs[key] = aliases[alias]
	}
	return s
}

func preferAlias(key locationIdentity, alias Location, source Source, previous Location, current Source) bool {
	canonical := source.Location().identity() == key
	currentCanonical := current.Location().identity() == key
	if canonical != currentCanonical {
		return canonical
	}
	return alias.Origin() < previous.Origin()
}

func (s Sources) cloneInputs(extra int) map[locationIdentity]Source {
	inputs := make(map[locationIdentity]Source, len(s.inputs)+extra)
	maps.Copy(inputs, s.inputs)
	return inputs
}

func (s Sources) Diagnostics() []Diagnostic { return slices.Clone(s.diagnostics) }

// Span carries source coordinates and optional byte offsets.
type Span struct {
	location   Location
	start      Point
	end        Point
	offsets    [2]int
	hasOffsets bool
}

func NewSpan(location Location, start, end Point) Span {
	return Span{location: location, start: start, end: end}
}

// NewSpanWithOffsets also retains exact byte offsets within the source.
func NewSpanWithOffsets(location Location, start, end Point, startOffset, endOffset int) Span {
	return Span{
		location:   location,
		start:      start,
		end:        end,
		offsets:    [2]int{startOffset, endOffset},
		hasOffsets: true,
	}
}

func (s Span) Location() Location { return s.location }
func (s Span) Start() Point       { return s.start }
func (s Span) End() Point         { return s.end }

// Offsets returns the start and end byte offsets when known.
func (s Span) Offsets() (start, end int, ok bool) {
	return s.offsets[0], s.offsets[1], s.hasOffsets
}

// Include describes a source include directive.
type Include struct {
	key  string
	span Span
}

func NewInclude(key string, span Span) Include {
	return Include{key: key, span: span}
}

func (i Include) Key() string { return i.key }
func (i Include) Span() Span  { return i.span }

// IncludeAlias identifies a raw include reference within its canonical source.
func IncludeAlias(include Include) Location {
	span := include.Span()
	location := span.Location()
	reference := include.Key()
	// Quoting each component keeps tuple boundaries unambiguous.
	key := fmt.Sprintf("%q:%q:%q", location.Kind(), location.Key(), reference)
	return NewLocation("include-alias", key, reference)
}

// Diagnostic describes a message at a source span.
type Diagnostic struct {
	severity string
	span     Span
	message  string
}

func NewDiagnostic(severity string, span Span, message string) Diagnostic {
	return Diagnostic{severity: severity, span: span, message: message}
}

func (d Diagnostic) Severity() string { return d.severity }
func (d Diagnostic) Span() Span       { return d.span }
func (d Diagnostic) Message() string  { return d.message }

// Token is a lexical unit with a dialect-defined kind.
type Token struct {
	kind string
	text string
	span Span
}

func NewToken(kind, text string, span Span) Token {
	return Token{kind: kind, text: text, span: span}
}

func (t Token) Kind() string { return t.kind }
func (t Token) Text() string { return t.text }
func (t Token) Span() Span   { return t.span }
