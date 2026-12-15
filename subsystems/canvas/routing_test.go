package canvas

import (
	"testing"

	"ofam.dev/o-mmd/subsystems/values"
)

func TestRoutesAvoidBoxesAndPointIntoDestination(t *testing.T) {
	for _, dir := range []values.Direction{down, right, up, left} {
		t.Run(string(dir), func(t *testing.T) {
			chain := fixtureChain(dir)
			a, b, c := itemRef("a"), itemRef("b"), itemRef("c")
			links := append(chain.Links(), values.NewLink(a, c, ""), values.NewLink(c, a, ""), values.NewLink(b, b, ""))
			metadata := []values.Definition{
				row(ref("link", "ab")), row(ref("link", "bc")),
				row(ref("link", "long"), prop("label", "A link wider than a box")),
				row(ref("link", "back"), prop("label", "back")),
				row(ref("link", "self"), prop("label", "self")),
			}
			cluster := values.NewCluster([]values.Ref{a, b, c}, "rounded")
			clusters := []values.Definition{row(ref("cluster", "group"), prop("label", "Cluster title"))}
			g := fixtureGraph(chain.Items(), links, []values.Cluster{cluster}, dir)
			scene := Layout(g.WithAnnotations(NewAnnotations(values.Definitions{}, metadata, clusters, nil)))
			for i, route := range scene.Routes() {
				if route.Ref() != metadata[i].Ref() {
					t.Fatal("lost route identity", route.Ref(), metadata[i].Ref())
				}
				from, to := links[i].Endpoints()
				assertRoute(t, scene, route, from, to)
			}
		})
	}
}

func assertRoute(t *testing.T, scene Scene, route Route, from, to values.Ref) {
	t.Helper()
	points := route.Points()
	if len(points) < 2 {
		t.Fatal("missing route", route)
	}
	obstacles := NewRouting(scene).obstacles()
	for i := 1; i < len(points); i++ {
		a, b := points[i-1], points[i]
		if a.X != b.X && a.Y != b.Y {
			t.Fatal("nonorthogonal", route)
		}
		if !clearSegment(a, b, obstacles) {
			t.Fatal("route through obstacle", route, a, b)
		}
	}
	end, prev := points[len(points)-1], points[len(points)-2]
	if !inside(add(end, stepFrom(prev, end)), fixtureBounds(scene, to)) {
		t.Fatal("arrow does not point into target", route)
	}
	start, next := points[0], points[1]
	if !inside(add(start, stepFrom(next, start)), fixtureBounds(scene, from)) {
		t.Fatal("source departure does not point outward", route)
	}
	if route.Text() != "" {
		label := values.NewRect(route.Label(), textSize(fixtureMetrics{}, route.Text()))
		if !clearRect(label, obstacles) || union(scene.Bounds(), label) != scene.Bounds() {
			t.Fatal("label overlaps an obstacle or runs outside bounds", route, label)
		}
	}
}

func stepFrom(a, b values.Point) values.Point {
	return values.Point{X: sign(b.X - a.X), Y: sign(b.Y - a.Y)}
}

func sign(n int) int {
	if n < 0 {
		return -1
	}
	if n > 0 {
		return 1
	}
	return 0
}

func TestRouterUsesObstacleBoundariesForLargeOffsets(t *testing.T) {
	graph := fixtureChain(down).WithGeometry(values.NewGeometry(nil, map[values.Ref]values.Point{itemRef("c"): {X: 1000000}}))
	scene := Layout(graph)
	if routes := scene.Routes(); len(routes) != 2 || len(routes[1].Points()) < 2 {
		t.Fatal("large offset route")
	}
	frame := Paint(scene, NewWindow(rect(0, 0, 30, 10), values.Ref{}, nil, nil), false)
	if len(frame.Lines()) != 10 {
		t.Fatal("viewport height")
	}
}

func TestRouteAttachmentsOffsetsAndSelectionGeometry(t *testing.T) {
	a, b := itemRef("a"), itemRef("b")
	edge := ref("link", "first")
	chain := fixtureChain(right)
	items := chain.Items()[:2]
	link := values.NewLink(a, b, "dotted").WithRouting(values.NewLinkRouting("right", "left", -100, 100, 5, "both"))
	scene := Layout(fixtureGraph(items, []values.Link{link}, nil, right).WithAnnotations(
		NewAnnotations(values.Definitions{}, []values.Definition{row(edge, prop("label", "Relationship"))}, nil, nil)))
	route, ok := scene.Route(edge)
	if !ok || route.Arrows() != "both" {
		t.Fatalf("route = %v, %t", route, ok)
	}
	assertRoute(t, scene, route, a, b)
	points := route.Points()
	from, to := points[0], points[len(points)-1]
	first, last := fixtureBounds(scene, a), fixtureBounds(scene, b)
	if from.X != first.Origin().X+first.Size().Width || from.Y != first.Origin().Y ||
		to.X != last.Origin().X-1 || to.Y != last.Origin().Y+last.Size().Height-1 {
		t.Fatalf("ports %v and %v miss requested box sides %v and %v", from, to, first, last)
	}
	bounds, ok := scene.RouteBounds(edge)
	labelBounds := values.NewRect(route.Label(), textSize(fixtureMetrics{}, route.Text()))
	if !ok || !inside(from, bounds) || !inside(to, bounds) || union(bounds, labelBounds) != bounds {
		t.Fatalf("route bounds %v exclude endpoint or label %v", bounds, labelBounds)
	}
	if got, ok := scene.Neighbor(edge, "right"); !ok || got != b {
		t.Fatalf("right of route = %v (%t), want %v", got, ok, b)
	}
}

func TestBendOffsetSeparatesParallelLinks(t *testing.T) {
	a, b := itemRef("a"), itemRef("b")
	items := fixtureChain(right).Items()[:2]
	link := values.NewLink(a, b, "solid")
	routed := link.WithRouting(values.NewLinkRouting("auto", "auto", 0, 0, 3, "end"))
	scene := Layout(fixtureGraph(items, []values.Link{link, routed}, nil, right))
	routes := scene.Routes()
	plain, nudged := routes[0].Points(), routes[1].Points()
	assertRoute(t, scene, routes[1], a, b)
	if plain[0] != nudged[0] || plain[len(plain)-1] != nudged[len(nudged)-1] {
		t.Fatalf("bend changed endpoints: plain %v, nudged %v", plain, nudged)
	}
	for i := 1; i < len(nudged); i++ {
		p, q := nudged[i-1], nudged[i]
		if p.Y == plain[0].Y+3 && q.Y == p.Y && p.X != q.X {
			return
		}
	}
	t.Fatalf("route lacks shifted midsegment: %v, base %v", nudged, plain)
}
