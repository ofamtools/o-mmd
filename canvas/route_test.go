package canvas

import "testing"

func TestRoutesAvoidBoxesAndPointIntoDestination(t *testing.T) {
	for _, dir := range []string{"TD", "LR", "BT", "RL"} {
		t.Run(dir, func(t *testing.T) {
			g := chainGraph(dir)
			g.Clusters = []Cluster{{ID: "group", Label: "Cluster title", ItemIDs: []string{"a", "b", "c"}}}
			g.Links = append(g.Links, Link{ID: "long", From: "a", To: "c", Label: "A link wider than a box"}, Link{ID: "back", From: "c", To: "a", Label: "back"}, Link{ID: "self", From: "b", To: "b", Label: "self"})
			s := Layout(g, LayoutConfig{})
			for _, r := range s.routes {
				if len(r.Points) < 2 {
					t.Fatalf("missing route %+v", r)
				}
				for i := 1; i < len(r.Points); i++ {
					a, b := r.Points[i-1], r.Points[i]
					if a.X != b.X && a.Y != b.Y {
						t.Fatal("nonorthogonal", r)
					}
					for _, c := range s.clusters {
						w, h := textSize(c.Cluster.Label)
						if !clearSegment(a, b, []Rect{{c.Rect.X + 2, c.Rect.Y + 1, w, h}}) {
							t.Fatal("route through cluster title", r, c)
						}
					}
					for _, box := range s.boxes {
						if !clearSegment(a, b, []Rect{box.Rect}) {
							t.Fatal("route through box", r, box)
						}
					}
				}
				b, _ := s.Box(r.Link.To)
				end, prev := r.Points[len(r.Points)-1], r.Points[len(r.Points)-2]
				step := Point{sign(end.X - prev.X), sign(end.Y - prev.Y)}
				if !inside(Point{end.X + step.X, end.Y + step.Y}, b.Rect) {
					t.Fatal("arrow does not point into target", r, b)
				}
				a, _ := s.Box(r.Link.From)
				start, next := r.Points[0], r.Points[1]
				step = Point{sign(start.X - next.X), sign(start.Y - next.Y)}
				if !inside(Point{start.X + step.X, start.Y + step.Y}, a.Rect) {
					t.Fatal("source departure does not point outward", r, a)
				}
				if r.HasLabel {
					w, h := textSize(r.Link.Label)
					label := Rect{r.LabelPos.X, r.LabelPos.Y, w, h}
					for _, box := range s.boxes {
						if intersects(label, box.Rect) {
							t.Fatal("label overlaps box", r, box)
						}
					}
					if label.X < 0 || label.Y < 0 || label.X+w > s.bounds.W || label.Y+h > s.bounds.H {
						t.Fatal("label outside bounds", r, s.bounds)
					}
				}
			}
		})
	}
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
	g := chainGraph("TD")
	g.Items[2].OffsetX = 1000000
	s := Layout(g, LayoutConfig{})
	if len(s.routes) != 2 || len(s.routes[1].Points) < 2 {
		t.Fatal("large offset route")
	}
	f := s.Render(RenderOptions{Width: 30, Height: 10})
	if len(f.Lines) != 10 {
		t.Fatal("viewport height")
	}
}
