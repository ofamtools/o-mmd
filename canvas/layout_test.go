package canvas

import (
	"reflect"
	"strings"
	"testing"
)

func chainGraph(dir string) Graph {
	return Graph{Direction: dir, Items: []Item{{ID: "a", Label: "Alpha"}, {ID: "b", Label: "Beta"}, {ID: "c", Label: "Gamma"}}, Links: []Link{{ID: "ab", From: "a", To: "b"}, {ID: "bc", From: "b", To: "c"}}}
}

func TestLayoutDirectionsAndDeterminism(t *testing.T) {
	for _, dir := range []string{"TD", "LR", "BT", "RL", "unknown"} {
		t.Run(dir, func(t *testing.T) {
			g := chainGraph(dir)
			s := Layout(g, DefaultLayoutConfig())
			if !reflect.DeepEqual(s, Layout(g, DefaultLayoutConfig())) {
				t.Fatal("layout is not deterministic")
			}
			if s.Bounds().X != 0 || s.Bounds().Y != 0 {
				t.Fatal(s.Bounds())
			}
			for i, b := range s.Boxes() {
				if b.Rank != i {
					t.Fatalf("rank %d: %+v", i, b)
				}
				if b.Rect.X < 2 || b.Rect.Y < 1 || b.Rect.X+b.Rect.W > s.bounds.W-2 || b.Rect.Y+b.Rect.H > s.bounds.H-1 {
					t.Fatal("missing margins", b, s.bounds)
				}
				if i == 0 {
					continue
				}
				prev := s.boxes[i-1].Rect
				r := b.Rect
				switch dir {
				case "LR":
					if prev.X+prev.W >= r.X {
						t.Fatal("LR order")
					}
				case "RL":
					if r.X+r.W >= prev.X {
						t.Fatal("RL order")
					}
				case "BT":
					if r.Y+r.H >= prev.Y {
						t.Fatal("BT order")
					}
				default:
					if prev.Y+prev.H >= r.Y {
						t.Fatal("TD order")
					}
				}
			}
		})
	}
}

func TestLayoutCyclesDisconnectedAndEmpty(t *testing.T) {
	g := chainGraph("TD")
	g.Items = append(g.Items, Item{ID: "island", Label: "Island"})
	g.Links = append(g.Links, Link{ID: "back", From: "c", To: "a"}, Link{ID: "self", From: "b", To: "b"}, Link{ID: "dangling", From: "a", To: "missing"})
	s := Layout(g, LayoutConfig{})
	if len(s.boxes) != 4 || len(s.routes) != 4 {
		t.Fatalf("lost cycle or island: %+v %+v", s.boxes, s.routes)
	}
	for i, a := range s.boxes {
		for _, b := range s.boxes[i+1:] {
			if intersects(a.Rect, b.Rect) {
				t.Fatal("overlapping auto boxes", a, b)
			}
		}
	}
	for _, r := range s.routes {
		if len(r.Points) < 2 {
			t.Fatal("missing path", r)
		}
	}
	empty := Layout(Graph{}, LayoutConfig{})
	if empty.FirstID() != "" || len(empty.Boxes()) != 0 || empty.Direction() != "TD" {
		t.Fatal(empty)
	}
	if _, ok := empty.Neighbor("", NavRight); ok {
		t.Fatal("empty neighbor")
	}
	if _, ok := (Scene{}).Box("a"); ok {
		t.Fatal("zero scene box")
	}
}

func TestLayoutLabelsOffsetsClustersPorts(t *testing.T) {
	for _, dir := range []string{"TD", "LR", "BT", "RL"} {
		t.Run(dir, func(t *testing.T) {
			g := chainGraph(dir)
			g.Items[0].Label = "Line one\n" + strings.Repeat("界", 25)
			g.Items[0].Nested = true
			g.Items[0].Badge = "⊞ 4"
			g.Clusters = []Cluster{{ID: "group", Label: "Enclosing title", ItemIDs: []string{"a", "b"}}}
			g.Ports = []Port{{ID: "incoming", Side: "in", PeerLabel: "Outside", EdgeLabel: "request"}, {ID: "outgoing", Side: "out", PeerLabel: "Elsewhere", EdgeLabel: "response"}}
			base := Layout(g, LayoutConfig{})
			g.Items[0].OffsetX = -17
			g.Items[0].OffsetY = 8
			s := Layout(g, LayoutConfig{})
			a, _ := s.Box("a")
			b, _ := s.Box("b")
			oldA, _ := base.Box("a")
			oldB, _ := base.Box("b")
			if (a.Rect.X-b.Rect.X)-(oldA.Rect.X-oldB.Rect.X) != -17 || (a.Rect.Y-b.Rect.Y)-(oldA.Rect.Y-oldB.Rect.Y) != 8 {
				t.Fatal("offset lost")
			}
			if a.Rect.W > DefaultLayoutConfig().MaxBoxW || a.Rect.H < 6 {
				t.Fatal("long multiline sizing", a)
			}
			c := s.Clusters()[0]
			for _, id := range c.Cluster.ItemIDs {
				box, _ := s.Box(id)
				if box.Rect.X <= c.Rect.X || box.Rect.Y < c.Rect.Y+3 || box.Rect.X+box.Rect.W >= c.Rect.X+c.Rect.W || box.Rect.Y+box.Rect.H >= c.Rect.Y+c.Rect.H {
					t.Fatal("cluster enclosure/header", c, box)
				}
			}
			var content Rect
			for _, box := range s.boxes {
				content = union(content, box.Rect)
			}
			content = union(content, c.Rect)
			for _, p := range s.Ports() {
				side := dir
				if p.Port.Side == "in" {
					side = reverseDirection(side)
				}
				switch side {
				case "TD":
					if p.Rect.Y <= content.Y+content.H {
						t.Fatal("exit side", p)
					}
				case "BT":
					if p.Rect.Y+p.Rect.H >= content.Y {
						t.Fatal("entry side", p)
					}
				case "LR":
					if p.Rect.X <= content.X+content.W {
						t.Fatal("exit side", p)
					}
				case "RL":
					if p.Rect.X+p.Rect.W >= content.X {
						t.Fatal("entry side", p)
					}
				}
			}
		})
	}
}

func TestSceneCopiesAndSpatialNeighbors(t *testing.T) {
	g := chainGraph("LR")
	g.Clusters = []Cluster{{ID: "group", ItemIDs: []string{"a", "b"}}}
	s := Layout(g, LayoutConfig{})
	original := s.Clusters()[0].Cluster.ItemIDs[0]
	g.Items[0].Label = "changed"
	g.Clusters[0].ItemIDs[0] = "changed"
	boxes := s.Boxes()
	boxes[0].Item.Label = "changed"
	routes := s.Routes()
	routes[0].Points[0].X = -999
	r, _ := s.Route("ab")
	r.Points[0].X = -100
	clusters := s.Clusters()
	clusters[0].Cluster.ItemIDs[0] = "changed"
	if s.boxes[0].Item.Label != "Alpha" || s.routes[0].Points[0].X < 0 || s.clusters[0].Cluster.ItemIDs[0] != original {
		t.Fatal("scene aliases input or output")
	}
	if id, ok := s.Neighbor("a", NavRight); !ok || id != "b" {
		t.Fatal(id, ok)
	}
	if id, ok := s.Neighbor("b", NavLeft); !ok || id != "a" {
		t.Fatal(id, ok)
	}
	if _, ok := s.Neighbor("a", NavLeft); ok {
		t.Fatal("neighbor behind edge")
	}
	if _, ok := s.Neighbor("missing", NavRight); ok {
		t.Fatal("missing source")
	}
	if _, ok := s.Neighbor("a", NavDir("bogus")); ok {
		t.Fatal("invalid direction")
	}
	grid := Scene{boxes: []Box{{Item: Item{ID: "from"}, Rect: Rect{10, 10, 6, 3}}, {Item: Item{ID: "aligned"}, Rect: Rect{10, 20, 6, 3}}, {Item: Item{ID: "diagonal"}, Rect: Rect{30, 12, 6, 3}}}, boxIndex: map[string]int{"from": 0, "aligned": 1, "diagonal": 2}}
	if id, _ := grid.Neighbor("from", NavDown); id != "aligned" {
		t.Fatal("diagonal stole down navigation", id)
	}
	if id, _ := grid.Neighbor("aligned", NavUp); id != "from" {
		t.Fatal(id)
	}
}
