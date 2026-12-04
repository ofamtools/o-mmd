package codec

import (
	"fmt"
	"slices"
	"strings"
	"unicode"

	"ofam.dev/o-mmd/domain"
)

func parseNodeOrEdgeStatement(stmt string, shapes []domain.ShapeSpec, edges []domain.EdgeSpec) ([]parsedNode, []domain.EdgeData, error) {
	var allNodes []parsedNode
	var allEdges []domain.EdgeData

	lhs, pos, err := parseNodeGroup(stmt, 0, shapes)
	if err != nil {
		return nil, nil, err
	}
	allNodes = append(allNodes, lhs...)

	for {
		pos = skipSpaces(stmt, pos)
		if pos >= len(stmt) {
			break
		}
		kind, label, nextPos, ok, eerr := parseEdgeOp(stmt, pos, edges)
		if eerr != nil {
			return allNodes, allEdges, eerr
		}
		if !ok {
			return allNodes, allEdges, fmt.Errorf("unexpected token %q", stmt[pos:])
		}
		rhs, afterRHS, rerr := parseNodeGroup(stmt, nextPos, shapes)
		if rerr != nil {
			return allNodes, allEdges, rerr
		}
		allNodes = append(allNodes, rhs...)
		for _, src := range lhs {
			for _, dst := range rhs {
				allEdges = append(allEdges, domain.EdgeData{
					From:  src.id,
					To:    dst.id,
					Label: label,
					Kind:  kind,
				})
			}
		}
		lhs = rhs
		pos = afterRHS
	}
	return allNodes, allEdges, nil
}

func parseNodeGroup(s string, pos int, shapes []domain.ShapeSpec) ([]parsedNode, int, error) {
	first, pos, err := parseNodeExpr(s, pos, shapes)
	if err != nil {
		return nil, pos, err
	}
	group := []parsedNode{first}
	for {
		next := skipSpaces(s, pos)
		if next >= len(s) || s[next] != '&' {
			return group, pos, nil
		}
		pn, after, err := parseNodeExpr(s, next+1, shapes)
		if err != nil {
			return group, after, err
		}
		group = append(group, pn)
		pos = after
	}
}

func parseNodeExpr(s string, pos int, shapes []domain.ShapeSpec) (parsedNode, int, error) {
	pos = skipSpaces(s, pos)
	id, pos := scanNodeID(s, pos)
	if id == "" {
		return parsedNode{}, pos, fmt.Errorf("expected node ID near %q", s[pos:])
	}
	pn := parsedNode{id: id}

	// Match shape delimiters longest-open-first from domain.DefaultRegistry().Shapes().
	for _, spec := range shapes {
		if strings.HasPrefix(s[pos:], spec.Open) {
			lbl, endPos, err := scanDelimitedContent(s, pos, spec.Open, spec.Close)
			if err != nil {
				return parsedNode{}, pos, fmt.Errorf("node %q: %w", id, err)
			}
			pn.shape = spec.ID
			pn.label = lbl
			pn.hasShape = true
			pos = endPos
			break
		}
	}

	// Optional :::className suffix.
	if strings.HasPrefix(s[pos:], ":::") {
		pos += 3
		cls, endPos := scanIdentifier(s, pos)
		if cls == "" {
			return parsedNode{}, pos, fmt.Errorf("node %q: expected class name after ':::'", id)
		}
		pn.class = cls
		pos = endPos
	}
	return pn, pos, nil
}

func parseEdgeOp(s string, pos int, edges []domain.EdgeSpec) (kind, label string, nextPos int, ok bool, err error) {
	pos = skipSpaces(s, pos)
	if pos >= len(s) {
		return "", "", pos, false, nil
	}

	// 1. Registry edge tokens (matched longest-first: <--> / -.-> before --> / ==> / ---).
	for _, spec := range edges {
		if !strings.HasPrefix(s[pos:], spec.Token) {
			continue
		}
		afterTok := pos + len(spec.Token)
		afterSpaces := skipSpaces(s, afterTok)
		// Pipe label (e.g. -->|label| or --> |label|).
		pipeSuffix := spec.LabeledSuffix
		if pipeSuffix == "" {
			pipeSuffix = "|"
		}
		pipeOpen := "|"
		if strings.HasPrefix(spec.LabeledPrefix, spec.Token) && len(spec.LabeledPrefix) > len(spec.Token) {
			pipeOpen = spec.LabeledPrefix[len(spec.Token):]
		}
		if strings.HasPrefix(s[afterSpaces:], pipeOpen) {
			lbl, endPos, perr := scanDelimitedContent(s, afterSpaces, pipeOpen, pipeSuffix)
			if perr != nil {
				return "", "", pos, false, fmt.Errorf("edge label: %w", perr)
			}
			return spec.ID, lbl, endPos, true, nil
		}
		return spec.ID, "", afterTok, true, nil
	}

	// 2. Inline-labeled edge syntax derived from registry edge kinds:
	//    -- label --> (arrow), -- label --- (open), -. label .-> (dotted), == label ==> (thick).
	type inlineForm struct {
		prefix string
		suffix string
		token  string
	}
	forms := []inlineForm{
		{prefix: "--", suffix: "-->", token: "-->"},
		{prefix: "--", suffix: "---", token: "---"},
		{prefix: "-.", suffix: ".->", token: "-.->"},
		{prefix: "==", suffix: "==>", token: "==>"},
	}

	bestIdx := -1
	var bestForm inlineForm
	for _, f := range forms {
		if !strings.HasPrefix(s[pos:], f.prefix) {
			continue
		}
		idx := findUnquoted(s, pos+len(f.prefix), f.suffix)
		if idx >= 0 && (bestIdx < 0 || idx < bestIdx) {
			bestIdx = idx
			bestForm = f
		}
	}
	if bestIdx >= 0 {
		edgeKind := edgeIDForToken(edges, bestForm.token)
		rawLbl := strings.TrimSpace(s[pos+len(bestForm.prefix) : bestIdx])
		lbl, uerr := unquoteIfWrapped(rawLbl)
		if uerr != nil {
			return "", "", pos, false, fmt.Errorf("inline edge label: %w", uerr)
		}
		return edgeKind, lbl, bestIdx + len(bestForm.suffix), true, nil
	}

	return "", "", pos, false, nil
}

func edgeIDForToken(edges []domain.EdgeSpec, token string) string {
	for _, e := range edges {
		if e.Token == token {
			return e.ID
		}
	}
	return "arrow"
}

func scanNodeID(s string, pos int) (string, int) {
	start := pos
	for pos < len(s) {
		ch := s[pos]
		if ch == '-' {
			// Stop before edge operators (-->, ---, -.->, -- label -->, -. label .->)
			// or trailing hyphen at end of token.
			if pos+1 >= len(s) {
				break
			}
			next := s[pos+1]
			if next == '-' || next == '.' || next == '>' || next == ' ' || next == '\t' {
				break
			}
			pos++
			continue
		}
		if isNodeIDByte(ch) {
			pos++
			continue
		}
		break
	}
	return s[start:pos], pos
}

func scanIdentifier(s string, pos int) (string, int) {
	start := pos
	for pos < len(s) && (isNodeIDByte(s[pos]) || s[pos] == '-') {
		pos++
	}
	return s[start:pos], pos
}

func isNodeIDByte(b byte) bool {
	return (b >= 'a' && b <= 'z') ||
		(b >= 'A' && b <= 'Z') ||
		(b >= '0' && b <= '9') ||
		b == '_' || b == '.'
}

func scanDelimitedContent(s string, pos int, open, close string) (string, int, error) {
	if !strings.HasPrefix(s[pos:], open) {
		return "", pos, fmt.Errorf("expected %q", open)
	}
	pos += len(open)
	wsPos := skipSpaces(s, pos)
	if wsPos < len(s) && s[wsPos] == '"' {
		val, endQ, err := scanQuotedString(s, wsPos)
		if err != nil {
			return "", pos, err
		}
		afterQ := skipSpaces(s, endQ)
		if !strings.HasPrefix(s[afterQ:], close) {
			return "", pos, fmt.Errorf("missing closing delimiter %q", close)
		}
		return val, afterQ + len(close), nil
	}
	endIdx := findUnquoted(s, pos, close)
	if endIdx < 0 {
		return "", pos, fmt.Errorf("missing closing delimiter %q", close)
	}
	raw := strings.TrimSpace(s[pos:endIdx])
	return raw, endIdx + len(close), nil
}

func scanQuotedString(s string, pos int) (string, int, error) {
	if pos >= len(s) || s[pos] != '"' {
		return "", pos, fmt.Errorf("expected opening quote")
	}
	pos++
	var b strings.Builder
	for pos < len(s) {
		ch := s[pos]
		if ch == '\\' && pos+1 < len(s) {
			next := s[pos+1]
			switch next {
			case '"', '\\':
				b.WriteByte(next)
			case 'n':
				b.WriteByte('\n')
			case 't':
				b.WriteByte('\t')
			default:
				b.WriteByte('\\')
				b.WriteByte(next)
			}
			pos += 2
			continue
		}
		if ch == '"' {
			return b.String(), pos + 1, nil
		}
		b.WriteByte(ch)
		pos++
	}
	return "", pos, fmt.Errorf("unterminated quoted string")
}

func unquoteIfWrapped(s string) (string, error) {
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		val, endPos, err := scanQuotedString(s, 0)
		if err != nil {
			return "", err
		}
		if endPos == len(s) {
			return val, nil
		}
	}
	return s, nil
}

func findUnquoted(s string, start int, target string) int {
	inQuote := false
	for i := start; i <= len(s)-len(target); i++ {
		if s[i] == '\\' && inQuote {
			i++
			continue
		}
		if s[i] == '"' {
			inQuote = !inQuote
			continue
		}
		if !inQuote && strings.HasPrefix(s[i:], target) {
			return i
		}
	}
	return -1
}

func splitSemicolonStatements(line string) []string {
	var out []string
	var cur strings.Builder
	inQuote := false
	for i := 0; i < len(line); i++ {
		ch := line[i]
		if ch == '\\' && inQuote && i+1 < len(line) {
			cur.WriteByte(ch)
			cur.WriteByte(line[i+1])
			i++
			continue
		}
		if ch == '"' {
			inQuote = !inQuote
			cur.WriteByte(ch)
			continue
		}
		if ch == ';' && !inQuote {
			part := strings.TrimSpace(cur.String())
			if part != "" {
				out = append(out, part)
			}
			cur.Reset()
			continue
		}
		cur.WriteByte(ch)
	}
	if part := strings.TrimSpace(cur.String()); part != "" {
		out = append(out, part)
	}
	return out
}

func skipSpaces(s string, pos int) int {
	for pos < len(s) && (s[pos] == ' ' || s[pos] == '\t') {
		pos++
	}
	return pos
}

func sanitizeID(label string) string {
	var b strings.Builder
	lastUnderscore := false
	for _, r := range strings.ToLower(strings.TrimSpace(label)) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			lastUnderscore = false
		} else if !lastUnderscore && b.Len() > 0 {
			b.WriteByte('_')
			lastUnderscore = true
		}
	}
	out := strings.TrimRight(b.String(), "_")
	if out == "" {
		return "group"
	}
	return out
}

func sortedShapesByOpenLen(shapes []domain.ShapeSpec) []domain.ShapeSpec {
	out := slices.Clone(shapes)
	slices.SortStableFunc(out, func(a, b domain.ShapeSpec) int {
		if len(a.Open) != len(b.Open) {
			return len(b.Open) - len(a.Open)
		}
		if len(a.Close) != len(b.Close) {
			return len(b.Close) - len(a.Close)
		}
		return strings.Compare(a.ID, b.ID)
	})
	return out
}

func sortedEdgesByTokenLen(edges []domain.EdgeSpec) []domain.EdgeSpec {
	out := slices.Clone(edges)
	slices.SortStableFunc(out, func(a, b domain.EdgeSpec) int {
		if len(a.Token) != len(b.Token) {
			return len(b.Token) - len(a.Token)
		}
		return strings.Compare(a.ID, b.ID)
	})
	return out
}
