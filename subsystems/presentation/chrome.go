package presentation

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"ofam.dev/o-mmd/subsystems/diagrams"
	"ofam.dev/o-mmd/subsystems/values"
	"ofam.dev/ochazuke/ui"
)

func (p Page) chrome(root *ui.ViewNode, facts map[string]any) {
	bounds, _ := p.snapshot.Geometry().Bounds(localRef("pane", "root"))
	width := bounds.Size().Width
	if width == 0 {
		width = factInt(facts, "screenWidth")
	}
	if width == 0 {
		width = 120
	}
	p.header(root.ByID("header"), facts, width)
	p.info(root.ByID("info"), facts, width)
	hints := firstText(stringValue(facts["hints"]), p.hints(*root, facts))
	setChromeText(root.ByID("footer.hints"), clip(" "+hints, width), "muted")
	notice := p.snapshot.Page().Notice()
	status := fmt.Sprintf("theme:%s · undo:%d redo:%d ", p.snapshot.Native().Theme().Name, factInt(facts, "undoCount"), factInt(facts, "redoCount"))
	setChromeText(root.ByID("footer.status"), alignStatus(" "+notice.Text(), status, " · ", width), notice.Tone())
}

func (p Page) header(node *ui.ViewNode, facts map[string]any, width int) {
	if node == nil {
		return
	}
	mode := firstText(stringValue(facts["mode"]), "normal")
	definition, _ := p.snapshot.Definitions().Lookup(localRef("mode", mode))
	label := strings.ToUpper(firstText(propertyDefinitionText(definition, "label"), mode))
	if rawMode := strings.ToUpper(stringValue(facts["rawMode"])); mode == "raw" && rawMode != "" {
		label += " [" + rawMode + "]"
	}
	modeTone := firstText(propertyDefinitionText(definition, "tone"), "accent")
	file := p.snapshot.Source().Location().Key()
	if file == "" {
		file = "sample-c4.mmd"
	}
	file = filepath.Base(file)
	if dirty, _ := facts["dirty"].(bool); dirty {
		file += " ●"
	}
	valid, validTone := p.validity()
	left := fmt.Sprintf(" o-mmd  [%s]  %s", label, file)
	right := fmt.Sprintf("[%s]  %s ", p.snapshot.ActiveLevel().Direction(), valid)
	text := alignStatus(left, right, "  ", width)
	spans := []ui.ToneSpan{{From: 0, To: 7, Tone: "accent"}, {From: 8, To: 10 + utf8.RuneCountInString(label), Tone: modeTone}}
	if i := strings.LastIndex(text, valid); i >= 0 {
		start := utf8.RuneCountInString(text[:i])
		spans = append(spans, ui.ToneSpan{From: start, To: start + utf8.RuneCountInString(valid), Tone: validTone})
	}
	setChromeText(node, text, "text")
	node.Props["spans"] = spans
}

func (p Page) validity() (label, tone string) {
	if diagnostics := len(p.snapshot.Diagnostics()); diagnostics > 0 {
		return fmt.Sprintf("✗ %d err", diagnostics), "error"
	}
	if diagnostics := len(diagrams.NewInspector(p.snapshot.Graph()).Diagnostics()); diagnostics > 0 {
		return fmt.Sprintf("! %d diag", diagnostics), "class.biz"
	}
	return "✓ valid", "class.dat"
}

func (p Page) info(node *ui.ViewNode, facts map[string]any, width int) {
	if node == nil {
		return
	}
	ref, _ := p.snapshot.Selection().Entity()
	if diagnostics := p.snapshot.Diagnostics(); len(diagnostics) > 0 {
		d := diagnostics[0]
		position := d.Span().Start()
		msg := fmt.Sprintf(" ✗ L%d:%d %s (keeping last valid diagram)", position.Y, position.X, d.Message())
		setChromeText(node, clip(msg, width), "error")
		return
	}
	if from, _ := facts["connectFrom"].(values.Ref); from.ID() != "" {
		msg := fmt.Sprintf(" ⇢ Connect %s → %s · h/j/k/l pick target · enter link · esc cancel", from.ID(), firstText(ref.ID(), "…"))
		setChromeText(node, clip(msg, width), "canvas.connect")
		return
	}
	level := p.snapshot.ActiveLevel()
	entity, ok := level.Entity(ref)
	text := " (empty level · press a to add a node, backspace to zoom out)"
	if ok {
		text = entityInfo(entity, level)
	}
	setChromeText(node, clip(text, width), "muted")
}

func entityInfo(entity diagrams.Entity, level diagrams.Level) string {
	parts := []string{" ● " + entity.ID()}
	if label := entity.Label(); label != "" && label != entity.ID() {
		parts = append(parts, fmt.Sprintf("%q", label))
	}
	if shape := entity.Shape(); entity.Kind() == diagrams.KindNode && shape != "" {
		parts = append(parts, "shape:"+shape)
	}
	if class := entity.Class(); class != "" {
		parts = append(parts, "class:"+class)
	}
	if entity.Kind() == diagrams.KindNode {
		in, out := edgeCounts(level, entity.ID())
		parts = append(parts, fmt.Sprintf("in:%d out:%d", in, out), zoomHint(entity))
	}
	return strings.Join(parts, " · ")
}

func zoomHint(entity diagrams.Entity) string {
	if entity.HasChildren() {
		return fmt.Sprintf("%s children (enter zoom)", zoomBadge(entity, true))
	}
	if entity.IsLinked() {
		return fmt.Sprintf("⊞ → %s (enter zoom)", entity.ChildLink())
	}
	return "enter zoom/create"
}

func edgeCounts(level diagrams.Level, id string) (in, out int) {
	for _, edge := range level.Edges() {
		if edge.FromID() == id {
			out++
		}
		if edge.ToID() == id {
			in++
		}
	}
	return in, out
}

func (p Page) hints(root ui.ViewNode, facts map[string]any) string {
	mode := firstText(stringValue(facts["mode"]), "normal")
	modes := p.modeChain(mode)
	scopes := make(map[string]bool)
	for _, frame := range ui.ContextChain(root, p.snapshot.Page().Focused().ID(), facts) {
		scopes[frame.Scope] = true
	}
	seen := make(map[string]bool)
	var local, global []string
	for _, binding := range p.snapshot.Definitions().Bindings() {
		if binding.Hint == "" || binding.Unbind || len(binding.Keys) == 0 {
			continue
		}
		if binding.Mode != "" && !slices.Contains(modes, binding.Mode) {
			continue
		}
		if binding.Scope != "" && !scopes[binding.Scope] {
			continue
		}
		label := strings.Join(binding.Keys, "") + " " + binding.Hint
		if !seen[label] {
			seen[label] = true
			if binding.Scope != "" {
				local = append(local, label)
			} else {
				global = append(global, label)
			}
		}
	}
	return strings.Join(append(local, global...), " · ")
}

func (p Page) modeChain(mode string) []string {
	bases := make(map[string]string)
	for _, entry := range p.snapshot.Definitions().Modes() {
		bases[entry.Name] = entry.Base
	}
	var chain []string
	for mode != "" && !slices.Contains(chain, mode) {
		chain = append(chain, mode)
		mode = bases[mode]
	}
	return chain
}

func setChromeText(node *ui.ViewNode, text, tone string) {
	if node == nil {
		return
	}
	node.Tone = firstText(tone, node.Tone)
	node.Props = mergeFacts(node.Props, map[string]any{"text": text})
}

func alignStatus(left, right, separator string, width int) string {
	pad := width - (textMetrics{}).Width(left) - (textMetrics{}).Width(right)
	if pad >= 2 {
		return left + strings.Repeat(" ", pad) + right
	}
	return clip(left+separator+right, width)
}

func factInt(facts map[string]any, key string) int {
	value, _ := facts[key].(int)
	return value
}
