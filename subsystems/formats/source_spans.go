package formats

import (
	"slices"
	"strings"

	"ofam.dev/o-mmd/subsystems/values"
)

// Coordinates are one-based, with zero-based, end-exclusive byte offsets.
type sourceSpans struct {
	location values.Location
	lines    []int
}

func newSourceSpans(location values.Location, content string) sourceSpans {
	starts := []int{0}
	for i := 0; i < len(content); i++ {
		if content[i] == '\n' {
			starts = append(starts, i+1)
		}
	}
	return sourceSpans{location: location, lines: starts}
}

func (s sourceSpans) point(offset int) values.Point {
	index, exact := slices.BinarySearch(s.lines, offset)
	if !exact {
		index--
	}
	return values.Point{X: offset - s.lines[index] + 1, Y: index + 1}
}

func (s sourceSpans) span(start, end int) values.Span {
	return values.NewSpanWithOffsets(s.location, s.point(start), s.point(end), start, end)
}

func mermaidLines(content string, spans sourceSpans) []values.Token {
	var tokens []values.Token
	offset := 0
	for line := range strings.SplitSeq(content, "\n") {
		end := offset + len(strings.TrimSuffix(line, "\r"))
		tokens = append(tokens, values.NewToken("line", strings.TrimSuffix(line, "\r"), spans.span(offset, end)))
		offset += len(line) + 1
	}
	return tokens
}

func zoomLine(token values.Token, text string, delta int) values.Token {
	span := token.Span()
	start, end, _ := span.Offsets()
	point := span.Start()
	point.X += delta
	return values.NewToken(token.Kind(), text,
		values.NewSpanWithOffsets(span.Location(), point, span.End(), start+delta, end))
}
