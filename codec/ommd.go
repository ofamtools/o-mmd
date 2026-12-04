package codec

import (
	"encoding/json"
	"fmt"
	"strings"

	"ofam.dev/o-mmd/domain"
	"ofam.dev/ochazuke/config"
)

type ommdCodec struct{}

func (ommdCodec) Format() string {
	return "ommd"
}

func (ommdCodec) Extensions() []string {
	return []string{".ommd", ".json", ".jsonc"}
}

func (ommdCodec) Decode(src []byte, opts DecodeOptions) ParseResult {
	return decodeOMMDWithVisited(src, opts, seedVisited(opts))
}

func decodeOMMDWithVisited(src []byte, opts DecodeOptions, visited map[string]bool) ParseResult {
	stripped := config.StripJSONC(src)
	var data domain.DiagramData
	if err := json.Unmarshal(stripped, &data); err != nil {
		line, col := jsonErrorLocation(stripped, err)
		diag := Diagnostic{
			Severity: domain.SeverityError,
			Line:     line,
			Column:   col,
			Message:  fmt.Sprintf("invalid JSONC diagram: %v", err),
		}
		return newParseResult(domain.New(domain.DirTD), src, "ommd", []Diagnostic{diag})
	}
	if data.Dialect == "" {
		data.Dialect = "flowchart"
	}
	if data.Direction == "" {
		data.Direction = domain.DirTD
	}
	var diags []Diagnostic
	if opts.ReadFile != nil || opts.BaseDir != "" || opts.FilePath != "" {
		resolveGraphLinks(&data.Root, &data, opts, visited, &diags)
	}
	return newParseResult(domain.FromData(data), src, "ommd", diags)
}

func (ommdCodec) Encode(d domain.Diagram, _ EncodeOptions) ([]byte, error) {
	b, err := json.MarshalIndent(d.Data(), "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

func jsonErrorLocation(src []byte, err error) (line, col int) {
	line, col = 1, 1
	se, ok := err.(*json.SyntaxError)
	if !ok || se.Offset <= 0 {
		return line, col
	}
	limit := int(se.Offset)
	if limit > len(src) {
		limit = len(src)
	}
	for i := 0; i < limit; i++ {
		if src[i] == '\n' {
			line++
			col = 1
		} else {
			col++
		}
	}
	return line, col
}

// resolveGraphLinks recursively populates nil Children from ChildLink references
// when a reader or base directory is available.
func resolveGraphLinks(g *domain.GraphData, root *domain.DiagramData, opts DecodeOptions, visited map[string]bool, diags *[]Diagnostic) {
	if g == nil {
		return
	}
	for _, id := range orderedNodeIDs(*g) {
		nd, ok := g.Nodes[id]
		if !ok {
			continue
		}
		if nd.Children != nil {
			resolveGraphLinks(nd.Children, root, opts, visited, diags)
			g.Nodes[id] = nd
			continue
		}
		if strings.TrimSpace(nd.ChildLink) == "" {
			continue
		}
		childGraph, childClasses, linkDiags := loadLinkedFile(nd.ChildLink, 1, opts, visited)
		*diags = append(*diags, linkDiags...)
		if childGraph != nil {
			nd.Children = childGraph
			g.Nodes[id] = nd
		}
		mergeClasses(root, childClasses)
	}
}
