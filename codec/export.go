package codec

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"ofam.dev/o-mmd/domain"
)

// ExportLevel projects only the zoom level at path as plain standard Mermaid
// without %% @zoom directives.
func ExportLevel(d domain.Diagram, path domain.ZoomPath) ([]byte, error) {
	lv, err := d.Level(path)
	if err != nil {
		return nil, err
	}
	dir := lv.Direction()
	if dir == "" {
		dir = d.Direction()
	}
	if dir == "" {
		dir = domain.DirTD
	}

	nodes := lv.Nodes()
	graph := domain.GraphData{
		Direction: dir,
		Order:     make([]string, 0, len(nodes)),
		Nodes:     make(map[string]domain.NodeData, len(nodes)),
	}
	for _, n := range nodes {
		nd := n.Data()
		nd.Children = nil
		nd.ChildLink = ""
		graph.Order = append(graph.Order, nd.ID)
		graph.Nodes[nd.ID] = nd
	}
	for _, e := range lv.Edges() {
		graph.Edges = append(graph.Edges, e.Data())
	}
	for _, g := range lv.Groups() {
		graph.Groups = append(graph.Groups, g.Data())
	}

	var classes map[string]domain.StyleClass
	if clsList := d.Classes(); len(clsList) > 0 {
		classes = make(map[string]domain.StyleClass, len(clsList))
		for _, c := range clsList {
			classes[c.Name] = c
		}
	}

	levelDiag := domain.FromData(domain.DiagramData{
		Dialect:   d.Dialect(),
		Direction: dir,
		Root:      graph,
		Classes:   classes,
	})
	return Mermaid().Encode(levelDiag, EncodeOptions{
		IncludeZoomDirectives: false,
		IncludeClassDefs:      true,
	})
}

// ExportFlattened expands composite nodes with Children into nested standard
// Mermaid subgraph containers up to maxDepth (<= 0 means unlimited).
func ExportFlattened(d domain.Diagram, maxDepth int) ([]byte, error) {
	data := d.Data()
	reg := domain.DefaultRegistry()

	header := dialectHeader(data.Dialect, reg)
	dir := data.Direction
	if dir == "" {
		dir = data.Root.Direction
	}
	if dir == "" {
		dir = domain.DirTD
	}

	var b strings.Builder
	fmt.Fprintf(&b, "%s %s\n", header, dir)

	usedIDs := make(map[string]bool)
	var subgraphClassLines []string
	writeFlattenedGraph(&b, "  ", "", data.Root, dir, 0, maxDepth, usedIDs, &subgraphClassLines, reg)

	for _, line := range subgraphClassLines {
		b.WriteString(line)
		b.WriteByte('\n')
	}
	if len(data.Classes) > 0 {
		writeClassDefs(&b, data.Classes)
	}
	return []byte(b.String()), nil
}

func writeFlattenedGraph(
	b *strings.Builder,
	indent string,
	parentPrefix string,
	g domain.GraphData,
	parentDir domain.Direction,
	depth int,
	maxDepth int,
	usedIDs map[string]bool,
	subgraphClassLines *[]string,
	reg domain.Registry,
) {
	ids := orderedNodeIDs(g)
	idMap := make(map[string]string, len(ids))
	for _, id := range ids {
		idMap[id] = allocateFlatID(parentPrefix, id, usedIDs)
	}

	nodeGroup := make(map[string]int)
	for gi, grp := range g.Groups {
		for _, nid := range grp.NodeIDs {
			if _, exists := nodeGroup[nid]; !exists {
				nodeGroup[nid] = gi
			}
		}
	}

	emittedNode := make(map[string]bool, len(ids))
	emittedGroup := make(map[int]bool, len(g.Groups))

	emitNode := func(curIndent string, id string) {
		if emittedNode[id] {
			return
		}
		nd, ok := g.Nodes[id]
		if !ok {
			return
		}
		emittedNode[id] = true
		flatID := idMap[id]

		canExpand := nd.Children != nil && len(nd.Children.Nodes) > 0 && (maxDepth <= 0 || depth < maxDepth)
		if canExpand {
			lbl := nd.Label
			if lbl == "" {
				lbl = nd.ID
			}
			if lbl != flatID {
				fmt.Fprintf(b, "%ssubgraph %s [%s]\n", curIndent, flatID, formatMermaidLabel(lbl))
			} else {
				fmt.Fprintf(b, "%ssubgraph %s\n", curIndent, flatID)
			}
			childDir := nd.Children.Direction
			if childDir == "" {
				childDir = parentDir
			}
			if childDir != "" {
				fmt.Fprintf(b, "%s  direction %s\n", curIndent, childDir)
			}
			writeFlattenedGraph(b, curIndent+"  ", flatID, *nd.Children, childDir, depth+1, maxDepth, usedIDs, subgraphClassLines, reg)
			fmt.Fprintf(b, "%send\n", curIndent)
			if nd.Class != "" {
				*subgraphClassLines = append(*subgraphClassLines, fmt.Sprintf("  class %s %s", flatID, nd.Class))
			}
			return
		}

		nd.ID = flatID
		b.WriteString(formatNodeLine(curIndent, nd, reg))
		b.WriteByte('\n')
	}

	emitGroup := func(gi int) {
		if emittedGroup[gi] {
			return
		}
		emittedGroup[gi] = true
		grp := g.Groups[gi]
		grpFlatID := allocateFlatID(parentPrefix, grp.ID, usedIDs)
		if grp.Label != "" && grp.Label != grpFlatID {
			fmt.Fprintf(b, "%ssubgraph %s [%s]\n", indent, grpFlatID, formatMermaidLabel(grp.Label))
		} else {
			fmt.Fprintf(b, "%ssubgraph %s\n", indent, grpFlatID)
		}
		if grp.Direction != "" {
			fmt.Fprintf(b, "%s  direction %s\n", indent, grp.Direction)
		}
		for _, nid := range grp.NodeIDs {
			emitNode(indent+"  ", nid)
		}
		fmt.Fprintf(b, "%send\n", indent)
	}

	for _, id := range ids {
		if emittedNode[id] {
			continue
		}
		if gi, inGroup := nodeGroup[id]; inGroup && !emittedGroup[gi] {
			emitGroup(gi)
			if emittedNode[id] {
				continue
			}
		}
		emitNode(indent, id)
	}
	for gi := range g.Groups {
		if !emittedGroup[gi] {
			emitGroup(gi)
		}
	}

	for _, e := range g.Edges {
		remapped := e
		if mapped, ok := idMap[e.From]; ok {
			remapped.From = mapped
		}
		if mapped, ok := idMap[e.To]; ok {
			remapped.To = mapped
		}
		b.WriteString(formatEdgeLine(indent, remapped, reg))
		b.WriteByte('\n')
	}
}

func allocateFlatID(prefix, id string, used map[string]bool) string {
	if !used[id] {
		used[id] = true
		return id
	}
	base := id
	if prefix != "" {
		base = prefix + "_" + id
	}
	if !used[base] {
		used[base] = true
		return base
	}
	for n := 2; ; n++ {
		cand := fmt.Sprintf("%s_%d", base, n)
		if !used[cand] {
			used[cand] = true
			return cand
		}
	}
}

// ExportMarkdownBundle emits a Markdown document with a heading and fenced
// mermaid block for Root (Level 1) and every zoomable composite node in BFS order.
func ExportMarkdownBundle(d domain.Diagram) ([]byte, error) {
	var b strings.Builder

	docTitle := "Diagram Architecture"
	if title, ok := d.Prop("title"); ok && strings.TrimSpace(title) != "" {
		docTitle = strings.TrimSpace(title)
	}
	fmt.Fprintf(&b, "# %s\n\n", docTitle)

	queue := []domain.ZoomPath{domain.RootPath()}
	for len(queue) > 0 {
		path := queue[0]
		queue = queue[1:]

		lv, err := d.Level(path)
		if err != nil {
			return nil, err
		}

		title := formatBreadcrumbTitle(lv.Breadcrumbs())
		fmt.Fprintf(&b, "## Level %d: %s\n\n", lv.Depth()+1, title)

		mmd, err := ExportLevel(d, path)
		if err != nil {
			return nil, err
		}
		b.WriteString("```mermaid\n")
		b.Write(mmd)
		if !bytes.HasSuffix(mmd, []byte("\n")) {
			b.WriteByte('\n')
		}
		b.WriteString("```\n\n")

		for _, n := range lv.Nodes() {
			if n.HasChildren() {
				queue = append(queue, n.ChildPath())
			}
		}
	}

	return []byte(b.String()), nil
}

func formatBreadcrumbTitle(crumbs []domain.Breadcrumb) string {
	if len(crumbs) == 0 {
		return "Root"
	}
	parts := make([]string, 0, len(crumbs))
	for _, c := range crumbs {
		lbl := strings.TrimSpace(c.Label)
		if lbl == "" {
			if c.NodeID == "" {
				lbl = "Root"
			} else {
				lbl = c.NodeID
			}
		}
		parts = append(parts, lbl)
	}
	return strings.Join(parts, " / ")
}

// ExportViaOMermaid invokes the external o-mermaid binary on PATH to render
// Mermaid bytes to SVG, PNG, or HTML.
func ExportViaOMermaid(mmdBytes []byte, opts ExportOptions) (ExportResult, error) {
	format := strings.ToLower(strings.TrimSpace(opts.Format))
	switch format {
	case "svg", "png", "html":
	default:
		return ExportResult{}, fmt.Errorf("unsupported export format %q (expected svg, png, or html)", opts.Format)
	}

	outPath := strings.TrimSpace(opts.Output)
	if outPath == "" {
		return ExportResult{}, fmt.Errorf("export output path is required")
	}

	binPath, err := exec.LookPath("o-mermaid")
	if err != nil {
		return ExportResult{}, fmt.Errorf("o-mermaid not found on PATH: %w", err)
	}

	args := []string{format, "--input", "-", "--output", outPath}
	if theme := strings.TrimSpace(opts.Theme); theme != "" {
		args = append(args, "--theme", theme)
	}
	args = append(args, "--force")

	cmd := exec.Command(binPath, args...)
	cmd.Stdin = bytes.NewReader(mmdBytes)
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg != "" {
			return ExportResult{}, fmt.Errorf("o-mermaid %s failed: %w: %s", format, err, msg)
		}
		return ExportResult{}, fmt.Errorf("o-mermaid %s failed: %w", format, err)
	}

	info, err := os.Stat(outPath)
	if err != nil {
		return ExportResult{}, fmt.Errorf("stat exported output %q: %w", outPath, err)
	}
	return ExportResult{
		Path:   outPath,
		Format: format,
		Bytes:  int(info.Size()),
	}, nil
}
