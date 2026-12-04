package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"ofam.dev/o-mmd/canvas"
	"ofam.dev/o-mmd/codec"
	"ofam.dev/o-mmd/domain"
	"ofam.dev/ochazuke/core"
	"ofam.dev/ochazuke/widgets/tree"
)

func registerHandlers(eng *core.Engine, st *EditorState) {
	registerGlobalHandlers(eng, st)
	registerCanvasHandlers(eng, st)
	registerOutlineHandlers(eng, st)
	registerRawHandlers(eng, st)
	registerModalHandlers(eng, st)
}

func registerGlobalHandlers(eng *core.Engine, st *EditorState) {
	eng.Handle("help.toggle", func(s core.State, _ core.Command) core.StepResult {
		if st.ModalKind == ModalHelp {
			return core.Next(closeModal(s, st))
		}
		return core.Next(openHelpModal(s, st))
	})

	eng.Handle("palette.open", func(s core.State, _ core.Command) core.StepResult {
		return core.Next(openPaletteModal(s, st))
	})

	eng.Handle("export.open", func(s core.State, _ core.Command) core.StepResult {
		return core.Next(openExportModal(s, st))
	})

	eng.Handle("focus.cycle", func(s core.State, _ core.Command) core.StepResult {
		return core.Next(cyclePaneFocus(s, st, 1))
	})

	eng.Handle("focus.cycle.prev", func(s core.State, _ core.Command) core.StepResult {
		return core.Next(cyclePaneFocus(s, st, -1))
	})

	eng.Handle("focus.canvas", func(s core.State, _ core.Command) core.StepResult {
		f := s.ActiveFrame()
		f.FocusID = "canvas"
		f.Mode = "normal"
		return core.Next(s.WithActiveFrame(f))
	})

	eng.Handle("mode.raw", func(s core.State, _ core.Command) core.StepResult {
		f := s.ActiveFrame()
		f.Mode = "raw"
		f.FocusID = "raw"
		st.SetStatus("Raw Source mode · Vim keys active · Tab/q/gv to return", "accent")
		return core.Next(s.WithActiveFrame(f))
	})

	eng.Handle("mode.visual", func(s core.State, _ core.Command) core.StepResult {
		st.ApplyRawText()
		f := s.ActiveFrame()
		f.Mode = "normal"
		f.FocusID = "canvas"
		st.FollowSelection()
		st.SetStatus("Visual Canvas mode", "accent")
		return core.Next(s.WithActiveFrame(f))
	})

	eng.Handle("view.split.toggle", func(s core.State, _ core.Command) core.StepResult {
		st.Settings.SplitView = !st.Settings.SplitView
		st.CanvasW, st.CanvasH = estimateCanvasSize(st.Width, st.Height, st.Settings)
		if st.Settings.SplitView {
			st.SetStatus("Split View ON (Visual | Raw)", "accent")
		} else {
			f := s.ActiveFrame()
			if f.Mode == "raw" {
				f.FocusID = "raw"
			} else {
				f.FocusID = "canvas"
			}
			s = s.WithActiveFrame(f)
			st.SetStatus("Split View OFF", "muted")
		}
		st.FollowSelection()
		return core.Next(s)
	})

	eng.Handle("view.outline.toggle", func(s core.State, _ core.Command) core.StepResult {
		st.Settings.ShowOutline = !st.Settings.ShowOutline
		st.CanvasW, st.CanvasH = estimateCanvasSize(st.Width, st.Height, st.Settings)
		if st.Settings.ShowOutline {
			st.SyncOutlineFromDiagram()
			f := s.ActiveFrame()
			f.FocusID = "outline"
			f.Mode = "normal"
			s = s.WithActiveFrame(f)
			st.SetStatus("C4 Outline ON · j/k move · enter jump · esc canvas", "accent")
		} else {
			f := s.ActiveFrame()
			if f.FocusID == "outline" {
				f.FocusID = "canvas"
			}
			s = s.WithActiveFrame(f)
			st.SetStatus("C4 Outline OFF", "muted")
		}
		return core.Next(s)
	})

	eng.Handle("view.ports.toggle", func(s core.State, _ core.Command) core.StepResult {
		st.Settings.ShowBoundaryPorts = !st.Settings.ShowBoundaryPorts
		if st.Settings.ShowBoundaryPorts {
			st.SetStatus("Boundary ports ON", "accent")
		} else {
			st.SetStatus("Boundary ports OFF", "muted")
		}
		return core.Next(s)
	})

	eng.Handle("view.badges.toggle", func(s core.State, _ core.Command) core.StepResult {
		st.Settings.ShowZoomBadges = !st.Settings.ShowZoomBadges
		if st.Settings.ShowZoomBadges {
			st.SetStatus("Zoom badges ON", "accent")
		} else {
			st.SetStatus("Zoom badges OFF", "muted")
		}
		return core.Next(s)
	})

	eng.Handle("diagram.direction.cycle", func(s core.State, _ core.Command) core.StepResult {
		order := []domain.Direction{domain.DirTD, domain.DirLR, domain.DirBT, domain.DirRL}
		cur := st.ActiveLevel().Direction()
		nextDir := order[0]
		for i, d := range order {
			if d == cur {
				nextDir = order[(i+1)%len(order)]
				break
			}
		}
		next, cs, err := st.Diagram().SetDirection(st.Path, nextDir)
		if err != nil {
			st.SetStatus(err.Error(), "error")
			return core.Next(s)
		}
		st.CommitDiagram(next, cs, true)
		st.CenterViewport()
		st.SetStatus(fmt.Sprintf("Direction → %s", nextDir), "accent")
		return core.Next(s)
	})

	eng.Handle("view.theme.cycle", func(s core.State, _ core.Command) core.StepResult {
		if len(st.Themes) == 0 {
			return core.Next(s)
		}
		st.ThemeIdx = (st.ThemeIdx + 1) % len(st.Themes)
		th := st.ActiveTheme()
		st.Settings.Theme = th.Name
		st.SetStatus("Theme → "+th.Name, "accent")
		return core.Next(s, core.CustomEffect{Kind: "theme", Data: th})
	})

	eng.Handle("history.undo", func(s core.State, _ core.Command) core.StepResult {
		h, cs, ok := st.History.Undo()
		if !ok {
			st.SetStatus("Nothing to undo", "muted")
			return core.Next(s)
		}
		st.History = h
		st.Dirty = true
		st.ActiveLevel()
		st.EnsureSelection()
		st.SyncOutlineFromDiagram()
		st.SyncRawFromDiagram()
		st.FollowSelection()
		st.SetStatus("Undo: "+cs.Summary, "accent")
		return core.Next(s)
	})

	eng.Handle("history.redo", func(s core.State, _ core.Command) core.StepResult {
		h, cs, ok := st.History.Redo()
		if !ok {
			st.SetStatus("Nothing to redo", "muted")
			return core.Next(s)
		}
		st.History = h
		st.Dirty = true
		st.ActiveLevel()
		st.EnsureSelection()
		st.SyncOutlineFromDiagram()
		st.SyncRawFromDiagram()
		st.FollowSelection()
		st.SetStatus("Redo: "+cs.Summary, "accent")
		return core.Next(s)
	})

	eng.Handle("file.save", func(s core.State, _ core.Command) core.StepResult {
		if st.FilePath == "" {
			st.FilePath = "diagram." + st.Format
		}
		var out []byte
		var err error
		if st.Raw != nil && len(st.RawDiagnostics) > 0 {
			out = []byte(st.Raw.Value())
		} else {
			out, err = st.Codec().Encode(st.Diagram(), codec.DefaultEncodeOptions())
			if err != nil {
				st.SetStatus("Save failed: "+err.Error(), "error")
				return core.Next(s)
			}
		}
		if dir := filepath.Dir(st.FilePath); dir != "" && dir != "." {
			_ = os.MkdirAll(dir, 0o755)
		}
		if err := os.WriteFile(st.FilePath, out, 0o644); err != nil {
			st.SetStatus("Save failed: "+err.Error(), "error")
			return core.Next(s)
		}
		st.Dirty = false
		st.SetStatus(fmt.Sprintf("Saved %s (%d bytes)", st.FilePath, len(out)), "accent")
		return core.Next(s)
	})
}

func registerCanvasHandlers(eng *core.Engine, st *EditorState) {
	eng.Handle("canvas.nav", func(s core.State, cmd core.Command) core.StepResult {
		dir := canvas.NavDir(cmd.Arg("dir"))
		sc := st.Scene()
		if st.SelectedID == "" {
			st.SelectedID = sc.FirstID()
			st.FollowSelection()
			return core.Next(s)
		}
		if nextID, ok := sc.Neighbor(st.SelectedID, dir); ok {
			st.SelectedID = nextID
			st.FollowSelection()
		}
		return core.Next(s)
	})

	eng.Handle("canvas.pan", func(s core.State, cmd core.Command) core.StepResult {
		dx := intArgValue(cmd.Args["dx"])
		dy := intArgValue(cmd.Args["dy"])
		st.ViewportX = max(0, st.ViewportX+dx)
		st.ViewportY = max(0, st.ViewportY+dy)
		return core.Next(s)
	})

	eng.Handle("canvas.center", func(s core.State, _ core.Command) core.StepResult {
		st.CenterViewport()
		st.SetStatus("Centered viewport", "muted")
		return core.Next(s)
	})

	eng.Handle("node.nudge", func(s core.State, cmd core.Command) core.StepResult {
		nv, ok := st.SelectedNode()
		if !ok {
			return core.Next(s)
		}
		dx := intArgValue(cmd.Args["dx"])
		dy := intArgValue(cmd.Args["dy"])
		ox, oy := nv.Offset()
		next := st.Diagram()
		var err error
		if dx != 0 {
			next, _, err = next.SetNodeProp(st.Path, nv.ID(), "offsetX", strconv.Itoa(ox+dx))
			if err != nil {
				st.SetStatus(err.Error(), "error")
				return core.Next(s)
			}
		}
		if dy != 0 {
			next, _, err = next.SetNodeProp(st.Path, nv.ID(), "offsetY", strconv.Itoa(oy+dy))
			if err != nil {
				st.SetStatus(err.Error(), "error")
				return core.Next(s)
			}
		}
		st.CommitDiagram(next, domain.ChangeSet{
			Op:      "nudge-node",
			Summary: fmt.Sprintf("nudged %s to (%d,%d)", nv.ID(), ox+dx, oy+dy),
			Path:    st.Path,
			Target:  nv.ID(),
		}, true)
		return core.Next(s)
	})

	eng.Handle("zoom.in", func(s core.State, _ core.Command) core.StepResult {
		nv, ok := st.SelectedNode()
		if !ok {
			return core.Next(s)
		}
		if !nv.HasChildren() {
			next, cs, err := st.Diagram().OpenChildGraph(st.Path, nv.ID())
			if err != nil {
				st.SetStatus(err.Error(), "error")
				return core.Next(s)
			}
			st.CommitDiagram(next, cs, true)
		}
		st.Path = st.Path.Child(nv.ID())
		st.SelectedID = ""
		st.EnsureSelection()
		st.SyncOutlineFromDiagram()
		st.CenterViewport()
		st.SetStatus("Zoomed into "+st.BreadcrumbLine(), "accent")
		return core.Next(s)
	})

	eng.Handle("zoom.out", func(s core.State, _ core.Command) core.StepResult {
		if st.Path.IsRoot() {
			return core.Next(s)
		}
		parentNodeID := st.Path.CurrentID()
		st.Path = st.Path.Parent()
		st.SelectedID = parentNodeID
		st.EnsureSelection()
		st.SyncOutlineFromDiagram()
		st.CenterViewport()
		st.SetStatus("Zoomed out to "+st.BreadcrumbLine(), "accent")
		return core.Next(s)
	})

	eng.Handle("zoom.root", func(s core.State, _ core.Command) core.StepResult {
		if st.Path.IsRoot() {
			return core.Next(s)
		}
		st.Path = domain.RootPath()
		st.SelectedID = ""
		st.EnsureSelection()
		st.SyncOutlineFromDiagram()
		st.CenterViewport()
		st.SetStatus("Returned to Root", "accent")
		return core.Next(s)
	})

	eng.Handle("node.promote", func(s core.State, _ core.Command) core.StepResult {
		if st.Path.IsRoot() || st.SelectedID == "" {
			return core.Next(s)
		}
		id := st.SelectedID
		next, cs, err := st.Diagram().PromoteOut(st.Path, id)
		if err != nil {
			st.SetStatus(err.Error(), "error")
			return core.Next(s)
		}
		st.CommitDiagram(next, cs, true)
		return core.Next(s)
	})

	eng.Handle("node.add", func(s core.State, _ core.Command) core.StepResult {
		id := st.NextNodeID()
		next, cs, err := st.Diagram().AddNode(st.Path, domain.NodeData{
			ID:    id,
			Label: "Node " + strings.TrimPrefix(id, "n"),
			Shape: "rect",
			Class: "app",
		})
		if err != nil {
			st.SetStatus(err.Error(), "error")
			return core.Next(s)
		}
		st.SelectedID = id
		st.CommitDiagram(next, cs, true)
		return core.Next(s)
	})

	eng.Handle("node.add.linked", func(s core.State, _ core.Command) core.StepResult {
		fromID := st.SelectedID
		id := st.NextNodeID()
		next, cs, err := st.Diagram().AddNode(st.Path, domain.NodeData{
			ID:    id,
			Label: "Node " + strings.TrimPrefix(id, "n"),
			Shape: "rect",
			Class: "app",
		})
		if err != nil {
			st.SetStatus(err.Error(), "error")
			return core.Next(s)
		}
		if fromID != "" {
			if linked, _, lerr := next.Connect(st.Path, domain.EdgeData{
				From: fromID,
				To:   id,
				Kind: "arrow",
			}); lerr == nil {
				next = linked
				cs.Summary = fmt.Sprintf("added %s linked from %s", id, fromID)
			}
		}
		st.SelectedID = id
		st.CommitDiagram(next, cs, true)
		return core.Next(s)
	})

	eng.Handle("edge.connect.start", func(s core.State, _ core.Command) core.StepResult {
		if st.SelectedID == "" {
			return core.Next(s)
		}
		st.ConnectFromID = st.SelectedID
		f := s.ActiveFrame()
		f.Mode = "connect"
		st.SetStatus(fmt.Sprintf("Connect from %s: navigate to target and press Enter", st.ConnectFromID), "canvas.connect")
		return core.Next(s.WithActiveFrame(f))
	})

	eng.Handle("edge.connect.commit", func(s core.State, _ core.Command) core.StepResult {
		fromID := st.ConnectFromID
		toID := st.SelectedID
		st.ConnectFromID = ""
		f := s.ActiveFrame()
		f.Mode = "normal"
		s = s.WithActiveFrame(f)
		if fromID == "" || toID == "" {
			return core.Next(s)
		}
		next, cs, err := st.Diagram().Connect(st.Path, domain.EdgeData{
			From: fromID,
			To:   toID,
			Kind: "arrow",
		})
		if err != nil {
			st.SetStatus(err.Error(), "error")
			return core.Next(s)
		}
		st.CommitDiagram(next, cs, true)
		return core.Next(s)
	})

	eng.Handle("edge.connect.cancel", func(s core.State, _ core.Command) core.StepResult {
		st.ConnectFromID = ""
		f := s.ActiveFrame()
		f.Mode = "normal"
		st.SetStatus("Connect cancelled", "muted")
		return core.Next(s.WithActiveFrame(f))
	})

	eng.Handle("edge.kind.cycle", func(s core.State, _ core.Command) core.StepResult {
		nv, ok := st.SelectedNode()
		if !ok {
			return core.Next(s)
		}
		out := nv.Outgoing()
		if len(out) == 0 {
			st.SetStatus("No outgoing edges on "+nv.ID(), "muted")
			return core.Next(s)
		}
		edge := out[0]
		nextKind := st.Registry.NextEdgeKind(edge.Kind())
		next, cs, err := st.Diagram().SetEdgeProp(st.Path, edge.ID(), "kind", nextKind)
		if err != nil {
			st.SetStatus(err.Error(), "error")
			return core.Next(s)
		}
		st.CommitDiagram(next, cs, true)
		st.SetStatus(fmt.Sprintf("Edge %s → %s", edge.ID(), nextKind), "accent")
		return core.Next(s)
	})

	eng.Handle("node.edit.label", func(s core.State, _ core.Command) core.StepResult {
		return core.Next(openLabelModal(s, st))
	})

	eng.Handle("node.edit.props", func(s core.State, _ core.Command) core.StepResult {
		return core.Next(openPropsModal(s, st))
	})

	eng.Handle("node.shape.cycle", func(s core.State, _ core.Command) core.StepResult {
		nv, ok := st.SelectedNode()
		if !ok {
			return core.Next(s)
		}
		nextShape := st.Registry.NextShape(nv.Shape())
		next, cs, err := st.Diagram().SetNodeProp(st.Path, nv.ID(), "shape", nextShape)
		if err != nil {
			st.SetStatus(err.Error(), "error")
			return core.Next(s)
		}
		st.CommitDiagram(next, cs, true)
		st.SetStatus(fmt.Sprintf("Shape %s → %s", nv.ID(), nextShape), "accent")
		return core.Next(s)
	})

	eng.Handle("node.class.cycle", func(s core.State, _ core.Command) core.StepResult {
		nv, ok := st.SelectedNode()
		if !ok {
			return core.Next(s)
		}
		nextClass := st.Registry.NextPreset(nv.Class())
		next, cs, err := st.Diagram().SetNodeProp(st.Path, nv.ID(), "class", nextClass)
		if err != nil {
			st.SetStatus(err.Error(), "error")
			return core.Next(s)
		}
		st.CommitDiagram(next, cs, true)
		st.SetStatus(fmt.Sprintf("C4 class %s → %s", nv.ID(), nextClass), "accent")
		return core.Next(s)
	})

	eng.Handle("node.delete", func(s core.State, _ core.Command) core.StepResult {
		if st.SelectedID == "" {
			return core.Next(s)
		}
		id := st.SelectedID
		next, cs, err := st.Diagram().DeleteNode(st.Path, id)
		if err != nil {
			st.SetStatus(err.Error(), "error")
			return core.Next(s)
		}
		st.SelectedID = ""
		st.CommitDiagram(next, cs, true)
		return core.Next(s)
	})
}

func registerOutlineHandlers(eng *core.Engine, st *EditorState) {
	for _, cmdID := range []string{"motion.down", "motion.up", "motion.top", "motion.bottom", tree.CmdFoldOpen, tree.CmdFoldClose, tree.CmdFoldToggle} {
		id := cmdID
		eng.HandleScope("outline", id, func(s core.State, cmd core.Command) core.StepResult {
			if st.Outline != nil {
				st.Outline.HandleCommand(cmd)
			}
			return core.Next(s)
		})
	}

	eng.HandleScope("outline", "outline.jump", func(s core.State, _ core.Command) core.StepResult {
		if st.Outline == nil {
			return core.Next(s)
		}
		row, ok := st.Outline.Focused()
		if !ok {
			return core.Next(s)
		}
		if row.ID == outlineRootID {
			st.Path = domain.RootPath()
			st.SelectedID = ""
			st.EnsureSelection()
		} else {
			zoomable, _ := row.Node.Facts["zoomable"].(bool)
			zoomPathStr, _ := row.Node.Facts["zoomPath"].(string)
			parentPathStr, _ := row.Node.Facts["parentPath"].(string)
			nodeID, _ := row.Node.Facts["nodeId"].(string)
			if zoomable && zoomPathStr != "" {
				if _, err := st.Diagram().Level(ParseZoomPathString(zoomPathStr)); err == nil {
					st.Path = ParseZoomPathString(zoomPathStr)
					st.SelectedID = ""
					st.EnsureSelection()
				}
			} else {
				st.Path = ParseZoomPathString(parentPathStr)
				st.SelectedID = nodeID
				st.EnsureSelection()
			}
		}
		st.CenterViewport()
		f := s.ActiveFrame()
		f.FocusID = "canvas"
		f.Mode = "normal"
		st.SetStatus("Jumped to "+st.BreadcrumbLine(), "accent")
		return core.Next(s.WithActiveFrame(f))
	})
}

func registerRawHandlers(eng *core.Engine, st *EditorState) {
	eng.Handle("raw.key", func(s core.State, cmd core.Command) core.StepResult {
		if st.Raw == nil {
			return core.Next(s)
		}
		before := st.Raw.Value()
		st.Raw.HandleInput(cmd.Arg("key"), cmd.Arg("text"))
		if st.Raw.Value() != before {
			st.ApplyRawText()
		}
		return core.Next(s)
	})
}

func cyclePaneFocus(s core.State, st *EditorState, delta int) core.State {
	var panes []string
	if st.Settings.ShowOutline {
		panes = append(panes, "outline")
	}
	panes = append(panes, "canvas")
	if st.Settings.SplitView {
		panes = append(panes, "raw")
	}
	if len(panes) <= 1 {
		return s
	}
	f := s.ActiveFrame()
	idx := 0
	for i, id := range panes {
		if id == f.FocusID {
			idx = i
			break
		}
	}
	nextID := panes[((idx+delta)%len(panes)+len(panes))%len(panes)]
	f.FocusID = nextID
	if nextID == "raw" {
		f.Mode = "raw"
	} else {
		if f.Mode == "raw" {
			st.ApplyRawText()
		}
		f.Mode = "normal"
	}
	return s.WithActiveFrame(f)
}

func intArgValue(v any) int {
	switch x := v.(type) {
	case int:
		return x
	case float64:
		return int(x)
	case int64:
		return int(x)
	case string:
		n, _ := strconv.Atoi(x)
		return n
	}
	return 0
}
