package formats_test

import (
	"slices"
	"strings"
	"testing"

	"ofam.dev/o-mmd/subsystems/diagrams"
	"ofam.dev/o-mmd/subsystems/formats"
	"ofam.dev/o-mmd/subsystems/values"
)

func includes(source values.Source, defs values.Definitions) []values.Include {
	return formats.NewParser(values.NewSources(source, nil, nil)).Includes(defs)
}

func TestResolvedIncludesPreserveCanonicalProvenance(t *testing.T) {
	defs := grammar(t)
	root := unit("/proj/root.mmd", "mmd", "flowchart TD\r\n  A[Engine]\r\n%% @zoom-file A ./alias/../engine.mmd\r\n", defs)
	engine := unit("/mounted/service/engine.mmd", "mmd", "flowchart LR\n N[Planner]\n%% @zoom-file N ./planner.ommd\n", defs)
	planner := unit("/mounted/service/planner.ommd", "ommd", `{
  // JSONC in a linked source
  "root": {"nodes": {"opt": {"id":"opt","label":"Optimizer","shape":"hexagon",},},},
}`, defs)
	request := includes(root, defs)
	next := includes(engine, defs)
	if len(request) != 1 || len(next) != 1 || request[0].Key() != "./alias/../engine.mmd" || request[0].Span().Start().Y != 3 {
		t.Fatalf("unexpected include discovery: %v %v", request, next)
	}
	start, end, _ := request[0].Span().Offsets()
	if got := string(root.Bytes()[start:end]); got != "%% @zoom-file A ./alias/../engine.mmd" {
		t.Fatalf("raw CRLF span = %q", got)
	}
	bundle := values.NewSources(root, []values.Source{engine, planner}, nil).
		WithAlias(values.IncludeAlias(request[0]), engine).
		WithAlias(values.IncludeAlias(next[0]), planner)
	result := formats.Decode(bundle, defs)
	if !result.OK() {
		t.Fatalf("parse: %v", messages(result.Diagnostics()))
	}
	level, ok := result.Diagram().Level(diagrams.Path("A", "N"))
	opt, found := level.Node("opt")
	origin, tracked := result.Origin(opt.Ref())
	if !ok || !found || !tracked || opt.Shape() != "hexagon" || origin != planner.Location() {
		t.Fatalf("linked node: %t %t %t %q %v", ok, found, tracked, opt.Shape(), origin)
	}
	output, err := formats.Encode(result.Diagram(), root.Format())
	if err != nil || !strings.Contains(string(output), "@zoom-file A ./alias/../engine.mmd") || strings.Contains(string(output), "@zoom-begin A") {
		t.Fatalf("linked source rendered incorrectly: %v\n%s", err, output)
	}

	broken := unit(planner.Location().Key(), "ommd", "{\n/* keep column */ \"root\": %\n}", defs)
	result = formats.Decode(bundle.WithAlias(values.IncludeAlias(next[0]), broken), defs)
	if result.OK() {
		t.Fatal("broken linked source accepted")
	}
	finding := result.Diagnostics()[0]
	if span := finding.Span(); span.Location() != planner.Location() || span.Start().X != 27 || span.Start().Y != 2 {
		t.Errorf("linked JSONC error span: %v", span)
	}
}

func TestUnresolvedIncludeAndCycleDiagnostics(t *testing.T) {
	defs := grammar(t)
	root := unit("/p/root.mmd", "mmd", "flowchart TD\n%% @zoom-file A a.mmd\n", defs)
	child := unit("/p/a.mmd", "mmd", "flowchart TD\n%% @zoom-file B root.mmd\n", defs)
	outer := includes(root, defs)[0]
	inner := includes(child, defs)[0]
	sources := values.NewSources(root, nil, nil)
	missing := formats.Decode(sources, defs)
	if missing.OK() || missing.Diagnostics()[0].Span() != outer.Span() {
		t.Fatalf("missing include: %v", messages(missing.Diagnostics()))
	}
	linked := sources.WithAlias(values.IncludeAlias(outer), child).WithAlias(values.IncludeAlias(inner), root)
	cycle := formats.Decode(linked, defs)
	if cycle.OK() || !strings.Contains(cycle.Diagnostics()[0].Message(), "cycle") || cycle.Diagnostics()[0].Span() != inner.Span() {
		t.Fatalf("cycle: %v", messages(cycle.Diagnostics()))
	}
	diagnostic := values.NewDiagnostic("error", outer.Span(), "documents: file is missing")
	missing = formats.Decode(values.NewSources(root, nil, []values.Diagnostic{diagnostic}), defs)
	if !slices.Equal(missing.Diagnostics(), []values.Diagnostic{diagnostic}) {
		t.Fatalf("duplicate or lost loader diagnostic: %v", messages(missing.Diagnostics()))
	}
}

func TestOMMDDiscoversOnlyUnresolvedWireLinks(t *testing.T) {
	defs := grammar(t)
	root := unit("/p/root.ommd", "ommd", `{
 "props": {"childLink": "not-a-link.mmd"},
 "root": {"nodes": {
   "a": {"childLink": "skip.mmd", "children": {"nodes": {"b": {"childLink": "./nested.mmd"}}}},
   "c": {"childLink": /* comment */ "./with spaces.mmd"}
 }}
}`, defs)
	got := includes(root, defs)
	if len(got) != 2 || got[0].Key() != "./nested.mmd" || got[1].Key() != "./with spaces.mmd" {
		t.Fatalf("OMMD includes: %v", got)
	}
	start, end, ok := got[1].Span().Offsets()
	if !ok || got[1].Span().Start().Y != 5 || string(root.Bytes()[start:end]) != `"./with spaces.mmd"` {
		t.Errorf("OMMD include span = %v", got[1].Span())
	}
}
