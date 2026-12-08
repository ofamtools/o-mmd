package documents

import (
	"fmt"

	"ofam.dev/o-mmd/subsystems/values"
)

// LinkedSources owns the traversal state of one document decode.
type LinkedSources struct {
	root        values.Source
	active      map[string]values.Include
	loaded      map[string]values.Source
	aliases     map[values.Location]values.Source
	diagnostics []values.Diagnostic
}

func newLinkedSources(root values.Source) LinkedSources {
	active := make(map[string]values.Include)
	if root.Location().Kind() == "file" {
		active[root.Location().Key()] = values.Include{}
	}
	return LinkedSources{
		root: root, active: active,
		loaded: make(map[string]values.Source), aliases: make(map[values.Location]values.Source),
	}
}

func (s LinkedSources) Visit(include values.Include) (LinkedSources, bool) {
	if _, active := s.active[include.Key()]; active {
		return s, false
	}
	s.active[include.Key()] = include
	return s, true
}

func (s LinkedSources) Leave(include values.Include, source values.Source) LinkedSources {
	delete(s.active, include.Key())
	if source.Location().Kind() != "" {
		s.loaded[include.Key()] = source
	}
	return s
}

func (s LinkedSources) Snapshot() values.Sources {
	inputs := make([]values.Source, 0, len(s.loaded))
	for _, source := range s.loaded {
		inputs = append(inputs, source)
	}
	return values.NewSources(s.root, inputs, s.diagnostics).WithAliases(s.aliases)
}

func (s LinkedSources) cached(key string) (values.Source, bool) {
	source, ok := s.loaded[key]
	return source, ok
}

func (s *LinkedSources) recordAlias(include values.Include, source values.Source) {
	s.aliases[values.IncludeAlias(include)] = source
}

func (s *LinkedSources) loadFailure(include values.Include, err error) {
	message := fmt.Sprintf("failed to load @zoom-file %q: %v", include.Key(), err)
	s.diagnostics = append(s.diagnostics, values.NewDiagnostic("error", include.Span(), message))
}

func (s *LinkedSources) cycle(include values.Include) {
	message := fmt.Sprintf("zoom-file cycle detected: %q", include.Key())
	s.diagnostics = append(s.diagnostics, values.NewDiagnostic("error", include.Span(), message))
}
