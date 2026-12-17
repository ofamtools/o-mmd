package workspace

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"ofam.dev/ochazuke/ui"
)

// toneText is a run of text in one theme tone.
type toneText struct{ text, tone string }

func newToneText(text, tone string) toneText { return toneText{text: text, tone: tone} }

func (t toneText) width() int { return utf8.RuneCountInString(t.text) }

func (t toneText) draw(theme ui.Theme) string {
	style := theme.SGR(t.tone)
	if style == "" || t.text == "" {
		return t.text
	}
	return style + t.text + "\x1b[0m"
}

// from drops the first columns of the run.
func (t toneText) from(columns int) toneText {
	runes := []rune(t.text)
	t.text = string(runes[min(max(columns, 0), len(runes)):])
	return t
}

// firstTone is the first tone the theme draws with a style.
func firstTone(theme ui.Theme, tones ...string) string {
	for _, tone := range tones {
		if theme.SGR(tone) != "" {
			return tone
		}
	}
	return ""
}

// selectionTone paints the whole selected slot, brighter in the focused pane.
func selectionTone(theme ui.Theme, focused bool) string {
	if focused {
		return firstTone(theme, "canvas.focus", "selected")
	}
	return firstTone(theme, "selected.inactive", "selected")
}

func (e *structuredEditor) view(theme ui.Theme, focused bool) ui.ViewNode {
	from, to := e.offset, len(e.lines)
	if e.size.Height > 0 {
		to = min(to, from+e.size.Height)
	}
	digits := len(fmt.Sprint(len(e.lines)))
	lines := make([]string, 0, to-from)
	for row := from; row < to; row++ {
		gutter := newToneText(fmt.Sprintf("  %*d ", digits, row+1), "muted")
		if row == e.row {
			gutter = newToneText(fmt.Sprintf("▸ %*d ", digits, row+1), "accent")
		}
		spans, start, end := e.spans(row, selectionTone(theme, focused))
		shift := 0
		if width := e.size.Width - gutter.width(); e.size.Width > 0 && end > width {
			shift = min(start, end-width)
		}
		lines = append(lines, gutter.draw(theme)+drawSpans(theme, spans, shift))
	}
	return ui.ViewNode{
		ID: "raw", Kind: ui.KindRaw, Scope: "structured", Focusable: true,
		Facts: map[string]any{"line": e.row, "slot": e.slotIndex()},
		Props: map[string]any{"lines": lines},
	}
}

func drawSpans(theme ui.Theme, spans []toneText, shift int) string {
	var out strings.Builder
	for _, span := range spans {
		out.WriteString(span.from(shift).draw(theme))
		shift = max(shift-span.width(), 0)
	}
	return out.String()
}

// spans projects a row. On the active row start and end are the columns of the
// selected slot.
func (e *structuredEditor) spans(row int, selected string) (spans []toneText, start, end int) {
	line := e.lines[row]
	active := row == e.row
	column := 0
	add := func(text, tone string) {
		spans = append(spans, newToneText(text, tone))
		column += utf8.RuneCountInString(text)
	}
	indent := line.indentation()
	add(strings.ReplaceAll(line.zoomMargin(), "\t", " ")+indentGuides(indent), "muted")
	add(strings.TrimPrefix(line.opening(), indent), "muted")
	wrapper, body := line.schema().enclosed()
	for i, cell := range line.slots() {
		chosen := active && i == e.slotIndex()
		add(cell.leading(), "muted")
		if chosen {
			start = column
		}
		add(e.cellText(cell, chosen), cellTone(cell, chosen, selected))
		if chosen {
			end = column
		}
		closing := "muted"
		if active && i == body && e.slotIndex() == wrapper {
			closing = selected
		}
		add(cell.trailing(), closing)
	}
	add(strings.TrimRight(line.ending(), "\r"), "muted")
	if active {
		add(e.prompt(), "muted")
	}
	return spans, start, end
}

func (e *structuredEditor) cellText(cell lineCell, chosen bool) string {
	switch {
	case chosen && e.editing():
		return withCaret(*e.draft)
	case cell.filled():
		return strings.ReplaceAll(cell.source(), "\t", " ")
	default:
		return cell.schema().hint()
	}
}

func cellTone(cell lineCell, chosen bool, selected string) string {
	switch {
	case chosen:
		return selected
	case cell.filled():
		return cell.schema().toneFor(cell.source())
	default:
		return "muted"
	}
}

// indentGuides draws a guide at every second column of the indentation.
func indentGuides(indent string) string {
	indent = strings.ReplaceAll(indent, "\t", "  ")
	return strings.Repeat("┊ ", len(indent)/2) + strings.Repeat(" ", len(indent)%2)
}

// prompt says what the selected slot is, or what the code buffer can become.
func (e *structuredEditor) prompt() string {
	if e.active().empty() {
		return e.active().schema().hint()
	}
	cell, ok := e.cell()
	if !ok {
		return ""
	}
	name := "   " + cell.schema().name()
	if e.code != "" {
		var options []string
		for _, choice := range e.matches(e.code) {
			options = append(options, fmt.Sprintf("[%s] %s", choice.shortcut(), choice.caption()))
		}
		return name + " " + e.code + "▏ " + strings.Join(options, " · ")
	}
	choices := e.choices()
	if i := e.currentChoice(choices); i >= 0 && cell.filled() {
		return fmt.Sprintf("%s [%s] %s", name, choices[i].shortcut(), choices[i].caption())
	}
	return name
}
