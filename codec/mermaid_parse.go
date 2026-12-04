package codec

import (
	"fmt"
	"slices"
	"strings"

	"ofam.dev/o-mmd/domain"
)

type mermaidCodec struct{}

func (mermaidCodec) Format() string {
	return "mmd"
}

func (mermaidCodec) Extensions() []string {
	return []string{".mmd", ".mermaid"}
}

func (mermaidCodec) Decode(src []byte, opts DecodeOptions) ParseResult {
	return decodeMermaidWithVisited(src, opts, seedVisited(opts))
}

func decodeMermaidWithVisited(src []byte, opts DecodeOptions, visited map[string]bool) ParseResult {
	reg := domain.DefaultRegistry()
	shapes := sortedShapesByOpenLen(reg.Shapes())
	edges := sortedEdgesByTokenLen(reg.EdgeKinds())

	text := strings.ReplaceAll(string(src), "\r\n", "\n")
	lines := strings.Split(text, "\n")

	data := domain.DiagramData{
		Dialect:   "flowchart",
		Direction: domain.DirTD,
		Classes:   make(map[string]domain.StyleClass),
	}
	var diags []Diagnostic

	rootGraph, rootDir, rootDialect := parseMermaidLines(lines, 0, true, &data, reg, shapes, edges, opts, visited, &diags)
	if rootDialect != "" {
		data.Dialect = rootDialect
	}
	if rootDir != "" {
		data.Direction = rootDir
	}
	rootGraph.Direction = data.Direction
	data.Root = rootGraph

	if len(data.Classes) == 0 {
		data.Classes = nil
	}
	return newParseResult(domain.FromData(data), src, "mmd", diags)
}

type parsedNode struct {
	id       string
	label    string
	shape    string
	class    string
	hasShape bool
}

type activeZoom struct {
	nodeID          string
	startLine       int
	bodyStartOffset int
	lines           []string
	innerBeginDepth int
}

func parseMermaidLines(
	lines []string,
	lineOffset int,
	isRoot bool,
	root *domain.DiagramData,
	reg domain.Registry,
	shapes []domain.ShapeSpec,
	edges []domain.EdgeSpec,
	opts DecodeOptions,
	visited map[string]bool,
	diags *[]Diagnostic,
) (domain.GraphData, domain.Direction, string) {
	graph := domain.GraphData{
		Nodes: make(map[string]domain.NodeData),
	}
	nodeInGroup := make(map[string]bool)
	var groupStack []int
	var edgeSeq int
	var foundHeader bool
	var warnedNoHeader bool
	var parsedDir domain.Direction
	var parsedDialect string
	var zoom *activeZoom

	addDiag := func(sev domain.Severity, line int, msg string) {
		*diags = append(*diags, Diagnostic{
			Severity: sev,
			Line:     line,
			Column:   1,
			Message:  msg,
		})
	}

	upsert := func(pn parsedNode, explicit bool) {
		nd, exists := graph.Nodes[pn.id]
		if !exists {
			lbl := pn.label
			if lbl == "" {
				lbl = pn.id
			}
			shp := pn.shape
			if shp == "" {
				shp = "rect"
			}
			nd = domain.NodeData{
				ID:    pn.id,
				Label: lbl,
				Shape: shp,
				Class: pn.class,
			}
			graph.Order = append(graph.Order, pn.id)
		} else {
			if pn.hasShape {
				if pn.shape != "" {
					nd.Shape = pn.shape
				}
				if pn.label != "" {
					nd.Label = pn.label
				}
			}
			if pn.class != "" {
				nd.Class = pn.class
			}
		}
		graph.Nodes[pn.id] = nd
		if len(groupStack) > 0 && (!exists || (explicit && !nodeInGroup[pn.id])) {
			top := groupStack[len(groupStack)-1]
			if !slices.Contains(graph.Groups[top].NodeIDs, pn.id) {
				graph.Groups[top].NodeIDs = append(graph.Groups[top].NodeIDs, pn.id)
				nodeInGroup[pn.id] = true
			}
		}
	}

	finishZoom := func(z *activeZoom) {
		childGraph, childDir, _ := parseMermaidLines(z.lines, z.bodyStartOffset, false, root, reg, shapes, edges, opts, visited, diags)
		if childDir != "" {
			childGraph.Direction = childDir
		} else if parsedDir != "" {
			childGraph.Direction = parsedDir
		} else {
			childGraph.Direction = domain.DirTD
		}
		upsert(parsedNode{id: z.nodeID}, false)
		nd := graph.Nodes[z.nodeID]
		nd.Children = &childGraph
		graph.Nodes[z.nodeID] = nd
	}

	for i, rawLine := range lines {
		lineNo := lineOffset + i + 1
		trimmed := strings.TrimSpace(rawLine)

		// Active %% @zoom-begin block accumulation.
		if zoom != nil {
			if trimmed == "" {
				zoom.lines = append(zoom.lines, "")
				continue
			}
			if strings.HasPrefix(trimmed, "%%") {
				unwrapped := unwrapSingleComment(trimmed)
				innerTrim := strings.TrimSpace(unwrapped)
				if !strings.HasPrefix(innerTrim, "%%") {
					if strings.HasPrefix(innerTrim, "@zoom-begin") {
						zoom.innerBeginDepth++
						zoom.lines = append(zoom.lines, unwrapped)
						continue
					}
					if strings.HasPrefix(innerTrim, "@zoom-end") {
						if zoom.innerBeginDepth > 0 {
							zoom.innerBeginDepth--
							zoom.lines = append(zoom.lines, unwrapped)
							continue
						}
						endID := strings.TrimSpace(strings.TrimPrefix(innerTrim, "@zoom-end"))
						if endID != "" && endID != zoom.nodeID {
							addDiag(domain.SeverityError, lineNo, fmt.Sprintf("@zoom-end %q does not match open @zoom-begin %q", endID, zoom.nodeID))
						}
						finishZoom(zoom)
						zoom = nil
						continue
					}
				}
				zoom.lines = append(zoom.lines, unwrapped)
				continue
			}
			addDiag(domain.SeverityWarning, lineNo, fmt.Sprintf("non-comment line inside @zoom-begin %q", zoom.nodeID))
			zoom.lines = append(zoom.lines, rawLine)
			continue
		}

		if trimmed == "" {
			continue
		}

		// Comment & C4 directives.
		if strings.HasPrefix(trimmed, "%%") {
			body := strings.TrimSpace(strings.TrimPrefix(trimmed, "%%"))
			switch {
			case strings.HasPrefix(body, "@zoom-begin"):
				rest := strings.TrimSpace(strings.TrimPrefix(body, "@zoom-begin"))
				fields := strings.Fields(rest)
				if len(fields) == 0 {
					addDiag(domain.SeverityError, lineNo, "@zoom-begin requires a node ID")
					continue
				}
				zoom = &activeZoom{
					nodeID:          fields[0],
					startLine:       lineNo,
					bodyStartOffset: lineNo,
				}
			case strings.HasPrefix(body, "@zoom-end"):
				addDiag(domain.SeverityError, lineNo, "unexpected @zoom-end without matching @zoom-begin")
			case strings.HasPrefix(body, "@zoom-file"):
				nodeID, linkPath, err := parseZoomFileDirective(strings.TrimPrefix(body, "@zoom-file"))
				if err != nil {
					addDiag(domain.SeverityError, lineNo, err.Error())
					continue
				}
				upsert(parsedNode{id: nodeID}, false)
				nd := graph.Nodes[nodeID]
				nd.ChildLink = linkPath
				if opts.ReadFile != nil || opts.BaseDir != "" || opts.FilePath != "" {
					childGraph, childClasses, linkDiags := loadLinkedFile(linkPath, lineNo, opts, visited)
					*diags = append(*diags, linkDiags...)
					if childGraph != nil {
						nd.Children = childGraph
					}
					mergeClasses(root, childClasses)
				}
				graph.Nodes[nodeID] = nd
			case strings.HasPrefix(body, "@prop"):
				nodeID, props, err := parsePropDirective(strings.TrimPrefix(body, "@prop"))
				if err != nil {
					addDiag(domain.SeverityError, lineNo, err.Error())
					continue
				}
				upsert(parsedNode{id: nodeID}, false)
				nd := graph.Nodes[nodeID]
				if nd.Props == nil {
					nd.Props = make(map[string]string, len(props))
				}
				for k, v := range props {
					nd.Props[k] = v
				}
				graph.Nodes[nodeID] = nd
			}
			continue
		}

		// Header detection (flowchart / graph).
		if !foundHeader {
			if dialect, dir, ok, err := parseHeaderLine(trimmed, reg); ok {
				foundHeader = true
				parsedDialect = dialect
				parsedDir = dir
				if err != nil {
					addDiag(domain.SeverityError, lineNo, err.Error())
				}
				continue
			}
		}

		// Subgraph open/close & direction.
		lower := strings.ToLower(trimmed)
		if lower == "end" || strings.HasPrefix(lower, "end;") {
			if len(groupStack) == 0 {
				addDiag(domain.SeverityError, lineNo, "unexpected 'end' without matching subgraph")
				continue
			}
			groupStack = groupStack[:len(groupStack)-1]
			continue
		}
		if strings.HasPrefix(lower, "subgraph ") || lower == "subgraph" {
			grp, err := parseSubgraphHeader(trimmed)
			if err != nil {
				addDiag(domain.SeverityError, lineNo, err.Error())
				continue
			}
			graph.Groups = append(graph.Groups, grp)
			groupStack = append(groupStack, len(graph.Groups)-1)
			continue
		}
		if strings.HasPrefix(lower, "direction ") {
			dirTok := strings.TrimSpace(strings.TrimRight(trimmed[len("direction "):], ";"))
			dir, ok := normalizeDirection(dirTok)
			if !ok {
				addDiag(domain.SeverityError, lineNo, fmt.Sprintf("invalid direction %q", dirTok))
				continue
			}
			if len(groupStack) > 0 {
				top := groupStack[len(groupStack)-1]
				graph.Groups[top].Direction = dir
			} else {
				parsedDir = dir
			}
			continue
		}

		// Styling statements.
		if strings.HasPrefix(lower, "classdef ") {
			cls, err := parseClassDefLine(trimmed, reg)
			if err != nil {
				addDiag(domain.SeverityError, lineNo, err.Error())
				continue
			}
			if root.Classes == nil {
				root.Classes = make(map[string]domain.StyleClass)
			}
			root.Classes[cls.Name] = cls
			continue
		}
		if strings.HasPrefix(lower, "class ") {
			ids, className, err := parseClassAssignLine(trimmed)
			if err != nil {
				addDiag(domain.SeverityError, lineNo, err.Error())
				continue
			}
			for _, id := range ids {
				upsert(parsedNode{id: id, class: className}, false)
			}
			continue
		}
		if strings.HasPrefix(lower, "style ") || strings.HasPrefix(lower, "linkstyle ") || strings.HasPrefix(lower, "click ") {
			addDiag(domain.SeverityWarning, lineNo, fmt.Sprintf("unsupported Mermaid directive ignored: %s", strings.Fields(trimmed)[0]))
			continue
		}

		// Node / Edge statement(s), optionally semicolon-separated.
		stmts := splitSemicolonStatements(trimmed)
		for _, stmt := range stmts {
			if stmt == "" {
				continue
			}
			parsedNodes, parsedEdges, err := parseNodeOrEdgeStatement(stmt, shapes, edges)
			if err != nil {
				addDiag(domain.SeverityError, lineNo, err.Error())
				continue
			}
			if !foundHeader && isRoot && !warnedNoHeader {
				warnedNoHeader = true
				addDiag(domain.SeverityWarning, lineNo, "missing flowchart header; defaulting to flowchart TD")
			}
			for _, pn := range parsedNodes {
				upsert(pn, pn.hasShape)
			}
			for _, pe := range parsedEdges {
				edgeSeq++
				pe.ID = fmt.Sprintf("e%d", edgeSeq)
				graph.Edges = append(graph.Edges, pe)
			}
		}
	}

	if zoom != nil {
		addDiag(domain.SeverityError, zoom.startLine, fmt.Sprintf("unclosed @zoom-begin %q (missing @zoom-end)", zoom.nodeID))
		finishZoom(zoom)
	}
	for range groupStack {
		addDiag(domain.SeverityError, lineOffset+len(lines), "unclosed subgraph (missing 'end')")
	}

	if parsedDir != "" {
		graph.Direction = parsedDir
	}
	return graph, parsedDir, parsedDialect
}

func unwrapSingleComment(trimmed string) string {
	rest := strings.TrimPrefix(trimmed, "%%")
	if strings.HasPrefix(rest, " ") {
		return rest[1:]
	}
	return rest
}

func parseHeaderLine(trimmed string, reg domain.Registry) (dialect string, dir domain.Direction, matched bool, err error) {
	cleaned := strings.TrimSpace(strings.TrimRight(trimmed, ";"))
	fields := strings.Fields(cleaned)
	if len(fields) == 0 {
		return "", "", false, nil
	}
	kw := strings.ToLower(fields[0])
	for _, d := range reg.Dialects() {
		if strings.ToLower(d.Header) == kw || slices.ContainsFunc(d.Aliases, func(a string) bool { return strings.ToLower(a) == kw }) {
			if len(fields) == 1 {
				return d.ID, d.DefaultDirection, true, nil
			}
			if len(fields) > 2 {
				return d.ID, d.DefaultDirection, true, fmt.Errorf("unexpected tokens in %s header", fields[0])
			}
			dir, ok := normalizeDirection(fields[1])
			if !ok {
				return d.ID, d.DefaultDirection, true, fmt.Errorf("invalid direction %q in %s header", fields[1], fields[0])
			}
			return d.ID, dir, true, nil
		}
	}
	return "", "", false, nil
}

func normalizeDirection(tok string) (domain.Direction, bool) {
	switch strings.ToUpper(strings.TrimSpace(tok)) {
	case "TD", "TB":
		return domain.DirTD, true
	case "LR":
		return domain.DirLR, true
	case "BT":
		return domain.DirBT, true
	case "RL":
		return domain.DirRL, true
	default:
		return "", false
	}
}

func parseSubgraphHeader(trimmed string) (domain.GroupData, error) {
	rest := strings.TrimSpace(trimmed[len("subgraph"):])
	if rest == "" {
		return domain.GroupData{}, fmt.Errorf("subgraph requires an ID or label")
	}
	if strings.HasPrefix(rest, `"`) {
		lbl, endPos, err := scanQuotedString(rest, 0)
		if err != nil {
			return domain.GroupData{}, fmt.Errorf("subgraph label: %w", err)
		}
		if strings.TrimSpace(rest[endPos:]) != "" {
			return domain.GroupData{}, fmt.Errorf("unexpected trailing text in subgraph header")
		}
		return domain.GroupData{ID: sanitizeID(lbl), Label: lbl}, nil
	}
	id, pos := scanIdentifier(rest, 0)
	if id == "" {
		return domain.GroupData{}, fmt.Errorf("invalid subgraph identifier")
	}
	after := strings.TrimSpace(rest[pos:])
	if after == "" {
		return domain.GroupData{ID: id, Label: id}, nil
	}
	if strings.HasPrefix(after, "[") {
		lbl, endPos, err := scanDelimitedContent(after, 0, "[", "]")
		if err != nil {
			return domain.GroupData{}, fmt.Errorf("subgraph %q label: %w", id, err)
		}
		if strings.TrimSpace(after[endPos:]) != "" {
			return domain.GroupData{}, fmt.Errorf("unexpected trailing text after subgraph %q label", id)
		}
		return domain.GroupData{ID: id, Label: lbl}, nil
	}
	// Legacy Mermaid `subgraph Multi Word Label`.
	return domain.GroupData{ID: sanitizeID(rest), Label: rest}, nil
}

func parseClassDefLine(trimmed string, reg domain.Registry) (domain.StyleClass, error) {
	rest := strings.TrimSpace(strings.TrimRight(trimmed[len("classdef"):], ";"))
	fields := strings.Fields(rest)
	if len(fields) < 2 {
		return domain.StyleClass{}, fmt.Errorf("classDef requires a class name and style attributes")
	}
	name := fields[0]
	attrStr := strings.TrimSpace(rest[len(name):])
	cls := domain.StyleClass{Name: name}
	if preset, ok := reg.Preset(name); ok {
		cls.Tone = preset.Tone
		cls.Description = preset.Description
		cls.DefaultShape = preset.DefaultShape
	}
	for _, part := range strings.Split(attrStr, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		k, v, ok := strings.Cut(part, ":")
		if !ok {
			return domain.StyleClass{}, fmt.Errorf("classDef %q: invalid style pair %q", name, part)
		}
		k = strings.ToLower(strings.TrimSpace(k))
		v = strings.TrimSpace(v)
		switch k {
		case "fill":
			cls.Fill = v
		case "stroke":
			cls.Stroke = v
		case "stroke-width":
			cls.StrokeWidth = v
		case "stroke-dasharray":
			cls.DashArray = v
		case "color":
			cls.Color = v
		}
	}
	return cls, nil
}

func parseClassAssignLine(trimmed string) ([]string, string, error) {
	rest := strings.TrimSpace(strings.TrimRight(trimmed[len("class"):], ";"))
	lastSpace := strings.LastIndexAny(rest, " \t")
	if lastSpace <= 0 {
		return nil, "", fmt.Errorf("class statement requires node IDs and class name")
	}
	className := strings.TrimSpace(rest[lastSpace+1:])
	idPart := strings.TrimSpace(rest[:lastSpace])
	if className == "" || idPart == "" {
		return nil, "", fmt.Errorf("class statement requires node IDs and class name")
	}
	var ids []string
	for _, raw := range strings.Split(idPart, ",") {
		id := strings.TrimSpace(raw)
		if id != "" {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil, "", fmt.Errorf("class statement has no node IDs")
	}
	return ids, className, nil
}

func parseZoomFileDirective(rest string) (nodeID, linkPath string, err error) {
	s := strings.TrimSpace(rest)
	id, pos := scanIdentifier(s, 0)
	if id == "" {
		return "", "", fmt.Errorf("@zoom-file requires a node ID and file path")
	}
	pathPart := strings.TrimSpace(s[pos:])
	if pathPart == "" {
		return "", "", fmt.Errorf("@zoom-file %q requires a file path", id)
	}
	if strings.HasPrefix(pathPart, `"`) {
		unq, endPos, qerr := scanQuotedString(pathPart, 0)
		if qerr != nil {
			return "", "", fmt.Errorf("@zoom-file %q path: %w", id, qerr)
		}
		if strings.TrimSpace(pathPart[endPos:]) != "" {
			return "", "", fmt.Errorf("@zoom-file %q has unexpected trailing tokens", id)
		}
		return id, unq, nil
	}
	fields := strings.Fields(pathPart)
	if len(fields) != 1 {
		return "", "", fmt.Errorf("@zoom-file %q expects a single path (quote paths with spaces)", id)
	}
	return id, fields[0], nil
}

func parsePropDirective(rest string) (string, map[string]string, error) {
	s := strings.TrimSpace(rest)
	id, pos := scanIdentifier(s, 0)
	if id == "" {
		return "", nil, fmt.Errorf("@prop requires a node ID and key=value pairs")
	}
	props := make(map[string]string)
	pos = skipSpaces(s, pos)
	if pos >= len(s) {
		return "", nil, fmt.Errorf("@prop %q requires at least one key=value pair", id)
	}
	for pos < len(s) {
		eqIdx := strings.IndexByte(s[pos:], '=')
		if eqIdx <= 0 {
			return "", nil, fmt.Errorf("@prop %q: expected key=value near %q", id, s[pos:])
		}
		key := strings.TrimSpace(s[pos : pos+eqIdx])
		if key == "" || strings.ContainsAny(key, " \t") {
			return "", nil, fmt.Errorf("@prop %q: invalid property key %q", id, key)
		}
		pos += eqIdx + 1
		if pos >= len(s) {
			props[key] = ""
			break
		}
		if s[pos] == '"' {
			val, endPos, err := scanQuotedString(s, pos)
			if err != nil {
				return "", nil, fmt.Errorf("@prop %q key %q: %w", id, key, err)
			}
			props[key] = val
			pos = skipSpaces(s, endPos)
		} else {
			start := pos
			for pos < len(s) && s[pos] != ' ' && s[pos] != '\t' {
				pos++
			}
			props[key] = s[start:pos]
			pos = skipSpaces(s, pos)
		}
	}
	return id, props, nil
}
