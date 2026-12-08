package workspace

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"ofam.dev/o-mmd/subsystems/catalog"
	"ofam.dev/o-mmd/subsystems/diagrams"
	"ofam.dev/o-mmd/subsystems/documents"
	"ofam.dev/o-mmd/subsystems/presentation"
	"ofam.dev/o-mmd/subsystems/values"
	"ofam.dev/ochazuke/ui"
)

// CommandWriter lets the host supply its existing text and structured output
// formatting at the workspace I/O boundary.
type CommandWriter interface {
	Println(...any) error
	WriteJSON(any) error
	WriteTable([]string, [][]string) error
}

type commandOutput struct {
	emit   func(CommandWriter) error
	status int
}

func (o commandOutput) write(writer CommandWriter) (int, error) {
	if err := o.emit(writer); err != nil {
		return 0, err
	}
	return o.status, nil
}

func (o commandOutput) withStatus(status int) commandOutput {
	o.status = status
	return o
}

func commandText(lines []string) commandOutput {
	return commandOutput{emit: func(writer CommandWriter) error {
		for _, line := range lines {
			if err := writer.Println(line); err != nil {
				return err
			}
		}
		return nil
	}}
}

func commandJSON(payload any) commandOutput {
	return commandOutput{emit: func(writer CommandWriter) error { return writer.WriteJSON(payload) }}
}

func commandTable(headers []string, rows [][]string) commandOutput {
	return commandOutput{emit: func(writer CommandWriter) error { return writer.WriteTable(headers, rows) }}
}

type commandJSONField struct {
	key   string
	value any
}

func jsonField(key string, value any) commandJSONField {
	return commandJSONField{key: key, value: value}
}

func (f commandJSONField) appendTo(buffer *bytes.Buffer, encoder *json.Encoder) error {
	// CLI field names are literal identifiers. Go and JSON quote them alike.
	buffer.WriteString(strconv.Quote(f.key))
	buffer.WriteByte(':')
	if err := encoder.Encode(f.value); err != nil {
		return err
	}
	buffer.Truncate(buffer.Len() - 1)
	return nil
}

// commandRecord retains the original field order through Oden's JSON encoder
// without exposing internal projection state as a JSON DTO.
type commandRecord []commandJSONField

func (r commandRecord) MarshalJSON() ([]byte, error) {
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	buffer.WriteByte('{')
	for index, field := range r {
		if index != 0 {
			buffer.WriteByte(',')
		}
		if err := field.appendTo(&buffer, encoder); err != nil {
			return nil, err
		}
	}
	buffer.WriteByte('}')
	return buffer.Bytes(), nil
}

type commandArguments map[string]any

func newCommandArguments(event values.Event) commandArguments {
	args := make(commandArguments)
	for _, property := range event.Arguments() {
		args[property.Key()] = property.Value()
	}
	return args
}

func (a commandArguments) text(key string) string {
	value, _ := a[key].(string)
	return value
}

func (a commandArguments) path() values.Path {
	path, _ := a["path"].(values.Path)
	return path
}

func (a commandArguments) wantsTable() bool { return a.text("format") == "table" }

func (a commandArguments) renderBounds() values.Rect {
	width, _ := a["width"].(int)
	height, _ := a["height"].(int)
	return values.NewRect(values.Point{}, values.Size{Width: width, Height: height})
}

func (a commandArguments) renderSettings() []values.Property {
	var overrides []values.Property
	for _, pair := range [][2]string{{"density", "density"}, {"ports", "showBoundaryPorts"}, {"badges", "showZoomBadges"}} {
		if value, ok := a[pair[0]]; ok {
			overrides = append(overrides, values.NewProperty(pair[1], value, ""))
		}
	}
	return overrides
}

func projectCommand(ctx context.Context, source *documents.Buffer, event values.Event, definitions catalog.Definitions) (commandOutput, error) {
	if err := ctx.Err(); err != nil {
		return commandOutput{}, err
	}
	revision := source.Snapshot()
	args := newCommandArguments(event)
	graph := revision.Diagram()
	switch event.Verb() {
	case "cli.check":
		return projectCheck(revision, args), nil
	case "cli.outline":
		entries := slices.DeleteFunc(graph.Outline(), func(entity diagrams.Entity) bool { return entity.Kind() != diagrams.KindNode })
		return outlineColumns().project(entries, args.wantsTable()), nil
	}

	level, err := commandLevel(graph, args.path())
	if err != nil {
		return commandOutput{}, err
	}
	switch event.Verb() {
	case "cli.render":
		return projectRender(level, args, definitions), nil
	case "cli.node.list":
		return nodeColumns().project(level.Nodes(), args.wantsTable()), nil
	case "cli.edge.list":
		return edgeColumns().project(level.Edges(), args.wantsTable()), nil
	default:
		return commandOutput{}, fmt.Errorf("unknown headless command %q", event.Verb())
	}
}

func commandLevel(graph diagrams.Diagram, path values.Path) (diagrams.Level, error) {
	level := graph.Root()
	for _, segment := range path.Segments() {
		id := segment.Ref().ID()
		node, ok := level.Node(id)
		if !ok {
			return diagrams.Level{}, fmt.Errorf("node %q does not exist at %s", id, diagrams.PathString(level.Path()))
		}
		child, ok := node.ChildLevel()
		if !ok {
			return diagrams.Level{}, fmt.Errorf("node %q at %s has no inline graph", id, diagrams.PathString(level.Path()))
		}
		level = child
	}
	return level, nil
}

func projectRender(level diagrams.Level, args commandArguments, definitions catalog.Definitions) commandOutput {
	theme := commandTheme(definitions, args.text("theme"))
	frame := presentation.CanvasFrame(level, definitions, args.renderBounds(), values.Ref{}, values.Ref{}, theme, false, args.renderSettings()...)
	return commandText(frame.Lines())
}

func commandTheme(definitions catalog.Definitions, name string) ui.Theme {
	themes := definitions.Themes()
	for _, theme := range themes {
		if theme.Name == name {
			return theme
		}
	}
	if len(themes) > 0 {
		return themes[0]
	}
	return ui.DefaultDarkTheme()
}

type commandColumns struct {
	headers []string
	table   func(diagrams.Entity) []string
	json    func(diagrams.Entity) any
}

func (c commandColumns) project(entities []diagrams.Entity, table bool) commandOutput {
	if table {
		rows := make([][]string, 0, len(entities))
		for _, entity := range entities {
			rows = append(rows, c.table(entity))
		}
		return commandTable(c.headers, rows)
	}
	rows := make([]any, 0, len(entities))
	for _, entity := range entities {
		rows = append(rows, c.json(entity))
	}
	return commandJSON(rows)
}

func outlineColumns() commandColumns {
	return commandColumns{
		headers: []string{"node", "label", "class", "path", "children"},
		table:   outlineTableRow,
		json:    outlineJSONRow,
	}
}

func outlineTableRow(node diagrams.Entity) []string {
	icon, children := "●", ""
	if node.CanZoomIn() {
		icon = "◈"
		count := childCount(node)
		if node.IsLinked() && count == 0 {
			children = "→ linked"
		} else {
			children = strconv.Itoa(count)
		}
	}
	indent := strings.Repeat("  ", len(node.Ref().Path().Segments()))
	return []string{indent + icon + " " + node.ID(), node.Label(), node.Class(), diagrams.PathString(node.ChildPath()), children}
}

func outlineJSONRow(node diagrams.Entity) any {
	parent := node.Ref().Path()
	row := commandRecord{
		jsonField("path", diagrams.PathString(node.ChildPath())), jsonField("parentPath", diagrams.PathString(parent)),
		jsonField("nodeId", node.ID()), jsonField("label", node.Label()),
	}
	if class := node.Class(); class != "" {
		row = append(row, jsonField("class", class))
	}
	return append(row, jsonField("depth", len(parent.Segments())), jsonField("childCount", childCount(node)),
		jsonField("zoomable", node.CanZoomIn()), jsonField("linked", node.IsLinked()))
}

func nodeColumns() commandColumns {
	return commandColumns{
		headers: []string{"id", "label", "shape", "class", "children"},
		table: func(node diagrams.Entity) []string {
			return []string{node.ID(), node.Label(), node.Shape(), node.Class(), strconv.Itoa(childCount(node))}
		},
		json: nodeJSONRow,
	}
}

func nodeJSONRow(node diagrams.Entity) any {
	row := commandRecord{jsonField("id", node.ID()), jsonField("label", node.Label()), jsonField("shape", node.Shape())}
	if class := node.Class(); class != "" {
		row = append(row, jsonField("class", class))
	}
	return append(row, jsonField("childCount", childCount(node)), jsonField("canZoomIn", node.CanZoomIn()))
}

func childCount(node diagrams.Entity) int {
	child, ok := node.ChildLevel()
	if !ok {
		return 0
	}
	return len(child.Nodes())
}

func edgeColumns() commandColumns {
	return commandColumns{
		headers: []string{"id", "from", "to", "kind", "label"},
		table: func(edge diagrams.Entity) []string {
			return []string{edge.ID(), edge.FromID(), edge.ToID(), edge.EdgeKind(), edge.Label()}
		},
		json: edgeJSONRow,
	}
}

func edgeJSONRow(edge diagrams.Entity) any {
	row := commandRecord{
		jsonField("id", edge.ID()), jsonField("from", edge.FromID()), jsonField("to", edge.ToID()), jsonField("kind", edge.EdgeKind()),
	}
	if label := edge.Label(); label != "" {
		row = append(row, jsonField("label", label))
	}
	return row
}

func projectCheck(revision documents.Revision, args commandArguments) commandOutput {
	file, format := args.text("file"), revision.Format().Key()
	parse, domain := revision.Diagnostics(), diagrams.Validate(revision.Diagram())
	diagnostics := checkDiagnostics(parse, domain)
	ok := !diagnostics.hasErrors()
	output := diagnostics.output(file, format, ok, args.wantsTable())
	if !ok {
		return output.withStatus(1)
	}
	return output
}

type commandDiagnostics struct {
	parse, domain []values.Diagnostic
}

func checkDiagnostics(parse, domain []values.Diagnostic) commandDiagnostics {
	var onlyParse []values.Diagnostic
	for _, diagnostic := range parse {
		if !slices.Contains(domain, diagnostic) {
			onlyParse = append(onlyParse, diagnostic)
		}
	}
	return commandDiagnostics{parse: onlyParse, domain: domain}
}

func (d commandDiagnostics) hasErrors() bool {
	for _, diagnostics := range [][]values.Diagnostic{d.parse, d.domain} {
		for _, diagnostic := range diagnostics {
			if diagnostic.Severity() == diagrams.SeverityError {
				return true
			}
		}
	}
	return false
}

func (d commandDiagnostics) output(file, format string, ok, table bool) commandOutput {
	if table {
		return d.table(file, format)
	}
	var parse, domain []any
	for _, diagnostic := range d.parse {
		parse = append(parse, parseDiagnosticJSON(diagnostic))
	}
	for _, diagnostic := range d.domain {
		domain = append(domain, domainDiagnosticJSON(diagnostic))
	}
	return commandJSON(map[string]any{
		"file": file, "format": format, "ok": ok, "parseDiagnostics": parse, "domainDiagnostics": domain,
	})
}

func (d commandDiagnostics) table(file, format string) commandOutput {
	if len(d.parse)+len(d.domain) == 0 {
		return commandText([]string{fmt.Sprintf("ok: %s (%s)", file, format)})
	}
	rows := make([][]string, 0, len(d.parse)+len(d.domain))
	for _, diagnostic := range d.parse {
		start := diagnostic.Span().Start()
		location := fmt.Sprintf("L%d:%d", start.Y, start.X)
		rows = append(rows, []string{"parse", diagnostic.Severity(), location, diagnostic.Message()})
	}
	for _, diagnostic := range d.domain {
		location := diagnostic.Span().Location()
		_, message := domainDiagnosticText(diagnostic)
		rows = append(rows, []string{"domain", diagnostic.Severity(), location.Origin() + ":" + location.Key(), message})
	}
	return commandTable([]string{"source", "severity", "location", "message"}, rows)
}

func parseDiagnosticJSON(diagnostic values.Diagnostic) any {
	start := diagnostic.Span().Start()
	return commandRecord{
		jsonField("Severity", diagnostic.Severity()), jsonField("Line", start.Y),
		jsonField("Column", start.X), jsonField("Message", diagnostic.Message()),
	}
}

func domainDiagnosticJSON(diagnostic values.Diagnostic) any {
	code, message := domainDiagnosticText(diagnostic)
	return commandRecord{
		jsonField("Severity", diagnostic.Severity()), jsonField("Code", code), jsonField("Message", message),
		jsonField("Path", struct{}{}), jsonField("TargetID", diagnostic.Span().Location().Key()),
	}
}

func domainDiagnosticText(diagnostic values.Diagnostic) (code, message string) {
	code, message, ok := strings.Cut(diagnostic.Message(), ": ")
	if !ok {
		return "", diagnostic.Message()
	}
	return code, message
}
