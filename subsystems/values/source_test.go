package values_test

import (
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
