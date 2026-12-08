package values_test

import (
	"reflect"
	"testing"

	"ofam.dev/o-mmd/subsystems/values"
)

func TestSourcesDetachBytesAndPublishCanonicalUnits(t *testing.T) {
	rootLocation := values.NewLocation("file", "/root.mmd", "./root.mmd")
	alias := values.NewLocation("file", "/root.mmd", "../root.mmd")
	otherKind := values.NewLocation("stream", "/root.mmd", "stdin")
	format := values.NewFormat("mermaid", values.Definition{})
	input := []byte("exact input")
	root := values.NewSource(rootLocation, format, input)
	start, end := values.Point{X: 3, Y: 2}, values.Point{X: 5, Y: 2}
	span := values.NewSpanWithOffsets(rootLocation, start, end, 8, 10)
	diagnostic := values.NewDiagnostic("warning", span, "check")
	diagnostics := []values.Diagnostic{diagnostic}
	units := []values.Source{values.NewSource(otherKind, format, []byte("stream"))}
	sources := values.NewSources(root, units, diagnostics)

	input[0] = 'X'
	units[0] = values.Source{}
	diagnostics[0] = values.Diagnostic{}
	sources.Root().Bytes()[0] = 'X'
	sources.Diagnostics()[0] = values.Diagnostic{}

	found, ok := sources.Get(alias)
	if !ok || string(found.Bytes()) != "exact input" || found.Location() != rootLocation {
		t.Fatalf("canonical root lookup = %v, %v", found, ok)
	}
	if stream, ok := sources.Get(otherKind); !ok || string(stream.Bytes()) != "stream" {
		t.Fatalf("stream with same key = %v, %v", stream, ok)
	}
	updated := sources.Put(values.NewSource(alias, format, []byte("updated")))
	if got := string(sources.Root().Bytes()); got != "exact input" {
		t.Errorf("original root changed: %q", got)
	}
	if got := string(updated.Root().Bytes()); got != "updated" {
		t.Errorf("updated root = %q", got)
	}
	if got := sources.Diagnostics(); len(got) != 1 || got[0] != diagnostic {
		t.Fatalf("snapshot diagnostics = %v, want original", got)
	}
	if lo, hi, ok := span.Offsets(); !ok || lo != 8 || hi != 10 ||
		span.Start() != start || span.End() != end || span.Location() != rootLocation {
		t.Fatal("span lost exact coordinates or offsets")
	}
}

func TestSourcesWithAliasPreservesCanonicalIdentity(t *testing.T) {
	rootLocation := values.NewLocation("file", "/root.mmd", "./root.mmd")
	canonical := values.NewLocation("file", "/shared/detail.mmd", "../shared/detail.mmd")
	alias := values.NewLocation("file", "/links/detail.mmd", "links/detail.mmd")
	format := values.NewFormat("mermaid", values.Definition{})
	root := values.NewSource(rootLocation, format, []byte("root"))
	linked := values.NewSource(canonical, format, []byte("linked"))
	sources := values.NewSources(root, []values.Source{linked}, nil)

	updated := sources.WithAlias(alias, linked).
		WithAlias(rootLocation, linked).
		WithAlias(canonical, root)

	for _, lookup := range []struct {
		key  values.Location
		want values.Source
	}{
		{alias, linked},
		{canonical, linked},
		{rootLocation, root},
	} {
		got, ok := updated.Get(lookup.key)
		if !ok || got.Location() != lookup.want.Location() ||
			got.Format().Key() != format.Key() || string(got.Bytes()) != string(lookup.want.Bytes()) {
			t.Errorf("lookup %q = %v, %v, want %v", lookup.key.Key(), got, ok, lookup.want)
		}
	}
	if got := updated.Root(); got.Location() != rootLocation || string(got.Bytes()) != "root" {
		t.Errorf("root = %v, want original root", got)
	}
	if _, ok := sources.Get(alias); ok {
		t.Error("original snapshot gained an alias")
	}
}

func TestSourcesWithAliasesMatchesSingleUpdatesAndKeepsSnapshots(t *testing.T) {
	rootLocation := values.NewLocation("file", "/root.mmd", "./root.mmd")
	detailLocation := values.NewLocation("file", "/detail.mmd", "./detail.mmd")
	lateLocation := values.NewLocation("file", "/late.mmd", "late.mmd")
	format := values.NewFormat("mermaid", values.Definition{})
	root := values.NewSource(rootLocation, format, []byte("root"))
	detail := values.NewSource(detailLocation, format, []byte("detail"))
	late := values.NewSource(lateLocation, format, []byte("late"))
	rootSpan := values.NewSpan(rootLocation, values.Point{}, values.Point{})
	detailSpan := values.NewSpan(detailLocation, values.Point{}, values.Point{})
	first := values.IncludeAlias(values.NewInclude("detail.mmd", rootSpan))
	second := values.IncludeAlias(values.NewInclude("late.mmd", detailSpan))
	duplicate := values.NewLocation("file", "/link.mmd", "./link.mmd")
	otherSpelling := values.NewLocation("file", "/link.mmd", "link.mmd")
	lateAlias := values.NewLocation("file", "/late.mmd", "./late.mmd")
	diagnostic := values.NewDiagnostic("warning", rootSpan, "check")
	sources := values.NewSources(root, []values.Source{detail}, []values.Diagnostic{diagnostic}).
		WithAlias(duplicate, root)

	aliases := map[values.Location]values.Source{
		first: detail, second: late,
		rootLocation: detail, detailLocation: root,
		duplicate: detail, otherSpelling: root,
		lateLocation: late, lateAlias: root,
	}
	bulk := sources.WithAliases(aliases)
	aliases[first] = root
	delete(aliases, second)
	want := sources.WithAlias(first, detail).WithAlias(second, late).
		WithAlias(otherSpelling, root).WithAlias(duplicate, detail).
		WithAlias(lateLocation, late).WithAlias(lateAlias, root)
	if !reflect.DeepEqual(bulk, want) {
		t.Errorf("bulk aliases = %v, want sequential snapshot %v", bulk, want)
	}
	for _, key := range []values.Location{first, second, lateLocation} {
		if _, ok := sources.Get(key); ok {
			t.Errorf("original snapshot gained %v", key)
		}
	}
	if got, ok := sources.Get(duplicate); !ok || !reflect.DeepEqual(got, root) {
		t.Errorf("original alias = %v, %v, want original root", got, ok)
	}
}

func TestIncludeAliasResolvesLexicalReferences(t *testing.T) {
	rootLocation := values.NewLocation("file", "/one/root.mmd", "./one/./root.mmd")
	format := values.NewFormat("mermaid", values.Definition{})
	root := values.NewSource(rootLocation, format, nil)
	sources := values.NewSources(root, nil, nil)

	fixtures := []struct {
		name   string
		parent values.Location
		raw    string
	}{
		{"root", rootLocation, "./detail.mmd"},
		{"other-directory", values.NewLocation("file", "/two/root.mmd", "root.mmd"), "./detail.mmd"},
		{"other-kind", values.NewLocation("stream", rootLocation.Key(), "stdin"), "./detail.mmd"},
		{"other-spelling", rootLocation, "detail.mmd"},
		{"delimiter-in-parent", values.NewLocation("file", "/one/root.mmd:sub", "root.mmd:sub"), "detail.mmd"},
		{"delimiter-in-reference", rootLocation, "sub:detail.mmd"},
	}

	targets := make([]values.Location, len(fixtures))
	aliases := make([]values.Location, len(fixtures))
	for n, fixture := range fixtures {
		targets[n] = values.NewLocation("file", "/canonical/"+fixture.name+".mmd", fixture.raw)
		span := values.NewSpan(fixture.parent, values.Point{}, values.Point{})
		aliases[n] = values.IncludeAlias(values.NewInclude(fixture.raw, span))
		target := values.NewSource(targets[n], format, []byte(fixture.name))
		sources = sources.Put(target).WithAlias(aliases[n], target)
	}
	for n, fixture := range fixtures {
		alias := aliases[n]
		if alias.Kind() == fixture.parent.Kind() || alias.Origin() != fixture.raw {
			t.Errorf("%s: alias kind = %q, origin = %q", fixture.name, alias.Kind(), alias.Origin())
		}
		got, ok := sources.Get(alias)
		if !ok || got.Location() != targets[n] || string(got.Bytes()) != fixture.name {
			t.Errorf("%s: lookup = %v, %v, want %v", fixture.name, got, ok, targets[n])
		}
	}

	otherOrigin := values.NewLocation(rootLocation.Kind(), rootLocation.Key(), "../one/root.mmd")
	otherSpan := values.NewSpanWithOffsets(otherOrigin, values.Point{Y: 1}, values.Point{Y: 1}, 10, 22)
	if got := values.IncludeAlias(values.NewInclude(fixtures[0].raw, otherSpan)); got != aliases[0] {
		t.Errorf("alias changed with origin spelling or span coordinates: %v, want %v", got, aliases[0])
	}
	if got := sources.Root().Location(); got != rootLocation {
		t.Errorf("root provenance = %v, want %v", got, rootLocation)
	}
}

func TestGeometryAndClusterOwnCollections(t *testing.T) {
	ref := values.NewRef("pane", "canvas", values.Path{})
	rect := values.NewRect(values.Point{X: 2, Y: -3}, values.Size{Width: 4, Height: 5})
	bounds := map[values.Ref]values.Rect{ref: rect}
	point := values.Point{X: 1, Y: 2}
	offsets := map[values.Ref]values.Point{ref: point}
	geometry := values.NewGeometry(bounds, offsets)
	delete(bounds, ref)
	offsets[ref] = values.Point{}

	if got, ok := geometry.Bounds(ref); !ok || got != rect ||
		got.Center() != (values.Point{X: 4, Y: -1}) {
		t.Errorf("bounds = %v, %v, want original rectangle", got, ok)
	}
	if got, ok := geometry.Offset(ref); !ok || got != point {
		t.Errorf("offset = %v, %v, want %v", got, ok, point)
	}
	members := []values.Ref{ref}
	cluster := values.NewCluster(members, "outline")
	members[0] = values.Ref{}
	cluster.Members()[0] = values.Ref{}
	if got := cluster.Members()[0]; got != ref {
		t.Errorf("cluster member = %v, want %v", got, ref)
	}
}
