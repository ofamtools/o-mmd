package workspace

import (
	"strings"
	"testing"

	"ofam.dev/o-mmd/subsystems/diagrams"
	"ofam.dev/o-mmd/subsystems/presentation"
	"ofam.dev/o-mmd/subsystems/values"
	"ofam.dev/ochazuke/ui"
)

func TestDockedPropertiesEditsAndHistory(t *testing.T) {
	eng, script := openScriptedSession(t)
	target, _ := eng.session.pair.Location().Entity()
	original := entityValue(t, eng.session, target, "label")
	view := func() *ui.ViewNode {
		root := presentation.View(eng.session.Snapshot())
		return &root
	}
	if view().ByID("properties") != nil {
		t.Fatal("Properties should be closed by default")
	}
	script.Keys("P", "tab")
	if eng.session.focus.Active() != pane("properties") {
		t.Fatalf("Tab did not focus dock: %v", eng.session.focus.Active())
	}
	var focusField = func(field string) {
		t.Helper()
		for i := 0; i < 50; i++ {
			f := eng.session.page.properties.form
			if spec, ok := f.model.ActiveField(); ok && spec.Name == field {
				return
			}
			script.Keys("j")
		}
		t.Fatalf("cannot focus %q", field)
	}
	focusField("label")
	script.Keys("enter", "ctrl+u", "Dock Name", "enter")
	if got := entityValue(t, eng.session, target, "label"); got != "Dock Name" {
		t.Fatalf("docked label update = %v; status=%q", got, eng.session.page.Notice().Text())
	}
	if !strings.Contains(string(eng.session.Snapshot().Source().Bytes()), "Dock Name") {
		t.Fatal("edited property did not reach source")
	}
	script.Keys("u")
	if got := entityValue(t, eng.session, target, "label"); got != original {
		t.Fatalf("u left label %v, want %v", got, original)
	}
	script.Keys("ctrl+r", "enter", "ctrl+u", "Unapplied", "esc")
	if got := entityValue(t, eng.session, target, "label"); got != "Dock Name" {
		t.Fatalf("cancel or redo changed label to %v", got)
	}
	focusField("newProp")
	script.Keys("space", "owner", "tab", "platform", "enter")
	if got := entityValue(t, eng.session, target, "owner"); got != "platform" {
		t.Fatalf("+ Add property saved %v", got)
	}
	script.Keys("shift+tab", "n", "tab")
	edge, _ := eng.session.pair.Location().Entity()
	if edge.Kind() != diagrams.KindEdge {
		t.Fatalf("Shift+Tab/n/Tab did not reach attached edge properties: %v", edge)
	}
	docked := view().ByID("properties")
	if docked == nil || !strings.Contains(docked.Title, "Edge "+edge.ID()) {
		t.Fatalf("properties pane did not follow edge: %+v", docked)
	}
	focusField("fromSide")
	script.Keys("l")
	if got := entityValue(t, eng.session, edge, "fromSide"); got != "top" {
		t.Fatalf("edge enum cycle = %v, want top; status=%q", got, eng.session.page.Notice().Text())
	}
	script.Keys("u")
	if got := entityValue(t, eng.session, edge, "fromSide"); got != "auto" {
		t.Fatalf("undo edge enum = %v, want auto", got)
	}
	script.Keys("ctrl+r")
	if got := entityValue(t, eng.session, edge, "fromSide"); got != "top" {
		t.Fatalf("redo edge enum = %v, want top", got)
	}
	focusField("fromOffset")
	script.Keys("enter", "ctrl+u", "-2", "enter")
	if got := selectedInt(t, eng.session, edge, "fromOffset"); got != -2 {
		t.Fatalf("inline edge number = %v; status=%q", got, eng.session.page.Notice().Text())
	}
	script.Keys("esc")
	if eng.session.focus.Active() != canvasPane {
		t.Fatalf("Esc did not return to Canvas: %v", eng.session.focus.Active())
	}
	// Tab moves between slots in the structured editor and between panes in classic raw.
	if err := eng.session.configure(map[string]any{"raw.structured": false}); err != nil {
		t.Fatal(err)
	}
	script.Keys("V", "z", "t")
	combined := view()
	for _, id := range []string{"outline", "raw", "canvas", "properties"} {
		if combined.ByID(id) == nil {
			t.Fatalf("combined layout missing %s", id)
		}
	}
	for _, id := range []string{"canvas", "raw", "properties", "outline"} {
		script.Keys("tab")
		if got := eng.session.focus.Active().ID(); got != id {
			t.Fatalf("Tab focus=%q, want %q in combined layout", got, id)
		}
	}
	script.Keys("shift+tab", "P")
	if view().ByID("properties") != nil || eng.session.focus.Active() != canvasPane {
		t.Fatalf("P did not close dock and return focus to Canvas: %v", eng.session.focus.Active())
	}
}

func TestDockedPropertiesBoolToggle(t *testing.T) {
	eng, script := openScriptedSession(t)
	target, _ := eng.session.pair.Location().Entity()
	change := values.NewChange("edit", target, []values.Property{values.NewProperty("enabled", true, "bool")})
	if _, err := eng.session.sourceBuffer().Apply(change); err != nil {
		t.Fatal(err)
	}
	script.Command(toCommand(values.NewEvent("view.refresh", values.Ref{}, nil)))
	script.Keys("P", "tab")
	for i := 0; i < 50; i++ {
		if spec, ok := eng.session.page.properties.form.model.ActiveField(); ok && spec.Name == "enabled" {
			script.Keys("space")
			if got := entityValue(t, eng.session, target, "enabled"); got != false {
				t.Fatalf("bool edit = %v, want false", got)
			}
			return
		}
		script.Keys("j")
	}
	t.Fatal("custom bool was missing from dock")
}

func TestPropertiesRatioUsesTrailingPane(t *testing.T) {
	eng, script := openScriptedSession(t)
	script.Keys("P")
	layout := eng.session.viewport.Bounds()
	canvas, _ := layout.Bounds(canvasPane)
	properties, got := layout.Bounds(pane("properties"))
	if !got {
		t.Fatal("properties layout missing solved inner bounds")
	}
	width := canvas.Size().Width + properties.Size().Width
	if ratio := float64(properties.Size().Width) / float64(width); ratio < 0.27 || ratio > 0.33 {
		t.Fatalf("properties inner width=%d of %d, want approximately 30%%", properties.Size().Width, width)
	}
	if settings := eng.session.configuration().Settings(); settings.Float("propertiesRatio", 0) != 0.30 {
		t.Fatalf("propertiesRatio = %v", settings.Float("propertiesRatio", 0))
	}
}
