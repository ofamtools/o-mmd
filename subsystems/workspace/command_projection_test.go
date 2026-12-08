package workspace

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"reflect"
	"strings"
	"testing"

	"ofam.dev/o-mmd/subsystems/catalog"
	"ofam.dev/o-mmd/subsystems/diagrams"
	"ofam.dev/o-mmd/subsystems/documents"
	"ofam.dev/o-mmd/subsystems/values"
)

const headlessHierarchy = `{"direction":"LR","root":{
	"nodes":{
		"container":{"id":"container","label":"Container","class":"app","children":{"nodes":{"inside":{"id":"inside","label":"Inner"}}}},
		"outside":{"id":"outside","label":"Outer < Middle"}
	},
	"edges":[{"id":"outer-edge","from":"outside","to":"container"}],
	"groups":[{"id":"group","label":"A Group","nodeIDs":["outside"]}]
}}`

func TestHeadlessListAndOutlineWireFields(t *testing.T) {
	source, defs := headlessSource(t, "hierarchy.ommd", headlessHierarchy)
	tests := []struct {
		verb string
		path values.Path
		want string
	}{
		{"cli.outline", values.Path{}, `[
			{"path":"/container","parentPath":"/","nodeId":"container","label":"Container","class":"app","depth":0,"childCount":1,"zoomable":true,"linked":false},
			{"path":"/container/inside","parentPath":"/container","nodeId":"inside","label":"Inner","depth":1,"childCount":0,"zoomable":false,"linked":false},
			{"path":"/outside","parentPath":"/","nodeId":"outside","label":"Outer < Middle","depth":0,"childCount":0,"zoomable":false,"linked":false}
		]`},
		{"cli.node.list", diagrams.Path("container"), `[{"id":"inside","label":"Inner","shape":"rect","childCount":0,"canZoomIn":false}]`},
		{"cli.edge.list", values.Path{}, `[{"id":"outer-edge","from":"outside","to":"container","kind":"arrow"}]`},
		{"cli.edge.list", diagrams.Path("container"), `[]`},
	}
	for _, tt := range tests {
		t.Run(tt.verb+diagrams.PathString(tt.path), func(t *testing.T) {
			sink, status := runHeadlessProjection(t, source, defs, tt.verb, values.NewProperty("path", tt.path, ""))
			if status != 0 {
				t.Fatalf("status = %d, want 0", status)
			}
			assertHeadlessJSON(t, sink.payload, tt.want)
		})
	}

	t.Run("outline table", func(t *testing.T) {
		sink, status := runHeadlessProjection(t, source, defs, "cli.outline", values.NewProperty("format", "table", ""))
		wantRows := [][]string{
			{"◈ container", "Container", "app", "/container", "1"},
			{"  ● inside", "Inner", "", "/container/inside", ""},
			{"● outside", "Outer < Middle", "", "/outside", ""},
		}
		if want := []string{"node", "label", "class", "path", "children"}; status != 0 ||
			!reflect.DeepEqual(sink.headers, want) || !reflect.DeepEqual(sink.rows, wantRows) {
			t.Fatalf("outline table = %v %v (status %d)", sink.headers, sink.rows, status)
		}
	})
}

func TestHeadlessCheckDiagnosticWireFields(t *testing.T) {
	tests := []struct {
		file, body, json string
		table            []string
	}{
		{
			file: "malformed.mmd",
			body: "flowchart TD\nA[missing closing bracket\n",
			json: `{"domainDiagnostics":null,"file":"malformed.mmd","format":"mmd","ok":false,"parseDiagnostics":[
				{"Severity":"error","Line":2,"Column":1,"Message":"node \"A\": missing closing delimiter \"]\""}
			]}`,
			table: []string{"parse", "error", "L2:1", `node "A": missing closing delimiter "]"`},
		},
		{
			file: "diagnostics.ommd",
			body: `{"direction":"TD","root":{"nodes":{"a":{"id":"a","label":"A"}},"edges":[{"id":"x","from":"a","to":"missing"}]}}`,
			json: `{"domainDiagnostics":[
				{"Severity":"error","Code":"dangling-edge","Message":"Edge \"x\" references a missing endpoint (\"a\" to \"missing\")","Path":{},"TargetID":"x"}
			],"file":"diagnostics.ommd","format":"ommd","ok":false,"parseDiagnostics":null}`,
			table: []string{"domain", "error", "/:x", `Edge "x" references a missing endpoint ("a" to "missing")`},
		},
	}
	for _, tt := range tests {
		t.Run(tt.file, func(t *testing.T) {
			source, defs := headlessSource(t, tt.file, tt.body)
			file := values.NewProperty("file", tt.file, "")
			sink, status := runHeadlessProjection(t, source, defs, "cli.check", file)
			if status != 1 {
				t.Fatalf("JSON status = %d, want 1", status)
			}
			assertHeadlessJSON(t, sink.payload, tt.json)

			sink, status = runHeadlessProjection(t, source, defs, "cli.check", file, values.NewProperty("format", "table", ""))
			wantHeaders := []string{"source", "severity", "location", "message"}
			if status != 1 || !reflect.DeepEqual(sink.headers, wantHeaders) || !reflect.DeepEqual(sink.rows, [][]string{tt.table}) {
				t.Fatalf("check table = %v %v (status %d)", sink.headers, sink.rows, status)
			}
		})
	}
}

func TestHeadlessRenderSettingOverrides(t *testing.T) {
	source, defs := headlessSource(t, "hierarchy.ommd", headlessHierarchy)
	tests := []struct {
		name            string
		path            values.Path
		key             string
		wanted, omitted string
	}{
		{"zoom badges", values.Path{}, "badges", "Container", "⊞ 1"},
		{"boundary ports", diagrams.Path("container"), "ports", "Inner", "Outer < Middle"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := []values.Property{
				values.NewProperty("path", tt.path, ""),
				values.NewProperty("width", 60, ""),
				values.NewProperty("height", 14, ""),
				values.NewProperty("theme", "c4-paper", ""),
				values.NewProperty("density", "compact", ""),
			}
			on, status := runHeadlessProjection(t, source, defs, "cli.render", append(args, values.NewProperty(tt.key, true, ""))...)
			if status != 0 || len(on.lines) != 14 || !strings.Contains(strings.Join(on.lines, "\n"), tt.omitted) {
				t.Fatalf("enabled render (status %d):\n%s", status, strings.Join(on.lines, "\n"))
			}

			off, status := runHeadlessProjection(t, source, defs, "cli.render", append(args, values.NewProperty(tt.key, false, ""))...)
			frame := strings.Join(off.lines, "\n")
			if status != 0 || len(off.lines) != 14 || !strings.Contains(frame, tt.wanted) || strings.Contains(frame, tt.omitted) {
				t.Fatalf("disabled render (status %d):\n%s", status, frame)
			}
		})
	}
}

func headlessSource(t *testing.T, file, body string) (*documents.Buffer, catalog.Definitions) {
	t.Helper()
	defs, err := catalog.New(values.Location{}).Load()
	if err != nil {
		t.Fatal(err)
	}
	docs := documents.NewWithStreams(values.Location{}, strings.NewReader(body), io.Discard)
	source, err := docs.Open(values.NewLocation("stdin", file, ""), defs.Values())
	if err != nil {
		t.Fatal(err)
	}
	return source, defs
}

func runHeadlessProjection(t *testing.T, source *documents.Buffer, defs catalog.Definitions, verb string, args ...values.Property) (*recordedCommand, int) {
	t.Helper()
	output, err := projectCommand(context.Background(), source, values.NewEvent(verb, values.Ref{}, args), defs)
	if err != nil {
		t.Fatal(err)
	}
	sink := &recordedCommand{}
	status, err := output.write(sink)
	if err != nil {
		t.Fatal(err)
	}
	return sink, status
}

func assertHeadlessJSON(t *testing.T, payload any, want string) {
	t.Helper()
	var actual, expected bytes.Buffer
	encoder := json.NewEncoder(&actual)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(payload); err != nil {
		t.Fatal(err)
	}
	if err := json.Compact(&expected, []byte(want)); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(bytes.TrimSuffix(actual.Bytes(), []byte{'\n'}), expected.Bytes()) {
		t.Fatalf("JSON = %s\nwant %s", &actual, &expected)
	}
}

type recordedCommand struct {
	payload any
	headers []string
	rows    [][]string
	lines   []string
}

func (s *recordedCommand) Println(args ...any) error {
	for _, arg := range args {
		s.lines = append(s.lines, arg.(string))
	}
	return nil
}

func (s *recordedCommand) WriteJSON(payload any) error {
	s.payload = payload
	return nil
}

func (s *recordedCommand) WriteTable(headers []string, rows [][]string) error {
	s.headers, s.rows = headers, rows
	return nil
}
