package canvas

import (
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"ofam.dev/o-mmd/subsystems/values"
)

// These operations match the injected presentation seam.
type fixtureMetrics struct{}

func (fixtureMetrics) Width(s string) int { return ansi.StringWidth(s) }

func (fixtureMetrics) Wrap(text string, width int) []string {
	return strings.Split(ansi.Hardwrap(text, width, true), "\n")
}

func ref(kind, id string) values.Ref { return values.NewRef(kind, id, values.Path{}) }
func itemRef(id string) values.Ref   { return ref("item", id) }

func row(id values.Ref, props ...values.Property) values.Definition {
	return values.NewDefinition(id, props)
}

func prop(key string, value any) values.Property { return values.NewProperty(key, value, "") }

func fixtureDefinitions() values.Definitions {
	rows := []values.Definition{
		frameRow("rect", "┌─┐││└─┘"),
		frameRow("rounded", "╭─╮││╰─╯"),
		frameRow("double", "╔═╗║║╚═╝"),
		frameRow("custom", "1-2||3-4"),
		linkRow("solid", "─", "│", false, false),
		linkRow("dotted", "┄", "┆", false, false),
		linkRow("thick", "━", "┃", false, false),
		linkRow("open", "─", "│", true, false),
		linkRow("both", "─", "│", false, true),
	}
	for mask, glyph := range map[int]string{3: "└", 6: "┌", 7: "├", 9: "┘", 11: "┴", 12: "┐", 13: "┤", 14: "┬", 15: "┼"} {
		rows = append(rows, row(ref("canvas.junction", strconv.Itoa(mask)), prop("glyph", glyph)))
	}
	return values.NewDefinitions(rows)
}

func frameRow(id, glyphs string) values.Definition {
	key := []string{"tl", "t", "tr", "l", "r", "bl", "b", "br"}
	var properties []values.Property
	for i, glyph := range []rune(glyphs) {
		properties = append(properties, prop(key[i], string(glyph)))
	}
	return row(ref("canvas.frame", id), properties...)
}

func linkRow(id, h, v string, open, bi bool) values.Definition {
	return row(ref("canvas.link", id), prop("h", h), prop("v", v), prop("open", open), prop("bi", bi),
		prop("arrowRight", "▶"), prop("arrowLeft", "◀"), prop("arrowDown", "▼"), prop("arrowUp", "▲"))
}

func fixtureChain(dir values.Direction) Graph {
	items := []values.Item{
		values.NewItem(itemRef("a"), "Alpha", ""),
		values.NewItem(itemRef("b"), "Beta", ""),
		values.NewItem(itemRef("c"), "Gamma", ""),
	}
	links := []values.Link{values.NewLink(itemRef("a"), itemRef("b"), "solid"), values.NewLink(itemRef("b"), itemRef("c"), "solid")}
	return fixtureGraph(items, links, nil, dir)
}

func fixtureGraph(items []values.Item, links []values.Link, clusters []values.Cluster, dir values.Direction) Graph {
	return NewGraph(items, links, clusters, dir, fixtureDefinitions()).WithTextMetrics(fixtureMetrics{})
}

func fixtureBounds(s Scene, id values.Ref) values.Rect {
	box, _ := s.Box(id)
	return box.Rect()
}
