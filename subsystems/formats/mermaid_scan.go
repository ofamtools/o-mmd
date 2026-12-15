package formats

import (
	"fmt"
	"strings"
	"unicode"
)

func parseNodeOrEdgeStatement(stmt string, shapes []shapeSyntax, edges []edgeSyntax) ([]parsedNode, []edgeWire, error) {
	var allNodes []parsedNode
	var allEdges []edgeWire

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
		spec, label, nextPos, ok, eerr := parseEdgeOp(stmt, pos, edges)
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
				allEdges = append(allEdges, spec.wire(src.identity(), dst.identity(), label))
			}
		}
		lhs = rhs
		pos = afterRHS
	}
	return allNodes, allEdges, nil
}

func parseNodeGroup(s string, pos int, shapes []shapeSyntax) ([]parsedNode, int, error) {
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

func parseNodeExpr(s string, pos int, shapes []shapeSyntax) (parsedNode, int, error) {
	pos = skipSpaces(s, pos)
	id, pos := scanNodeID(s, pos)
	if id == "" {
		return parsedNode{}, pos, fmt.Errorf("expected node ID near %q", s[pos:])
	}
	shape, label, end, err := scanShape(s, pos, shapes)
	if err != nil {
		return parsedNode{}, pos, fmt.Errorf("node %q: %w", id, err)
	}
	pos = end
	var class string

	// Optional :::className suffix.
	if strings.HasPrefix(s[pos:], ":::") {
		pos += 3
		cls, endPos := scanIdentifier(s, pos)
		if cls == "" {
			return parsedNode{}, pos, fmt.Errorf("node %q: expected class name after ':::'", id)
		}
		class = cls
		pos = endPos
	}
	return parsedNode{id: id, shape: shape, label: label, class: class, hasShape: shape != ""}, pos, nil
}

func scanShape(s string, pos int, shapes []shapeSyntax) (id, label string, end int, err error) {
	for _, shape := range shapes {
		if strings.HasPrefix(s[pos:], shape.opening()) {
			label, end, err := scanDelimitedContent(s, pos, shape.opening(), shape.closing())
			return shape.key(), label, end, err
		}
	}
	return "", "", pos, nil
}

func parseEdgeOp(s string, pos int, edges []edgeSyntax) (spec edgeSyntax, label string, nextPos int, ok bool, err error) {
	pos = skipSpaces(s, pos)
	if pos >= len(s) {
		return edgeSyntax{}, "", pos, false, nil
	}

	for _, spec := range edges {
		if strings.HasPrefix(s[pos:], spec.operator()) {
			return scanEdgeToken(s, pos, spec)
		}
	}
	return scanInlineEdge(s, pos, edges)
}

func scanEdgeToken(s string, pos int, spec edgeSyntax) (edgeSyntax, string, int, bool, error) {
	after := pos + len(spec.operator())
	labelStart := skipSpaces(s, after)
	prefix, close := spec.pipe()
	open := strings.TrimPrefix(prefix, spec.operator())
	if !strings.HasPrefix(s[labelStart:], open) {
		return spec, "", after, true, nil
	}
	label, end, err := scanDelimitedContent(s, labelStart, open, close)
	if err != nil {
		return edgeSyntax{}, "", pos, false, fmt.Errorf("edge label: %w", err)
	}
	return spec, label, end, true, nil
}

func scanInlineEdge(s string, pos int, edges []edgeSyntax) (edgeSyntax, string, int, bool, error) {
	best := -1
	var matched edgeSyntax
	var matchedLeft, matchedRight string
	for _, edge := range edges {
		left, right := edge.inline()
		if left == "" || right == "" || !strings.HasPrefix(s[pos:], left) {
			continue
		}
		end := findUnquoted(s, pos+len(left), right)
		if end >= 0 && (best < 0 || end < best) {
			best, matched, matchedLeft, matchedRight = end, edge, left, right
		}
	}
	if best < 0 {
		return edgeSyntax{}, "", pos, false, nil
	}
	label, err := unquoteIfWrapped(strings.TrimSpace(s[pos+len(matchedLeft) : best]))
	if err != nil {
		return edgeSyntax{}, "", pos, false, fmt.Errorf("inline edge label: %w", err)
	}
	return matched, label, best + len(matchedRight), true, nil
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
