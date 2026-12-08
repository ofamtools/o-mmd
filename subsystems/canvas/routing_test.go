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
