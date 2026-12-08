package canvas

import "ofam.dev/o-mmd/subsystems/values"

const (
	down  values.Direction = "TD"
	up    values.Direction = "BT"
	right values.Direction = "LR"
	left  values.Direction = "RL"
)

func direction(dir values.Direction) values.Direction {
	switch dir {
	case down, up, right, left:
		return dir
	default:
		return down
	}
}

func reverse(dir values.Direction) values.Direction {
	switch dir {
	case down:
		return up
	case up:
		return down
	case right:
		return left
	default:
		return right
	}
}

func horizontal(dir values.Direction) bool { return dir == right || dir == left }

func rect(x, y, w, h int) values.Rect {
	return values.NewRect(values.Point{X: x, Y: y}, values.Size{Width: w, Height: h})
}

func cellRect(p values.Point) values.Rect { return rect(p.X, p.Y, 1, 1) }

func translated(r values.Rect, delta values.Point) values.Rect {
	return values.NewRect(add(r.Origin(), delta), r.Size())
}

func add(a, b values.Point) values.Point { return values.Point{X: a.X + b.X, Y: a.Y + b.Y} }

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func inside(p values.Point, r values.Rect) bool {
	origin, size := r.Origin(), r.Size()
	return p.X >= origin.X && p.X < origin.X+size.Width && p.Y >= origin.Y && p.Y < origin.Y+size.Height
}

func intersects(a, b values.Rect) bool {
	x, y := a.Origin(), b.Origin()
	as, bs := a.Size(), b.Size()
	return x.X < y.X+bs.Width && y.X < x.X+as.Width && x.Y < y.Y+bs.Height && y.Y < x.Y+as.Height
}

func union(a, b values.Rect) values.Rect {
	as, bs := a.Size(), b.Size()
	if as.Width == 0 || as.Height == 0 {
		return b
	}
	if bs.Width == 0 || bs.Height == 0 {
		return a
	}
	x, y := a.Origin(), b.Origin()
	left, top := min(x.X, y.X), min(x.Y, y.Y)
	return rect(left, top, max(x.X+as.Width, y.X+bs.Width)-left, max(x.Y+as.Height, y.Y+bs.Height)-top)
}

func extent(shapes []placedShape) values.Rect {
	var bounds values.Rect
	for _, s := range shapes {
		bounds = union(bounds, s.bounds())
	}
	return bounds
}
