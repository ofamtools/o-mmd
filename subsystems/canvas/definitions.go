package canvas

import (
	"encoding/json"
	"strconv"
	"strings"

	"ofam.dev/o-mmd/subsystems/values"
)

func property(def values.Definition, key string) (any, bool) {
	for _, prop := range def.Properties() {
		if prop.Key() == key {
			return prop.Value(), true
		}
	}
	return nil, false
}

func stringProp(def values.Definition, key string) string {
	value, _ := property(def, key)
	text, _ := value.(string)
	return text
}

func glyphProp(def values.Definition, key string) string {
	return strings.ReplaceAll(plainText(stringProp(def, key)), "\n", "")
}

func boolProp(def values.Definition, key string) bool {
	value, _ := property(def, key)
	set, _ := value.(bool)
	return set
}

func intProp(def values.Definition, key string, fallback int) int {
	value, _ := property(def, key)
	switch v := value.(type) {
	case int:
		return v
	case float64:
		return int(v)
	case json.Number:
		if n, err := strconv.Atoi(string(v)); err == nil {
			return n
		}
	}
	return fallback
}

func definition(defs values.Definitions, kind, id string) values.Definition {
	def, _ := defs.Get(values.NewRef(kind, id, values.Path{}))
	return def
}

type layoutSpacing struct {
	minWidth int
	maxWidth int
	gaps     values.Point
	pads     values.Point
}

func layoutFrom(defs values.Definitions) layoutSpacing {
	row := definition(defs, "canvas.layout", "default")
	minimum := max(6, positive(intProp(row, "minBoxW", 10), 10))
	return layoutSpacing{
		minWidth: minimum,
		maxWidth: max(minimum, positive(intProp(row, "maxBoxW", 36), 36)),
		gaps:     values.Point{X: positive(intProp(row, "gapX", 6), 6), Y: positive(intProp(row, "gapY", 4), 4)},
		pads:     values.Point{X: max(0, intProp(row, "padX", 2)), Y: max(0, intProp(row, "padY", 1))},
	}
}

func positive(n, fallback int) int {
	if n <= 0 {
		return fallback
	}
	return n
}

func (l layoutSpacing) boxWidth(preferred int) int {
	return max(l.minWidth, min(l.maxWidth, preferred))
}
func (l layoutSpacing) gap() values.Point     { return l.gaps }
func (l layoutSpacing) padding() values.Point { return l.pads }

type glyphCatalog struct{ defs values.Definitions }

func newGlyphCatalog(defs values.Definitions) glyphCatalog { return glyphCatalog{defs: defs} }

func (g glyphCatalog) frame(style, fallback string) values.Definition {
	return g.style("canvas.frame", style, fallback)
}

func (g glyphCatalog) link(style string) linkGlyphs {
	return newLinkGlyphs(g.style("canvas.link", style, "solid"))
}

func newLinkGlyphs(def values.Definition) linkGlyphs {
	return linkGlyphs{
		h: glyphProp(def, "h"), v: glyphProp(def, "v"),
		arrows: [4]string{glyphProp(def, "arrowUp"), glyphProp(def, "arrowRight"), glyphProp(def, "arrowDown"), glyphProp(def, "arrowLeft")},
		both:   boolProp(def, "bi"), open: boolProp(def, "open"),
	}
}

func (g glyphCatalog) style(kind, id, fallback string) values.Definition {
	if row, ok := g.defs.Get(values.NewRef(kind, id, values.Path{})); ok {
		return row
	}
	return definition(g.defs, kind, fallback)
}

func (g glyphCatalog) junction(mask int) string {
	return glyphProp(definition(g.defs, "canvas.junction", strconv.Itoa(mask)), "glyph")
}

type linkGlyphs struct {
	h, v       string
	arrows     [4]string
	both, open bool
}

func (g linkGlyphs) horizontal() string                { return g.h }
func (g linkGlyphs) vertical() string                  { return g.v }
func (g linkGlyphs) arrow(dir values.Direction) string { return g.arrows[sideIndex(dir)] }
func (g linkGlyphs) bidirectional() bool               { return g.both }
func (g linkGlyphs) openEnded() bool                   { return g.open }
