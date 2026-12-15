package presentation

import (
	"fmt"
	"strings"

	"ofam.dev/o-mmd/subsystems/diagrams"
	"ofam.dev/o-mmd/subsystems/values"
	"ofam.dev/ochazuke/ui"
)

// Outline projects one diagram to native tree data. Fields retain typed
// selection and jump arguments alongside the stable native row ID.
func Outline(graph diagrams.Diagram) []ui.TreeNode {
	children := make(map[values.Path][]diagrams.Entity)
	for _, entity := range graph.Outline() {
		if entity.Kind() == diagrams.KindNode || entity.Kind() == diagrams.KindEdge {
			path := entity.Ref().Path()
			children[path] = append(children[path], entity)
		}
	}
	title := strings.TrimSpace(propertyText(graph.Properties(), "title"))
	root := graph.Root()
	return []ui.TreeNode{{
		Label: firstText(title, "Root"), Icon: "◈", IconTone: "accent",
		Badge:    fmt.Sprint(len(root.Nodes())),
		Fields:   outlineFields(root.Ref(), values.Path{}, false),
		Children: outlineChildren(graph, values.Path{}, children),
	}}
}

func outlineChildren(graph diagrams.Diagram, path values.Path, children map[values.Path][]diagrams.Entity) []ui.TreeNode {
	nodes := children[path]
	rows := make([]ui.TreeNode, 0, len(nodes))
	for _, node := range nodes {
		if node.Kind() == diagrams.KindEdge {
			ref := node.Ref()
			fields := outlineFields(ref, ref.Path(), false)
			fields["id"] = "edge:" + pathLabel(ref.Path()) + "/" + escapePathSegment(ref.ID())
			fields["nodeId"] = ""
			rows = append(rows, ui.TreeNode{Label: entityLabel(node), Icon: "↔", Fields: fields})
			continue
		}
		child := node.ChildPath()
		rows = append(rows, outlineRow(graph, node, outlineChildren(graph, child, children)))
	}
	return rows
}

func outlineRow(graph diagrams.Diagram, node diagrams.Entity, children []ui.TreeNode) ui.TreeNode {
	row := ui.TreeNode{
		Label: entityLabel(node), Icon: "●", Badge: zoomBadge(node, true),
		Fields:   outlineFields(node.Ref(), node.ChildPath(), node.CanZoomIn()),
		Children: children,
	}
	if node.CanZoomIn() {
		row.Icon = "◈"
	}
	if class := node.Class(); class != "" {
		style, _ := graph.Class(class)
		tone := firstText(propertyDefinitionText(style, "tone"), "class."+class)
		row.Tone, row.IconTone = tone, tone
		row.Badges = []ui.Badge{{Text: class, Tone: tone}}
	}
	return row
}

func outlineFields(ref values.Ref, childPath values.Path, zoomable bool) map[string]any {
	id := pathLabel(childPath)
	nodeID := ref.ID()
	if childPath.IsRoot() {
		id, nodeID = "__root__", ""
	}
	return map[string]any{
		"id": id, "ref": ref, "path": ref.Path(), "childPath": childPath,
		"parentPath": pathLabel(ref.Path()), "nodeId": nodeID, "zoomPath": pathLabel(childPath),
		"zoomable": zoomable,
	}
}

func pathLabel(path values.Path) string {
	segments := path.Segments()
	names := make([]string, len(segments))
	for i, segment := range segments {
		names[i] = escapePathSegment(segment.Ref().ID())
	}
	return strings.Join(names, "/")
}

func escapePathSegment(text string) string {
	var out strings.Builder
	for i := 0; i < len(text); i++ {
		b := text[i]
		if isUnreservedPathByte(b) {
			out.WriteByte(b)
		} else {
			fmt.Fprintf(&out, "%%%02X", b)
		}
	}
	return out.String()
}

func isUnreservedPathByte(b byte) bool {
	return (b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z') || (b >= '0' && b <= '9') ||
		b == '-' || b == '_' || b == '.' || b == '~'
}

func (p Page) outlineNode(focused bool) ui.ViewNode {
	node, captured := p.snapshot.Native().Widget("outline")
	if !captured {
		node = p.initialOutline()
	}
	node.Facts = mergeFacts(node.Facts, map[string]any{"focused": focused})
	return node
}

func (p Page) initialOutline() ui.ViewNode {
	rows := Outline(p.snapshot.Graph())
	selection := p.snapshot.Selection()
	ref, _ := selection.Entity()
	index, _, fields := outlineIndex(rows, ref, selection.Path())
	if index < 0 {
		index, _, fields = outlineIndex(rows, values.Ref{}, selection.Path())
	}
	offset, _ := p.snapshot.Geometry().Offset(localRef("pane", "outline"))
	return ui.ViewNode{
		Kind: ui.KindTree, Focusable: true, Facts: fields,
		Props: map[string]any{"nodes": rows, "selected": index, "offset": offset.Y, "guides": true},
	}
}

func outlineIndex(rows []ui.TreeNode, selected values.Ref, target values.Path) (index, count int, facts map[string]any) {
	for _, row := range rows {
		ref, _ := row.Fields["ref"].(values.Ref)
		atLevel := row.Fields["childPath"] == target && ref.Kind() != diagrams.KindEdge
		if ref == selected || selected == (values.Ref{}) && atLevel {
			return count, count + 1, row.Fields
		}
		if child, n, fields := outlineIndex(row.Children, selected, target); child >= 0 {
			return count + child + 1, count + n + 1, fields
		} else {
			count += n + 1
		}
	}
	return -1, count, nil
}
