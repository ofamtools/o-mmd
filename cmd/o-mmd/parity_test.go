package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestCLIOutputParity(t *testing.T) {
	renderOut, stderr, err := runCLI(t, "render", "--width", "80", "--height", "24")
	if err != nil || stderr != "" || !strings.Contains(renderOut, "Storefront") {
		t.Fatalf("render parity: err=%v stderr=%q\n%s", err, stderr, renderOut)
	}

	outlineJSON, stderr, err := runCLI(t, "outline", "--format", "json")
	if err != nil || stderr != "" {
		t.Fatalf("outline json: err=%v stderr=%q", err, stderr)
	}
	var outlineRows []map[string]any
	if err := json.Unmarshal([]byte(outlineJSON), &outlineRows); err != nil || len(outlineRows) == 0 {
		t.Fatalf("outline json decode: err=%v rows=%d", err, len(outlineRows))
	}
	outlineTable, stderr, err := runCLI(t, "outline", "--format", "table")
	if err != nil || stderr != "" || !strings.Contains(outlineTable, "orders") {
		t.Fatalf("outline table: err=%v stderr=%q\n%s", err, stderr, outlineTable)
	}

	nodeJSON, stderr, err := runCLI(t, "node", "list", "--format", "json")
	if err != nil || stderr != "" {
		t.Fatalf("node list json: err=%v stderr=%q", err, stderr)
	}
	var nodes []map[string]any
	if err := json.Unmarshal([]byte(nodeJSON), &nodes); err != nil || len(nodes) == 0 {
		t.Fatalf("node list decode: err=%v nodes=%d", err, len(nodes))
	}
	edgeJSON, stderr, err := runCLI(t, "edge", "list", "--format", "json")
	if err != nil || stderr != "" {
		t.Fatalf("edge list json: err=%v stderr=%q", err, stderr)
	}
	var edges []map[string]any
	if err := json.Unmarshal([]byte(edgeJSON), &edges); err != nil || len(edges) == 0 {
		t.Fatalf("edge list decode: err=%v edges=%d", err, len(edges))
	}

	checkJSON, stderr, err := runCLI(t, "check", "../../examples/c4-architecture.mmd", "--format", "json")
	if err != nil || stderr != "" || !strings.Contains(checkJSON, `"ok": true`) {
		t.Fatalf("check parity: err=%v stderr=%q\n%s", err, stderr, checkJSON)
	}
}
