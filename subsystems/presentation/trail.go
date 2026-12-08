package presentation

import (
	"ofam.dev/o-mmd/subsystems/diagrams"
	"ofam.dev/o-mmd/subsystems/values"
	"ofam.dev/ochazuke/ui"
)

// TrailOptions is the native renderer configuration for this generation.
func (s Snapshot) TrailOptions() ui.TrailOptions { return s.Definitions().Trail() }

func (p Page) mountTrail(root *ui.ViewNode) {
	owner := root.ByID("body")
	if p.snapshot.TrailOptions().Placement == ui.TrailTitle {
		owner = trailFrame(root, p.snapshot.Page().Focused().ID())
	}
	if owner == nil {
		owner = root
	}
	owner.SetTrail(p.trail())
}

func trailFrame(root *ui.ViewNode, focused string) *ui.ViewNode {
	for _, id := range [...]string{focused, "canvas", "raw", "outline"} {
		if node := root.ByID(id); node != nil && node.Border {
			return node
		}
	}
	return root.ByID("body")
}

func (p Page) trail() []ui.Crumb {
	graph := p.snapshot.Graph()
	segments := p.snapshot.Selection().Path().Segments()
	path := values.Path{}
	crumbs := []ui.Crumb{trailCrumb("Root", graph.Root().Ref(), path, len(segments) > 0)}
	for i, segment := range segments {
		ref := segment.Ref()
		entity, _ := diagrams.Inspect(graph, ref)
		path = path.Child(segment)
		crumbs = append(crumbs, trailCrumb(firstText(entityLabel(entity), ref.ID()), ref, path, i+1 < len(segments)))
	}
	return crumbs
}

func trailCrumb(label string, ref values.Ref, path values.Path, ancestor bool) ui.Crumb {
	crumb := ui.Crumb{Label: label, Ref: uiRef(ref)}
	if ancestor {
		crumb.Command = "outline.jump"
		crumb.Args = map[string]any{"path": path}
	}
	return crumb
}
