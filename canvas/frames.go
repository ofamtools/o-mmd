package canvas

import (
	_ "embed"
	"encoding/json"
)

//go:embed frames.json
var frameData []byte

type frameGlyphs struct {
	TL string `json:"tl"`
	T  string `json:"t"`
	TR string `json:"tr"`
	L  string `json:"l"`
	R  string `json:"r"`
	BL string `json:"bl"`
	B  string `json:"b"`
	BR string `json:"br"`
}

type linkGlyphs struct {
	H     string `json:"h"`
	V     string `json:"v"`
	Right string `json:"arrowRight"`
	Left  string `json:"arrowLeft"`
	Down  string `json:"arrowDown"`
	Up    string `json:"arrowUp"`
	Bi    bool   `json:"bi"`
	Open  bool   `json:"open"`
}

type glyphCatalog struct {
	Frames    map[string]frameGlyphs `json:"frames"`
	Links     map[string]linkGlyphs  `json:"links"`
	Junctions map[int]string         `json:"junctions"`
}

var glyphs = loadGlyphs()

func loadGlyphs() glyphCatalog {
	var g glyphCatalog
	if err := json.Unmarshal(frameData, &g); err != nil {
		panic("canvas glyph catalog: " + err.Error())
	}
	return g
}

func frameStyle(name string) frameGlyphs {
	if f, ok := glyphs.Frames[name]; ok {
		return f
	}
	return glyphs.Frames["rect"]
}

func linkStyle(name string) linkGlyphs {
	if f, ok := glyphs.Links[name]; ok {
		return f
	}
	return glyphs.Links["solid"]
}
