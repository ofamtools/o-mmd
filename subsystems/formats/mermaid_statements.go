package formats

import (
	"fmt"
	"strings"
)

func parseSubgraphHeader(trimmed string) (groupWire, error) {
	rest := strings.TrimSpace(trimmed[len("subgraph"):])
	if rest == "" {
		return groupWire{}, fmt.Errorf("subgraph requires an ID or label")
	}
	if strings.HasPrefix(rest, `"`) {
		lbl, endPos, err := scanQuotedString(rest, 0)
		if err != nil {
			return groupWire{}, fmt.Errorf("subgraph label: %w", err)
		}
		if strings.TrimSpace(rest[endPos:]) != "" {
			return groupWire{}, fmt.Errorf("unexpected trailing text in subgraph header")
		}
		return newGroupWire(sanitizeID(lbl), lbl, nil, "", nil, nil), nil
	}
	id, pos := scanIdentifier(rest, 0)
	if id == "" {
		return groupWire{}, fmt.Errorf("invalid subgraph identifier")
	}
	after := strings.TrimSpace(rest[pos:])
	if after == "" {
		return newGroupWire(id, id, nil, "", nil, nil), nil
	}
	if strings.HasPrefix(after, "[") {
		lbl, endPos, err := scanDelimitedContent(after, 0, "[", "]")
		if err != nil {
			return groupWire{}, fmt.Errorf("subgraph %q label: %w", id, err)
		}
		if strings.TrimSpace(after[endPos:]) != "" {
			return groupWire{}, fmt.Errorf("unexpected trailing text after subgraph %q label", id)
		}
		return newGroupWire(id, lbl, nil, "", nil, nil), nil
	}
	// Legacy Mermaid `subgraph Multi Word Label`.
	return newGroupWire(sanitizeID(rest), rest, nil, "", nil, nil), nil
}

func parseClassDefLine(trimmed string, reg mermaidGrammar) (classWire, error) {
	rest := strings.TrimSpace(strings.TrimRight(trimmed[len("classdef"):], ";"))
	fields := strings.Fields(rest)
	if len(fields) < 2 {
		return classWire{}, fmt.Errorf("classDef requires a class name and style attributes")
	}
	name := fields[0]
	attrStr := strings.TrimSpace(rest[len(name):])
	cls := namedClass(name)
	if preset, ok := reg.Preset(name); ok {
		cls.inheritPreset(preset)
	}
	for _, part := range strings.Split(attrStr, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		k, v, ok := strings.Cut(part, ":")
		if !ok {
			return classWire{}, fmt.Errorf("classDef %q: invalid style pair %q", name, part)
		}
		k = strings.ToLower(strings.TrimSpace(k))
		v = strings.TrimSpace(v)
		cls.setStyle(k, v)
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

func parsePropDirective(rest string) (string, map[string]any, error) {
	s := strings.TrimSpace(rest)
	id, pos := scanIdentifier(s, 0)
	if strings.HasPrefix(s, `"`) {
		var err error
		id, pos, err = scanQuotedString(s, 0)
		if err != nil {
			return "", nil, err
		}
	}
	if id == "" {
		return "", nil, fmt.Errorf("@prop requires an entity ID and key=value pairs")
	}
	props := make(map[string]any)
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
		val, nextPos, err := scanPropValue(s, pos+eqIdx+1)
		if err != nil {
			return "", nil, fmt.Errorf("@prop %q key %q: %w", id, key, err)
		}
		props[key] = val
		pos = nextPos
	}
	return id, props, nil
}

func scanPropValue(s string, pos int) (string, int, error) {
	if pos >= len(s) {
		return "", pos, nil
	}
	if s[pos] == '"' {
		val, endPos, err := scanQuotedString(s, pos)
		if err != nil {
			return "", pos, err
		}
		return val, skipSpaces(s, endPos), nil
	}
	start := pos
	for pos < len(s) && s[pos] != ' ' && s[pos] != '\t' {
		pos++
	}
	return s[start:pos], skipSpaces(s, pos), nil
}
