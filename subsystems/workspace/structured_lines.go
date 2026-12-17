package workspace

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"ofam.dev/o-mmd/subsystems/catalog"
	"ofam.dev/o-mmd/subsystems/values"
)

// lineChoice is one value a coded slot accepts, with its source syntax.
type lineChoice struct {
	id      string
	code    string
	label   string
	open    string
	closing string
	aliases []string
}

func newLineChoice(id string, props []values.Property) lineChoice {
	read := func(keys ...string) string {
		for _, key := range keys {
			if value, ok := property(props, key); ok && text(value) != "" {
				return text(value)
			}
		}
		return ""
	}
	return lineChoice{
		id: id, code: read("code"), label: cmp.Or(read("label", "description"), id),
		open: cmp.Or(read("open", "token", "header"), id), closing: read("close"), aliases: recordStrings(props, "aliases"),
	}
}

// noChoice is the empty value of a slot that may be left out.
func noChoice(code string) lineChoice { return lineChoice{code: code, label: "none"} }

func (c lineChoice) key() string     { return c.id }
func (c lineChoice) syntax() string  { return c.open }
func (c lineChoice) closer() string  { return c.closing }
func (c lineChoice) caption() string { return c.label }

// shortcut is the code shown beside the choice; a choice without one is typed by its ID.
func (c lineChoice) shortcut() string { return cmp.Or(c.code, c.id) }

func (c lineChoice) tokens() []string { return append([]string{c.open}, c.aliases...) }

func (c lineChoice) writes(raw string) bool {
	return slices.ContainsFunc(c.tokens(), func(token string) bool { return strings.EqualFold(token, raw) })
}

// lineSlot is one declared spot on a line type.
type lineSlot struct {
	id          string
	kind        string
	placeholder string
	prefix      string
	suffix      string
	pattern     string
	bare        *regexp.Regexp
	whole       *regexp.Regexp
	reserved    []string
	initial     string
	unique      string
	declares    string
	wraps       string
	tone        string
	noneCode    string
	recent      int
	optional    bool
	pending     bool
	loose       bool
	symbols     bool
	sources     []string
	choices     []lineChoice
}

func newLineSlot(defs catalog.Definitions, row map[string]any) (lineSlot, error) {
	flag := func(key string) bool { on, _ := row[key].(bool); return on }
	sources := stringList(row["sources"])
	slot := lineSlot{
		id: text(row["id"]), kind: text(row["kind"]), placeholder: text(row["placeholder"]),
		prefix: text(row["prefix"]), suffix: text(row["suffix"]), initial: text(row["initial"]),
		unique: text(row["unique"]), declares: text(row["declares"]), wraps: text(row["wraps"]), tone: text(row["tone"]),
		noneCode: text(row["noneCode"]), recent: number(row["recent"]), sources: sources,
		choices:  catalogChoices(defs, sources, stringList(row["only"])),
		optional: flag("optional"), pending: flag("pending"), loose: flag("loose"), symbols: flag("symbols"),
	}
	return slot.withPattern(defs, text(row["pattern"]))
}

// withPattern resolves the named value pattern. A slot without one accepts
// exactly the syntax of its choices.
func (d lineSlot) withPattern(defs catalog.Definitions, name string) (lineSlot, error) {
	d.pattern = choicePattern(d.choices)
	if name != "" {
		ref := rootRef("line-pattern", name)
		entry, ok := defs.Lookup(ref)
		if !ok {
			return d, fmt.Errorf("slot %q: unknown catalog record line-pattern:%s", d.id, name)
		}
		d.pattern, d.reserved = definitionText(defs, ref, "pattern"), recordStrings(entry.Properties(), "reserved")
		if bare := definitionText(defs, ref, "bare"); bare != "" {
			compiled, err := regexp.Compile("^(?:" + bare + ")$")
			if err != nil {
				return d, fmt.Errorf("slot %q: %w", d.id, err)
			}
			d.bare = compiled
		}
	}
	whole, err := regexp.Compile("^(?:" + d.pattern + ")$")
	if err != nil {
		return d, fmt.Errorf("slot %q: %w", d.id, err)
	}
	d.whole = whole
	return d, nil
}

func catalogChoices(defs catalog.Definitions, sources, only []string) []lineChoice {
	var choices []lineChoice
	for _, kind := range sources {
		for _, entry := range defs.ByKind(kind) {
			if id := entry.Ref().ID(); len(only) == 0 || slices.Contains(only, id) {
				choices = append(choices, newLineChoice(id, entry.Properties()))
			}
		}
	}
	return choices
}

func choicePattern(choices []lineChoice) string {
	var tokens []string
	for _, choice := range choices {
		tokens = append(tokens, choice.tokens()...)
	}
	// The longest operator wins, as "-.->" over "-.-".
	slices.SortStableFunc(tokens, func(a, b string) int { return len(b) - len(a) })
	for i, token := range tokens {
		tokens[i] = regexp.QuoteMeta(token)
	}
	return "(?i:" + strings.Join(tokens, "|") + ")"
}

func (d lineSlot) name() string                    { return d.id }
func (d lineSlot) affixes() (before, after string) { return d.prefix, d.suffix }
func (d lineSlot) coded() bool                     { return d.kind == "code" }
func (d lineSlot) kindName() string                { return d.kind }
func (d lineSlot) hint() string                    { return d.placeholder }
func (d lineSlot) clearable() bool                 { return d.optional }
func (d lineSlot) wrapper() string                 { return d.wraps }
func (d lineSlot) sourceKinds() []string           { return d.sources }
func (d lineSlot) defines(kind string) bool {
	return d.declares == kind
}
func (d lineSlot) catalogChoices() []lineChoice { return slices.Clone(d.choices) }
func (d lineSlot) defaultValue() string         { return d.initial }
func (d lineSlot) uniquePrefix() string         { return d.unique }
func (d lineSlot) recentRank() int              { return d.recent }

// none is the choice that leaves the slot out, when cycling may reach it.
func (d lineSlot) none() (lineChoice, bool) {
	return noChoice(d.noneCode), d.optional && d.noneCode != ""
}

func (d lineSlot) toneFor(raw string) string { return strings.ReplaceAll(d.tone, "*", raw) }

// codes lists what a user may type to choose a value.
func (d lineSlot) codes(choice lineChoice) []string {
	codes := []string{choice.shortcut()}
	if d.symbols && choice.syntax() != codes[0] {
		codes = append(codes, choice.syntax())
	}
	return codes
}

// encode writes plain text in the slot's source syntax.
func (d lineSlot) encode(value, previous string) (string, error) {
	raw := value
	if d.bare != nil && (strings.HasPrefix(previous, `"`) || !d.bare.MatchString(value) ||
		slices.Contains(d.reserved, strings.ToLower(value))) {
		raw = `"` + sourceEscapes.Replace(value) + `"`
	}
	if !d.whole.MatchString(raw) {
		return "", fmt.Errorf("%q is not a valid %s", value, d.id)
	}
	return raw, nil
}

// decode is the plain text behind a quoted slot value.
func (d lineSlot) decode(raw string) string {
	if d.bare == nil || len(raw) < 2 || raw[0] != '"' {
		return raw
	}
	return sourceUnescapes.Replace(raw[1 : len(raw)-1])
}

var (
	sourceEscapes   = strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "\t", `\t`)
	sourceUnescapes = strings.NewReplacer(`\\`, `\`, `\"`, `"`, `\n`, "\n", `\t`, "\t")
)

// capture is the expression for the slot as before, value and after groups.
func (d lineSlot) capture() string {
	group := "(" + spacing(d.prefix, d.loose) + ")(" + d.pattern + ")(" + regexp.QuoteMeta(d.suffix) + ")"
	if d.optional || d.pending {
		return "(?:" + group + ")?"
	}
	return group
}

// spacing matches literal syntax. Whitespace is required only where two words
// would otherwise run together.
func spacing(literal string, loose bool) string {
	if loose {
		return `\s*` + regexp.QuoteMeta(strings.TrimSpace(literal))
	}
	parts := strings.Split(literal, " ")
	for i, part := range parts {
		parts[i] = regexp.QuoteMeta(part)
	}
	return strings.Join(parts, `(?:\s+|\b)`)
}

// lineType is one catalog "line-type" record: a Mermaid line and its ordered slots.
type lineType struct {
	id            string
	label         string
	key           string
	lead          string
	placeholder   string
	expand        string
	indents       bool
	slots         []lineSlot
	closing       string
	closingValues map[string]any
	nests         map[string]any
	subject       map[string]any
	patterns      []*regexp.Regexp
}

func newLineType(defs catalog.Definitions, definition values.Definition) (lineType, error) {
	props := definition.Properties()
	read := func(key string) string { value, _ := property(props, key); return text(value) }
	record := func(key string) map[string]any {
		value, _ := property(props, key)
		row, _ := value.(map[string]any)
		return row
	}
	closing := record("closing")
	closingValues, _ := closing["values"].(map[string]any)
	indents, _ := property(props, "indents")
	kind := lineType{
		id: definition.Ref().ID(), label: read("label"), key: read("key"), lead: read("lead"),
		placeholder: read("placeholder"), expand: read("expand"), indents: indents == true,
		closing: text(closing["type"]), closingValues: closingValues, nests: record("nests"), subject: record("subject"),
	}
	rows, _ := property(props, "slots")
	return kind.withSlots(defs, rows)
}

func (t lineType) withSlots(defs catalog.Definitions, rows any) (lineType, error) {
	items, _ := rows.([]any)
	for _, item := range items {
		row, _ := item.(map[string]any)
		slot, err := newLineSlot(defs, row)
		if err != nil {
			return t, fmt.Errorf("line-type %s: %w", t.id, err)
		}
		t.slots = append(t.slots, slot)
	}
	return t.compiled()
}

func (t lineType) name() string           { return t.id }
func (t lineType) caption() string        { return t.label }
func (t lineType) shortcut() string       { return t.key }
func (t lineType) hint() string           { return t.placeholder }
func (t lineType) indentsChildren() bool  { return t.indents }
func (t lineType) closingType() string    { return t.closing }
func (t lineType) slotSchema() []lineSlot { return slices.Clone(t.slots) }
func (t lineType) closingValue(slot string) string {
	return text(t.closingValues[slot])
}
func (t lineType) nesting(key string) string { return text(t.nests[key]) }
func (t lineType) about(key string) string   { return text(t.subject[key]) }

func (t lineType) expansionName() string { return t.expand }

// expansion is the coded slot whose choices the picker lists one by one.
func (t lineType) expansion() (lineSlot, bool) {
	i := t.slotIndex(t.expand)
	if i < 0 {
		return lineSlot{}, false
	}
	return t.slots[i], true
}

func (t lineType) slotIndex(id string) int {
	return slices.IndexFunc(t.slots, func(slot lineSlot) bool { return slot.name() == id })
}

// enclosed pairs the slot whose value brackets another one with that slot, or -1.
func (t lineType) enclosed() (wrapper, body int) {
	body = slices.IndexFunc(t.slots, func(slot lineSlot) bool { return slot.wrapper() != "" })
	if body < 0 {
		return -1, -1
	}
	return t.slotIndex(t.slots[body].wrapper()), body
}

// compiled builds one expression per bracket pair, or a single one for a line
// whose slots do not enclose each other.
func (t lineType) compiled() (lineType, error) {
	wrapper, body := t.enclosed()
	if body >= 0 && wrapper < 0 {
		return t, fmt.Errorf("line-type %s: slot %q wraps an unknown slot", t.id, t.slots[body].name())
	}
	choices := []lineChoice{noChoice("")}
	if body >= 0 {
		choices = append(t.slots[wrapper].catalogChoices(), choices...)
	}
	for _, choice := range choices {
		pattern, err := regexp.Compile(t.expression(wrapper, body, choice))
		if err != nil {
			return t, fmt.Errorf("line-type %s: %w", t.id, err)
		}
		t.patterns = append(t.patterns, pattern)
	}
	return t, nil
}

func (t lineType) expression(wrapper, body int, choice lineChoice) string {
	var out strings.Builder
	out.WriteString(`^(\s*` + spacing(t.lead, false) + ")")
	for i, slot := range t.slots {
		switch {
		case i != wrapper && i != body:
			out.WriteString(slot.capture())
		case choice.syntax() == "":
			out.WriteString("()()()")
		case i == wrapper:
			out.WriteString("()(" + regexp.QuoteMeta(choice.syntax()) + ")()")
		default:
			out.WriteString(slot.enclosedCapture(choice))
		}
	}
	return out.String() + `(\s*;?\s*)$`
}

func (d lineSlot) enclosedCapture(choice lineChoice) string {
	return `(\s*)(` + d.pattern + `)?(\s*` + regexp.QuoteMeta(choice.closer()) + ")"
}

func (t lineType) parse(body string) (sourceLine, bool) {
	for _, pattern := range t.patterns {
		if groups := pattern.FindStringSubmatch(body); groups != nil {
			return newSourceLine(t, groups), true
		}
	}
	return sourceLine{}, false
}

// blank is the type's line with every slot empty.
func (t lineType) blank(indent string) sourceLine {
	groups := make([]string, 3*len(t.slots)+3)
	groups[1] = indent + t.lead
	return newSourceLine(t, groups)
}

// preview shows the type's syntax with its placeholders.
func (t lineType) preview(expanded lineChoice) string {
	line := t.blank("")
	if i := t.slotIndex(t.expand); i >= 0 {
		line = line.choose(i, expanded)
	}
	out := t.lead
	for _, cell := range line.slots() {
		raw := cell.source()
		if raw == "" {
			raw = cell.schema().hint()
		}
		out += cell.leading() + raw + cell.trailing()
	}
	return out
}

// lineCell is one slot's text on one line. Enclosed cells keep their brackets
// when their value is empty.
type lineCell struct {
	slot     lineSlot
	before   string
	raw      string
	after    string
	enclosed bool
}

func newLineCell(slot lineSlot, before, raw, after string, enclosed bool) lineCell {
	if raw == "" && !enclosed {
		before, after = slot.affixes()
	}
	return lineCell{slot: slot, before: before, raw: raw, after: after, enclosed: enclosed}
}

func (c lineCell) schema() lineSlot         { return c.slot }
func (c lineCell) source() string           { return c.raw }
func (c lineCell) value() string            { return c.slot.decode(c.raw) }
func (c lineCell) filled() bool             { return c.raw != "" }
func (c lineCell) bracketed() bool          { return c.enclosed }
func (c lineCell) leading() string          { return c.before }
func (c lineCell) trailing() string         { return c.after }
func (c lineCell) written() bool            { return c.filled() || c.enclosed }
func (c lineCell) with(raw string) lineCell { c.raw = raw; return c }
func (c lineCell) bracket(closer string) lineCell {
	c.before, c.after, c.enclosed = "", closer, closer != ""
	return c
}

func (c lineCell) String() string {
	if !c.written() {
		return ""
	}
	return c.before + c.raw + c.after
}

// sourceLine is one line of Mermaid source split into slots. Text outside the
// slots is kept as written, so an untouched line serializes to itself.
type sourceLine struct {
	kind   lineType
	margin string
	lead   string
	cells  []lineCell
	tail   string
	path   []string
}

func newSourceLine(kind lineType, groups []string) sourceLine {
	var cells []lineCell
	_, body := kind.enclosed()
	for i, slot := range kind.slotSchema() {
		before, raw, after := groups[2+3*i], groups[3+3*i], groups[4+3*i]
		cells = append(cells, newLineCell(slot, before, raw, after, i == body && after != ""))
	}
	return sourceLine{kind: kind, lead: groups[1], cells: cells, tail: groups[len(groups)-1]}
}

func (l sourceLine) String() string {
	var out strings.Builder
	out.WriteString(l.margin + l.lead)
	for _, cell := range l.cells {
		out.WriteString(cell.String())
	}
	return out.String() + l.tail
}

func (l sourceLine) schema() lineType   { return l.kind }
func (l sourceLine) zoomMargin() string { return l.margin }
func (l sourceLine) opening() string    { return l.lead }
func (l sourceLine) ending() string     { return l.tail }
func (l sourceLine) slots() []lineCell  { return slices.Clone(l.cells) }
func (l sourceLine) zoomPath() []string { return slices.Clone(l.path) }
func (l sourceLine) empty() bool        { return strings.TrimSpace(l.String()[len(l.margin):]) == "" }
func (l sourceLine) indentation() string {
	return l.lead[:len(l.lead)-len(strings.TrimLeft(l.lead, " \t"))]
}
func (l sourceLine) in(path []string) bool { return slices.Equal(l.path, path) }
func (l sourceLine) text(slot string) string {
	if i := l.kind.slotIndex(slot); i >= 0 {
		return l.cells[i].value()
	}
	return ""
}

func (l sourceLine) at(margin string, path []string) sourceLine {
	l.margin, l.path = margin, path
	return l
}

// nests reports whether the line plays the given part ("open" or "close") in a
// zoom block.
func (l sourceLine) nests(part string) bool {
	key := l.kind.nesting("slot")
	return key != "" && strings.EqualFold(l.text(key), l.kind.nesting(part))
}

// opens is the zoom level the line starts.
func (l sourceLine) opens() (string, bool) {
	id := l.text(l.kind.nesting("into"))
	return id, l.nests("open") && id != ""
}

// choose writes a coded value. A bracketing choice rewrites both brackets.
func (l sourceLine) choose(index int, choice lineChoice) sourceLine {
	l.cells = slices.Clone(l.cells)
	l.cells[index] = l.cells[index].with(choice.syntax())
	if wrapper, body := l.kind.enclosed(); wrapper == index {
		l.cells[body] = l.cells[body].bracket(choice.closer())
	}
	return l
}

// write stores plain text in a slot, opening the default brackets it needs.
func (l sourceLine) write(index int, value string) (sourceLine, error) {
	cell := l.cells[index]
	raw := ""
	if value != "" {
		encoded, err := cell.schema().encode(value, cell.source())
		if err != nil {
			return l, err
		}
		raw = encoded
	}
	if wrapper, body := l.kind.enclosed(); body == index && raw != "" && !l.cells[wrapper].filled() {
		slot := l.cells[wrapper].schema()
		if choice, ok := findChoice(slot.catalogChoices(), slot.defaultValue()); ok {
			l = l.choose(wrapper, choice)
		}
	}
	l.cells = slices.Clone(l.cells)
	l.cells[index] = l.cells[index].with(raw)
	return l, nil
}

func findChoice(choices []lineChoice, id string) (lineChoice, bool) {
	i := slices.IndexFunc(choices, func(choice lineChoice) bool { return choice.key() == id })
	if i < 0 {
		return lineChoice{}, false
	}
	return choices[i], true
}

// lineGrammar is the ordered set of line types. The first match wins.
type lineGrammar struct{ types []lineType }

func newLineGrammar(defs catalog.Definitions) (lineGrammar, error) {
	var types []lineType
	for _, definition := range defs.ByKind("line-type") {
		kind, err := newLineType(defs, definition)
		if err != nil {
			return lineGrammar{}, err
		}
		types = append(types, kind)
	}
	return lineGrammar{types: types}, nil
}

func (g lineGrammar) lineTypes() []lineType { return slices.Clone(g.types) }

func (g lineGrammar) lineType(id string) (lineType, bool) {
	i := slices.IndexFunc(g.types, func(kind lineType) bool { return kind.name() == id })
	if i < 0 {
		return lineType{}, false
	}
	return g.types[i], true
}

// marker is the comment marker that carries nested zoom levels.
func (g lineGrammar) marker() string {
	for _, kind := range g.types {
		if marker := kind.nesting("margin"); marker != "" {
			return marker
		}
	}
	return ""
}

func (g lineGrammar) parse(source string) []sourceLine {
	var path []string
	rows := strings.Split(source, "\n")
	lines := make([]sourceLine, 0, len(rows))
	for _, row := range rows {
		line := g.parseLine(row, path)
		path = line.zoomPath()
		if id, opens := line.opens(); opens {
			path = append(path, id)
		}
		lines = append(lines, line)
	}
	return lines
}

// parseLine reads a row at a zoom depth. The line that closes a level sits one
// level out, so that reading is tried first.
func (g lineGrammar) parseLine(row string, path []string) sourceLine {
	depth := len(path)
	if depth > 0 {
		margin, body := g.splitMargin(row, depth-1)
		if line := g.match(body); line.nests("close") {
			return line.at(margin, path[:depth-1])
		}
	}
	margin, body := g.splitMargin(row, depth)
	return g.match(body).at(margin, path)
}

func (g lineGrammar) match(body string) sourceLine {
	for _, kind := range g.types {
		if line, ok := kind.parse(body); ok {
			return line
		}
	}
	return newSourceLine(lineType{}, []string{"", body, ""})
}

// splitMargin separates the comment markers of depth zoom levels from a row.
func (g lineGrammar) splitMargin(row string, depth int) (margin, body string) {
	marker := g.marker()
	body = row
	for ; depth > 0; depth-- {
		next, ok := strings.CutPrefix(strings.TrimLeft(body, " \t"), marker)
		if !ok {
			break
		}
		body = strings.TrimPrefix(next, " ")
	}
	return row[:len(row)-len(body)], body
}

func recordStrings(props []values.Property, key string) []string {
	value, _ := property(props, key)
	return stringList(value)
}

func stringList(value any) []string {
	items, _ := value.([]any)
	out := make([]string, 0, len(items))
	for _, item := range items {
		out = append(out, text(item))
	}
	return out
}
