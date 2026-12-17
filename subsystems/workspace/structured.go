package workspace

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"ofam.dev/o-mmd/subsystems/catalog"
	"ofam.dev/o-mmd/subsystems/diagrams"
	"ofam.dev/o-mmd/subsystems/values"
	"ofam.dev/ochazuke/core"
	"ofam.dev/ochazuke/widgets/input"
)

// structuredEditor edits Mermaid source as lines of selectable slots.
type structuredEditor struct {
	grammar lineGrammar
	source  values.Source
	lines   []sourceLine
	row     int
	column  int
	code    string
	draft   *input.Line
	filling bool
	size    values.Size
	offset  int
}

func (e *structuredEditor) configure(defs catalog.Definitions) error {
	grammar, err := newLineGrammar(defs)
	if err != nil {
		return err
	}
	e.grammar = grammar
	e.load(string(e.source.Bytes()))
	return nil
}

func (e *structuredEditor) sync(source values.Source) {
	e.source = source
	if content := string(source.Bytes()); e.lines == nil || content != e.content() {
		e.settle()
		e.load(content)
	}
}

func (e *structuredEditor) load(content string) {
	e.lines = e.grammar.parse(content)
	e.row = min(max(e.row, 0), len(e.lines)-1)
	e.scroll()
}

func (e *structuredEditor) content() string {
	rows := make([]string, len(e.lines))
	for i, line := range e.lines {
		rows[i] = line.String()
	}
	return strings.Join(rows, "\n")
}

func (e *structuredEditor) document() values.Source {
	return values.NewSource(e.source.Location(), e.source.Format(), []byte(e.content()))
}

func (e *structuredEditor) resize(size values.Size) {
	e.size = size
	e.scroll()
}

// scroll keeps the active line inside the measured pane.
func (e *structuredEditor) scroll() {
	height := e.size.Height
	if height <= 0 {
		e.offset = 0
		return
	}
	e.offset = min(max(e.offset, e.row-height+1), e.row, max(len(e.lines)-height, 0))
}

// settle leaves every typing state: the code buffer, the inline edit and the
// fill-in pass that follows a new line.
func (e *structuredEditor) settle() { e.code, e.draft, e.filling = "", nil, false }

func (e *structuredEditor) active() sourceLine {
	if e.row >= len(e.lines) {
		return sourceLine{}
	}
	return e.lines[e.row]
}

func (e *structuredEditor) slotIndex() int {
	return min(max(e.column, 0), max(len(e.active().slots())-1, 0))
}

func (e *structuredEditor) cell() (lineCell, bool) {
	cells := e.active().slots()
	if len(cells) == 0 {
		return lineCell{}, false
	}
	return cells[e.slotIndex()], true
}

func (e *structuredEditor) onCode() bool {
	cell, ok := e.cell()
	return ok && cell.schema().coded()
}

func (e *structuredEditor) onText() bool {
	cell, ok := e.cell()
	return ok && !cell.schema().coded()
}

func (e *structuredEditor) editing() bool { return e.draft != nil }

// step resolves a direction to an index in a list of size entries.
func step(direction string, index, size int) (int, error) {
	switch direction {
	case "next", "down":
		index++
	case "previous", "up":
		index--
	case "first":
		index = 0
	case "last":
		index = size - 1
	case "stay":
	default:
		return index, fmt.Errorf("unknown direction %q", direction)
	}
	return min(max(index, 0), max(size-1, 0)), nil
}

func (e *structuredEditor) moveLine(direction string) error {
	row, err := step(direction, e.row, len(e.lines))
	if err != nil {
		return err
	}
	e.settle()
	e.row = row
	e.scroll()
	return nil
}

func (e *structuredEditor) moveSlot(direction string) error {
	column, err := step(direction, e.slotIndex(), len(e.active().slots()))
	if err != nil {
		return err
	}
	e.code, e.draft = "", nil
	e.column = column
	return nil
}

// replace swaps rows for new text and reads the whole source again, because a
// line can change the zoom level of every line after it.
func (e *structuredEditor) replace(from, to int, rows ...string) {
	content := make([]string, 0, len(e.lines)+len(rows))
	for _, line := range e.lines[:from] {
		content = append(content, line.String())
	}
	content = append(content, rows...)
	for _, line := range e.lines[to:] {
		content = append(content, line.String())
	}
	e.load(strings.Join(content, "\n"))
}

func (e *structuredEditor) openLine(direction string) error {
	at := e.row
	switch direction {
	case "below":
		at++
	case "above":
	default:
		return fmt.Errorf("unknown direction %q", direction)
	}
	e.settle()
	e.row, e.column = at, 0
	e.replace(at, at, "")
	return nil
}

func (e *structuredEditor) deleteLine() {
	e.settle()
	if len(e.lines) == 1 {
		e.replace(0, 1, "")
		return
	}
	e.replace(e.row, e.row+1)
}

// shiftLine trades places with a neighbor. A line that crosses the edge of a
// zoom level takes on the margin of the level it enters.
func (e *structuredEditor) shiftLine(direction string) error {
	target, err := step(direction, e.row, len(e.lines))
	if err != nil || target == e.row {
		return err
	}
	e.settle()
	moved, neighbor := e.lines[e.row], e.lines[target]
	from := min(e.row, target)
	crossing := neighbor.nests("open") && target > e.row || neighbor.nests("close") && target < e.row
	switch {
	case moved.empty():
	case crossing:
		moved = moved.at(e.innerMargin(neighbor), nil)
	case neighbor.nests("open") || neighbor.nests("close"):
		moved = moved.at(neighbor.zoomMargin(), nil)
	}
	rows := []string{neighbor.String(), moved.String()}
	if target < e.row {
		slices.Reverse(rows)
	}
	e.row = target
	e.replace(from, from+2, rows...)
	return nil
}

func (e *structuredEditor) innerMargin(edge sourceLine) string {
	return edge.zoomMargin() + edge.indentation() + e.grammar.marker() + " "
}

// insert writes a line of the named type on a blank row, or on a new row below
// a used one, and selects the slot to fill in first.
func (e *structuredEditor) insert(id, value, focus string, replace bool) error {
	kind, ok := e.grammar.lineType(id)
	if !ok {
		return fmt.Errorf("unknown line type %q", id)
	}
	row := e.row
	if !e.active().empty() {
		row++
	}
	margin, indent := e.placement(row)
	line := kind.blank(indent).at(margin, e.pathAt(row))
	expanded, _ := kind.expansion()
	line, err := e.fillDefaults(line, row, func(slot string) string {
		if slot == expanded.name() {
			return value
		}
		return ""
	})
	if err != nil {
		return err
	}
	rows := []string{line.String()}
	if closing, ok := e.grammar.lineType(kind.closingType()); ok {
		last, err := e.fillDefaults(closing.blank(indent).at(margin, nil), row, func(slot string) string {
			if fixed := kind.closingValue(slot); fixed != "" {
				return fixed
			}
			return line.text(slot)
		})
		if err != nil {
			return err
		}
		rows = append(rows, last.String())
	}
	used := row
	if row == e.row {
		used++
	}
	e.settle()
	e.row, e.column, e.filling = row, max(kind.slotIndex(focus), 0), replace
	e.replace(row, used, rows...)
	return nil
}

// placement is the zoom margin and indentation a new line on row takes from
// the written line above it.
func (e *structuredEditor) placement(row int) (margin, indent string) {
	for _, line := range slices.Backward(e.lines[:row]) {
		if line.empty() {
			continue
		}
		if _, opens := line.opens(); opens {
			return e.innerMargin(line), ""
		}
		if line.schema().indentsChildren() {
			return line.zoomMargin(), line.indentation() + "  "
		}
		return line.zoomMargin(), line.indentation()
	}
	return "", ""
}

func (e *structuredEditor) pathAt(row int) []string {
	for _, line := range slices.Backward(e.lines[:row]) {
		if id, opens := line.opens(); opens {
			return append(line.zoomPath(), id)
		}
		return line.zoomPath()
	}
	return nil
}

// fillDefaults gives a new line its starting values: the given ones first,
// then each slot's own default.
func (e *structuredEditor) fillDefaults(line sourceLine, row int, given func(string) string) (sourceLine, error) {
	for i, cell := range line.slots() {
		slot := cell.schema()
		value := given(slot.name())
		if value == "" {
			value = e.defaultFor(slot, row, line.zoomPath())
		}
		if value == "" {
			continue
		}
		if choice, ok := findChoice(slot.catalogChoices(), value); ok {
			line = line.choose(i, choice)
			continue
		}
		next, err := line.write(i, value)
		if err != nil {
			return line, err
		}
		line = next
	}
	return line, nil
}

func (e *structuredEditor) defaultFor(slot lineSlot, row int, path []string) string {
	if prefix := slot.uniquePrefix(); prefix != "" {
		taken := e.names(func(lineSlot) bool { return true }, e.lines)
		for n := 1; ; n++ {
			if id := prefix + strconv.Itoa(n); !slices.Contains(taken, id) {
				return id
			}
		}
	}
	if rank := slot.recentRank(); rank > 0 {
		if ids := e.recentNames(slot, row, path); len(ids) > 0 {
			return ids[min(rank, len(ids))-1]
		}
	}
	return slot.defaultValue()
}

// recentNames lists the names a reference may take, nearest above row first.
func (e *structuredEditor) recentNames(slot lineSlot, row int, path []string) []string {
	above := e.references(slot, path, e.lines[:row])
	slices.Reverse(above)
	for _, id := range e.references(slot, path, e.lines) {
		if !slices.Contains(above, id) {
			above = append(above, id)
		}
	}
	return above
}

// names collects the values of matching slots, each at its last mention.
func (e *structuredEditor) names(match func(lineSlot) bool, lines []sourceLine) []string {
	var ids []string
	for _, line := range lines {
		for _, cell := range line.slots() {
			if id := cell.value(); id != "" && match(cell.schema()) {
				ids = append(slices.DeleteFunc(ids, func(known string) bool { return known == id }), id)
			}
		}
	}
	return ids
}

// references are the names the source itself declares for a slot's source
// kinds. A "level:" kind stays inside its own zoom level.
func (e *structuredEditor) references(slot lineSlot, path []string, lines []sourceLine) []string {
	var ids []string
	for _, kind := range slot.sourceKinds() {
		scope := lines
		if strings.HasPrefix(kind, "level:") {
			scope = slices.DeleteFunc(slices.Clone(lines), func(line sourceLine) bool { return !line.in(path) })
		}
		ids = append(ids, e.names(func(other lineSlot) bool { return other.defines(kind) }, scope)...)
	}
	return ids
}

// choices are the values the selected coded slot can take.
func (e *structuredEditor) choices() []lineChoice {
	cell, ok := e.cell()
	if !ok || !cell.schema().coded() {
		return nil
	}
	slot := cell.schema()
	choices := slot.catalogChoices()
	names := append(e.references(slot, e.active().zoomPath(), e.lines), cell.source())
	for _, id := range names {
		if id != "" && !slices.ContainsFunc(choices, func(choice lineChoice) bool { return choice.writes(id) }) {
			choices = append(choices, newLineChoice(id, nil))
		}
	}
	if none, ok := slot.none(); ok {
		choices = append(choices, none)
	}
	return choices
}

func (e *structuredEditor) currentChoice(choices []lineChoice) int {
	cell, _ := e.cell()
	return slices.IndexFunc(choices, func(choice lineChoice) bool { return choice.writes(cell.source()) })
}

func (e *structuredEditor) lineTypes() []lineType { return e.grammar.lineTypes() }

func (e *structuredEditor) put(line sourceLine) { e.replace(e.row, e.row+1, line.String()) }

func (e *structuredEditor) choose(choice lineChoice) {
	e.code = ""
	e.put(e.active().choose(e.slotIndex(), choice))
}

func (e *structuredEditor) cycle(direction string) error {
	choices := e.choices()
	if len(choices) == 0 {
		return fmt.Errorf("the selected slot has no choices to cycle")
	}
	index := e.currentChoice(choices)
	switch direction {
	case "next":
		index++
	case "previous":
		index = max(index, 0) - 1
	default:
		return fmt.Errorf("unknown direction %q", direction)
	}
	e.choose(choices[(index+len(choices))%len(choices)])
	return nil
}

// set writes a choice ID, or plain text for a text slot.
func (e *structuredEditor) set(value string) error {
	cell, ok := e.cell()
	if !ok {
		return fmt.Errorf("this line has no slot to set")
	}
	if cell.schema().coded() {
		choice, known := findChoice(e.choices(), value)
		if !known {
			return fmt.Errorf("%q is not a %s", value, cell.schema().name())
		}
		e.choose(choice)
		return nil
	}
	line, err := e.active().write(e.slotIndex(), value)
	if err == nil {
		e.put(line)
	}
	return err
}

// clear empties an optional slot. With a code half typed it drops the last key.
func (e *structuredEditor) clear() error {
	if e.code != "" {
		keys := []rune(e.code)
		e.code = string(keys[:len(keys)-1])
		return nil
	}
	cell, ok := e.cell()
	if !ok || !cell.schema().clearable() {
		return fmt.Errorf("the selected slot is required")
	}
	if cell.schema().coded() {
		e.choose(noChoice(""))
		return nil
	}
	return e.set("")
}

func (e *structuredEditor) edit() {
	if cell, ok := e.cell(); ok && !cell.schema().coded() {
		e.startDraft(cell.value())
	}
}

func (e *structuredEditor) startDraft(value string) {
	e.draft = &input.Line{}
	e.draft.Set(value)
}

// commit stores the typed text or code, then moves. An empty draft of a
// required slot keeps the old text.
func (e *structuredEditor) commit(direction string) error {
	if err := e.store(); err != nil {
		return err
	}
	last := e.slotIndex() == len(e.active().slots())-1
	if direction == "next" && last {
		e.filling = false
	}
	return e.moveSlot(direction)
}

func (e *structuredEditor) store() error {
	if e.code != "" {
		matches := e.matches(e.code)
		if len(matches) == 0 {
			return fmt.Errorf("no choice starts with %q", e.code)
		}
		e.choose(matches[0])
		return nil
	}
	if e.draft == nil {
		return nil
	}
	cell, _ := e.cell()
	value := e.draft.Value()
	if value != cell.value() && (value != "" || cell.schema().clearable()) {
		if err := e.set(value); err != nil {
			return err
		}
	}
	e.draft = nil
	return nil
}

// leave ends typing and keeps an inline edit; a half-typed code is dropped.
func (e *structuredEditor) leave() error {
	e.code, e.filling = "", false
	return e.store()
}

// typeKey feeds one printable key to the selected slot.
func (e *structuredEditor) typeKey(inserted string, replace bool) error {
	inserted = strings.NewReplacer("\r", "", "\n", " ").Replace(inserted)
	switch {
	case inserted == "":
	case e.editing():
		e.draft.Insert(inserted)
	case e.onCode():
		return e.typeCode(inserted)
	case e.onText() && replace:
		e.startDraft(inserted)
	case e.active().empty():
		return fmt.Errorf("no line type on %q: p lists them all", inserted)
	}
	return nil
}

// typeCode extends the code buffer and commits it once only one choice is left
// and its code is complete.
func (e *structuredEditor) typeCode(key string) error {
	code := e.code + key
	matches := e.matches(code)
	if len(matches) == 0 {
		return fmt.Errorf("no choice starts with %q", code)
	}
	e.code = code
	if len(matches) == 1 && e.spells(matches[0], code) {
		e.choose(matches[0])
	}
	return nil
}

func (e *structuredEditor) spells(choice lineChoice, code string) bool {
	cell, _ := e.cell()
	return slices.Contains(cell.schema().codes(choice), code)
}

// matches lists the choices a code can still become, an exact one first.
func (e *structuredEditor) matches(code string) []lineChoice {
	cell, _ := e.cell()
	var matches []lineChoice
	for _, choice := range e.choices() {
		if !slices.ContainsFunc(cell.schema().codes(choice), func(known string) bool { return strings.HasPrefix(known, code) }) {
			continue
		}
		if e.spells(choice, code) {
			matches = slices.Insert(matches, 0, choice)
		} else {
			matches = append(matches, choice)
		}
	}
	return matches
}

func (e *structuredEditor) widget(command string) {
	if e.draft != nil {
		e.draft.HandleCommand(core.Command{ID: command})
	}
}

// claims lists the keys the selected slot takes as text or as a code. Bindings
// on those keys stand aside.
func (e *structuredEditor) claims() []string {
	printable := func() []string {
		keys := make([]string, 0, '~'-'!'+1)
		for key := '!'; key <= '~'; key++ {
			keys = append(keys, string(key))
		}
		return keys
	}
	switch {
	case e.code != "":
		return printable()
	case e.filling && e.onText():
		return append(printable(), "space")
	}
	cell, _ := e.cell()
	var keys []string
	for _, choice := range e.choices() {
		for _, code := range cell.schema().codes(choice) {
			if key := string([]rune(code)[0]); !slices.Contains(keys, key) {
				keys = append(keys, key)
			}
		}
	}
	return keys
}

func (e *structuredEditor) state() string {
	switch {
	case e.editing():
		return "edit"
	case e.code != "":
		return "code " + e.code
	case e.filling:
		return "fill"
	default:
		return "select"
	}
}

func (e *structuredEditor) facts() map[string]any {
	line := e.active()
	facts := map[string]any{
		"rawMode": "structured " + e.state(), "lineType": line.schema().name(), "lineBlank": line.empty(),
		"slotEditing": e.editing(), "slotFilling": e.filling, "slotCode": e.code, "slotClaims": e.claims(),
		"slot": "", "slotKind": "", "slotOptional": false,
	}
	if cell, ok := e.cell(); ok {
		slot := cell.schema()
		facts["slot"], facts["slotKind"], facts["slotOptional"] = slot.name(), slot.kindName(), slot.clearable()
	}
	return facts
}

// target is the diagram entity the active line describes.
func (e *structuredEditor) target(graph diagrams.Diagram) (values.Ref, bool) {
	return e.subject(e.row, graph)
}

func (e *structuredEditor) subject(row int, graph diagrams.Diagram) (values.Ref, bool) {
	line := e.lines[row]
	kind, id := line.schema().about("kind"), line.text(line.schema().about("slot"))
	if id == "" {
		return values.Ref{}, false
	}
	path := diagrams.Path(line.zoomPath()...)
	level, ok := graph.Level(path)
	if !ok {
		return values.Ref{}, false
	}
	if kind == diagrams.KindEdge {
		return e.edgeAt(row, id, level)
	}
	ref := values.NewRef(kind, id, path)
	if kind == diagrams.KindStyle {
		_, known := graph.Class(id)
		return ref, known
	}
	entity, known := level.Entity(ref)
	if !known && kind == diagrams.KindNode {
		// A property line may describe an edge by its ID.
		entity, known = level.Edge(id)
	}
	return entity.Ref(), known
}

// edgeAt finds the edge of a line among parallel edges by its position.
func (e *structuredEditor) edgeAt(row int, from string, level diagrams.Level) (values.Ref, bool) {
	line := e.lines[row]
	to := line.schema().about("to")
	earlier := 0
	for _, other := range e.lines[:row] {
		if other.schema().name() == line.schema().name() && other.in(line.zoomPath()) &&
			other.text(line.schema().about("slot")) == from && other.text(to) == line.text(to) {
			earlier++
		}
	}
	for _, edge := range level.Edges() {
		if edge.FromID() != from || edge.ToID() != line.text(to) {
			continue
		}
		if earlier == 0 {
			return edge.Ref(), true
		}
		earlier--
	}
	return values.Ref{}, false
}

// reveal moves to the first line that describes an entity.
func (e *structuredEditor) reveal(ref values.Ref, graph diagrams.Diagram) {
	if current, ok := e.target(graph); ok && current == ref {
		return
	}
	for row := range e.lines {
		if found, ok := e.subject(row, graph); ok && found == ref {
			e.settle()
			e.row, e.column = row, 0
			e.scroll()
			return
		}
	}
}
