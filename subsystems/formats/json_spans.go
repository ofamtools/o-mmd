package formats

import (
	"bytes"
	"encoding/json"
	"strings"

	"ofam.dev/o-mmd/subsystems/values"
)

// The normalizer preserves newlines but removes other bytes from comments and
// trailing commas. Track the origin of surviving bytes before reporting errors.
type jsonPositions struct {
	source  sourceSpans
	offsets []int
}

func newJSONPositions(location values.Location, raw, normalized string) jsonPositions {
	offsets := make([]int, 0, len(normalized)+1)
	for i := 0; i < len(raw) && len(offsets) < len(normalized); {
		next := normalized[len(offsets)]
		switch {
		case raw[i] == '"':
			end := jsonStringEnd(raw, i)
			for ; i < end && len(offsets) < len(normalized); i++ {
				offsets = append(offsets, i)
			}
		case strings.HasPrefix(raw[i:], "//"):
			i = lineCommentEnd(raw, i)
		case strings.HasPrefix(raw[i:], "/*"):
			i = appendCommentNewlines(raw, i, &offsets)
		default:
			if raw[i] == next {
				offsets = append(offsets, i)
			}
			i++
		}
	}
	return jsonPositions{source: newSourceSpans(location, raw), offsets: append(offsets, len(raw))}
}

func jsonStringEnd(raw string, start int) int {
	for i := start + 1; i < len(raw); i++ {
		switch raw[i] {
		case '\\':
			i++
		case '"':
			return i + 1
		}
	}
	return len(raw)
}

func lineCommentEnd(raw string, start int) int {
	if delta := strings.IndexByte(raw[start:], '\n'); delta >= 0 {
		return start + delta
	}
	return len(raw)
}

func appendCommentNewlines(raw string, start int, offsets *[]int) int {
	for i := start + 2; i < len(raw); i++ {
		if strings.HasPrefix(raw[i:], "*/") {
			return i + 2
		}
		if raw[i] == '\n' {
			*offsets = append(*offsets, i)
		}
	}
	return len(raw)
}

func (p jsonPositions) span(start, end int) values.Span {
	last := len(p.offsets) - 1
	first := p.offsets[min(max(start, 0), last)]
	if end <= start || start >= last {
		return p.source.span(first, first)
	}
	final := p.offsets[min(end-1, last-1)] + 1
	return p.source.span(first, final)
}

type linkSpans struct {
	fallback values.Span
	includes map[string]values.Span
	children map[string]linkSpans
}

func (l linkSpans) child(id string) linkSpans {
	if child, ok := l.children[id]; ok {
		return child
	}
	return linkSpans{fallback: l.fallback}
}

func (l linkSpans) include(id string) values.Span {
	if span, ok := l.includes[id]; ok {
		return span
	}
	return l.fallback
}

type jsonLinkScan struct {
	input     []byte
	decoder   *json.Decoder
	positions jsonPositions
}

func newLinkSpans(fallback values.Span, includes map[string]values.Span, children map[string]linkSpans) linkSpans {
	return linkSpans{fallback: fallback, includes: includes, children: children}
}

func newJSONLinkScan(clean []byte, positions jsonPositions) jsonLinkScan {
	return jsonLinkScan{input: clean, decoder: json.NewDecoder(bytes.NewReader(clean)), positions: positions}
}

func jsonChildLinks(clean []byte, positions jsonPositions) linkSpans {
	s := newJSONLinkScan(clean, positions)
	root := newLinkSpans(positions.span(0, 0), nil, nil)
	s.object(func(field string) {
		if strings.EqualFold(field, "root") {
			root = s.level()
		} else {
			s.skip()
		}
	})
	return root
}

func (s jsonLinkScan) level() linkSpans {
	includes := make(map[string]values.Span)
	children := make(map[string]linkSpans)
	fallback := s.positions.span(int(s.decoder.InputOffset()), int(s.decoder.InputOffset()))
	s.object(func(key string) {
		if strings.EqualFold(key, "nodes") {
			s.nodes(includes, children)
		} else {
			s.skip()
		}
	})
	return newLinkSpans(fallback, includes, children)
}

func (s jsonLinkScan) nodes(includes map[string]values.Span, children map[string]linkSpans) {
	s.object(func(id string) {
		s.object(func(field string) {
			switch {
			case strings.EqualFold(field, "childLink"):
				start := int(s.decoder.InputOffset())
				s.skip()
				end := int(s.decoder.InputOffset())
				for start < end && s.input[start] != '"' {
					start++
				}
				includes[id] = s.positions.span(start, end)
			case strings.EqualFold(field, "children"):
				children[id] = s.level()
			default:
				s.skip()
			}
		})
	})
}

func (s jsonLinkScan) object(field func(string)) {
	open, _ := s.decoder.Token()
	if open != json.Delim('{') {
		return // Optional wire objects may be null.
	}
	for s.decoder.More() {
		key, err := s.decoder.Token()
		if err != nil {
			return
		}
		field(key.(string)) // The wire decoder already accepted this object.
	}
	_, _ = s.decoder.Token()
}

func (s jsonLinkScan) skip() {
	var raw json.RawMessage
	_ = s.decoder.Decode(&raw)
}
