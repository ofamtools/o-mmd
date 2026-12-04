package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ofam.dev/o-mmd/codec"
	"ofam.dev/o-mmd/domain"
	"ofam.dev/oden"
)

func runCLI(t *testing.T, args ...string) (string, string, error) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	cli := newCLI(args, oden.WithStdio(strings.NewReader(""), &stdout, &stderr))
	err := cli.Run(context.Background())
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
	initial, err := codec.Mermaid().Encode(domain.SampleC4(), codec.DefaultEncodeOptions())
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
	if _, _, err := runCLI(t, "edge", "connect", file, "--from", "orders", "--to", "billing", "--label", "invoice"); err != nil {
		t.Fatalf("edge connect: %v", err)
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
