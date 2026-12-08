package formats

import (
	"fmt"
	"slices"
	"strings"
)

func parseHeaderLine(trimmed string, reg mermaidGrammar) (dialect string, dir string, matched bool, err error) {
	cleaned := strings.TrimSpace(strings.TrimRight(trimmed, ";"))
	fields := strings.Fields(cleaned)
	if len(fields) == 0 {
		return "", "", false, nil
	}
	kw := strings.ToLower(fields[0])
	for _, d := range reg.diagramDialects() {
		if d.matches(kw) {
			if len(fields) == 1 {
				return d.key(), d.defaultFlow(), true, nil
			}
			if len(fields) > 2 {
				return d.key(), d.defaultFlow(), true, fmt.Errorf("unexpected tokens in %s header", fields[0])
			}
			dir, ok := d.normalize(fields[1])
			if !ok || !d.permits(dir) {
				return d.key(), d.defaultFlow(), true, fmt.Errorf("invalid direction %q in %s header", fields[1], fields[0])
			}
			return d.key(), dir, true, nil
		}
	}
	return "", "", false, nil
}

func normalizeDirection(tok string) (string, bool) {
	switch strings.ToUpper(strings.TrimSpace(tok)) {
	case "TD", "TB":
		return "TD", true
	case "LR":
		return "LR", true
	case "BT":
		return "BT", true
	case "RL":
		return "RL", true
	default:
		return "", false
	}
}

func (d dialectSyntax) matches(kw string) bool {
	return strings.EqualFold(d.header, kw) || slices.ContainsFunc(d.aliases, func(a string) bool { return strings.EqualFold(a, kw) })
}

func (d dialectSyntax) permits(direction string) bool {
	return len(d.directions) == 0 || slices.Contains(d.directions, direction)
}

func (d dialectSyntax) normalize(direction string) (string, bool) {
	tok := strings.ToUpper(strings.TrimSpace(direction))
	if slices.Contains(d.directions, tok) {
		return tok, true
	}
	return normalizeDirection(tok)
}
