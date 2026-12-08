package canvas

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"ofam.dev/o-mmd/subsystems/values"
)

func plainText(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\t':
			return ' '
		case r == '\n':
			return r
		case unicode.IsControl(r), r == '\u2028', r == '\u2029':
			return -1
		default:
			return r
		}
	}, s)
}

func plainLines(s string) []string { return strings.Split(plainText(s), "\n") }

func textSize(text values.TextMetrics, s string) values.Size {
	lines := plainLines(s)
	w := 0
	for _, line := range lines {
		w = max(w, text.Width(line))
	}
	return values.Size{Width: w, Height: len(lines)}
}

func wrappedLines(text values.TextMetrics, s string, width int) []string {
	var out []string
	for _, line := range plainLines(s) {
		wrapped := text.Wrap(line, width)
		if len(wrapped) == 0 {
			out = append(out, "")
		} else {
			out = append(out, wrapped...)
		}
	}
	return out
}

func metricsOrDefault(text values.TextMetrics) values.TextMetrics {
	if text == nil {
		return runeMetrics{}
	}
	return text
}

// runeMetrics keeps a zero-value graph usable for plain cell text. Callers
// inject display metrics for grapheme boundaries and wide clusters.
type runeMetrics struct{}

func (runeMetrics) Width(s string) int { return utf8.RuneCountInString(s) }

func (runeMetrics) Wrap(s string, width int) []string {
	width = max(1, width)
	var lines []string
	start, n := 0, 0
	for offset := range s {
		if n == width {
			lines = append(lines, s[start:offset])
			start, n = offset, 0
		}
		n++
	}
	return append(lines, s[start:])
}
