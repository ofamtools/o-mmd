package codec_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ofam.dev/o-mmd/codec"
	"ofam.dev/o-mmd/domain"
)

func TestCodecLookupAndOptions(t *testing.T) {
	if got := codec.Mermaid().Format(); got != "mmd" {
		t.Fatalf("Mermaid().Format() = %q, want %q", got, "mmd")
	}
	if got := codec.OMMD().Format(); got != "ommd" {
		t.Fatalf("OMMD().Format() = %q, want %q", got, "ommd")
	}

	pathCases := []struct {
		path string
		want string
	}{
		{"diagram.mmd", "mmd"},
		{"diagram.mermaid", "mmd"},
		{"diagram.txt", "mmd"},
		{"diagram.ommd", "ommd"},
		{"diagram.json", "ommd"},
		{"diagram.JSONC", "ommd"},
	}
	for _, tc := range pathCases {
		if got := codec.ForPath(tc.path).Format(); got != tc.want {
			t.Errorf("ForPath(%q).Format() = %q, want %q", tc.path, got, tc.want)
		}
	}

	formatCases := []struct {
		format string
		want   string
		ok     bool
	}{
		{"mmd", "mmd", true},
		{".mermaid", "mmd", true},
		{"ommd", "ommd", true},
		{"jsonc", "ommd", true},
		{"yaml", "", false},
	}
	for _, tc := range formatCases {
		c, ok := codec.ForFormat(tc.format)
		if ok != tc.ok {
			t.Errorf("ForFormat(%q) ok = %v, want %v", tc.format, ok, tc.ok)
			continue
		}
		if ok && c.Format() != tc.want {
			t.Errorf("ForFormat(%q).Format() = %q, want %q", tc.format, c.Format(), tc.want)
		}
	}

	opts := codec.DefaultEncodeOptions()
	if !opts.IncludeZoomDirectives || !opts.IncludeClassDefs {
		t.Fatalf("DefaultEncodeOptions() = %+v, want both true", opts)
	}
}

func TestParseResultDefensiveCopies(t *testing.T) {
	src := []byte("flowchart TB\n  A[Hello]\n")
	res := codec.Mermaid().Decode(src, codec.DecodeOptions{})
	if !res.OK() {
		t.Fatalf("expected OK result, got errors: %+v", res.Errors())
	}
	if res.Format() != "mmd" {
		t.Fatalf("Format() = %q, want mmd", res.Format())
	}
	if res.Diagram().Direction() != domain.DirTD {
		t.Fatalf("TB direction should normalize to TD, got %q", res.Diagram().Direction())
	}

	// Mutating input or returned Source() must not affect stored provenance.
	src[0] = 'X'
	gotSrc := res.Source()
	if !strings.HasPrefix(string(gotSrc), "flowchart TB") {
		t.Fatalf("Source() mutated by caller input edit: %q", string(gotSrc))
	}
	gotSrc[0] = 'Y'
	if !strings.HasPrefix(string(res.Source()), "flowchart TB") {
		t.Fatalf("Source() mutated by caller slice edit: %q", string(res.Source()))
	}

	// Mutating returned Diagnostics() must not affect internal slice.
	bad := codec.Mermaid().Decode([]byte("flowchart NOPE\n  A[unclosed\n"), codec.DecodeOptions{})
	if bad.OK() {
		t.Fatalf("expected OK() == false for invalid input")
	}
	diags := bad.Diagnostics()
	if len(diags) < 2 {
		t.Fatalf("expected >= 2 diagnostics, got %+v", diags)
	}
	origMsg := diags[0].Message
	diags[0].Message = "mutated"
	if bad.Diagnostics()[0].Message != origMsg {
		t.Fatalf("Diagnostics() did not return defensive copy")
	}
}

func TestMermaidParseAllShapesEdgesSubgraphAndClasses(t *testing.T) {
	src := `graph TB
  nRect["Rect [1]"]:::app
  nRound(Rounded Label)
  nStad(["Stadium (Data)"])
  nDiam{"Decision?"}
  nCyl[("Postgres DB")]
  nSub[["Subroutine"]]
  nCirc(("Circle"))
  nHex{{"Hexagon"}}

  subgraph core ["Core Pipeline"]
    direction LR
    S1["Ingest"] --> S2["Transform"] --> S3["Emit"]
  end

  nRect -->|pipe arrow| nRound
  nRound -- inline arrow --> nStad
  nStad -. inline dotted .-> nDiam
  nDiam == inline thick ==> nCyl
  nCyl ---|open link| nSub
  nSub <-->|both ways| nCirc
  nCirc -.->|pipe dotted| nHex
  nHex ==>|pipe thick| S1

  classDef app fill:#1e3a8a,stroke:#60a5fa,stroke-width:2px,color:#ffffff
  classDef biz fill:#fef3c7,stroke:#d97706,stroke-width:2px,stroke-dasharray:5 5,color:#78350f
  class nRound,nDiam biz
`
	res := codec.Mermaid().Decode([]byte(src), codec.DecodeOptions{})
	if !res.OK() {
		t.Fatalf("unexpected parse errors: %+v", res.Errors())
	}

	d := res.Diagram()
	if d.Direction() != domain.DirTD {
		t.Fatalf("Direction() = %q, want TD", d.Direction())
	}
	root := d.Root()

	wantShapes := map[string]struct {
		shape string
		label string
		class string
	}{
		"nRect":  {"rect", "Rect [1]", "app"},
		"nRound": {"rounded", "Rounded Label", "biz"},
		"nStad":  {"stadium", "Stadium (Data)", ""},
		"nDiam":  {"diamond", "Decision?", "biz"},
		"nCyl":   {"cylinder", "Postgres DB", ""},
		"nSub":   {"subroutine", "Subroutine", ""},
		"nCirc":  {"circle", "Circle", ""},
		"nHex":   {"hexagon", "Hexagon", ""},
	}
	for id, want := range wantShapes {
		n, ok := root.Node(id)
		if !ok {
			t.Fatalf("missing node %q", id)
		}
		if n.Shape() != want.shape {
			t.Errorf("node %q shape = %q, want %q", id, n.Shape(), want.shape)
		}
		if n.Label() != want.label {
			t.Errorf("node %q label = %q, want %q", id, n.Label(), want.label)
		}
		if n.Class() != want.class {
			t.Errorf("node %q class = %q, want %q", id, n.Class(), want.class)
		}
	}

	// Subgraph check.
	grp, ok := root.Group("core")
	if !ok {
		t.Fatalf("missing subgraph 'core'")
	}
	if grp.Label() != "Core Pipeline" || grp.Direction() != domain.DirLR {
		t.Errorf("subgraph core = (%q, %q), want (Core Pipeline, LR)", grp.Label(), grp.Direction())
	}
	for _, member := range []string{"S1", "S2", "S3"} {
		if !grp.Contains(member) {
			t.Errorf("subgraph core missing member %q", member)
		}
	}

	// Edge check (2 chained inside subgraph + 8 cross-edges = 10 total).
	edges := root.Edges()
	if len(edges) != 10 {
		t.Fatalf("edge count = %d, want 10", len(edges))
	}
	wantEdgeKinds := []struct {
		from, to, kind, label string
	}{
		{"S1", "S2", "arrow", ""},
		{"S2", "S3", "arrow", ""},
		{"nRect", "nRound", "arrow", "pipe arrow"},
		{"nRound", "nStad", "arrow", "inline arrow"},
		{"nStad", "nDiam", "dotted", "inline dotted"},
		{"nDiam", "nCyl", "thick", "inline thick"},
		{"nCyl", "nSub", "open", "open link"},
		{"nSub", "nCirc", "bidirectional", "both ways"},
		{"nCirc", "nHex", "dotted", "pipe dotted"},
		{"nHex", "S1", "thick", "pipe thick"},
	}
	for i, want := range wantEdgeKinds {
		e := edges[i]
		if e.FromID() != want.from || e.ToID() != want.to || e.Kind() != want.kind || e.Label() != want.label {
			t.Errorf("edge[%d] = (%s -> %s, %s, %q), want (%s -> %s, %s, %q)",
				i, e.FromID(), e.ToID(), e.Kind(), e.Label(), want.from, want.to, want.kind, want.label)
		}
	}

	// classDef check.
	biz, ok := d.Class("biz")
	if !ok {
		t.Fatalf("missing classDef 'biz'")
	}
	if biz.Fill != "#fef3c7" || biz.DashArray != "5 5" || biz.Color != "#78350f" {
		t.Errorf("classDef biz = %+v", biz)
	}
}

func TestMermaidRoundTripThreeLevelZoomAndProps(t *testing.T) {
	src := `flowchart TD
  user["User"]:::app
  engine["Rules Engine"]:::biz
  db[("Database")]:::dat
  user -->|request| engine
  engine -->|query| db
  classDef app fill:#1e3a8a,stroke:#60a5fa,stroke-width:2px,color:#ffffff
  classDef biz fill:#fef3c7,stroke:#d97706,stroke-width:2px,stroke-dasharray:5 5,color:#78350f
  classDef dat fill:#ecfdf5,stroke:#10b981,stroke-width:2px,color:#064e3b
%% @prop engine c4Role=container offsetX=4 tech="Go 1.26"
%% @zoom-begin engine
%% flowchart LR
%%   parser["Parser"]:::app
%%   eval["Evaluator"]:::biz
%%   parser -->|AST| eval
%%   %% @prop eval note="Executes \"rules\" fast"
%%   %% @zoom-begin eval
%%   %% flowchart TD
%%   %%   ast["AST Walker"]
%%   %%   vm["Bytecode VM"]
%%   %%   ast -->|ops| vm
%%   %%   %% @zoom-begin vm
%%   %%   %% flowchart LR
%%   %%   %%   stack["Stack"] --> reg["Registers"]
%%   %%   %% @zoom-end vm
%%   %% @zoom-end eval
%% @zoom-end engine
`
	res1 := codec.Mermaid().Decode([]byte(src), codec.DecodeOptions{})
	if !res1.OK() {
		t.Fatalf("first decode errors: %+v", res1.Errors())
	}

	d1 := res1.Diagram()
	engNode, ok := d1.Root().Node("engine")
	if !ok {
		t.Fatalf("missing root node engine")
	}
	if tech, ok := engNode.Prop("tech"); !ok || tech != "Go 1.26" {
		t.Errorf("engine prop tech = (%q, %v), want (Go 1.26, true)", tech, ok)
	}
	if ox, ok := engNode.Prop("offsetX"); !ok || ox != "4" {
		t.Errorf("engine prop offsetX = (%q, %v), want (4, true)", ox, ok)
	}

	// Verify 3 levels deep.
	lv3, err := d1.Level(domain.NewZoomPath("engine", "eval", "vm"))
	if err != nil {
		t.Fatalf("Level(engine/eval/vm) failed: %v", err)
	}
	if lv3.Direction() != domain.DirLR {
		t.Errorf("level 3 direction = %q, want LR", lv3.Direction())
	}
	if _, ok := lv3.Node("stack"); !ok {
		t.Fatalf("level 3 missing node 'stack'")
	}
	if _, ok := lv3.Node("reg"); !ok {
		t.Fatalf("level 3 missing node 'reg'")
	}

	// Encode -> Decode -> Encode must be identical and lossless.
	enc1, err := codec.Mermaid().Encode(d1, codec.DefaultEncodeOptions())
	if err != nil {
		t.Fatalf("Encode 1 failed: %v", err)
	}
	res2 := codec.Mermaid().Decode(enc1, codec.DecodeOptions{})
	if !res2.OK() {
		t.Fatalf("second decode errors: %+v\nencoded:\n%s", res2.Errors(), string(enc1))
	}
	enc2, err := codec.Mermaid().Encode(res2.Diagram(), codec.DefaultEncodeOptions())
	if err != nil {
		t.Fatalf("Encode 2 failed: %v", err)
	}
	if !bytes.Equal(enc1, enc2) {
		t.Fatalf("round-trip encode not deterministic:\n--- enc1 ---\n%s\n--- enc2 ---\n%s", string(enc1), string(enc2))
	}

	// Check quoted escape round-trip in nested @prop.
	lv1, err := res2.Diagram().Level(domain.NewZoomPath("engine"))
	if err != nil {
		t.Fatalf("Level(engine) after round-trip: %v", err)
	}
	evalNode, ok := lv1.Node("eval")
	if !ok {
		t.Fatalf("missing eval node after round-trip")
	}
	if note, ok := evalNode.Prop("note"); !ok || note != `Executes "rules" fast` {
		t.Errorf("eval prop note = (%q, %v), want %q", note, ok, `Executes "rules" fast`)
	}
}

func TestMermaidZoomFileAndCycleGuard(t *testing.T) {
	files := map[string]string{
		"/proj/engine.mmd": `flowchart LR
  P1["Parser"] --> P2["Planner"]
%% @zoom-file P2 ./planner.ommd
`,
		"/proj/planner.ommd": `{
  // JSONC linked child
  "dialect": "flowchart",
  "direction": "TD",
  "root": {
    "order": ["opt"],
    "nodes": {
      "opt": { "id": "opt", "label": "Optimizer", "shape": "hexagon" }
    }
  }
}`,
	}
	readMock := func(p string) ([]byte, error) {
		if content, ok := files[p]; ok {
			return []byte(content), nil
		}
		return nil, os.ErrNotExist
	}

	rootSrc := `flowchart TD
  api["API"] --> engine["Engine"]
%% @zoom-file engine ./engine.mmd
`
	res := codec.Mermaid().Decode([]byte(rootSrc), codec.DecodeOptions{
		BaseDir:  "/proj",
		FilePath: "/proj/root.mmd",
		ReadFile: readMock,
	})
	if !res.OK() {
		t.Fatalf("unexpected errors: %+v", res.Errors())
	}

	d := res.Diagram()
	eng, ok := d.Root().Node("engine")
	if !ok || eng.ChildLink() != "./engine.mmd" || !eng.HasChildren() {
		t.Fatalf("engine node link/children mismatch: link=%q hasChildren=%v", eng.ChildLink(), eng.HasChildren())
	}
	lv2, err := d.Level(domain.NewZoomPath("engine", "P2"))
	if err != nil {
		t.Fatalf("Level(engine/P2) from linked .ommd failed: %v", err)
	}
	opt, ok := lv2.Node("opt")
	if !ok || opt.Label() != "Optimizer" || opt.Shape() != "hexagon" {
		t.Fatalf("linked .ommd child node mismatch: ok=%v label=%q shape=%q", ok, opt.Label(), opt.Shape())
	}

	// Re-encoding keeps %% @zoom-file and does NOT duplicate children inline.
	enc, err := codec.Mermaid().Encode(d, codec.DefaultEncodeOptions())
	if err != nil {
		t.Fatalf("Encode failed: %v", err)
	}
	encStr := string(enc)
	if !strings.Contains(encStr, "%% @zoom-file engine ./engine.mmd") {
		t.Errorf("expected @zoom-file directive in encoded output:\n%s", encStr)
	}
	if strings.Contains(encStr, "@zoom-begin engine") {
		t.Errorf("linked node should not also emit @zoom-begin:\n%s", encStr)
	}

	// Cycle detection: root.mmd -> a.mmd -> root.mmd.
	cycleFiles := map[string]string{
		"/proj/a.mmd": "flowchart TD\n  B[Back]\n%% @zoom-file B ./root.mmd\n",
	}
	cycleRes := codec.Mermaid().Decode([]byte("flowchart TD\n  A[Start]\n%% @zoom-file A ./a.mmd\n"), codec.DecodeOptions{
		BaseDir:  "/proj",
		FilePath: "/proj/root.mmd",
		ReadFile: func(p string) ([]byte, error) {
			if content, ok := cycleFiles[p]; ok {
				return []byte(content), nil
			}
			return nil, os.ErrNotExist
		},
	})
	if cycleRes.OK() {
		t.Fatalf("expected cycle error diagnostic")
	}
	foundCycle := false
	for _, diag := range cycleRes.Errors() {
		if strings.Contains(strings.ToLower(diag.Message), "cycle") {
			foundCycle = true
		}
	}
	if !foundCycle {
		t.Fatalf("expected cycle diagnostic message, got: %+v", cycleRes.Errors())
	}
}

func TestMermaidMalformedDiagnosticsResilient(t *testing.T) {
	src := `flowchart INVALID
  A["Good Node"] --> B["Also Good"]
  C["Unterminated
  subgraph unclosed ["Open Group"]
    D[Inside]
  %% @zoom-end orphan
  %% @zoom-begin D
  %% flowchart TD
  %%   X[Partial Child]
`
	res := codec.Mermaid().Decode([]byte(src), codec.DecodeOptions{})
	if res.OK() {
		t.Fatalf("expected OK() == false for malformed input")
	}
	errs := res.Errors()
	if len(errs) < 4 {
		t.Fatalf("expected >= 4 error diagnostics, got %d: %+v", len(errs), errs)
	}
	for _, e := range errs {
		if e.Line < 1 {
			t.Errorf("expected 1-based line number, got %+v", e)
		}
	}
	// Still builds partial diagram without panicking.
	if _, ok := res.Diagram().Root().Node("A"); !ok {
		t.Errorf("expected partial diagram to retain valid node A")
	}
	if _, ok := res.Diagram().Root().Node("D"); !ok {
		t.Errorf("expected partial diagram to retain valid node D")
	}
}

func TestOMMDCodecJSONCRoundTrip(t *testing.T) {
	jsonc := `{
  // Diagram in JSONC format with comments and trailing commas
  "dialect": "flowchart",
  "direction": "LR",
  "root": {
    "order": ["api", "db"],
    "nodes": {
      "api": {
        "id": "api",
        "label": "API Gateway",
        "shape": "rect",
        "class": "app",
        "props": { "tech": "Go" },
        "children": {
          "direction": "TD",
          "order": ["auth"],
          "nodes": {
            "auth": { "id": "auth", "label": "Auth Check", "shape": "diamond" },
          },
        },
      },
      "db": { "id": "db", "label": "Primary DB", "shape": "cylinder", "class": "dat" },
    },
    "edges": [
      { "id": "e1", "from": "api", "to": "db", "label": "SQL", "kind": "arrow" },
    ],
  },
  /* Class definitions */
  "classes": {
    "app": { "name": "app", "fill": "#1e3a8a", "color": "#ffffff" },
  },
}
`
	res := codec.OMMD().Decode([]byte(jsonc), codec.DecodeOptions{})
	if !res.OK() {
		t.Fatalf("OMMD Decode errors: %+v", res.Errors())
	}
	d := res.Diagram()
	if d.Direction() != domain.DirLR {
		t.Fatalf("Direction() = %q, want LR", d.Direction())
	}
	lv, err := d.Level(domain.NewZoomPath("api"))
	if err != nil {
		t.Fatalf("Level(api) failed: %v", err)
	}
	if _, ok := lv.Node("auth"); !ok {
		t.Fatalf("missing nested node 'auth'")
	}

	encoded, err := codec.OMMD().Encode(d, codec.DefaultEncodeOptions())
	if err != nil {
		t.Fatalf("OMMD Encode failed: %v", err)
	}
	res2 := codec.OMMD().Decode(encoded, codec.DecodeOptions{})
	if !res2.OK() {
		t.Fatalf("OMMD round-trip decode failed: %+v", res2.Errors())
	}

	// Malformed JSONC reports error cleanly.
	bad := codec.OMMD().Decode([]byte("{\n  \"direction\": \n}"), codec.DecodeOptions{})
	if bad.OK() || len(bad.Errors()) == 0 {
		t.Fatalf("expected error on invalid JSONC")
	}
}

func TestExportsLevelFlattenedMarkdownAndOMermaid(t *testing.T) {
	// Build a multi-level diagram with colliding child IDs across sibling composite nodes.
	d := domain.FromData(domain.DiagramData{
		Dialect:   "flowchart",
		Direction: domain.DirTD,
		Props:     map[string]string{"title": "Payments Platform"},
		Classes: map[string]domain.StyleClass{
			"app": {Name: "app", Fill: "#1e3a8a", Stroke: "#60a5fa", Color: "#ffffff"},
		},
		Root: domain.GraphData{
			Direction: domain.DirTD,
			Order:     []string{"svcA", "svcB"},
			Nodes: map[string]domain.NodeData{
				"svcA": {
					ID:    "svcA",
					Label: "Service A",
					Shape: "rect",
					Class: "app",
					Props: map[string]string{"tech": "Go"},
					Children: &domain.GraphData{
						Direction: domain.DirLR,
						Order:     []string{"worker", "sub"},
						Nodes: map[string]domain.NodeData{
							"worker": {ID: "worker", Label: "A Worker", Shape: "rect"},
							"sub": {
								ID:    "sub",
								Label: "Deep Sub",
								Shape: "rect",
								Children: &domain.GraphData{
									Direction: domain.DirTD,
									Order:     []string{"leaf"},
									Nodes: map[string]domain.NodeData{
										"leaf": {ID: "leaf", Label: "Leaf Step", Shape: "rounded"},
									},
								},
							},
						},
						Edges: []domain.EdgeData{
							{ID: "e1", From: "worker", To: "sub", Kind: "arrow"},
						},
					},
				},
				"svcB": {
					ID:    "svcB",
					Label: "Service B",
					Shape: "rect",
					Children: &domain.GraphData{
						Direction: domain.DirTD,
						Order:     []string{"worker"},
						Nodes: map[string]domain.NodeData{
							"worker": {ID: "worker", Label: "B Worker", Shape: "rect"},
						},
					},
				},
			},
			Edges: []domain.EdgeData{
				{ID: "e1", From: "svcA", To: "svcB", Label: "events", Kind: "arrow"},
			},
		},
	})

	// 1. ExportLevel
	lvBytes, err := codec.ExportLevel(d, domain.NewZoomPath("svcA"))
	if err != nil {
		t.Fatalf("ExportLevel failed: %v", err)
	}
	lvStr := string(lvBytes)
	if strings.Contains(lvStr, "@zoom") || strings.Contains(lvStr, "@prop") {
		t.Errorf("ExportLevel must omit zoom/prop directives:\n%s", lvStr)
	}
	if !strings.Contains(lvStr, "flowchart LR") || !strings.Contains(lvStr, "worker") || !strings.Contains(lvStr, "classDef app") {
		t.Errorf("ExportLevel output missing expected content:\n%s", lvStr)
	}

	// 2. ExportFlattened (unlimited vs maxDepth=1)
	flatAll, err := codec.ExportFlattened(d, 0)
	if err != nil {
		t.Fatalf("ExportFlattened(0) failed: %v", err)
	}
	flatAllStr := string(flatAll)
	if strings.Contains(flatAllStr, "@zoom") {
		t.Errorf("ExportFlattened must not emit @zoom directives:\n%s", flatAllStr)
	}
	if !strings.Contains(flatAllStr, `subgraph svcA ["Service A"]`) ||
		!strings.Contains(flatAllStr, `subgraph sub ["Deep Sub"]`) ||
		!strings.Contains(flatAllStr, `leaf("Leaf Step")`) ||
		!strings.Contains(flatAllStr, `svcB_worker["B Worker"]`) ||
		!strings.Contains(flatAllStr, `svcA -->|events| svcB`) {
		t.Errorf("ExportFlattened(0) missing expected subgraphs/collision-free IDs/edges:\n%s", flatAllStr)
	}

	flatDepth1, err := codec.ExportFlattened(d, 1)
	if err != nil {
		t.Fatalf("ExportFlattened(1) failed: %v", err)
	}
	flatDepth1Str := string(flatDepth1)
	if strings.Contains(flatDepth1Str, `subgraph sub`) {
		t.Errorf("ExportFlattened(1) should not expand depth-2 subgraph 'sub':\n%s", flatDepth1Str)
	}
	if !strings.Contains(flatDepth1Str, `sub["Deep Sub"]`) {
		t.Errorf("ExportFlattened(1) should render depth-2 node as leaf:\n%s", flatDepth1Str)
	}

	// 3. ExportMarkdownBundle (BFS order: Root -> svcA, svcB -> svcA/sub)
	mdBytes, err := codec.ExportMarkdownBundle(d)
	if err != nil {
		t.Fatalf("ExportMarkdownBundle failed: %v", err)
	}
	md := string(mdBytes)
	if !strings.Contains(md, "# Payments Platform") {
		t.Errorf("expected diagram title heading in bundle:\n%s", md)
	}
	idxRoot := strings.Index(md, "## Level 1: Root")
	idxSvcA := strings.Index(md, "## Level 2: Root / Service A")
	idxSvcB := strings.Index(md, "## Level 2: Root / Service B")
	idxSub := strings.Index(md, "## Level 3: Root / Service A / Deep Sub")
	if idxRoot < 0 || idxSvcA < 0 || idxSvcB < 0 || idxSub < 0 {
		t.Fatalf("missing expected level headings in markdown bundle:\n%s", md)
	}
	if !(idxRoot < idxSvcA && idxSvcA < idxSvcB && idxSvcB < idxSub) {
		t.Errorf("expected BFS ordering of headings: root=%d svcA=%d svcB=%d sub=%d", idxRoot, idxSvcA, idxSvcB, idxSub)
	}
	if strings.Count(md, "```mermaid\n") != 4 {
		t.Errorf("expected 4 fenced mermaid blocks, got %d", strings.Count(md, "```mermaid\n"))
	}

	// 4. ExportViaOMermaid validation & CLI invocation with stub binary
	if _, err := codec.ExportViaOMermaid(lvBytes, codec.ExportOptions{Format: "gif", Output: "out.gif"}); err == nil {
		t.Errorf("expected error for unsupported format 'gif'")
	}
	if _, err := codec.ExportViaOMermaid(lvBytes, codec.ExportOptions{Format: "svg", Output: ""}); err == nil {
		t.Errorf("expected error for empty output path")
	}

	tmpDir := t.TempDir()
	stubBin := filepath.Join(tmpDir, "o-mermaid")
	argsLog := filepath.Join(tmpDir, "args.txt")
	outSVG := filepath.Join(tmpDir, "out.svg")
	script := "#!/bin/sh\n" +
		"printf '%s\n' \"$@\" > \"" + argsLog + "\"\n" +
		"cat > \"" + outSVG + "\"\n"
	if err := os.WriteFile(stubBin, []byte(script), 0o755); err != nil {
		t.Fatalf("write stub o-mermaid: %v", err)
	}
	t.Setenv("PATH", tmpDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	expRes, err := codec.ExportViaOMermaid(lvBytes, codec.ExportOptions{
		Format: "SVG",
		Theme:  "dark",
		Output: outSVG,
	})
	if err != nil {
		t.Fatalf("ExportViaOMermaid failed: %v", err)
	}
	if expRes.Format != "svg" || expRes.Path != outSVG || expRes.Bytes != len(lvBytes) {
		t.Errorf("ExportViaOMermaid result = %+v, want path=%s format=svg bytes=%d", expRes, outSVG, len(lvBytes))
	}
	gotArgs, err := os.ReadFile(argsLog)
	if err != nil {
		t.Fatalf("read args log: %v", err)
	}
	wantArgs := "svg\n--input\n-\n--output\n" + outSVG + "\n--theme\ndark\n--force\n"
	if string(gotArgs) != wantArgs {
		t.Errorf("o-mermaid args =\n%q\nwant\n%q", string(gotArgs), wantArgs)
	}
}
