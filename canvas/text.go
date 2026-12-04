package canvas

import (
	"strings"
	"unicode"

	"ofam.dev/ochazuke/buffer"
)

// Labels are plain data. Buffer owns grapheme parsing and terminal cell widths;
// control characters cannot turn a label into terminal instructions.
func plainText(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\t' {
			return ' '
		}
		if r == '\n' {
			return r
		}
		if unicode.IsControl(r) || r == '\u2028' || r == '\u2029' {
			return -1
		}
		return r
	}, s)
}

func canonicalLine(s string) string {
	b := buffer.New(2*len(s)+2, 1)
	b.SetLine(0, s+"|")
	return strings.TrimSuffix(strings.TrimRight(b.String(), " "), "|")
}

func lineWidth(s string) int {
	// A final visible sentinel preserves trailing spaces and makes the count
	// independent of byte length, combining marks and wide grapheme clusters.
	b := buffer.New(2*len(s)+2, 1)
	b.SetLine(0, s+"|")
	out := b.String()
	return b.Width() - (len(out) - len(strings.TrimRight(out, " "))) - 1
}

func textSize(s string) (int, int) {
	lines := strings.Split(plainText(s), "\n")
	w := 0
	for _, line := range lines {
		w = max(w, lineWidth(line))
	}
	return w, len(lines)
}

func wrappedLines(s string, width int) []string {
	width = max(2, width)
	var out []string
	for _, line := range strings.Split(plainText(s), "\n") {
		line = canonicalLine(line)
		if line == "" {
			out = append(out, "")
			continue
		}
		for line != "" {
			b := buffer.New(width, 1)
			b.SetLine(0, line)
			prefix := b.String()
			// A clipped wide glyph leaves padding. Remove only padding which
			// was not part of the original string, retaining intentional spaces.
			for !strings.HasPrefix(line, prefix) && strings.HasSuffix(prefix, " ") {
				prefix = strings.TrimSuffix(prefix, " ")
			}
			if prefix == "" {
				// Standalone zero-width marks have no cell of their own.
				break
			}
			out = append(out, prefix)
			line = strings.TrimPrefix(line, prefix)
		}
	}
	if len(out) == 0 {
		return []string{""}
	}
	return out
}

func itemLines(item Item, width int, badges bool) []string {
	lines := wrappedLines(item.Label, width)
	if badges && item.Badge != "" {
		lines = append(lines, wrappedLines(item.Badge, width)...)
	}
	return lines
}
