package formats

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"

	"ofam.dev/o-mmd/subsystems/diagrams"
	"ofam.dev/o-mmd/subsystems/values"
)

type Projection struct {
	graph diagrams.Diagram
}

func NewProjection(graph diagrams.Diagram) Projection { return Projection{graph: graph} }

func (p Projection) Plan(target values.Export) (ExportPlan, error) {
	props := propertiesByKey(target.Definition().Properties())
	driver := target.Driver()
	if driver == "" {
		driver = textValue(props, "driver")
	}
	format, _ := props["format"].(values.Format)
	grammarDefs := formatGrammar(format)
	if len(grammarDefs.Entries()) == 0 {
		grammarDefs = suppliedGrammar(props)
	}
	grammar := newMermaidGrammar(grammarDefs)
	var result []byte
	var err error
	switch projection := textValue(props, "projection"); projection {
	case "level":
		result, err = p.level(target.Path(), grammar)
	case "flatten":
		result = p.flatten(exportDepth(props["depth"]), grammar)
	case "bundle":
		result, err = p.bundle(grammar)
	case "encode":
		result, err = Encode(p.graph, format)
	default:
		return ExportPlan{}, fmt.Errorf("unsupported diagram projection %q", projection)
	}
	if err != nil {
		return ExportPlan{}, err
	}
	return newExportPlan(result, target, driver), nil
}

func newExportPlan(content []byte, target values.Export, driver string) ExportPlan {
	return ExportPlan{content: content, target: target, driver: driver}
}

func exportDepth(value any) int {
	switch n := value.(type) {
	case int:
		return n
	case float64:
		if math.Trunc(n) == n && n < float64(math.MaxInt) && n >= float64(math.MinInt) {
			return int(n)
		}
	case json.Number:
		depth, _ := strconv.Atoi(n.String())
		return depth
	}
	return 0
}

func (p Projection) level(path values.Path, grammar mermaidGrammar) ([]byte, error) {
	level, ok := p.graph.Level(path)
	if !ok {
		return nil, fmt.Errorf("unknown diagram level")
	}
	plain := levelToWire(level, false)
	plain.addPorts(level.BoundaryPorts())
	wire := newDiagramWire("", p.graph.Dialect(), string(level.Direction()), plain, classesToWire(p.graph.Classes()), nil, nil)
	return []byte(wire.mermaid(grammar, false)), nil
}

func (w *levelWire) addPorts(ports []diagrams.Entity) {
	used := make(map[string]bool, len(w.nodes)+len(ports))
	for id := range w.nodes {
		used[id] = true
	}
	for _, group := range w.groups {
		used[group.idValue()] = true
	}
	ids := make(map[string]string, len(ports))
	for _, port := range ports {
		id := port.Ref().ID()
		if w.nodes[id].idValue() != "" {
			continue
		}
		anchor := allocateFlatID("", "boundary_"+sanitizeID(id), used)
		ids[id] = anchor
		w.order = append(w.order, anchor)
		w.nodes[anchor] = newNodeWire(anchor, port.Label(), "", "", "", nil, nil, nil)
	}
	w.remapPorts(ids)
}

func (w *levelWire) remapPorts(ids map[string]string) {
	for i, edge := range w.edges {
		w.edges[i] = edge.remap(ids)
	}
}

func (p Projection) bundle(grammar mermaidGrammar) ([]byte, error) {
	title := strings.TrimSpace(textValue(propertiesByKey(p.graph.StoredProperties()), "title"))
	if title == "" {
		title = "Diagram Architecture"
	}
	var out strings.Builder
	fmt.Fprintf(&out, "# %s\n\n", title)
	queue := []bundleLevel{newBundleLevel(values.Path{}, "Root", 0)}
	for i := 0; i < len(queue); i++ {
		entry := queue[i]
		mmd, err := p.level(entry.levelPath(), grammar)
		if err != nil {
			return nil, err
		}
		fmt.Fprintf(&out, "## Level %d: %s\n\n```mermaid\n%s```\n\n", entry.levelDepth()+1, entry.levelTitle(), mmd)
		level, _ := p.graph.Level(entry.levelPath())
		queue = append(queue, entry.children(level)...)
	}
	return []byte(out.String()), nil
}

type bundleLevel struct {
	path  values.Path
	title string
	depth int
}

func newBundleLevel(path values.Path, title string, depth int) bundleLevel {
	return bundleLevel{path: path, title: title, depth: depth}
}

func (b bundleLevel) levelPath() values.Path { return b.path }
func (b bundleLevel) levelTitle() string     { return b.title }
func (b bundleLevel) levelDepth() int        { return b.depth }

func (b bundleLevel) children(level diagrams.Level) []bundleLevel {
	var children []bundleLevel
	for _, node := range level.Nodes() {
		if node.HasChildren() {
			label := strings.TrimSpace(node.Label())
			if label == "" {
				label = node.Ref().ID()
			}
			children = append(children, newBundleLevel(node.ChildPath(), b.title+" / "+label, b.depth+1))
		}
	}
	return children
}
