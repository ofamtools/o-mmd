package app

import (
	"fmt"
	"strings"

	"ofam.dev/o-mmd/canvas"
	"ofam.dev/o-mmd/domain"
	"ofam.dev/ochazuke/core"
	"ofam.dev/ochazuke/ui"
	"ofam.dev/ochazuke/widgets/form"
	"ofam.dev/ochazuke/widgets/input"
	"ofam.dev/ochazuke/widgets/tree"
)

// LayoutConfigForDensity projects a theme density name to canvas spacing parameters.
func LayoutConfigForDensity(density string) canvas.LayoutConfig {
	cfg := canvas.DefaultLayoutConfig()
	switch density {
	case ui.DensityCompact:
		cfg.GapX = max(cfg.GapX-2, 2)
		cfg.GapY = max(cfg.GapY-1, 1)
		cfg.PadX = 1
		cfg.PadY = 0
	case ui.DensitySpacious:
		cfg.GapX += 2
		cfg.GapY += 1
		cfg.PadX += 1
	}
	return cfg
}

// ProjectCanvas converts one immutable domain.Level into a generic canvas.Graph.
// Pure projection: zero mutation, zero I/O.
func ProjectCanvas(level domain.Level, d domain.Diagram, reg domain.Registry, showPorts, showBadges bool) canvas.Graph {
	dir := string(level.Direction())
	if dir == "" {
		dir = string(d.Direction())
	}
	if dir == "" {
		dir = string(domain.DirTD)
	}

	nodes := level.Nodes()
	items := make([]canvas.Item, 0, len(nodes))
	for _, n := range nodes {
		frame := "rect"
		if spec, ok := reg.Shape(n.Shape()); ok && spec.Frame != "" {
			frame = spec.Frame
		}
		accent := ""
		if clsName := n.Class(); clsName != "" {
			if cls, ok := d.Class(clsName); ok && cls.Tone != "" {
				accent = cls.Tone
			} else {
				accent = "class." + clsName
			}
		} else if n.CanZoomIn() {
			accent = "canvas.nested"
		}

		badge := ""
		if showBadges && n.CanZoomIn() {
			if n.IsLinked() && !n.HasChildren() {
				badge = "⊞ →"
			} else {
				badge = fmt.Sprintf("⊞ %d", n.ChildCount())
			}
		}
		ox, oy := n.Offset()
		label := n.Label()
		if label == "" {
			label = n.ID()
		}
		items = append(items, canvas.Item{
			ID:      n.ID(),
			Label:   label,
			Frame:   frame,
			Badge:   badge,
			Accent:  accent,
			Nested:  n.CanZoomIn(),
			OffsetX: ox,
			OffsetY: oy,
		})
	}

	edges := level.Edges()
	links := make([]canvas.Link, 0, len(edges))
	for _, e := range edges {
		style := "solid"
		if spec, ok := reg.EdgeKind(e.Kind()); ok && spec.LinkStyle != "" {
			style = spec.LinkStyle
		}
		links = append(links, canvas.Link{
			ID:    e.ID(),
			From:  e.FromID(),
			To:    e.ToID(),
			Label: e.Label(),
			Style: style,
		})
	}

	groups := level.Groups()
	clusters := make([]canvas.Cluster, 0, len(groups))
	for _, g := range groups {
		members := g.Members()
		ids := make([]string, 0, len(members))
		for _, m := range members {
			ids = append(ids, m.ID())
		}
		lbl := g.Label()
		if lbl == "" {
			lbl = g.ID()
		}
		clusters = append(clusters, canvas.Cluster{
			ID:      g.ID(),
			Label:   lbl,
			ItemIDs: ids,
		})
	}

	var ports []canvas.Port
	if showPorts {
		bports := level.BoundaryPorts()
		ports = make([]canvas.Port, 0, len(bports))
		for _, p := range bports {
			peerLbl := p.ExternalNode().Label()
			if peerLbl == "" {
				peerLbl = p.ExternalNode().ID()
			}
			ports = append(ports, canvas.Port{
				ID:        p.ID(),
				Side:      string(p.Side()),
				PeerLabel: peerLbl,
				EdgeLabel: p.Edge().Label(),
			})
		}
	}

	return canvas.Graph{
		Direction: dir,
		Items:     items,
		Links:     links,
		Clusters:  clusters,
		Ports:     ports,
	}
}

// ProjectOutline builds the hierarchical C4 Outline tree for ui.KindTree.
func ProjectOutline(d domain.Diagram, activePath domain.ZoomPath) []tree.Node {
	rootTitle := "Root"
	if title, ok := d.Prop("title"); ok && strings.TrimSpace(title) != "" {
		rootTitle = strings.TrimSpace(title)
	}
	rootTone := "accent"
	if activePath.IsRoot() {
		rootTone = "focus.fg"
	}
	rootNode := tree.Node{
		ID:       outlineRootID,
		Label:    rootTitle,
		Icon:     "◈",
		IconTone: "accent",
		Tone:     rootTone,
		Badge:    fmt.Sprintf("%d", d.Root().NodeCount()),
		Facts: map[string]any{
			"parentPath": "",
			"nodeId":     "",
			"zoomPath":   "",
		},
		Children: projectOutlineLevel(d.Root(), d, activePath),
	}
	return []tree.Node{rootNode}
}

const outlineRootID = "__root__"

func projectOutlineLevel(lv domain.Level, d domain.Diagram, activePath domain.ZoomPath) []tree.Node {
	nodes := lv.Nodes()
	out := make([]tree.Node, 0, len(nodes))
	for _, n := range nodes {
		childPath := n.ChildPath()
		id := strings.Join(childPath.Segments(), "/")
		lbl := n.Label()
		if lbl == "" {
			lbl = n.ID()
		}

		icon := "●"
		if n.CanZoomIn() {
			icon = "◈"
		}
		tone := ""
		if clsName := n.Class(); clsName != "" {
			if cls, ok := d.Class(clsName); ok && cls.Tone != "" {
				tone = cls.Tone
			} else {
				tone = "class." + clsName
			}
		}
		if childPath.Equal(activePath) {
			tone = "accent"
		}

		var badges []ui.Badge
		if n.Class() != "" {
			badges = append(badges, ui.Badge{Text: n.Class(), Tone: tone})
		}
		badge := ""
		if n.CanZoomIn() {
			if n.IsLinked() && !n.HasChildren() {
				badge = "⊞ →"
			} else {
				badge = fmt.Sprintf("⊞ %d", n.ChildCount())
			}
		}

		var children []tree.Node
		if childLv, ok := n.ChildLevel(); ok {
			children = projectOutlineLevel(childLv, d, activePath)
		}

		out = append(out, tree.Node{
			ID:       id,
			Label:    lbl,
			Icon:     icon,
			IconTone: tone,
			Tone:     tone,
			Badge:    badge,
			Badges:   badges,
			Facts: map[string]any{
				"parentPath": strings.Join(lv.Path().Segments(), "/"),
				"nodeId":     n.ID(),
				"zoomPath":   id,
				"zoomable":   n.CanZoomIn(),
			},
			Children: children,
		})
	}
	return out
}

// ProjectNodeForm builds the universal Property Inspector form mapping EVERY
// Property of n 1-to-1 into []core.ParamSpec (zero omitted/hidden fields), plus
// a newProp ("key=value") field for adding custom properties.
func ProjectNodeForm(n domain.Node) *form.Model {
	props := n.Properties()
	specs := make([]core.ParamSpec, 0, len(props)+1)
	vals := make(map[string]any, len(props)+1)
	for _, p := range props {
		spec := core.ParamSpec{
			Name:        p.Key,
			Type:        core.ParamString,
			Description: p.Label,
		}
		if p.Key == "id" {
			spec.Required = true
		}
		switch p.Kind {
		case "enum":
			spec.Enum = p.Choices
		case "path":
			spec.Type = core.ParamPath
		}
		specs = append(specs, spec)
		vals[p.Key] = p.Value
	}
	specs = append(specs, core.ParamSpec{
		Name:        "newProp",
		Type:        core.ParamString,
		Description: "Add custom property (key=value)",
	})
	vals["newProp"] = ""

	title := fmt.Sprintf("Properties · %s", n.ID())
	m := form.New(title, specs, vals)
	m.SubmitLabel = "Apply"
	m.SubmitRow = true
	return m
}

// ProjectLabelForm builds a quick single-field inline label edit form.
func ProjectLabelForm(n domain.Node) *form.Model {
	specs := []core.ParamSpec{
		{
			Name:        "label",
			Type:        core.ParamString,
			Required:    true,
			Description: "Node display label",
		},
	}
	m := form.New(fmt.Sprintf("Rename · %s", n.ID()), specs, map[string]any{"label": n.Label()})
	m.SubmitLabel = "Save"
	m.SubmitRow = false
	m.Editing = true
	return m
}

// ProjectExportForm builds the Export overlay form.
func ProjectExportForm(d domain.Diagram, path domain.ZoomPath) *form.Model {
	defaultOut := "diagram-export.mmd"
	if title, ok := d.Prop("title"); ok && strings.TrimSpace(title) != "" {
		slug := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(title), " ", "-"))
		defaultOut = slug + "-export.mmd"
	}
	specs := []core.ParamSpec{
		{
			Name:        "kind",
			Type:        core.ParamString,
			Required:    true,
			Enum:        []string{"level", "flatten", "markdown", "ommd", "svg", "png", "html"},
			Description: "Export projection format",
		},
		{
			Name:        "output",
			Type:        core.ParamPath,
			Required:    true,
			Description: "Destination file path",
		},
		{
			Name:        "depth",
			Type:        core.ParamInt,
			Description: "Max flatten depth (0 = unlimited)",
		},
		{
			Name:        "theme",
			Type:        core.ParamString,
			Description: "Optional o-mermaid theme name (for svg/png/html)",
		},
	}
	initial := map[string]any{
		"kind":   "level",
		"output": defaultOut,
		"depth":  0,
		"theme":  "",
	}
	if !path.IsRoot() {
		initial["output"] = strings.Join(path.Segments(), "-") + ".mmd"
	}
	m := form.New("Export Diagram", specs, initial)
	m.SubmitLabel = "Export"
	m.SubmitRow = true
	return m
}

// Facts derives truthful, read-only boolean and numeric facts for declarative bindings.
func Facts(st *EditorState) map[string]any {
	nv, hasSel := st.SelectedNode()
	editing := false
	switch st.ModalKind {
	case ModalProps, ModalLabel, ModalExport:
		editing = st.ModalForm != nil && st.ModalForm.Editing
	case ModalPalette:
		editing = st.ModalPalette != nil && st.ModalPalette.Filtering
	}
	return map[string]any{
		"hasSelection": hasSel,
		"canZoomIn":    hasSel && nv.CanZoomIn(),
		"canZoomOut":   !st.Path.IsRoot(),
		"canUndo":      st.History.CanUndo(),
		"canRedo":      st.History.CanRedo(),
		"rawNormal":    st.Raw != nil && st.Raw.Mode() == input.ModeNormal,
		"editing":      editing,
		"splitView":    st.Settings.SplitView,
		"showOutline":  st.Settings.ShowOutline,
		"dirty":        st.Dirty,
		"zoomDepth":    st.Path.Depth(),
		"parseError":   len(st.RawDiagnostics) > 0,
	}
}
