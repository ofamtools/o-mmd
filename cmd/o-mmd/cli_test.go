package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ofam.dev/oden"
)

func runCLI(t *testing.T, args ...string) (string, string, error) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	cli, err := newCLI("", args, oden.WithPath(""), oden.WithStdio(strings.NewReader(""), &stdout, &stderr))
	if err != nil {
		t.Fatal(err)
	}
	err = cli.Run(context.Background())
	return stdout.String(), stderr.String(), err
}

func TestCLIRenderSample(t *testing.T) {
	out, _, err := runCLI(t, "render", "--width", "100", "--height", "28")
	if err != nil {
		t.Fatalf("render failed: %v", err)
	}
	if !strings.Contains(out, "Storefront") || !strings.Contains(out, "Order Fulfillment") {
		t.Errorf("expected rendered boxes in stdout, got:\n%s", out)
	}
}

func TestCLIOutlineAndExport(t *testing.T) {
	out, _, err := runCLI(t, "outline")
	if err != nil {
		t.Fatalf("outline failed: %v", err)
	}
	var rows []map[string]any
	if err := json.Unmarshal([]byte(out), &rows); err != nil {
		t.Fatalf("outline output not valid JSON: %v\n%s", err, out)
	}
	if len(rows) < 5 {
		t.Errorf("expected multi-level outline rows, got %d", len(rows))
	}

	md, _, err := runCLI(t, "export", "--kind", "markdown")
	if err != nil {
		t.Fatalf("export markdown failed: %v", err)
	}
	if !strings.Contains(md, "```mermaid") || !strings.Contains(md, "Level 2:") {
		t.Errorf("unexpected markdown bundle:\n%s", md)
	}
}

func TestCLINodeEdgeZoomMutations(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "arch.mmd")
	initial, err := os.ReadFile("../../examples/c4-architecture.mmd")
	if err != nil {
		t.Fatalf("encode sample: %v", err)
	}
	if err := os.WriteFile(file, initial, 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}

	// check valid file
	if out, _, err := runCLI(t, "check", file); err != nil || !strings.Contains(out, `"ok": true`) {
		t.Fatalf("check failed: err=%v out=%s", err, out)
	}

	// node add -> node set -> edge connect -> zoom open -> check
	if _, _, err := runCLI(t, "node", "add", file, "--id", "billing", "--label", "Billing API", "--class", "biz"); err != nil {
		t.Fatalf("node add: %v", err)
	}
	if _, _, err := runCLI(t, "node", "set", file, "--id", "billing", "--key", "tech", "--value", "Go"); err != nil {
		t.Fatalf("node set: %v", err)
	}
	if out, _, err := runCLI(t, "node", "set", file, "--id", "billing", "--key", "tech"); err != nil || !strings.Contains(out, `"value": ""`) {
		t.Fatalf("node set without a value: %v\n%s", err, out)
	}
	if out, _, err := runCLI(t, "edge", "connect", file, "--from", "orders", "--to", "billing", "--label", "invoice"); err != nil || !strings.Contains(out, `"target": "e4"`) {
		t.Fatalf("edge connect: %v\n%s", err, out)
	}
	if _, _, err := runCLI(t, "zoom", "open", file, "--node", "billing"); err != nil {
		t.Fatalf("zoom open: %v", err)
	}

	listOut, _, err := runCLI(t, "node", "list", file)
	if err != nil {
		t.Fatalf("node list: %v", err)
	}
	if !strings.Contains(listOut, `"id": "billing"`) || !strings.Contains(listOut, `"Billing API"`) {
		t.Errorf("billing node missing from node list:\n%s", listOut)
	}

	edgeOut, _, err := runCLI(t, "edge", "list", file)
	if err != nil {
		t.Fatalf("edge list: %v", err)
	}
	if !strings.Contains(edgeOut, `"to": "billing"`) {
		t.Errorf("billing edge missing from edge list:\n%s", edgeOut)
	}
}

func TestCLISmokeFlag(t *testing.T) {
	out, _, err := runCLI(t, "--smoke")
	if err != nil {
		t.Fatalf("--smoke failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, "smoke: all checks passed") {
		t.Errorf("unexpected smoke output:\n%s", out)
	}
}

func TestCLIHelpAndUsage(t *testing.T) {
	out, stderr, err := runCLI(t, "node", "set", "--help")
	if err != nil || stderr != "" || !strings.Contains(out, "--value <string> (required): property value") {
		t.Fatalf("node set help: err=%v stderr=%q\n%s", err, stderr, out)
	}
	out, stderr, err = runCLI(t, "node", "set", "--id", "billing", "--key", "tech")
	const usage = "usage: o-mmd-node set FILE --id ID --key KEY --value VALUE [--path a/b]\n"
	if oden.ExitCode(err) != 2 || err.Error() != "exit status 2" || out != "" || stderr != usage {
		t.Fatalf("node set usage: err=%v stdout=%q stderr=%q", err, out, stderr)
	}
	out, stderr, err = runCLI(t, "version")
	if err != nil || stderr != "" || out != "o-mmd "+Version+" (commit "+Commit+", built "+Date+")\n" {
		t.Fatalf("version: err=%v stdout=%q stderr=%q", err, out, stderr)
	}
}

func TestCLICheckReportsRecoverableParseErrors(t *testing.T) {
	file := filepath.Join(t.TempDir(), "broken.ommd")
	if err := os.WriteFile(file, []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, stderr, err := runCLI(t, "check", file)
	if oden.ExitCode(err) != 1 || err.Error() != "exit status 1" || stderr != "" ||
		!strings.Contains(out, `"ok": false`) || !strings.Contains(out, `"parseDiagnostics": [`) {
		t.Fatalf("check parse failure: err=%v stdout=%q stderr=%q", err, out, stderr)
	}
	out, stderr, err = runCLI(t, "outline", file)
	if err == nil || !strings.HasPrefix(err.Error(), "parse "+file+" L") || out != "" || stderr != "" {
		t.Fatalf("outline parse failure: err=%v stdout=%q stderr=%q", err, out, stderr)
	}
}

func TestCLIExportStreamsAndByteCount(t *testing.T) {
	destination := filepath.Join(t.TempDir(), "nested", "out.mmd")
	out, stderr, err := runCLI(t, "export", "--output", destination)
	if err != nil || stderr != "" {
		t.Fatalf("file export: err=%v stderr=%q", err, stderr)
	}
	var response struct {
		OK    bool
		Kind  string
		Path  string
		Bytes int
	}
	if err := json.Unmarshal([]byte(out), &response); err != nil {
		t.Fatalf("file export response: %v\n%s", err, out)
	}
	data, err := os.ReadFile(destination)
	if err != nil {
		t.Fatal(err)
	}
	if !response.OK || response.Kind != "level" || response.Path != destination || response.Bytes != len(data) {
		t.Fatalf("file export response: %s", out)
	}
	out, stderr, err = runCLI(t, "export", "--output", "-")
	if err != nil || stderr != "" || out != string(data) {
		t.Fatalf("stdout export: err=%v stderr=%q\n%s", err, stderr, out)
	}
	cli, err := newCLI("", []string{"export"}, oden.WithPath(""), oden.WithStdio(strings.NewReader(""), closedOutput{}, io.Discard))
	if err != nil {
		t.Fatal(err)
	}
	if err := cli.Run(context.Background()); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("stdout write error = %v, want %v", err, io.ErrClosedPipe)
	}
}

func TestCLIImageExportReport(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	const renderer = `#!/bin/sh
[ "$1" = svg ] && [ "$2" = --input ] && [ "$3" = - ] && [ "$4" = --output ] &&
[ "$6" = --theme ] && [ "$7" = passed-theme ] && [ "$8" = --force ] || exit 3
while IFS= read -r line; do :; done
printf '<svg/>' > "$5"
`
	if err := os.WriteFile(filepath.Join(dir, "o-mermaid"), []byte(renderer), 0o755); err != nil {
		t.Fatal(err)
	}
	destination := filepath.Join(dir, "diagram<&>.svg")
	out, stderr, err := runCLI(t, "export", "--kind", " SVG ", "--output", destination, "--theme", " passed-theme ")
	want := "{\n  \"Path\": \"" + destination + "\",\n  \"Format\": \"svg\",\n  \"Bytes\": 6\n}\n"
	if err != nil || stderr != "" || out != want {
		t.Fatalf("image export: err=%v stdout=%q stderr=%q", err, out, stderr)
	}
	data, err := os.ReadFile(destination)
	if err != nil || string(data) != "<svg/>" {
		t.Fatalf("image file: err=%v data=%q", err, data)
	}
	out, stderr, err = runCLI(t, "export", "--kind", "svg", "--path", "missing")
	if err == nil || err.Error() != "--output PATH is required for svg export" || out != "" || stderr != "" {
		t.Fatalf("image destination check: err=%v stdout=%q stderr=%q", err, out, stderr)
	}
}

type closedOutput struct{}

func (closedOutput) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

func TestCLIExternalCommandStreamsAndExit(t *testing.T) {
	dir := t.TempDir()
	script := "#!/bin/sh\nread -r input\nprintf '%s\\n' \"$1:$input:$ODEN_PARENT:$ODEN_ROOT\"\nprintf '%s\\n' 'extension stderr' >&2\nexit 17\n"
	if err := os.WriteFile(filepath.Join(dir, "o-mmd-example"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	cli, err := newCLI("", []string{"example", "argv"}, oden.WithPath(dir), oden.WithEnv([]string{}), oden.WithStdio(strings.NewReader("stdin\n"), &stdout, &stderr))
	if err != nil {
		t.Fatal(err)
	}
	err = cli.Run(context.Background())
	if oden.ExitCode(err) != 17 || err.Error() != "exit status 17" || stdout.String() != "argv:stdin:o-mmd:o-mmd\n" || stderr.String() != "extension stderr\n" {
		t.Fatalf("extension: err=%v stdout=%q stderr=%q", err, &stdout, &stderr)
	}
}
