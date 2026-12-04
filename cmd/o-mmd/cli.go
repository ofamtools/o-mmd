package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"ofam.dev/o-mmd/app"
	"ofam.dev/o-mmd/canvas"
	"ofam.dev/o-mmd/codec"
	"ofam.dev/o-mmd/domain"
	"ofam.dev/oden"
)

func newCLI(args []string, opts ...oden.Option) *oden.App {
	var a *oden.App
	baseOpts := []oden.Option{
		oden.WithBuiltins(),
		oden.WithDefault(func(_ context.Context, rest []string) error {
			return runDefault(a, rest)
		}),
	}
	baseOpts = append(baseOpts, opts...)
	a = oden.New("o-mmd", args, baseOpts...)
	a.HelpText = "Run `o-mmd` or `o-mmd FILE` to open the interactive Vim/C4 diagram editor, or pass a subcommand."

	a.Add(
		oden.Command{
			Name:     "render",
			Summary:  "render a diagram level as styled Unicode art to stdout",
			Category: "View",
			Usage:    "[FILE] [--path a/b] [--width 100] [--height 32] [--theme c4-midnight]",
			Parameters: []oden.Parameter{
				{Name: "path", Flag: "--path", Type: "string", Description: "C4 zoom path (e.g. orders/intake)"},
				{Name: "width", Flag: "--width", Type: "int", Default: "100", Description: "viewport width in columns"},
				{Name: "height", Flag: "--height", Type: "int", Default: "32", Description: "viewport height in rows"},
				{Name: "theme", Flag: "--theme", Type: "string", Default: "c4-midnight", Description: "theme preset name"},
				{Name: "density", Flag: "--density", Type: "string", Default: "balanced", Description: "layout density (compact|balanced|spacious)"},
				{Name: "ports", Flag: "--ports", Type: "bool", Default: "true", Description: "show C4 boundary ports"},
				{Name: "badges", Flag: "--badges", Type: "bool", Default: "true", Description: "show child-count zoom badges"},
			},
			Handle: handleRender,
		},
		oden.Command{
			Name:     "outline",
			Summary:  "print the hierarchical C4 architecture outline",
			Category: "View",
			Usage:    "[FILE] [--format json|table]",
			Handle:   handleOutline,
		},
		oden.Command{
			Name:     "check",
			Summary:  "decode and validate a .mmd or .ommd diagram file",
			Category: "Inspect",
			Usage:    "FILE [--format json|table]",
			Handle:   handleCheck,
		},
		oden.Command{
			Name:     "smoke",
			Aliases:  []string{"--smoke"},
			Summary:  "run the headless end-to-end TUI smoke verification",
			Category: "Inspect",
			Usage:    "[FILE] [--dump] [--width 120] [--height 36]",
			Parameters: []oden.Parameter{
				{Name: "dump", Flag: "--dump", Type: "bool", Description: "print the final rendered frame"},
				{Name: "width", Flag: "--width", Type: "int", Default: "120", Description: "terminal width"},
				{Name: "height", Flag: "--height", Type: "int", Default: "36", Description: "terminal height"},
			},
			Handle: handleSmoke,
		},
		oden.Command{
			Name:     "node",
			Summary:  "list, add, update, or delete nodes in a diagram file",
			Category: "Edit",
			Children: []oden.Command{
				{
					Name:    "list",
					Summary: "list nodes at a C4 zoom level",
					Usage:   "[FILE] [--path a/b] [--format json|table]",
					Parameters: []oden.Parameter{
						{Name: "path", Flag: "--path", Type: "string", Description: "C4 zoom path"},
					},
					Handle: handleNodeList,
				},
				{
					Name:    "add",
					Summary: "add a node to a diagram file",
					Usage:   "FILE --id ID [--label LABEL] [--shape rect] [--class app] [--path a/b]",
					Parameters: []oden.Parameter{
						{Name: "id", Flag: "--id", Type: "string", Required: true, Description: "node ID"},
						{Name: "label", Flag: "--label", Type: "string", Description: "display label"},
						{Name: "shape", Flag: "--shape", Type: "string", Default: "rect", Description: "node shape"},
						{Name: "class", Flag: "--class", Type: "string", Description: "style class (app|biz|dat)"},
						{Name: "path", Flag: "--path", Type: "string", Description: "C4 zoom path"},
					},
					Handle: handleNodeAdd,
				},
				{
					Name:    "set",
					Summary: "set any property on a node (id, label, shape, class, childLink, or custom)",
					Usage:   "FILE --id ID --key KEY --value VALUE [--path a/b]",
					Parameters: []oden.Parameter{
						{Name: "id", Flag: "--id", Type: "string", Required: true, Description: "node ID"},
						{Name: "key", Flag: "--key", Type: "string", Required: true, Description: "property key"},
						{Name: "value", Flag: "--value", Type: "string", Description: "property value"},
						{Name: "path", Flag: "--path", Type: "string", Description: "C4 zoom path"},
					},
					Handle: handleNodeSet,
				},
				{
					Name:    "delete",
					Summary: "delete a node from a diagram file",
					Usage:   "FILE --id ID [--path a/b]",
					Parameters: []oden.Parameter{
						{Name: "id", Flag: "--id", Type: "string", Required: true, Description: "node ID"},
						{Name: "path", Flag: "--path", Type: "string", Description: "C4 zoom path"},
					},
					Handle: handleNodeDelete,
				},
			},
		},
		oden.Command{
			Name:     "edge",
			Summary:  "list, connect, or disconnect edges in a diagram file",
			Category: "Edit",
			Children: []oden.Command{
				{
					Name:    "list",
					Summary: "list edges at a C4 zoom level",
					Usage:   "[FILE] [--path a/b] [--format json|table]",
					Parameters: []oden.Parameter{
						{Name: "path", Flag: "--path", Type: "string", Description: "C4 zoom path"},
					},
					Handle: handleEdgeList,
				},
				{
					Name:    "connect",
					Summary: "connect two nodes with an edge",
					Usage:   "FILE --from ID --to ID [--label LABEL] [--kind arrow] [--id EDGE_ID] [--path a/b]",
					Parameters: []oden.Parameter{
						{Name: "from", Flag: "--from", Type: "string", Required: true, Description: "source node ID"},
						{Name: "to", Flag: "--to", Type: "string", Required: true, Description: "target node ID"},
						{Name: "label", Flag: "--label", Type: "string", Description: "edge label"},
						{Name: "kind", Flag: "--kind", Type: "string", Default: "arrow", Description: "edge kind"},
						{Name: "id", Flag: "--id", Type: "string", Description: "optional edge ID"},
						{Name: "path", Flag: "--path", Type: "string", Description: "C4 zoom path"},
					},
					Handle: handleEdgeConnect,
				},
				{
					Name:    "disconnect",
					Summary: "remove an edge by ID",
					Usage:   "FILE --id EDGE_ID [--path a/b]",
					Parameters: []oden.Parameter{
						{Name: "id", Flag: "--id", Type: "string", Required: true, Description: "edge ID"},
						{Name: "path", Flag: "--path", Type: "string", Description: "C4 zoom path"},
					},
					Handle: handleEdgeDisconnect,
				},
			},
		},
		oden.Command{
			Name:     "zoom",
			Summary:  "manage C4 zoom levels (open child graph, nest nodes, promote out)",
			Category: "Edit",
			Children: []oden.Command{
				{
					Name:    "open",
					Summary: "initialize an inline child graph on a node",
					Usage:   "FILE --node ID [--path a/b]",
					Parameters: []oden.Parameter{
						{Name: "node", Flag: "--node", Type: "string", Required: true, Description: "composite node ID"},
						{Name: "path", Flag: "--path", Type: "string", Description: "parent zoom path"},
					},
					Handle: handleZoomOpen,
				},
				{
					Name:    "nest",
					Summary: "move sibling nodes inside a composite target node",
					Usage:   "FILE --target ID --nodes a,b [--path a/b]",
					Parameters: []oden.Parameter{
						{Name: "target", Flag: "--target", Type: "string", Required: true, Description: "container node ID"},
						{Name: "nodes", Flag: "--nodes", Type: "string", Required: true, Description: "comma-separated node IDs"},
						{Name: "path", Flag: "--path", Type: "string", Description: "zoom path"},
					},
					Handle: handleZoomNest,
				},
				{
					Name:    "promote",
					Summary: "lift a node from a zoomed child graph to its parent level",
					Usage:   "FILE --node ID --path a/b",
					Parameters: []oden.Parameter{
						{Name: "node", Flag: "--node", Type: "string", Required: true, Description: "node ID to promote"},
						{Name: "path", Flag: "--path", Type: "string", Required: true, Description: "child zoom path"},
					},
					Handle: handleZoomPromote,
				},
			},
		},
		oden.Command{
			Name:     "export",
			Summary:  "export a diagram to level, flattened Mermaid, C4 Markdown, .ommd, or SVG/PNG/HTML",
			Category: "Export",
			Usage:    "[FILE] --kind level|flatten|markdown|ommd|svg|png|html [--path a/b] [--depth 0] [--output -|PATH]",
			Parameters: []oden.Parameter{
				{Name: "kind", Flag: "--kind", Type: "string", Default: "level", Description: "projection kind"},
				{Name: "path", Flag: "--path", Type: "string", Description: "zoom path for level/image export"},
				{Name: "depth", Flag: "--depth", Type: "int", Default: "0", Description: "max flatten depth (0 = unlimited)"},
				{Name: "theme", Flag: "--theme", Type: "string", Description: "optional theme for o-mermaid"},
				{Name: "output", Flag: "--output", Type: "string", Default: "-", Description: "output path or - for stdout"},
			},
			Handle: handleExport,
		},
		oden.Command{
			Name:     "version",
			Summary:  "print version and build info",
			Category: "Inspect",
			Handle: func(c *oden.Ctx) error {
				return c.Printf("o-mmd %s (commit %s, built %s)\n", Version, Commit, Date)
			},
		},
	)

	return a
}

func runDefault(a *oden.App, args []string) error {
	params := []oden.Parameter{
		{Name: "smoke", Flag: "--smoke", Type: "bool", Description: "run headless smoke verification"},
		{Name: "dump", Flag: "--dump", Type: "bool", Description: "print final smoke frame"},
		{Name: "theme", Flag: "--theme", Type: "string", Description: "initial theme preset"},
		{Name: "split", Flag: "--split", Type: "bool", Description: "start in Split View"},
		{Name: "outline", Flag: "--outline", Type: "bool", Description: "start with C4 Outline open"},
		{Name: "width", Flag: "--width", Type: "int", Default: "120", Description: "smoke width"},
		{Name: "height", Flag: "--height", Type: "int", Default: "36", Description: "smoke height"},
	}
	parsed, err := oden.ParseFlags(args, params)
	if err != nil {
		return &oden.ExitError{Code: 2, Err: err}
	}
	file := parsed.Arg(0, "")
	if parsed.Bool("smoke") {
		return app.RunSmoke(app.SmokeOptions{
			FilePath: file,
			Width:    parsed.Int("width"),
			Height:   parsed.Int("height"),
			Dump:     parsed.Bool("dump"),
			Out:      a.Stdout,
		})
	}
	return app.Run(app.Options{
		FilePath: file,
		Theme:    parsed.String("theme"),
		Split:    parsed.Bool("split"),
		Outline:  parsed.Bool("outline"),
	})
}

func outputFormat(p oden.Parsed) string {
	if p.Has("format") || p.Has("json") {
		return p.Format()
	}
	return "json"
}

func loadDiagramArg(file string) (domain.Diagram, codec.ParseResult, codec.Codec, error) {
	if strings.TrimSpace(file) == "" {
		return domain.SampleC4(), codec.ParseResult{}, codec.Mermaid(), nil
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		return domain.Diagram{}, codec.ParseResult{}, nil, err
	}
	c := codec.ForPath(file)
	res := c.Decode(raw, codec.DecodeOptions{
		BaseDir:  filepath.Dir(file),
		FilePath: file,
	})
	if !res.OK() {
		errs := res.Errors()
		return res.Diagram(), res, c, fmt.Errorf("parse %s L%d:%d: %s", file, errs[0].Line, errs[0].Column, errs[0].Message)
	}
	return res.Diagram(), res, c, nil
}

func saveDiagram(file string, c codec.Codec, d domain.Diagram) error {
	out, err := c.Encode(d, codec.DefaultEncodeOptions())
	if err != nil {
		return err
	}
	if dir := filepath.Dir(file); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	return os.WriteFile(file, out, 0o644)
}

func handleSmoke(c *oden.Ctx) error {
	parsed, err := oden.ParseFlags(c.Args, []oden.Parameter{
		{Name: "dump", Flag: "--dump", Type: "bool"},
		{Name: "width", Flag: "--width", Type: "int", Default: "120"},
		{Name: "height", Flag: "--height", Type: "int", Default: "36"},
	})
	if err != nil {
		return &oden.ExitError{Code: 2, Err: err}
	}
	return app.RunSmoke(app.SmokeOptions{
		FilePath: parsed.Arg(0, ""),
		Width:    parsed.Int("width"),
		Height:   parsed.Int("height"),
		Dump:     parsed.Bool("dump"),
		Out:      c.Stdout,
	})
}

func handleRender(c *oden.Ctx) error {
	parsed, err := oden.ParseFlags(c.Args, []oden.Parameter{
		{Name: "path", Flag: "--path", Type: "string"},
		{Name: "width", Flag: "--width", Type: "int", Default: "100"},
		{Name: "height", Flag: "--height", Type: "int", Default: "32"},
		{Name: "theme", Flag: "--theme", Type: "string", Default: "c4-midnight"},
		{Name: "density", Flag: "--density", Type: "string", Default: "balanced"},
		{Name: "ports", Flag: "--ports", Type: "bool", Default: "true"},
		{Name: "badges", Flag: "--badges", Type: "bool", Default: "true"},
	})
	if err != nil {
		return &oden.ExitError{Code: 2, Err: err}
	}
	d, _, _, err := loadDiagramArg(parsed.Arg(0, ""))
	if err != nil {
		return err
	}
	zp := app.ParseZoomPathString(parsed.String("path"))
	lv, err := d.Level(zp)
	if err != nil {
		return err
	}
	cfg, err := app.LoadConfig()
	if err != nil {
		return err
	}
	th, _ := app.ThemeByName(cfg.Themes, parsed.String("theme"))
	g := app.ProjectCanvas(lv, d, domain.DefaultRegistry(), parsed.Bool("ports"), parsed.Bool("badges"))
	sc := canvas.Layout(g, app.LayoutConfigForDensity(parsed.String("density")))
	frame := sc.Render(canvas.RenderOptions{
		Theme:      th,
		Width:      parsed.Int("width"),
		Height:     parsed.Int("height"),
		ShowPorts:  parsed.Bool("ports"),
		ShowBadges: parsed.Bool("badges"),
	})
	for _, line := range frame.Lines {
		if err := c.Println(line); err != nil {
			return err
		}
	}
	return nil
}

func handleOutline(c *oden.Ctx) error {
	parsed, err := oden.ParseFlags(c.Args, nil)
	if err != nil {
		return &oden.ExitError{Code: 2, Err: err}
	}
	d, _, _, err := loadDiagramArg(parsed.Arg(0, ""))
	if err != nil {
		return err
	}
	entries := d.Outline()
	if outputFormat(parsed) == "table" {
		rows := make([][]string, 0, len(entries))
		for _, e := range entries {
			indent := strings.Repeat("  ", e.Depth)
			icon := "●"
			if e.Zoomable {
				icon = "◈"
			}
			children := ""
			if e.Zoomable {
				if e.Linked && e.ChildCount == 0 {
					children = "→ linked"
				} else {
					children = fmt.Sprintf("%d", e.ChildCount)
				}
			}
			rows = append(rows, []string{
				indent + icon + " " + e.NodeID,
				e.Label,
				e.Class,
				e.Path.String(),
				children,
			})
		}
		return c.WriteTable([]string{"node", "label", "class", "path", "children"}, rows)
	}
	type outRow struct {
		Path       string `json:"path"`
		ParentPath string `json:"parentPath"`
		NodeID     string `json:"nodeId"`
		Label      string `json:"label"`
		Class      string `json:"class,omitempty"`
		Depth      int    `json:"depth"`
		ChildCount int    `json:"childCount"`
		Zoomable   bool   `json:"zoomable"`
		Linked     bool   `json:"linked"`
	}
	out := make([]outRow, 0, len(entries))
	for _, e := range entries {
		out = append(out, outRow{
			Path:       e.Path.String(),
			ParentPath: e.ParentPath.String(),
			NodeID:     e.NodeID,
			Label:      e.Label,
			Class:      e.Class,
			Depth:      e.Depth,
			ChildCount: e.ChildCount,
			Zoomable:   e.Zoomable,
			Linked:     e.Linked,
		})
	}
	return c.WriteJSON(out)
}

func handleCheck(c *oden.Ctx) error {
	parsed, err := oden.ParseFlags(c.Args, nil)
	if err != nil {
		return &oden.ExitError{Code: 2, Err: err}
	}
	file := parsed.Arg(0, "")
	if file == "" {
		return c.Usage("FILE [--format json|table]")
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	cd := codec.ForPath(file)
	res := cd.Decode(raw, codec.DecodeOptions{BaseDir: filepath.Dir(file), FilePath: file})
	parseDiags := res.Diagnostics()
	domainDiags := res.Diagram().Diagnostics()
	ok := res.OK() && res.Diagram().Valid()

	if outputFormat(parsed) == "table" {
		var rows [][]string
		for _, pd := range parseDiags {
			rows = append(rows, []string{"parse", string(pd.Severity), fmt.Sprintf("L%d:%d", pd.Line, pd.Column), pd.Message})
		}
		for _, dd := range domainDiags {
			rows = append(rows, []string{"domain", string(dd.Severity), dd.Path.String() + ":" + dd.TargetID, dd.Message})
		}
		if len(rows) == 0 {
			if err := c.Printf("ok: %s (%s)\n", file, cd.Format()); err != nil {
				return err
			}
		} else if err := c.WriteTable([]string{"source", "severity", "location", "message"}, rows); err != nil {
			return err
		}
	} else {
		payload := map[string]any{
			"file":              file,
			"format":            cd.Format(),
			"ok":                ok,
			"parseDiagnostics":  parseDiags,
			"domainDiagnostics": domainDiags,
		}
		if err := c.WriteJSON(payload); err != nil {
			return err
		}
	}
	if !ok {
		return &oden.ExitError{Code: 1}
	}
	return nil
}

func handleNodeList(c *oden.Ctx) error {
	parsed, err := oden.ParseFlags(c.Args, []oden.Parameter{
		{Name: "path", Flag: "--path", Type: "string"},
	})
	if err != nil {
		return &oden.ExitError{Code: 2, Err: err}
	}
	d, _, _, err := loadDiagramArg(parsed.Arg(0, ""))
	if err != nil {
		return err
	}
	lv, err := d.Level(app.ParseZoomPathString(parsed.String("path")))
	if err != nil {
		return err
	}
	nodes := lv.Nodes()
	if outputFormat(parsed) == "table" {
		rows := make([][]string, 0, len(nodes))
		for _, n := range nodes {
			rows = append(rows, []string{n.ID(), n.Label(), n.Shape(), n.Class(), fmt.Sprintf("%d", n.ChildCount())})
		}
		return c.WriteTable([]string{"id", "label", "shape", "class", "children"}, rows)
	}
	type nodeRow struct {
		ID         string `json:"id"`
		Label      string `json:"label"`
		Shape      string `json:"shape"`
		Class      string `json:"class,omitempty"`
		ChildCount int    `json:"childCount"`
		CanZoomIn  bool   `json:"canZoomIn"`
	}
	out := make([]nodeRow, 0, len(nodes))
	for _, n := range nodes {
		out = append(out, nodeRow{
			ID:         n.ID(),
			Label:      n.Label(),
			Shape:      n.Shape(),
			Class:      n.Class(),
			ChildCount: n.ChildCount(),
			CanZoomIn:  n.CanZoomIn(),
		})
	}
	return c.WriteJSON(out)
}

func handleNodeAdd(c *oden.Ctx) error {
	parsed, err := oden.ParseFlags(c.Args, []oden.Parameter{
		{Name: "id", Flag: "--id", Type: "string", Required: true},
		{Name: "label", Flag: "--label", Type: "string"},
		{Name: "shape", Flag: "--shape", Type: "string", Default: "rect"},
		{Name: "class", Flag: "--class", Type: "string"},
		{Name: "path", Flag: "--path", Type: "string"},
	})
	if err != nil {
		return &oden.ExitError{Code: 2, Err: err}
	}
	file := parsed.Arg(0, "")
	if file == "" {
		return c.Usage("FILE --id ID [--label LABEL] [--shape rect] [--class app] [--path a/b]")
	}
	d, _, cd, err := loadDiagramArg(file)
	if err != nil {
		return err
	}
	lbl := parsed.String("label")
	if lbl == "" {
		lbl = parsed.String("id")
	}
	zp := app.ParseZoomPathString(parsed.String("path"))
	next, cs, err := d.AddNode(zp, domain.NodeData{
		ID:    parsed.String("id"),
		Label: lbl,
		Shape: parsed.String("shape"),
		Class: parsed.String("class"),
	})
	if err != nil {
		return err
	}
	if err := saveDiagram(file, cd, next); err != nil {
		return err
	}
	return c.WriteJSON(map[string]any{"ok": true, "op": cs.Op, "target": cs.Target, "summary": cs.Summary, "file": file})
}

func handleNodeSet(c *oden.Ctx) error {
	parsed, err := oden.ParseFlags(c.Args, []oden.Parameter{
		{Name: "id", Flag: "--id", Type: "string", Required: true},
		{Name: "key", Flag: "--key", Type: "string", Required: true},
		{Name: "value", Flag: "--value", Type: "string"},
		{Name: "path", Flag: "--path", Type: "string"},
	})
	if err != nil {
		return &oden.ExitError{Code: 2, Err: err}
	}
	file := parsed.Arg(0, "")
	if file == "" {
		return c.Usage("FILE --id ID --key KEY --value VALUE [--path a/b]")
	}
	d, _, cd, err := loadDiagramArg(file)
	if err != nil {
		return err
	}
	zp := app.ParseZoomPathString(parsed.String("path"))
	next, cs, err := d.SetNodeProp(zp, parsed.String("id"), parsed.String("key"), parsed.String("value"))
	if err != nil {
		return err
	}
	if err := saveDiagram(file, cd, next); err != nil {
		return err
	}
	return c.WriteJSON(map[string]any{"ok": true, "op": cs.Op, "target": cs.Target, "key": parsed.String("key"), "value": parsed.String("value"), "file": file})
}

func handleNodeDelete(c *oden.Ctx) error {
	parsed, err := oden.ParseFlags(c.Args, []oden.Parameter{
		{Name: "id", Flag: "--id", Type: "string", Required: true},
		{Name: "path", Flag: "--path", Type: "string"},
	})
	if err != nil {
		return &oden.ExitError{Code: 2, Err: err}
	}
	file := parsed.Arg(0, "")
	if file == "" {
		return c.Usage("FILE --id ID [--path a/b]")
	}
	d, _, cd, err := loadDiagramArg(file)
	if err != nil {
		return err
	}
	next, cs, err := d.DeleteNode(app.ParseZoomPathString(parsed.String("path")), parsed.String("id"))
	if err != nil {
		return err
	}
	if err := saveDiagram(file, cd, next); err != nil {
		return err
	}
	return c.WriteJSON(map[string]any{"ok": true, "op": cs.Op, "target": cs.Target, "file": file})
}

func handleEdgeList(c *oden.Ctx) error {
	parsed, err := oden.ParseFlags(c.Args, []oden.Parameter{
		{Name: "path", Flag: "--path", Type: "string"},
	})
	if err != nil {
		return &oden.ExitError{Code: 2, Err: err}
	}
	d, _, _, err := loadDiagramArg(parsed.Arg(0, ""))
	if err != nil {
		return err
	}
	lv, err := d.Level(app.ParseZoomPathString(parsed.String("path")))
	if err != nil {
		return err
	}
	edges := lv.Edges()
	if outputFormat(parsed) == "table" {
		rows := make([][]string, 0, len(edges))
		for _, e := range edges {
			rows = append(rows, []string{e.ID(), e.FromID(), e.ToID(), e.Kind(), e.Label()})
		}
		return c.WriteTable([]string{"id", "from", "to", "kind", "label"}, rows)
	}
	type edgeRow struct {
		ID    string `json:"id"`
		From  string `json:"from"`
		To    string `json:"to"`
		Kind  string `json:"kind"`
		Label string `json:"label,omitempty"`
	}
	out := make([]edgeRow, 0, len(edges))
	for _, e := range edges {
		out = append(out, edgeRow{ID: e.ID(), From: e.FromID(), To: e.ToID(), Kind: e.Kind(), Label: e.Label()})
	}
	return c.WriteJSON(out)
}

func handleEdgeConnect(c *oden.Ctx) error {
	parsed, err := oden.ParseFlags(c.Args, []oden.Parameter{
		{Name: "from", Flag: "--from", Type: "string", Required: true},
		{Name: "to", Flag: "--to", Type: "string", Required: true},
		{Name: "label", Flag: "--label", Type: "string"},
		{Name: "kind", Flag: "--kind", Type: "string", Default: "arrow"},
		{Name: "id", Flag: "--id", Type: "string"},
		{Name: "path", Flag: "--path", Type: "string"},
	})
	if err != nil {
		return &oden.ExitError{Code: 2, Err: err}
	}
	file := parsed.Arg(0, "")
	if file == "" {
		return c.Usage("FILE --from ID --to ID [--label LABEL] [--kind arrow] [--path a/b]")
	}
	d, _, cd, err := loadDiagramArg(file)
	if err != nil {
		return err
	}
	next, cs, err := d.Connect(app.ParseZoomPathString(parsed.String("path")), domain.EdgeData{
		ID:    parsed.String("id"),
		From:  parsed.String("from"),
		To:    parsed.String("to"),
		Label: parsed.String("label"),
		Kind:  parsed.String("kind"),
	})
	if err != nil {
		return err
	}
	if err := saveDiagram(file, cd, next); err != nil {
		return err
	}
	return c.WriteJSON(map[string]any{"ok": true, "op": cs.Op, "target": cs.Target, "file": file})
}

func handleEdgeDisconnect(c *oden.Ctx) error {
	parsed, err := oden.ParseFlags(c.Args, []oden.Parameter{
		{Name: "id", Flag: "--id", Type: "string", Required: true},
		{Name: "path", Flag: "--path", Type: "string"},
	})
	if err != nil {
		return &oden.ExitError{Code: 2, Err: err}
	}
	file := parsed.Arg(0, "")
	if file == "" {
		return c.Usage("FILE --id EDGE_ID [--path a/b]")
	}
	d, _, cd, err := loadDiagramArg(file)
	if err != nil {
		return err
	}
	next, cs, err := d.Disconnect(app.ParseZoomPathString(parsed.String("path")), parsed.String("id"))
	if err != nil {
		return err
	}
	if err := saveDiagram(file, cd, next); err != nil {
		return err
	}
	return c.WriteJSON(map[string]any{"ok": true, "op": cs.Op, "target": cs.Target, "file": file})
}

func handleZoomOpen(c *oden.Ctx) error {
	parsed, err := oden.ParseFlags(c.Args, []oden.Parameter{
		{Name: "node", Flag: "--node", Type: "string", Required: true},
		{Name: "path", Flag: "--path", Type: "string"},
	})
	if err != nil {
		return &oden.ExitError{Code: 2, Err: err}
	}
	file := parsed.Arg(0, "")
	if file == "" {
		return c.Usage("FILE --node ID [--path a/b]")
	}
	d, _, cd, err := loadDiagramArg(file)
	if err != nil {
		return err
	}
	next, cs, err := d.OpenChildGraph(app.ParseZoomPathString(parsed.String("path")), parsed.String("node"))
	if err != nil {
		return err
	}
	if err := saveDiagram(file, cd, next); err != nil {
		return err
	}
	return c.WriteJSON(map[string]any{"ok": true, "op": cs.Op, "target": cs.Target, "file": file})
}

func handleZoomNest(c *oden.Ctx) error {
	parsed, err := oden.ParseFlags(c.Args, []oden.Parameter{
		{Name: "target", Flag: "--target", Type: "string", Required: true},
		{Name: "nodes", Flag: "--nodes", Type: "string", Required: true},
		{Name: "path", Flag: "--path", Type: "string"},
	})
	if err != nil {
		return &oden.ExitError{Code: 2, Err: err}
	}
	file := parsed.Arg(0, "")
	if file == "" {
		return c.Usage("FILE --target ID --nodes a,b [--path a/b]")
	}
	d, _, cd, err := loadDiagramArg(file)
	if err != nil {
		return err
	}
	var ids []string
	for _, part := range strings.Split(parsed.String("nodes"), ",") {
		if id := strings.TrimSpace(part); id != "" {
			ids = append(ids, id)
		}
	}
	next, cs, err := d.NestInto(app.ParseZoomPathString(parsed.String("path")), parsed.String("target"), ids)
	if err != nil {
		return err
	}
	if err := saveDiagram(file, cd, next); err != nil {
		return err
	}
	return c.WriteJSON(map[string]any{"ok": true, "op": cs.Op, "target": cs.Target, "nested": ids, "file": file})
}

func handleZoomPromote(c *oden.Ctx) error {
	parsed, err := oden.ParseFlags(c.Args, []oden.Parameter{
		{Name: "node", Flag: "--node", Type: "string", Required: true},
		{Name: "path", Flag: "--path", Type: "string", Required: true},
	})
	if err != nil {
		return &oden.ExitError{Code: 2, Err: err}
	}
	file := parsed.Arg(0, "")
	if file == "" {
		return c.Usage("FILE --node ID --path a/b")
	}
	d, _, cd, err := loadDiagramArg(file)
	if err != nil {
		return err
	}
	next, cs, err := d.PromoteOut(app.ParseZoomPathString(parsed.String("path")), parsed.String("node"))
	if err != nil {
		return err
	}
	if err := saveDiagram(file, cd, next); err != nil {
		return err
	}
	return c.WriteJSON(map[string]any{"ok": true, "op": cs.Op, "target": cs.Target, "file": file})
}

func handleExport(c *oden.Ctx) error {
	parsed, err := oden.ParseFlags(c.Args, []oden.Parameter{
		{Name: "kind", Flag: "--kind", Type: "string", Default: "level"},
		{Name: "path", Flag: "--path", Type: "string"},
		{Name: "depth", Flag: "--depth", Type: "int", Default: "0"},
		{Name: "theme", Flag: "--theme", Type: "string"},
		{Name: "output", Flag: "--output", Type: "string", Default: "-"},
	})
	if err != nil {
		return &oden.ExitError{Code: 2, Err: err}
	}
	d, _, _, err := loadDiagramArg(parsed.Arg(0, ""))
	if err != nil {
		return err
	}
	kind := strings.ToLower(strings.TrimSpace(parsed.String("kind")))
	zp := app.ParseZoomPathString(parsed.String("path"))
	outPath := strings.TrimSpace(parsed.String("output"))

	var data []byte
	switch kind {
	case "level":
		data, err = codec.ExportLevel(d, zp)
	case "flatten":
		data, err = codec.ExportFlattened(d, parsed.Int("depth"))
	case "markdown":
		data, err = codec.ExportMarkdownBundle(d)
	case "ommd":
		data, err = codec.OMMD().Encode(d, codec.DefaultEncodeOptions())
	case "svg", "png", "html":
		if outPath == "" || outPath == "-" {
			return fmt.Errorf("--output PATH is required for %s export", kind)
		}
		mmd, merr := codec.ExportLevel(d, zp)
		if merr != nil {
			return merr
		}
		res, eerr := codec.ExportViaOMermaid(mmd, codec.ExportOptions{
			Format: kind,
			Theme:  parsed.String("theme"),
			Output: outPath,
		})
		if eerr != nil {
			return eerr
		}
		return c.WriteJSON(res)
	default:
		return fmt.Errorf("unsupported export kind %q", kind)
	}
	if err != nil {
		return err
	}
	if outPath == "" || outPath == "-" {
		_, err = io.Writer(c.Stdout).Write(data)
		return err
	}
	if dir := filepath.Dir(outPath); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	if err := os.WriteFile(outPath, data, 0o644); err != nil {
		return err
	}
	return c.WriteJSON(map[string]any{"ok": true, "kind": kind, "path": outPath, "bytes": len(data)})
}
