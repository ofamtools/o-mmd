package presentation

import (
	"strings"
	"unicode/utf8"

	"ofam.dev/ochazuke/buffer"
)

// textMetrics uses the same grapheme clipping as the native terminal renderer.
type textMetrics struct{}

func (textMetrics) Width(text string) int {
	if asciiCells(text) {
		return len(text)
	}
	// A trailing sentinel preserves the width of spaces in the original text.
	// Four cells per input byte bounds the native buffer's tab expansion.
	width := 4*len(text) + 1
	line := nativeLine(text+"x", width)
	return width - 1 - (len(line) - len(strings.TrimRight(line, " ")))
}

func (textMetrics) Wrap(text string, width int) []string {
	width = max(width, 1)
	var lines []string
	for text != "" {
		prefix := fittingPrefix(text, width)
		if prefix == "" {
			// A one-column window still needs the whole wide grapheme so
			// canvas can clip its two halves together.
			prefix = fittingPrefix(text, 2)
		}
		if prefix == "" {
			_, size := utf8.DecodeRuneInString(text)
			prefix = text[:size]
		}
		lines = append(lines, prefix)
		text = text[len(prefix):]
	}
	return lines
}

func fittingPrefix(text string, width int) string {
	if width < 1 {
		return ""
	}
	if asciiCells(text) {
		return text[:min(len(text), width)]
	}
	line := nativeLine(text, width)
	end := 0
	for end < min(len(line), len(text)) && line[end] == text[end] {
		end++
	}
	return text[:end]
}

func nativeLine(text string, width int) string {
	cells := buffer.New(width, 1)
	cells.SetLine(0, text)
	return cells.String()
}

func asciiCells(text string) bool {
	for i := range len(text) {
		if text[i] < ' ' || text[i] > '~' {
			return false
		}
	}
	return true
}

func clip(text string, width int) string {
	switch {
	case width <= 0:
		return ""
	case (textMetrics{}).Width(text) <= width:
		return text
	default:
		return fittingPrefix(text, width-1) + "…"
	}
}
