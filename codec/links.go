package codec

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"ofam.dev/o-mmd/domain"
)

func seedVisited(opts DecodeOptions) map[string]bool {
	visited := make(map[string]bool)
	if opts.FilePath != "" {
		if filepath.IsAbs(opts.FilePath) || opts.BaseDir == "" {
			visited[filepath.Clean(opts.FilePath)] = true
		} else {
			visited[filepath.Clean(filepath.Join(opts.BaseDir, opts.FilePath))] = true
		}
	}
	return visited
}

func loadLinkedFile(relPath string, lineNo int, opts DecodeOptions, visited map[string]bool) (*domain.GraphData, map[string]domain.StyleClass, []Diagnostic) {
	baseDir := opts.BaseDir
	if baseDir == "" && opts.FilePath != "" {
		baseDir = filepath.Dir(opts.FilePath)
	}
	var resolved string
	switch {
	case filepath.IsAbs(relPath):
		resolved = filepath.Clean(relPath)
	case baseDir != "":
		resolved = filepath.Clean(filepath.Join(baseDir, relPath))
	default:
		resolved = filepath.Clean(relPath)
	}

	if visited[resolved] {
		return nil, nil, []Diagnostic{{
			Severity: domain.SeverityError,
			Line:     lineNo,
			Column:   1,
			Message:  fmt.Sprintf("zoom-file cycle detected: %q", relPath),
		}}
	}

	var raw []byte
	var err error
	if opts.ReadFile != nil {
		raw, err = opts.ReadFile(resolved)
		if err != nil && baseDir == "" && resolved != relPath {
			if rawAlt, errAlt := opts.ReadFile(relPath); errAlt == nil {
				raw, err = rawAlt, nil
			}
		}
	} else {
		raw, err = os.ReadFile(resolved)
	}
	if err != nil {
		return nil, nil, []Diagnostic{{
			Severity: domain.SeverityError,
			Line:     lineNo,
			Column:   1,
			Message:  fmt.Sprintf("failed to load @zoom-file %q: %v", relPath, err),
		}}
	}

	nextVisited := make(map[string]bool, len(visited)+1)
	for k, v := range visited {
		nextVisited[k] = v
	}
	nextVisited[resolved] = true

	childOpts := DecodeOptions{
		BaseDir:  filepath.Dir(resolved),
		FilePath: resolved,
		ReadFile: opts.ReadFile,
	}

	var res ParseResult
	if ForPath(resolved).Format() == "ommd" {
		res = decodeOMMDWithVisited(raw, childOpts, nextVisited)
	} else {
		res = decodeMermaidWithVisited(raw, childOpts, nextVisited)
	}

	childData := res.Diagram().Data()
	childGraph := childData.Root
	if childGraph.Direction == "" {
		childGraph.Direction = childData.Direction
	}
	if childGraph.Direction == "" {
		childGraph.Direction = domain.DirTD
	}
	return &childGraph, childData.Classes, res.Diagnostics()
}

func mergeClasses(root *domain.DiagramData, extra map[string]domain.StyleClass) {
	if root == nil || len(extra) == 0 {
		return
	}
	if root.Classes == nil {
		root.Classes = make(map[string]domain.StyleClass, len(extra))
	}
	for k, v := range extra {
		if _, exists := root.Classes[k]; !exists {
			root.Classes[k] = v
		}
	}
}

func orderedNodeIDs(g domain.GraphData) []string {
	seen := make(map[string]bool, len(g.Nodes))
	out := make([]string, 0, len(g.Nodes))
	for _, id := range g.Order {
		if _, ok := g.Nodes[id]; ok && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	var extras []string
	for id := range g.Nodes {
		if !seen[id] {
			extras = append(extras, id)
		}
	}
	slices.Sort(extras)
	return append(out, extras...)
}
