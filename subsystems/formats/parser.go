package formats

import (
	"fmt"

	"ofam.dev/o-mmd/subsystems/diagrams"
	"ofam.dev/o-mmd/subsystems/values"
)

type Parser struct {
	sources    values.Sources
	normalizer engine
}

func NewParser(sources values.Sources) Parser { return Parser{sources: sources} }

// Includes discovers requests in the root source only, preserving each raw
// spelling and occurrence. The documents owner resolves and supplies them.
func (p Parser) Includes(grammar values.Definitions) []values.Include {
	var includes []values.Include
	p.read(p.sources.Root(), newMermaidGrammar(grammar), func(include values.Include) (*levelWire, map[string]classWire) {
		includes = append(includes, include)
		return nil, nil
	})
	return includes
}

func newParseResult(graph diagrams.Diagram, source values.Source, diagnostics []values.Diagnostic, origins map[values.Path]values.Location) ParseResult {
	return ParseResult{graph: graph, source: source, diagnostics: diagnostics, origins: origins}
}

func newSourceIdentity(location values.Location) sourceIdentity {
	return sourceIdentity{kind: location.Kind(), key: location.Key()}
}

func newSourceReduction(parser Parser, grammar mermaidGrammar, diagnostics []values.Diagnostic) sourceReduction {
	return sourceReduction{
		parser: parser, grammar: grammar, active: make(map[sourceIdentity]bool), diagnostics: diagnostics,
	}
}

func (p Parser) Decode(grammar values.Definitions) ParseResult {
	root := p.sources.Root()
	resolve := newSourceReduction(p, newMermaidGrammar(grammar), p.sources.Diagnostics())
	wire := resolve.read(root)
	origins := map[values.Path]values.Location{{}: root.Location()}
	graph := wire.diagram(grammar, origins)
	diagnostics := append(resolve.findings(), diagrams.Validate(graph)...)
	return newParseResult(graph, root, diagnostics, origins)
}

type includeResolver func(values.Include) (*levelWire, map[string]classWire)

func (p Parser) read(source values.Source, grammar mermaidGrammar, include includeResolver) (diagramWire, []values.Diagnostic) {
	switch codecKey(source.Format()) {
	case "ommd":
		return decodeOMMD(source, p.normalizer.normalize(source), include)
	case "mmd", "":
		return decodeMermaid(source, grammar, include)
	default:
		span := newSourceSpans(source.Location(), "").span(0, 0)
		message := fmt.Sprintf("unsupported diagram format %q", source.Format().Key())
		return diagramWire{}, []values.Diagnostic{values.NewDiagnostic("error", span, message)}
	}
}

func (p Parser) source(location values.Location) (values.Source, bool) {
	return p.sources.Get(location)
}

type sourceIdentity struct{ kind, key string }

type sourceReduction struct {
	parser      Parser
	grammar     mermaidGrammar
	active      map[sourceIdentity]bool
	diagnostics []values.Diagnostic
}

func (r *sourceReduction) findings() []values.Diagnostic { return r.diagnostics }

func (r *sourceReduction) read(source values.Source) diagramWire {
	identity := newSourceIdentity(source.Location())
	r.active[identity] = true
	defer delete(r.active, identity)
	wire, diagnostics := r.parser.read(source, r.grammar, r.include)
	r.diagnostics = append(r.diagnostics, diagnostics...)
	return wire
}

func (r *sourceReduction) include(include values.Include) (*levelWire, map[string]classWire) {
	source, ok := r.parser.source(values.IncludeAlias(include))
	if !ok {
		r.linkError(include, fmt.Sprintf("failed to load @zoom-file %q: source was not supplied", include.Key()))
		return nil, nil
	}
	resolved := source.Location()
	if r.active[newSourceIdentity(resolved)] {
		r.linkError(include, fmt.Sprintf("zoom-file cycle detected: %q", include.Key()))
		return nil, nil
	}
	child := r.read(source)
	return child.linkedRoot(resolved), child.classesValue()
}

func (r *sourceReduction) linkError(include values.Include, message string) {
	span := include.Span()
	for _, diagnostic := range r.diagnostics {
		if diagnostic.Severity() == "error" && diagnostic.Span() == span {
			return
		}
	}
	r.diagnostics = append(r.diagnostics, values.NewDiagnostic("error", span, message))
}
