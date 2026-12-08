package documents

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ofam.dev/o-mmd/subsystems/diagrams"
	"ofam.dev/o-mmd/subsystems/values"
)

const initialMermaid = "flowchart TD\n  a[Alpha]\n"

func TestDocumentLifecycle(t *testing.T) {
	t.Run("draft history and persisted bytes", testDraftHistory)
	t.Run("failed save and in-flight snapshot", testSaveSnapshot)
	t.Run("streams and missing live file", testDocumentStreams)
}

func testDraftHistory(t *testing.T) {
	dir := fixtureDir(t)
	documents := New(directory(dir))
	location := file(filepath.Join(dir, "graph.mmd"))
	putFile(t, location.Key(), initialMermaid)
	buffer := openBuffer(t, documents, location)
	if err := documents.Save(buffer, location); err != nil {
		t.Fatal(err)
	}
	original := buffer.Snapshot()
	if buffer.Dirty() || buffer.CanUndo() || buffer.CanRedo() {
		t.Fatal("saved initial revision should be clean with empty history")
	}
	assertLabel(t, original, "a", "Alpha")

	edited, err := buffer.Apply(nodeEdit("a", "label", "Beta"))
	if err != nil {
		t.Fatal(err)
	}
	assertLabel(t, edited, "a", "Beta")
	if !buffer.Dirty() || !buffer.CanUndo() || !bytes.Equal(edited.Source().Bytes(), edited.Writable().Bytes()) {
		t.Fatal("visual edit should publish canonical source and make history dirty")
	}
	undone, ok := buffer.Undo()
	if !ok || buffer.Dirty() || !buffer.CanRedo() || undone.ID().ID() <= edited.ID().ID() {
		t.Fatal("undo should recover the saved bytes with a fresh publication ID")
	}
	changedSpacing := append([]byte("%% formatting only\n"), undone.Source().Bytes()...)
	noOp, err := buffer.EditSource(draft(changedSpacing))
	if err != nil {
		t.Fatal(err)
	}
	if buffer.Dirty() || buffer.CanUndo() || !buffer.CanRedo() || !bytes.Equal(noOp.Source().Bytes(), changedSpacing) {
		t.Fatal("a canonical no-op should keep the exact draft and existing redo branch")
	}

	raw := []byte("flowchart TD\r\nsubgraph pending\r\n  b[Broken]\r\n")
	invalid, err := buffer.EditSource(draft(raw))
	if err != nil {
		t.Fatal(err)
	}
	assertLabel(t, invalid, "a", "Alpha")
	if len(invalid.Diagnostics()) == 0 || !buffer.CanRedo() || buffer.CanUndo() || !buffer.Dirty() {
		t.Fatal("invalid draft should keep the graph and redo branch")
	}
	if !bytes.Equal(invalid.Source().Bytes(), raw) || !bytes.Equal(invalid.Writable().Bytes(), raw) {
		t.Fatal("invalid draft should be writable byte for byte")
	}
	if err := documents.Save(buffer, values.Location{}); err != nil {
		t.Fatal(err)
	}
	assertFile(t, location.Key(), raw)
	if buffer.Dirty() {
		t.Fatal("successfully persisted invalid draft should be clean")
	}
	redone, ok := buffer.Redo()
	if !ok || len(redone.Diagnostics()) != 0 || !buffer.Dirty() {
		t.Fatal("redo should replace the invalid draft with canonical text")
	}
	assertLabel(t, redone, "a", "Beta")
	assertLabel(t, original, "a", "Alpha")
	if !bytes.Equal(redone.Source().Bytes(), edited.Source().Bytes()) {
		t.Fatal("redo did not regenerate the same canonical bytes")
	}

	renamed, err := buffer.Apply(nodeEdit("a", "id", "renamed"))
	if err != nil {
		t.Fatal(err)
	}
	if renamed.Transfer().Ref(nodeRef("a")).ID() != "renamed" {
		t.Fatal("visual rename did not publish its identity transfer")
	}
	assertLabel(t, renamed, "renamed", "Beta")
}

func testSaveSnapshot(t *testing.T) {
	dir := fixtureDir(t)
	documents := New(directory(dir))
	location := file(filepath.Join(dir, "graph.mmd"))
	putFile(t, location.Key(), initialMermaid)
	buffer := openBuffer(t, documents, location)

	blocked := filepath.Join(dir, "blocked")
	if err := os.Mkdir(blocked, 0o755); err != nil {
		t.Fatal(err)
	}
	initial := buffer.Snapshot()
	dirty := buffer.Dirty()
	if err := documents.Save(buffer, file(blocked)); err == nil {
		t.Fatal("saving over a directory succeeded")
	}
	if buffer.Snapshot().ID() != initial.ID() || buffer.Snapshot().Location() != location || buffer.Dirty() != dirty {
		t.Fatal("failed save changed the publication, destination or savepoint")
	}
	assertFile(t, location.Key(), []byte(initialMermaid))
	assertNoTemporaryFiles(t, dir)

	port := &blockedWrite{filePort: documents.core.files, started: make(chan []byte, 1), resume: make(chan struct{})}
	inFlight := &Documents{core: &engine{files: port}}
	destination := file(filepath.Join(dir, "save-as.mmd"))
	saved := make(chan error, 1)
	go func() { saved <- inFlight.Save(buffer, destination) }()
	var frozen []byte
	select {
	case frozen = <-port.started:
	case err := <-saved:
		t.Fatalf("save did not reach injected write: %v", err)
	}
	edit, editErr := buffer.Apply(nodeEdit("a", "label", "Newer"))
	close(port.resume)
	if err := <-saved; err != nil {
		t.Fatal(err)
	}
	if editErr != nil {
		t.Fatal(editErr)
	}
	assertFile(t, destination.Key(), frozen)
	if buffer.Snapshot().Location() != destination || !buffer.Dirty() {
		t.Fatal("successful save-as should retain dirty status for a newer draft")
	}
	if err := os.Chmod(destination.Key(), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := documents.Save(buffer, values.Location{}); err != nil {
		t.Fatal(err)
	}
	assertFile(t, destination.Key(), edit.Writable().Bytes())
	info, err := os.Stat(destination.Key())
	if err != nil || info.Mode().Perm() != 0o640 || buffer.Dirty() {
		t.Fatalf("successful retry must retain mode and clear dirty: %v, %v", info, err)
	}
	assertNoTemporaryFiles(t, dir)
}

func testDocumentStreams(t *testing.T) {
	dir := fixtureDir(t)
	var stdout bytes.Buffer
	docs := NewWithStreams(directory(dir), strings.NewReader(initialMermaid), &stdout)
	buffer := openBuffer(t, docs, values.NewLocation("stdin", "-", ""))
	old := buffer.Snapshot()
	short := NewWithStreams(directory(dir), nil, shortWriter{})
	destination := values.NewLocation("stdout", "-", "")
	if err := short.Save(buffer, destination); !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("short stdout write: %v", err)
	}
	if buffer.Snapshot().Location() != old.Location() {
		t.Fatal("short write adopted unconfirmed destination")
	}
	if err := docs.Save(buffer, destination); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(stdout.Bytes(), old.Writable().Bytes()) || buffer.Dirty() {
		t.Fatal("successful stdout save did not deliver/confirm exact bytes")
	}

	missing := filepath.Join(dir, "new.ommd")
	if _, err := docs.Open(file(missing), fixtureGrammar()); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("ordinary file open must report missing input: %v", err)
	}
	scratch := openBuffer(t, docs, values.NewLocation("scratch", missing, ""))
	revision := scratch.Snapshot()
	if revision.Location() != file(missing) || revision.Format().Key() != "ommd" || !revision.Diagram().Root().Empty() {
		t.Fatal("live scratch did not retain the inferred format and future destination")
	}
	if err := docs.Save(scratch, values.Location{}); err != nil {
		t.Fatal(err)
	}
	assertFile(t, missing, revision.Writable().Bytes())

	broken := file(filepath.Join(dir, "broken.ommd"))
	putFile(t, broken.Key(), "{ malformed")
	bad := openBuffer(t, docs, broken).Snapshot()
	if len(bad.Diagnostics()) == 0 || string(bad.Writable().Bytes()) != "{ malformed" {
		t.Fatal("recoverable malformed OMMD did not keep its diagnostics and exact input")
	}
}

type blockedWrite struct {
	filePort
	started chan []byte
	resume  chan struct{}
}

func (p *blockedWrite) Write(location values.Location, content []byte) error {
	p.started <- content
	<-p.resume
	return p.filePort.Write(location, content)
}

type shortWriter struct{}

func (shortWriter) Write(content []byte) (int, error) { return len(content) - 1, nil }

func fixtureGrammar() values.Definitions {
	return values.NewDefinitions([]values.Definition{
		definition("format", "mmd", props("codec", "mmd", "extensions", []string{".mmd", ".mermaid"}, "default", true)),
		definition("format", "ommd", props("codec", "ommd", "extensions", []string{".ommd", ".json"})),
		definition("shape", "rect", props("open", "[", "close", "]")),
		definition("dialect", "flowchart", props("header", "flowchart", "aliases", []string{"flowchart", "graph"}, "directions", []string{"TD", "LR"}, "defaultDirection", "TD")),
		definition("directive", "zoom-file", props("token", "@zoom-file", "handler", "zoom-file")),
		definition("sample", "empty", props("dialect", "flowchart", "direction", "TD", "root", map[string]any{})),
	})
}

func definition(kind, id string, properties []values.Property) values.Definition {
	return values.NewDefinition(values.NewRef(kind, id, values.Path{}), properties)
}

func props(pairs ...any) []values.Property {
	out := make([]values.Property, 0, len(pairs)/2)
	for i := 0; i < len(pairs); i += 2 {
		out = append(out, values.NewProperty(pairs[i].(string), pairs[i+1], ""))
	}
	return out
}

func directory(path string) values.Location { return values.NewLocation("directory", path, "") }
func file(path string) values.Location      { return values.NewLocation("file", path, filepath.Dir(path)) }
func draft(raw []byte) values.Source {
	return values.NewSource(values.Location{}, values.Format{}, raw)
}
func nodeRef(id string) values.Ref { return values.NewRef("node", id, values.Path{}) }

func nodeEdit(id, key, value string) values.Change {
	return values.NewChange("edit", nodeRef(id), props(key, value))
}

func openBuffer(t *testing.T, documents *Documents, location values.Location) *Buffer {
	t.Helper()
	buffer, err := documents.Open(location, fixtureGrammar())
	if err != nil {
		t.Fatal(err)
	}
	return buffer
}

func assertLabel(t *testing.T, revision Revision, id, label string) {
	t.Helper()
	node, found := diagrams.Inspect(revision.Diagram(), nodeRef(id))
	if !found || node.Label() != label {
		t.Fatalf("node %s label = %q (present %v), want %q", id, node.Label(), found, label)
	}
}

func fixtureDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func putFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func assertFile(t *testing.T, path string, expected []byte) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(got, expected) {
		t.Fatalf("file %s = %q, err %v, want %q", path, got, err, expected)
	}
}

func assertNoTemporaryFiles(t *testing.T, dir string) {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(dir, ".o-mmd-*"))
	if err != nil || len(files) != 0 {
		t.Fatalf("staged file leak: %v, %v", files, err)
	}
}
