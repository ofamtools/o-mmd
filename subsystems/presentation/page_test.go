package presentation

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"ofam.dev/o-mmd/subsystems/catalog"
	"ofam.dev/o-mmd/subsystems/diagrams"
	"ofam.dev/o-mmd/subsystems/values"
	"ofam.dev/ochazuke/core"
	"ofam.dev/ochazuke/traits"
	"ofam.dev/ochazuke/ui"
)

func defaults(t *testing.T) catalog.Definitions {
	t.Helper()
	definitions, err := catalog.New(values.Location{}).Load()
	if err != nil {
		t.Fatal(err)
	}
	return definitions
}

func nestedGraph(definitions catalog.Definitions, labels ...string) (diagrams.Diagram, values.Path) {
	var child *diagrams.Level
	for i := len(labels) - 1; i >= 0; i-- {
		level := diagrams.NewLevel(values.Path{}, []diagrams.Entity{
			diagrams.NewEntity(localRef(diagrams.KindNode, labels[i]), []values.Property{
				values.NewProperty("label", labels[i], "text"),
				values.NewProperty("enabled", true, "bool"),
			}, child, values.Lineage{}),
		})
		child = &level
	}
	return diagrams.NewDiagram(*child, nil).WithDefinitions(definitions.Values()), diagrams.Path(labels[:len(labels)-1]...)
}

func testSnapshot(graph diagrams.Diagram, path values.Path, definitions catalog.Definitions, focus string, overlay values.Ref, width int, facts map[string]any) Snapshot {
	level, _ := graph.Level(path)
	selected := level.Nodes()[0].Ref()
	geometry := values.NewGeometry(map[values.Ref]values.Rect{
		localRef("pane", "root"):   values.NewRect(values.Point{}, values.Size{Width: width, Height: 24}),
		localRef("pane", "canvas"): values.NewRect(values.Point{}, values.Size{Width: width, Height: 17}),
	}, nil)
	page := values.NewPage(values.NewSelection(path, &selected), geometry, localRef("pane", focus), localRef("page", "workspace"), overlay, values.Notice{})
	return NewSnapshot(graph, level, page, definitions, values.Source{}, nil).WithNative(
		NewNativeFrame(ui.DefaultDarkTheme(), nil, facts),
	)
}

func TestOneActiveFocusPaintsCanvasAndNativeOutline(t *testing.T) {
	definitions := defaults(t)
	graph, path := nestedGraph(definitions, "店e\u0301👩‍💻", "nested")
	theme := ui.DefaultDarkTheme()
	for _, focus := range []string{"canvas", "outline", "raw", "modal.form"} {
		t.Run(focus, func(t *testing.T) {
			var overlay values.Ref
			if focus == "modal.form" {
				overlay = localRef("overlay", "props")
			}
			snapshot := testSnapshot(graph, path.Parent(), definitions, focus, overlay, 116, map[string]any{
				"splitView": true, "showOutline": true,
			})
			root := View(snapshot)
			canvas := root.ByID("canvas")
			outline := root.ByID("outline")
			if canvas == nil || outline == nil {
				t.Fatalf("split view lacks a native pane: %#v", root)
			}
			for _, capability := range []string{traits.TraitNav, traits.TraitScroll, traits.TraitFilter, traits.TraitSelect} {
				if !slices.Contains(outline.Traits, capability) {
					t.Errorf("outline lacks %s", capability)
				}
			}
			canvasANSI := strings.Join(canvas.Props["lines"].([]string), "\n")
			if !strings.Contains(canvasANSI, "店e\u0301👩‍💻") {
				t.Errorf("canvas lost Unicode label:\n%s", canvasANSI)
			}
			want, forbidden := "selected.inactive", "focus.border"
			if focus == "canvas" {
				want, forbidden = "selected", "selected.inactive"
			}
			if !strings.Contains(canvasANSI, theme.SGR(want)) || strings.Contains(canvasANSI, theme.SGR(forbidden)) {
				t.Errorf("focus %s did not paint only the %s selection style", focus, want)
			}
			outlineFrame, _ := ui.Render(*outline, theme, focus, 33, 9)
			outlineStyle := "selected.inactive"
			if focus == "outline" {
				outlineStyle = "selected"
			}
			if !strings.Contains(outlineFrame.ANSI, theme.SGR(outlineStyle)) {
				t.Errorf("native outline missing %s selection:\n%s", outlineStyle, outlineFrame.ANSI)
			}
			if focus == "modal.form" {
				if !ui.InFocusTrap(root, "modal.form") || ui.InFocusTrap(root, "canvas") {
					t.Fatal("native overlay did not isolate focus")
				}
			}
		})
	}
}

func TestNativeTrailModesKeepTypedAncestors(t *testing.T) {
	definitions := defaults(t)
	graph, path := nestedGraph(definitions,
		"Long middle software system", "Long middle container", "Long middle component", "Long middle page", "末端", "Current node")
	for _, placement := range []string{ui.TrailHeader, ui.TrailTitle, ui.TrailOff} {
		t.Run(placement, func(t *testing.T) {
			resolved, err := definitions.WithSettings(map[string]any{"trail.placement": placement})
			if err != nil {
				t.Fatal(err)
			}
			snapshot := testSnapshot(graph, path, resolved, "canvas", values.Ref{}, 36, nil)
			root := View(snapshot)
			trail := ui.TrailAt(root, "canvas")
			if len(trail) != 6 || trail[0].Label != "Root" || trail[5].Label != "末端" {
				t.Fatalf("unexpected native trail: %#v", trail)
			}
			rootJump, ok := ui.TrailCommand(trail, 0)
			if !ok || rootJump.ID != "outline.jump" || rootJump.Args["path"] != (values.Path{}) {
				t.Errorf("missing typed root jump: %#v", rootJump)
			}
			jump, ok := ui.TrailCommand(trail, 2)
			wantPath := diagrams.Path("Long middle software system", "Long middle container")
			if !ok || jump.ID != "outline.jump" || jump.Args["path"] != wantPath {
				t.Errorf("missing typed ancestor jump: %#v", jump)
			}
			if _, ok := ui.TrailCommand(trail, -1); ok {
				t.Error("current breadcrumb unexpectedly navigates")
			}
			renderer := ui.NewRenderer(1)
			renderer.Trail = snapshot.TrailOptions()
			frame, _ := renderer.Render(root, snapshot.Native().Theme(), "canvas", 36, 24)
			if placement == ui.TrailOff {
				if strings.Contains(frame.ANSI, "末端") {
					t.Error("off still drew trail")
				}
			} else if !strings.Contains(frame.ANSI, "Root") || !strings.Contains(frame.ANSI, "…") || !strings.Contains(frame.ANSI, "末端") {
				t.Errorf("native trail did not keep the root and leaf in %s:\n%s", placement, frame.ANSI)
			}
		})
	}
}

func TestNativeSnapshotDetachesTypedWidgetPayloads(t *testing.T) {
	definitions := defaults(t)
	graph, path := nestedGraph(definitions, "Node")
	snapshot := testSnapshot(graph, path, definitions, "raw", values.Ref{}, 80, map[string]any{"mode": "raw"})
	theme := ui.DefaultDarkTheme()
	facts := map[string]any{"mode": "raw"}
	raw := ui.ViewNode{ID: "raw", Kind: ui.KindInput, Props: map[string]any{
		"value": "原文", "cursor": 1, "parts": []map[string]any{{"ref": graph.Root().Ref()}},
	}}
	snapshot = snapshot.WithNative(NewNativeFrame(theme, []ui.ViewNode{raw}, facts))
	first := View(snapshot)
	widget := first.ByID("raw")
	widget.Props["parts"].([]map[string]any)[0]["ref"] = values.Ref{}
	widget.Props["cursor"] = -1
	raw.Props["value"] = "mutated"
	facts["mode"] = "normal"
	theme.Roles["text"] = "0"
	projected := View(snapshot)
	widget = projected.ByID("raw")
	if widget.Props["value"] != "原文" || widget.Props["cursor"] != 1 ||
		widget.Props["parts"].([]map[string]any)[0]["ref"] != graph.Root().Ref() {
		t.Fatalf("native widget state aliased: %#v", widget.Props)
	}
	if snapshot.Native().Theme().Roles["text"] == "0" || projected.Facts["mode"] != "raw" {
		t.Fatal("theme or facts aliased snapshot inputs")
	}
	if repeat := View(snapshot); !reflect.DeepEqual(repeat, projected) {
		t.Fatal("projection varied across reads of one generation")
	}
}

func TestPaletteContextEnumeratesEveryCommand(t *testing.T) {
	definitions := defaults(t)
	graph, path := nestedGraph(definitions, "Node")
	snapshot := testSnapshot(graph, path, definitions, "modal.palette.picker", localRef("overlay", "palette"), 100, map[string]any{"mode": "modal"})
	root := View(snapshot)
	ids := make([]string, 0, len(definitions.Commands()))
	for _, spec := range definitions.Commands() {
		ids = append(ids, spec.ID)
	}
	context := ui.ContextChain(root, "modal.palette.picker", NewPage(snapshot).Facts())
	palette := root.ByID("modal.palette.picker")
	if palette == nil || !reflect.DeepEqual(ids, palette.Facts["paletteEntries"]) || !reflect.DeepEqual(ids, context[len(context)-1].Facts["paletteEntries"]) {
		t.Fatal("palette did not expose the complete command catalog in native context")
	}
	if len(palette.Props["items"].([]any)) != len(ids) || !slices.Contains(ids, "raw.key") || !slices.Contains(ids, "modal.key") {
		t.Fatal("commands were dropped from the palette")
	}
}

func TestContextualPropertyControls(t *testing.T) {
	definitions := defaults(t)
	graph, path := nestedGraph(definitions, "台")
	snapshot := testSnapshot(graph, path, definitions, "canvas", values.Ref{}, 100, nil)
	target, _ := snapshot.Selection().Entity()
	properties := NewProperties(snapshot, target)
	layout, _ := definitions.Lookup(localRef("page", "property.edit"))
	view := properties.View(layout)
	fields, _ := view.Props["fields"].([]core.ParamSpec)
	valuesByField, _ := view.Props["values"].(map[string]any)
	spec := make(map[string]core.ParamSpec)
	for _, field := range fields {
		spec[field.Name] = field
	}
	if len(spec) != len(properties.Rows()) || valuesByField["id"] != target.ID() {
		t.Fatal("the form did not expose the complete editable property stream")
	}
	if spec["enabled"].Type != core.ParamBool || spec["label"].Type != core.ParamString || len(spec["shape"].Enum) < 2 || spec["class"].Type != core.ParamRef {
		t.Errorf("unexpected contextual controls: %#v", spec)
	}
}
