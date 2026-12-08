package documents

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	renderexec "ofam.dev/o-mmd/ext/exec"
	"ofam.dev/o-mmd/ext/fs"
	"ofam.dev/o-mmd/subsystems/diagrams"
	"ofam.dev/o-mmd/subsystems/formats"
	"ofam.dev/o-mmd/subsystems/values"
)

var errUnconfigured = errors.New("documents instance is not configured")

type filePort interface {
	Canonical(values.Location) (values.Location, error)
	Destination(values.Location) (values.Location, error)
	Read(values.Location) ([]byte, error)
	Write(values.Location, []byte) error
	Stat(values.Location) (int64, error)
	Stage(values.Location) (fs.Stage, error)
}

type rendererPort interface {
	Run(context.Context, values.Export, []byte) error
}

type engine struct {
	files    filePort
	renderer rendererPort
	origin   values.Location
	grammar  values.Definitions
}

func newEngine(origin values.Location) *engine {
	return &engine{files: fs.Standard(), renderer: renderexec.Renderer{}, origin: origin}
}

func newStreamEngine(origin values.Location, stdin io.Reader, stdout io.Writer) *engine {
	return &engine{files: fs.New(stdin, stdout), renderer: renderexec.Renderer{}, origin: origin}
}

func (e *engine) open(location values.Location, grammar values.Definitions) (*Buffer, error) {
	if e == nil || e.files == nil {
		return nil, errUnconfigured
	}
	configured := *e
	configured.grammar = grammar
	source, err := configured.readRoot(location)
	if err != nil {
		return nil, err
	}
	result, err := configured.decode(source)
	if err != nil {
		return nil, err
	}
	target := source.Format()
	if location.Kind() == "scratch" && result.OK() {
		target, err = configured.formatFor(location.Key())
		if err != nil {
			return nil, err
		}
	}
	content, err := configured.encode(result.Diagram(), target)
	if err != nil {
		return nil, err
	}
	if location.Kind() == "scratch" && result.OK() {
		source = values.NewSource(source.Location(), target, content)
	}
	return newBuffer(&configured, newRevision(result.Diagram(), source, content, result.Diagnostics())), nil
}

func (e *engine) readRoot(location values.Location) (values.Source, error) {
	location = e.withOrigin(location)
	formatName := location.Key()
	switch location.Kind() {
	case "scratch":
		return e.scratch(location)
	case "file":
		canonical, err := e.files.Canonical(location)
		if err != nil {
			return values.Source{}, err
		}
		location = canonical
	case "stdin":
	default:
		return values.Source{}, fmt.Errorf("unsupported document input %q", location.Kind())
	}
	raw, err := e.files.Read(location)
	if err != nil {
		return values.Source{}, err
	}
	format, err := e.formatFor(formatName)
	if err != nil {
		return values.Source{}, err
	}
	return values.NewSource(location, format, raw), nil
}

func (e *engine) scratch(location values.Location) (values.Source, error) {
	sample, found := e.sample(location.Key())
	if !found && location.Key() != "" {
		destination, err := e.files.Destination(values.NewLocation("file", location.Key(), location.Origin()))
		if err != nil {
			return values.Source{}, err
		}
		location = destination
	}
	if !found {
		sample, found = e.sample("empty")
	}
	if !found {
		format, err := e.formatFor(location.Key())
		return values.NewSource(location, format, nil), err
	}
	return e.sampleSource(location, sample)
}

func (e *engine) withOrigin(location values.Location) values.Location {
	if location.Origin() != "" {
		return location
	}
	base := e.origin.Key()
	if e.origin.Kind() == "file" && base != "" {
		base = filepath.Dir(base)
	}
	if base == "" {
		base = e.origin.Origin()
	}
	return values.NewLocation(location.Kind(), location.Key(), base)
}

func (e *engine) decode(source values.Source) (formats.ParseResult, error) {
	return formats.Decode(e.resolve(source, newLinkedSources(source)), e.grammar), nil
}

func (e *engine) resolve(source values.Source, state LinkedSources) values.Sources {
	e.resolveIncludes(source, &state)
	return state.Snapshot()
}

func (e *engine) resolveIncludes(source values.Source, state *LinkedSources) {
	parser := formats.NewParser(values.NewSources(source, nil, nil))
	for _, include := range parser.Includes(e.grammar) {
		e.resolveInclude(state, include)
	}
}

func (e *engine) resolveInclude(state *LinkedSources, include values.Include) {
	parent := include.Span().Location()
	base := parent.Origin()
	if parent.Kind() == "file" {
		base = filepath.Dir(parent.Key())
	}
	if base == "" && !filepath.IsAbs(include.Key()) {
		state.loadFailure(include, errors.New("relative include has no source origin"))
		return
	}
	location, err := e.files.Canonical(values.NewLocation("file", include.Key(), base))
	if err != nil {
		state.loadFailure(include, err)
		return
	}
	canonical := values.NewInclude(location.Key(), include.Span())
	next, entered := state.Visit(canonical)
	if !entered {
		state.cycle(include)
		return
	}
	*state = next
	source, loaded := state.cached(location.Key())
	if !loaded {
		source, err = e.readLinked(location)
		if err != nil {
			state.loadFailure(include, err)
			*state = state.Leave(canonical, values.Source{})
			return
		}
		e.resolveIncludes(source, state)
	}
	*state = state.Leave(canonical, source)
	state.recordAlias(include, source)
}

func (e *engine) readLinked(location values.Location) (values.Source, error) {
	raw, err := e.files.Read(location)
	if err != nil {
		return values.Source{}, err
	}
	format, err := e.formatFor(location.Key())
	if err != nil {
		return values.Source{}, err
	}
	return values.NewSource(location, format, raw), nil
}

func (e *engine) encode(graph diagrams.Diagram, target values.Format) ([]byte, error) {
	return formats.Encode(graph, target)
}

func (e *engine) save(buffer *Buffer, location values.Location) error {
	if e == nil || e.files == nil {
		return errUnconfigured
	}
	if buffer == nil {
		return errors.New("documents buffer is nil")
	}
	if location.Kind() == "" {
		location = buffer.Snapshot().Location()
	}
	destination, err := e.destination(location)
	if err != nil {
		return err
	}
	unlock := writes.lock(destination)
	defer unlock()

	revision := buffer.Snapshot()
	if err := e.files.Write(destination, revision.Writable().Bytes()); err != nil {
		return err
	}
	buffer.markSaved(revision, destination)
	return nil
}

func (e *engine) destination(location values.Location) (values.Location, error) {
	switch location.Kind() {
	case "file":
		return e.files.Destination(e.withOrigin(location))
	case "stdout":
		return values.NewLocation("stdout", "-", ""), nil
	default:
		return values.Location{}, fmt.Errorf("unsupported document destination %q", location.Kind())
	}
}

func (e *engine) export(buffer *Buffer, target values.Export) (values.Delivery, error) {
	if e == nil || e.files == nil {
		return values.Delivery{}, errUnconfigured
	}
	if buffer == nil {
		return values.Delivery{}, errors.New("documents buffer is nil")
	}
	if err := validateDeliveryTarget(target.Driver(), target); err != nil {
		return values.Delivery{}, err
	}
	plan, err := formats.Project(buffer.Snapshot().Diagram(), target)
	if err != nil {
		return values.Delivery{}, err
	}
	return newDelivery(e, plan).Deliver()
}

func (e *engine) deliver(plan formats.ExportPlan) (values.Delivery, error) {
	target := plan.Target()
	if err := validateDeliveryTarget(plan.Driver(), target); err != nil {
		return values.Delivery{}, err
	}
	destination, err := e.destination(target.Destination())
	if err != nil {
		return values.Delivery{}, err
	}
	unlock := writes.lock(destination)
	defer unlock()

	content := plan.Bytes()
	count, err := e.writeExport(plan.Driver(), target, destination, content)
	if err != nil {
		return values.Delivery{}, err
	}
	format := values.NewFormat(target.Definition().Ref().ID(), target.Definition())
	return values.NewDelivery(destination, format, nil).WithByteCount(count), nil
}

func validateDeliveryTarget(driver string, target values.Export) error {
	if driver != "o-mermaid" {
		return nil
	}
	location := target.Destination()
	path := strings.TrimSpace(location.Key())
	if location.Kind() != "file" || path == "" || path == "-" {
		return fmt.Errorf("--output PATH is required for %s export", target.Definition().Ref().ID())
	}
	return nil
}

func (e *engine) writeExport(driver string, target values.Export, destination values.Location, content []byte) (int64, error) {
	switch driver {
	case "stream":
		return int64(len(content)), e.files.Write(destination, content)
	case "o-mermaid":
		return e.render(target, destination, content)
	default:
		return 0, fmt.Errorf("unsupported document delivery capability %q", driver)
	}
}

func (e *engine) render(target values.Export, destination values.Location, content []byte) (int64, error) {
	staged, err := e.files.Stage(destination)
	if err != nil {
		return 0, err
	}
	defer staged.Close()
	stageTarget := values.NewExport(target.Driver(), target.Path(), staged.Location(), target.Definition())
	if err := e.renderer.Run(context.Background(), stageTarget, content); err != nil {
		return 0, err
	}
	count, err := e.files.Stat(staged.Location())
	if err != nil {
		return 0, fmt.Errorf("stat exported output %q: %w", target.Destination().Key(), err)
	}
	return count, staged.Commit()
}
