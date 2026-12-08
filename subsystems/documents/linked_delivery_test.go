package documents

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ofam.dev/o-mmd/subsystems/diagrams"
	"ofam.dev/o-mmd/subsystems/formats"
	"ofam.dev/o-mmd/subsystems/values"
)

func TestLinkedAndExportedOutputs(t *testing.T) {
	t.Run("canonical linked source identity", testLinkedSources)
	t.Run("plain and external delivery use the pure plan", testExportedOutputs)
}

func testLinkedSources(t *testing.T) {
	dir := fixtureDir(t)
	root := filepath.Join(dir, "root.mmd")
	child := filepath.Join(dir, "real", "child.mmd")
	leaf := filepath.Join(dir, "real", "leaf.mmd")
	other := filepath.Join(dir, "other", "leaf.mmd")
	putFile(t, root, "flowchart TD\n a[A]\n b[B]\n%% @zoom-file a alias.mmd\n%% @zoom-file b real/child.mmd\n")
	putFile(t, child, "flowchart TD\n local[Local]\n other[Other]\n%% @zoom-file local leaf.mmd\n%% @zoom-file other hop/../leaf.mmd\n")
	putFile(t, leaf, "flowchart TD\n leaf[Canonical parent]\n")
	putFile(t, other, "flowchart TD\n leaf[Symlink traversal]\n")
	if err := os.Mkdir(filepath.Join(dir, "other", "deep"), 0o755); err != nil {
		t.Fatal(err)
	}
	makeLink(t, child, filepath.Join(dir, "alias.mmd"))
	makeLink(t, filepath.Join(dir, "other", "deep"), filepath.Join(dir, "real", "hop"))
	makeLink(t, root, filepath.Join(dir, "back.mmd"))

	core := newEngine(directory(dir))
	counts := &countingReads{filePort: core.files, counts: make(map[string]int)}
	core.files = counts
	docs := &Documents{core: core}
	buffer := openBuffer(t, docs, file(root))
	revision := buffer.Snapshot()
	if diagnostics := revision.Diagnostics(); len(diagnostics) != 0 {
		t.Fatalf("linked parse diagnostics: %v", diagnostics)
	}
	for _, branch := range []string{"a", "b"} {
		assertLinkedLabel(t, revision, diagrams.Path(branch, "local"), "Canonical parent")
		assertLinkedLabel(t, revision, diagrams.Path(branch, "other"), "Symlink traversal")
	}
	for _, path := range []string{root, child, leaf, other} {
		if counts.counts[path] != 1 {
			t.Fatalf("canonical loads for %s = %d, want 1", path, counts.counts[path])
		}
	}

	putFile(t, leaf, "flowchart TD\n leaf[Original]\n%% @zoom-file leaf ../back.mmd\n")
	invalid, err := buffer.EditSource(revision.Source())
	if err != nil {
		t.Fatal(err)
	}
	diagnostics := invalid.Diagnostics()
	if len(diagnostics) != 1 {
		t.Fatalf("cycle diagnostics count = %d, want 1", len(diagnostics))
	}
	diagnostic := diagnostics[0]
	if diagnostic.Span().Location().Key() != leaf || diagnostic.Span().Start().Y != 3 ||
		diagnostic.Message() != "zoom-file cycle detected: \"../back.mmd\"" {
		t.Fatalf("cycle lost canonical attribution or the original link: %s at %v", diagnostic.Message(), diagnostic.Span())
	}
	assertLinkedLabel(t, invalid, diagrams.Path("a", "local"), "Canonical parent")
}

func testExportedOutputs(t *testing.T) {
	dir := fixtureDir(t)
	var stdout bytes.Buffer
	docs := NewWithStreams(directory(dir), strings.NewReader(initialMermaid), &stdout)
	buffer := openBuffer(t, docs, values.NewLocation("stdin", "-", ""))
	id := buffer.Snapshot().ID()
	target := exportTarget("level", "stream", values.NewLocation("stdout", "-", ""))
	plan, err := formats.Project(buffer.Snapshot().Diagram(), target)
	if err != nil {
		t.Fatal(err)
	}
	delivered, err := docs.Export(buffer, target)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(stdout.Bytes(), plan.Bytes()) || delivered.ByteCount() != int64(len(plan.Bytes())) {
		t.Fatal("stdout bytes did not match the pure export plan")
	}

	bin := filepath.Join(dir, "o-mermaid")
	enum := filepath.Join(dir, "argv")
	t.Setenv("PATH", dir)
	t.Setenv("O_MMD_TEST_ARGV", enum)
	putRenderer(t, bin, `printf '%s\n' "$@" > "$O_MMD_TEST_ARGV"
/bin/cat > "$5"`)
	out := filepath.Join(dir, "target ; literal.svg")
	image := exportTarget("svg", "o-mermaid", file(out))
	delivered, err = docs.Export(buffer, image)
	if err != nil {
		t.Fatal(err)
	}
	assertFile(t, out, plan.Bytes())
	if delivered.Location() != file(out) || delivered.Format().Key() != "svg" || delivered.ByteCount() != int64(len(plan.Bytes())) {
		t.Fatalf("incorrect export metadata: %v", delivered)
	}
	verifyRenderArgs(t, enum, out)
	assertNoTemporaryFiles(t, dir)

	putRenderer(t, bin, `printf 'incomplete' > "$5"
printf 'render broke\n' >&2
exit 7`)
	if _, err := docs.Export(buffer, image); err == nil || !strings.Contains(err.Error(), "o-mermaid svg failed: exit status 7: render broke") {
		t.Fatalf("renderer diagnostic: %v", err)
	}
	assertFile(t, out, plan.Bytes())
	assertNoTemporaryFiles(t, dir)

	putRenderer(t, bin, "exit 0")
	if _, err := docs.Export(buffer, image); err == nil || !strings.Contains(err.Error(), "stat exported output") {
		t.Fatalf("successful process without a file: %v", err)
	}
	assertFile(t, out, plan.Bytes())
	assertNoTemporaryFiles(t, dir)
	if buffer.Snapshot().ID() != id {
		t.Fatal("export changed document state")
	}
}

type countingReads struct {
	filePort
	counts map[string]int
}

func (p *countingReads) Read(location values.Location) ([]byte, error) {
	p.counts[location.Key()]++
	return p.filePort.Read(location)
}

func makeLink(t *testing.T, target, path string) {
	t.Helper()
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
}

func assertLinkedLabel(t *testing.T, revision Revision, path values.Path, expected string) {
	t.Helper()
	ref := values.NewRef("node", "leaf", path)
	node, ok := diagrams.Inspect(revision.Diagram(), ref)
	if !ok || node.Label() != expected {
		t.Fatalf("linked label at %s = %q (found %v), want %q", path, node.Label(), ok, expected)
	}
}

func putRenderer(t *testing.T, path, body string) {
	t.Helper()
	putFile(t, path, "#!/bin/sh\n"+body+"\n")
	if err := os.Chmod(path, 0o755); err != nil {
		t.Fatal(err)
	}
}

func verifyRenderArgs(t *testing.T, log, output string) {
	t.Helper()
	content, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	args := strings.Split(strings.TrimSpace(string(content)), "\n")
	if len(args) != 8 || strings.Join(args[:4], " ") != "svg --input - --output" ||
		strings.Join(args[5:], " ") != "--theme quiet --force" || filepath.Base(args[4]) != filepath.Base(output) ||
		filepath.Dir(filepath.Dir(args[4])) != filepath.Dir(output) {
		t.Fatalf("unexpected renderer argv: %q", args)
	}
}

func exportTarget(kind, driver string, destination values.Location) values.Export {
	formatDefinition, _ := fixtureGrammar().Get(values.NewRef("format", "mmd", values.Path{}))
	format := values.NewFormat("mmd", formatDefinition)
	entry := definition("delivery", kind, props("projection", "level", "driver", driver,
		"format", format, "theme", " quiet ", "grammar", fixtureGrammar()))
	return values.NewExport(driver, values.Path{}, destination, entry)
}
