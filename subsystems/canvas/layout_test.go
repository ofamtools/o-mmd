package canvas

import (
	"reflect"
	"strings"
	"testing"

	"ofam.dev/o-mmd/subsystems/values"
)

func TestLayoutDirectionsAndDeterminism(t *testing.T) {
	for _, dir := range []values.Direction{down, right, up, left, "unknown"} {
		t.Run(string(dir), func(t *testing.T) {
			graph := fixtureChain(dir)
			scene := Layout(graph)
			if !reflect.DeepEqual(scene, New().Layout(graph)) {
				t.Fatal("layout is not deterministic across entry points")
			}
			if scene.Bounds().Origin() != (values.Point{}) {
				t.Fatal(scene.Bounds())
			}
			inner := rect(2, 1, scene.Bounds().Size().Width-4, scene.Bounds().Size().Height-2)
			for i, item := range scene.Boxes() {
				r := item.Rect()
				last := add(r.Origin(), values.Point{X: r.Size().Width - 1, Y: r.Size().Height - 1})
				if !inside(r.Origin(), inner) || !inside(last, inner) {
					t.Fatal("missing margins", item)
				}
				if i > 0 {
					prev := scene.Boxes()[i-1].Rect()
					assertLayerOrder(t, prev, r, dir)
				}
			}
		})
	}
}

func assertLayerOrder(t *testing.T, prev, next values.Rect, dir values.Direction) {
	t.Helper()
	a, b := prev.Origin(), next.Origin()
	as, bs := prev.Size(), next.Size()
	var spaced bool
	switch dir {
	case right:
		spaced = a.X+as.Width < b.X
	case left:
		spaced = b.X+bs.Width < a.X
	case up:
		spaced = b.Y+bs.Height < a.Y
	default:
		spaced = a.Y+as.Height < b.Y
	}
	if !spaced {
		t.Fatalf("layers overlap or run backward in %s: %v %v", dir, prev, next)
	}
}

func TestLayoutCyclesDisconnectedAndEmpty(t *testing.T) {
	chain := fixtureChain(down)
	items := append(chain.Items(), values.NewItem(itemRef("island"), "Island", "rect"))
	links := append(chain.Links(),
		values.NewLink(itemRef("c"), itemRef("a"), "solid"),
		values.NewLink(itemRef("b"), itemRef("b"), "solid"),
		values.NewLink(itemRef("a"), itemRef("missing"), "solid"))
	scene := Layout(fixtureGraph(items, links, nil, down))
	boxes, routes := scene.Boxes(), scene.Routes()
	if len(boxes) != 4 || len(routes) != 4 {
		t.Fatalf("lost cycle or island: %v %v", boxes, routes)
	}
	for i, a := range boxes {
		for _, b := range boxes[i+1:] {
			if intersects(a.Rect(), b.Rect()) {
				t.Fatal("overlapping auto boxes", a, b)
			}
		}
	}
	for _, r := range routes {
		if len(r.Points()) < 2 {
			t.Fatal("missing path", r)
		}
	}
	empty := Layout(Graph{})
	if _, ok := empty.FirstID(); ok || len(empty.Boxes()) != 0 || empty.Direction() != down {
		t.Fatal(empty)
	}
	if _, ok := empty.Neighbor(values.Ref{}, right); ok {
		t.Fatal("empty neighbor")
	}
	if _, ok := (Scene{}).Box(itemRef("a")); ok {
		t.Fatal("zero scene box")
	}
}

func TestLayoutLabelsOffsetsClustersPorts(t *testing.T) {
	for _, dir := range []values.Direction{down, right, up, left} {
		t.Run(string(dir), func(t *testing.T) {
			graph := fixtureChain(dir)
			a, b := itemRef("a"), itemRef("b")
			items := graph.Items()
			items[0] = values.NewItem(a, "Line one\n"+strings.Repeat("界", 25), "double")
			cluster := ref("cluster", "group")
			ports := []values.Definition{
				row(ref("port", "incoming"), prop("side", "in"), prop("label", "Outside"), prop("detail", "request")),
				row(ref("port", "outgoing"), prop("side", "out"), prop("label", "Elsewhere"), prop("detail", "response")),
			}
			details := NewAnnotations(values.NewDefinitions([]values.Definition{row(a, prop("badge", "⊞ 4"))}), nil,
				[]values.Definition{row(cluster, prop("label", "Enclosing title"))}, ports)
			graph = fixtureGraph(items, graph.Links(), []values.Cluster{values.NewCluster([]values.Ref{a, b}, "rounded")}, dir)
			graph = graph.WithAnnotations(details)
			before := Layout(graph)
			offset := values.Point{X: -17, Y: 8}
			after := Layout(graph.WithGeometry(values.NewGeometry(nil, map[values.Ref]values.Point{a: offset})))
			assertOffset(t, before, after, a, b, offset)
			bounds := fixtureBounds(after, a)
			if size := bounds.Size(); size.Width > 36 || size.Height < 6 {
				t.Fatal("long multiline sizing", bounds)
			}
			assertEnclosure(t, after, cluster, a, b)
			assertPorts(t, after, cluster, ports, dir)
		})
	}
}

func assertOffset(t *testing.T, before, after Scene, a, b values.Ref, offset values.Point) {
	t.Helper()
	oldA, oldB := fixtureBounds(before, a).Origin(), fixtureBounds(before, b).Origin()
	newA, newB := fixtureBounds(after, a).Origin(), fixtureBounds(after, b).Origin()
	if got := (values.Point{X: newA.X - newB.X - oldA.X + oldB.X, Y: newA.Y - newB.Y - oldA.Y + oldB.Y}); got != offset {
		t.Fatalf("offset got %v want %v", got, offset)
	}
}

func assertEnclosure(t *testing.T, after Scene, cluster, a, b values.Ref) {
	t.Helper()
	c := fixtureBounds(after, cluster)
	origin, size := c.Origin(), c.Size()
	inner := rect(origin.X+1, origin.Y+3, size.Width-2, size.Height-4)
	for _, id := range []values.Ref{a, b} {
		box := fixtureBounds(after, id)
		last := add(box.Origin(), values.Point{X: box.Size().Width - 1, Y: box.Size().Height - 1})
		if !inside(box.Origin(), inner) || !inside(last, inner) {
			t.Fatal("cluster enclosure/header", c, box)
		}
	}
}

func assertPorts(t *testing.T, scene Scene, cluster values.Ref, ports []values.Definition, dir values.Direction) {
	t.Helper()
	content := fixtureBounds(scene, cluster)
	for _, id := range []string{"a", "b", "c"} {
		content = union(content, fixtureBounds(scene, itemRef(id)))
	}
	for _, port := range ports {
		bounds := fixtureBounds(scene, port.Ref())
		assertLayerOrder(t, content, bounds, portSide(dir, stringProp(port, "side")))
	}
}

func TestSceneCopiesAndSpatialNeighbors(t *testing.T) {
	chain := fixtureChain(right)
	items, links := chain.Items(), chain.Links()
	graph := fixtureGraph(items, links, nil, right)
	scene := Layout(graph)
	items[0], links[0] = values.Item{}, values.Link{}
	loadedItems := graph.Items()
	loadedItems[0] = values.Item{}
	boxes := scene.Boxes()
	boxes[0] = values.Box{}
	routes := scene.Routes()
	points := routes[0].Points()
	points[0].X = -999
	routes[0] = Route{}
	a := itemRef("a")
	if id, ok := scene.FirstID(); !ok || id != a || graph.Items()[0].Ref() != a || scene.Routes()[0].Points()[0].X < 0 || scene.Boxes()[0].Ref() != a {
		t.Fatal("snapshot aliases its input or results")
	}
	assertNeighbor(t, scene, "a", "right", "b")
	assertNeighbor(t, scene, "b", "left", "a")
	for _, check := range []struct{ start, dir string }{{"a", "left"}, {"missing", "right"}, {"a", "bogus"}} {
		if id, ok := scene.Neighbor(itemRef(check.start), values.Direction(check.dir)); ok {
			t.Fatal("unexpected neighbor", id)
		}
	}

	grid := newScene(down, []placedShape{
		testShape("from", rect(10, 10, 6, 3)),
		testShape("aligned", rect(10, 20, 6, 3)),
		testShape("diagonal", rect(30, 12, 6, 3)),
		testShape("same-score", rect(10, 20, 6, 3)),
	}, nil, nil, values.Definitions{}, fixtureMetrics{})
	assertNeighbor(t, grid, "from", "down", "aligned")
	assertNeighbor(t, grid, "aligned", "up", "from")
}

func testShape(id string, r values.Rect) placedShape {
	return placedShape{box: values.NewBox(itemRef(id), r), label: id, style: "rect"}
}

func assertNeighbor(t *testing.T, s Scene, from string, dir values.Direction, want string) {
	t.Helper()
	if id, ok := s.Neighbor(itemRef(from), dir); !ok || id != itemRef(want) {
		t.Fatalf("neighbor %s %s: got %v %v want %s", from, dir, id, ok, want)
	}
}

func TestLayoutSpacingUsesResolvedDefinition(t *testing.T) {
	chain := fixtureChain(right)
	spacing := row(ref("canvas.layout", "default"), prop("minBoxW", 18), prop("gapX", 12), prop("padX", 0), prop("padY", 0))
	g := NewGraph(chain.Items(), chain.Links(), nil, right, values.NewDefinitions([]values.Definition{spacing}))
	scene := Layout(g)
	a, b := fixtureBounds(scene, itemRef("a")), fixtureBounds(scene, itemRef("b"))
	if a.Size().Width != 18 || a.Origin() != (values.Point{}) || b.Origin().X-a.Size().Width != 12 {
		t.Fatal(a, b)
	}
}
