package main

import (
	"image"
	"image/color"
	"math"
	"sort"
)

// A very small painter: filled shapes with soft edges, nothing else.
type pt struct{ x, y float64 }

type canvas struct {
	img   *image.RGBA
	scale float64
}

func (c *canvas) poly(p []pt, col color.RGBA) {
	const sub = 5
	b := c.img.Bounds()
	minX, maxX, minY, maxY := math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
	q := make([]pt, len(p))
	for i, a := range p {
		q[i] = pt{a.x * c.scale, a.y * c.scale}
		minX, maxX = math.Min(minX, q[i].x), math.Max(maxX, q[i].x)
		minY, maxY = math.Min(minY, q[i].y), math.Max(maxY, q[i].y)
	}
	x0, x1 := max(int(minX)-1, 0), min(int(maxX)+2, b.Max.X)
	y0, y1 := max(int(minY)-1, 0), min(int(maxY)+2, b.Max.Y)
	if x0 >= x1 || y0 >= y1 {
		return
	}
	cov := make([]float64, x1-x0)
	type cross struct {
		x float64
		d int
	}
	var xs []cross
	for y := y0; y < y1; y++ {
		clear(cov)
		for s := 0; s < sub; s++ {
			sy := float64(y) + (float64(s)+0.5)/sub
			xs = xs[:0]
			for i, a := range q {
				e := q[(i+1)%len(q)]
				if (a.y <= sy) != (e.y <= sy) {
					d := 1
					if a.y > e.y {
						d = -1
					}
					xs = append(xs, cross{a.x + (sy-a.y)/(e.y-a.y)*(e.x-a.x), d})
				}
			}
			sort.Slice(xs, func(i, j int) bool { return xs[i].x < xs[j].x })
			w := 0
			for i := 0; i+1 < len(xs); i++ {
				w += xs[i].d
				if w == 0 {
					continue
				}
				l, r := math.Max(xs[i].x, float64(x0)), math.Min(xs[i+1].x, float64(x1))
				for x := int(l); x < x1 && float64(x) < r; x++ {
					cov[x-x0] += math.Max(0, math.Min(r, float64(x+1))-math.Max(l, float64(x))) / sub
				}
			}
		}
		for x := x0; x < x1; x++ {
			a := math.Min(1, cov[x-x0]) * float64(col.A) / 255
			if a <= 0 {
				continue
			}
			i := c.img.PixOffset(x, y)
			for k, v := range [3]uint8{col.R, col.G, col.B} {
				c.img.Pix[i+k] = uint8(float64(c.img.Pix[i+k])*(1-a) + float64(v)*a + 0.5)
			}
			c.img.Pix[i+3] = 255
		}
	}
}

func oval(x, y, rx, ry float64) []pt {
	p := make([]pt, 40)
	for i := range p {
		s, k := math.Sincos(float64(i) / 40 * 2 * math.Pi)
		p[i] = pt{x + rx*k, y + ry*s}
	}
	return p
}

func (c *canvas) dot(x, y, r float64, col color.RGBA) { c.poly(oval(x, y, r, r), col) }

func (c *canvas) line(w float64, col color.RGBA, p ...pt) {
	for i, a := range p {
		c.dot(a.x, a.y, w/2, col)
		if i > 0 {
			b := p[i-1]
			dx, dy := a.x-b.x, a.y-b.y
			if l := math.Hypot(dx, dy); l > 0 {
				nx, ny := -dy/l*w/2, dx/l*w/2
				c.poly([]pt{{a.x + nx, a.y + ny}, {b.x + nx, b.y + ny}, {b.x - nx, b.y - ny}, {a.x - nx, a.y - ny}}, col)
			}
		}
	}
}

func rgb(h uint32) color.RGBA { return color.RGBA{uint8(h >> 16), uint8(h >> 8), uint8(h), 255} }

var (
	cInk, cBody, cWing = rgb(0x2b2d33), rgb(0xf3eee3), rgb(0xdcd4c3)
	cRed, cBeak, cDim  = rgb(0xc9503c), rgb(0xe5b454), rgb(0x3a3f4a)
	cStitch, cWhite    = rgb(0x6d6a63), rgb(0xffffff)
	cBack, cFloor      = rgb(0x20232a), rgb(0x2b2f38)
)

// bird draws Igor's body round (x, y), turned by rot. Feet are drawn by the
// sport itself. look is where the eyes point. It returns a function that turns
// a place on the body into a place on the picture.
func (c *canvas) bird(x, y, rot, squash float64, look pt) func(float64, float64) pt {
	s, k := math.Sincos(rot)
	at := func(a, b float64) pt {
		a, b = a*(2-squash), b*squash
		return pt{x + a*k - b*s, y + a*s + b*k}
	}
	put := func(col color.RGBA, p []pt) {
		q := make([]pt, len(p))
		for i, a := range p {
			q[i] = at(a.x, a.y)
		}
		c.poly(q, col)
	}
	// tail, comb, body
	put(cInk, []pt{{-17, -4}, {-36, -20}, {-33, -3}, {-37, 6}, {-18, 12}})
	put(cWing, []pt{{-18, -2}, {-33, -15}, {-30, -2}, {-33, 4}, {-18, 9}})
	put(cInk, []pt{{-7, -20}, {-7, -36}, {1, -28}, {8, -39}, {13, -28}, {22, -32}, {17, -15}})
	put(cRed, []pt{{-5, -20}, {-5, -32}, {1, -25}, {8, -35}, {12, -25}, {19, -28}, {15, -15}})
	put(cInk, oval(0, 0, 27, 25))
	put(cBody, oval(0, 0, 25, 23))
	// eyes: one big, one small
	put(cInk, oval(5, -8, 8.2, 8.2))
	put(cWhite, oval(5, -8, 6.8, 6.8))
	put(cInk, oval(18, -9, 5.8, 5.8))
	put(cWhite, oval(18, -9, 4.5, 4.5))
	put(cInk, oval(5+look.x*3.2, -8+look.y*3.2, 2.7, 2.7))
	put(cInk, oval(18+look.x*2, -9+look.y*2, 1.8, 1.8))
	put(cInk, []pt{{12, -3}, {31, 1}, {13, 8}})
	put(cBeak, []pt{{14, -1}, {28, 1.2}, {14.5, 5.8}})
	// the stitches
	c.line(1.5, cStitch, at(-17, 7), at(-3, 13))
	for i := 0.0; i < 3; i++ {
		c.line(1.3, cStitch, at(-13+i*4, 5.5+i*2), at(-15+i*4, 11.5+i*2))
	}
	return at
}

func (c *canvas) leg(from, knee, foot pt) {
	c.line(3.2, cBeak, from, knee, foot)
	c.line(2.4, cBeak, pt{foot.x - 4, foot.y + 1}, foot, pt{foot.x + 6, foot.y + 1})
}

func (c *canvas) wing(p ...pt) {
	c.line(11, cInk, p...)
	c.line(8, cWing, p...)
}

const ground = 112.0

var sports = []struct {
	name string
	draw func(*canvas, float64)
}{
	{"armbøjninger", pushups}, {"stangtennis", poleTennis}, {"fodbold", football}, {"sjipning", ropes}, {"vægtløftning", weights},
}

func pushups(c *canvas, t float64) {
	// slow up, a tired shake near the top, faster down
	p := math.Mod(t, 2.2) / 2.2
	up := math.Sin(math.Pi * math.Pow(p, 0.75))
	shake := 0.0
	if up > 0.75 {
		shake = math.Sin(t*42) * 0.8
	}
	x, y := 100+shake, ground-24-up*17
	rot := -0.05 - up*0.2
	c.leg(pt{x - 20, y + 14}, pt{x - 34, ground - 9 - up*4}, pt{x - 52, ground - 2})
	c.wing(pt{x + 4, y + 10}, pt{x + 24 - up*9, ground - 8 - up*7}, pt{x + 19, ground - 4})
	c.bird(x, y, rot, 1, pt{0.5, 0.8 - up})
	if up > 0.6 { // sweat
		d := math.Mod(t*1.6, 1)
		c.dot(x-8-d*9, y-31+d*d*22, 2.2, rgb(0x7db8d8))
	}
}

func poleTennis(c *canvas, t float64) {
	px, top := 140.0, 18.0
	a := t * 3.4
	s, k := math.Sincos(a)
	ball := pt{px + k*42, 63 + s*7}
	pole := func() { c.line(4, rgb(0x9a8b74), pt{px, top}, pt{px, ground}) }
	cord := func() {
		c.line(1.2, rgb(0xcfc8b8), pt{px, top + 3}, ball)
		c.dot(ball.x, ball.y, 6.4, cInk)
		c.dot(ball.x, ball.y, 5.2, rgb(0xd6e04c))
	}
	if s < 0 { // the ball is behind the pole
		cord()
		pole()
	}
	// he swings just as the ball comes round to him
	hit := math.Exp(-8 * (1 - math.Cos(a-math.Pi)))
	x, y := 60.0, ground-34-hit*6
	c.leg(pt{x - 7, y + 20}, pt{x - 9, y + 27}, pt{x - 9, ground - 2})
	c.leg(pt{x + 8, y + 20}, pt{x + 10, y + 27}, pt{x + 10, ground - 2})
	l := math.Hypot(ball.x-x, ball.y-y)
	at := c.bird(x, y, hit*0.16, 1-hit*0.03, pt{(ball.x - x) / l, (ball.y - y) / l})
	h := at(16, 10)
	ang := 0.7 - hit*1.35
	sn, cs := math.Sincos(ang)
	// the middle of the racket goes from its rest to where the ball will be
	rest := pt{h.x + 24, h.y + 15}
	m := pt{rest.x + (px-46-rest.x)*hit, rest.y + (64-rest.y)*hit}
	r := pt{m.x - cs*5, m.y - sn*5}
	g := pt{r.x - cs*13, r.y - sn*13}
	c.line(3, rgb(0x9a5b32), g, r)
	c.dot(r.x+cs*5, r.y+sn*5, 8.5, cInk)
	c.dot(r.x+cs*5, r.y+sn*5, 7, cRed)
	c.wing(at(4, 8), g)
	if s >= 0 {
		pole()
		cord()
	}
}

func football(c *canvas, t float64) {
	const beat = 0.95
	n := math.Floor(t / beat)
	p := t/beat - n
	header := int(n)%4 == 3 // every fourth goes to the head
	prev := int(n)%4 == 0
	x := 92.0
	foot, head := pt{x + 30, ground - 20}, pt{x + 12, ground - 86}
	from, to := foot, foot
	if header {
		from, to = foot, head
	} else if prev && n > 0 {
		from, to = head, foot
	}
	arc := 62.0
	if from != to {
		arc = 24
	}
	if header {
		arc = 34
	}
	arc *= 4 * p * (1 - p)
	ball := pt{from.x + (to.x-from.x)*p, from.y + (to.y-from.y)*p - arc}
	ball.y = math.Max(ball.y, 9)
	near := math.Exp(-14*p) + math.Exp(-14*(1-p))
	kick := near
	if header && p > 0.5 || prev && n > 0 && p < 0.5 {
		kick = 0
	}
	y := ground - 34 - near*2
	c.leg(pt{x - 7, y + 20}, pt{x - 9, y + 27}, pt{x - 8, ground - 2})
	f := pt{x + 12 + kick*15, ground - 2 - kick*12}
	c.leg(pt{x + 8, y + 20}, pt{x + 15, y + 26 - kick*4}, f)
	l := math.Hypot(ball.x-x, ball.y-y)
	at := c.bird(x, y, -0.1+kick*-0.08, 1, pt{(ball.x - x) / l, (ball.y - y) / l})
	c.wing(at(-4, 6), at(-20, 3-near*9))
	r := t * 4
	c.dot(ball.x, ball.y, 9.2, cInk)
	c.dot(ball.x, ball.y, 8, cWhite)
	c.dot(ball.x, ball.y, 2.7, cInk)
	for i := 0.0; i < 5; i++ {
		s, k := math.Sincos(r + i*2*math.Pi/5)
		c.dot(ball.x+k*6.3, ball.y+s*6.3, 1.6, cInk)
	}
}

func ropes(c *canvas, t float64) {
	a := t * 2 * math.Pi / 0.72
	jump := math.Max(0, math.Sin(a-0.35)) // in the air as the rope passes under
	x, y := 100.0, ground-34-jump*15
	land := 1 - 0.07*math.Exp(-9*jump)
	hy := y + 5
	l, r := pt{x - 35, hy}, pt{x + 35, hy}
	depth := math.Cos(a - math.Pi/2) // 1: under the feet, -1: over the head
	bow := make([]pt, 0, 21)
	for i := 0.0; i <= 20; i++ {
		u := i/10 - 1
		h := (1 - u*u)
		reach := ground - 1 - hy
		if depth < 0 {
			reach = hy - 14
		}
		bow = append(bow, pt{x + u*35*(1+0.35*h), hy + depth*reach*h})
	}
	front := math.Sin(a-math.Pi/2) < 0
	rope := func() { c.line(2.2, rgb(0x7db8d8), bow...) }
	if !front {
		rope()
	}
	fy := math.Min(ground-2, y+32)
	c.leg(pt{x - 8, y + 20}, pt{x - 11, y + 26}, pt{x - 9, fy})
	c.leg(pt{x + 8, y + 20}, pt{x + 11, y + 26}, pt{x + 9, fy})
	at := c.bird(x, y, 0, land, pt{0.2, -0.3 + jump})
	c.wing(at(-21, 4), l)
	c.wing(at(21, 6), r)
	if front {
		rope()
	}
}

func weights(c *canvas, t float64) {
	p := math.Mod(t, 4) / 4
	ease := func(a, b float64) float64 {
		u := math.Max(0, math.Min(1, (p-a)/(b-a)))
		return u * u * (3 - 2*u)
	}
	up := ease(0.12, 0.42) - ease(0.78, 0.86)
	strain := ease(0.12, 0.2) - ease(0.78, 0.8)
	w := math.Sin(t*38) * strain * 0.9
	x, y := 100+w, ground-32-up*3
	bar := ground - 14 - up*78
	c.leg(pt{x - 9, y + 20}, pt{x - 16 + up*4, y + 25}, pt{x - 14, ground - 2})
	c.leg(pt{x + 9, y + 20}, pt{x + 16 - up*4, y + 25}, pt{x + 14, ground - 2})
	at := c.bird(x, y, w*0.012, 0.93+up*0.07, pt{0, 0.8 - up*1.8})
	c.line(3.2, rgb(0xaeb3bd), pt{38, bar + w}, pt{162, bar - w})
	for _, s := range []float64{-1, 1} {
		bx, by := 100+s*57, bar-s*w
		c.line(9, cInk, pt{bx, by - 13}, pt{bx, by + 13})
		c.line(6.5, cRed, pt{bx, by - 13}, pt{bx, by + 13})
		c.line(7, cInk, pt{bx - s*9, by - 8}, pt{bx - s*9, by + 8})
		c.line(4.5, cBeak, pt{bx - s*9, by - 8}, pt{bx - s*9, by + 8})
		h := at(s*20, 4)
		c.wing(h, pt{100 + s*32, (h.y + bar) / 2}, pt{100 + s*28, bar - s*w*0.5})
	}
}

// sportFrame paints one picture, 200 by 124 units, t seconds in.
func sportFrame(which int, t, scale float64) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, int(200*scale), int(124*scale)))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = cBack.R, cBack.G, cBack.B, 255
	}
	c := &canvas{img, scale}
	c.poly([]pt{{0, ground}, {200, ground}, {200, 124}, {0, 124}}, cFloor)
	sports[which%len(sports)].draw(c, t)
	return img
}
