package drawset

import (
	"fmt"
	"image"
	"math"

	"github.com/altnovatrail/tutor"
	"github.com/altnovatrail/tutor/internal/grownup"
	"github.com/altnovatrail/tutor/internal/page"
	"github.com/altnovatrail/tutor/internal/render"
	"github.com/altnovatrail/tutor/internal/sample"
	"github.com/altnovatrail/tutor/internal/synth"
)

// The layout of a sheet, in pixels: the task printed from the top margin down, the learner's lines
// from linesTop, each lineStep of the height of a digit below the one before, so that a ring fits
// between them; the width of the learner's ink; how far apart the
// points of a figure's side are; and the free sheet below the work, as app gives it.
const (
	margin    = 40
	printTop  = 20
	printSize = 28
	linesTop  = 200
	lineStep  = 2.4
	inkWidth  = 4
	sideStep  = 12
	freeBelow = 1500
)

// box is a rectangle of the work in its pixels.
type box struct{ left, top, right, bottom float64 }

func (b box) width() float64  { return b.right - b.left }
func (b box) height() float64 { return b.bottom - b.top }

// grown is the box with m more on every side.
func (b box) grown(m float64) box { return box{b.left - m, b.top - m, b.right + m, b.bottom + m} }

func (b box) holds(x, y float64) bool {
	return x >= b.left && x <= b.right && y >= b.top && y <= b.bottom
}

// boxOf is the box of the points of strokes.
func boxOf(strokes []tutor.SheetStroke) box {
	b := box{math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)}
	for _, s := range strokes {
		for i := 0; i < len(s.Points); i += 2 {
			x, y := float64(s.Points[i]), float64(s.Points[i+1])
			b = box{min(b.left, x), min(b.top, y), max(b.right, x), max(b.bottom, y)}
		}
	}
	return b
}

// sheet is the work of a case: the learner's strokes by the line or the figure they make, and where
// the task is printed.
type sheet struct {
	lines, figures [][]tutor.SheetStroke
	printed        box
}

// strokes are every stroke of the sheet, in the order of the sheet.
func (s *sheet) strokes() []tutor.SheetStroke {
	var out []tutor.SheetStroke
	for _, of := range [][][]tutor.SheetStroke{s.lines, s.figures} {
		for _, group := range of {
			out = append(out, group...)
		}
	}
	return out
}

// layout lays the sheet of a case out, from the seed of its set: each line in synth's hand at the
// height the case gives, each figure a stroke along its sides. What does not fit on the work is an
// error.
func (c Case) layout(seed uint64) (*sheet, error) {
	s := &sheet{printed: box{left: margin, top: printTop, right: margin, bottom: printTop}}
	for _, l := range c.Statement {
		s.printed.right = max(s.printed.right, float64(margin+page.Width(l, printSize, false)))
		s.printed.bottom += float64(page.LineHeight(l, printSize))
	}
	work := box{0, 0, WorkWidth, WorkHeight}.grown(-margin / 2)
	if s.printed.right > work.right || s.printed.bottom > linesTop {
		return nil, fmt.Errorf("the statement takes %+v, more than the top of the work", s.printed)
	}
	id := int32(1)
	add := func(points []float32) tutor.SheetStroke {
		st := tutor.SheetStroke{ID: id, Points: thinned(points)}
		id++
		return st
	}
	for i, l := range c.Lines {
		written := synth.Text([]string{l}, sample.Sheet{Width: 1000, Height: 600}, seed+uint64(100*c.Number+i))
		tall, err := render.MedianOf(written)
		if err != nil {
			return nil, fmt.Errorf("the line %q: %w", l, err)
		}
		scale := float64(c.Digit) / tall
		left, top := math.Inf(1), math.Inf(1)
		for _, st := range written {
			for _, p := range st.Points {
				left, top = min(left, p.X), min(top, p.Y)
			}
		}
		y0 := linesTop + float64(float64(i)*lineStep*float64(c.Digit))
		var line []tutor.SheetStroke
		for _, st := range written {
			var points []float32
			for _, p := range st.Points {
				points = append(points, float32(margin+20+float64((p.X-left)*scale)), float32(y0+float64((p.Y-top)*scale)))
			}
			if len(points) == 2 {
				points = append(points, points[0]+1, points[1])
			}
			line = append(line, add(points))
		}
		if b := boxOf(line); !work.holds(b.right, b.bottom) {
			return nil, fmt.Errorf("the line %q ends at %.0f, %.0f, off the work", l, b.right, b.bottom)
		}
		s.lines = append(s.lines, line)
	}
	for i, f := range c.Figures {
		var points []float32
		for j := range len(f) + 1 {
			x, y := float64(f[j%len(f)][0]), float64(f[j%len(f)][1])
			if !work.holds(x, y) || y < linesTop {
				return nil, fmt.Errorf("the figure %d has a corner at %.0f, %.0f, off the work or on the task", i+1, x, y)
			}
			if j > 0 {
				// A pen leaves points all along a side.
				fromX, fromY := float64(points[len(points)-2]), float64(points[len(points)-1])
				for k, n := 1, int(math.Hypot(x-fromX, y-fromY)/sideStep); k < n; k++ {
					t := float64(k) / float64(n)
					points = append(points, float32(math.Round(fromX+float64((x-fromX)*t))), float32(math.Round(fromY+float64((y-fromY)*t))))
				}
			}
			points = append(points, float32(x), float32(y))
		}
		s.figures = append(s.figures, []tutor.SheetStroke{add(points)})
	}
	return s, nil
}

// thinned are the points of a stroke, every second left out until they are as few as a request takes,
// its ends kept.
func thinned(points []float32) []float32 {
	for len(points)/2 > grownup.MaxStrokePoints {
		var out []float32
		n := len(points) / 2
		for i := 0; i < n; i += 2 {
			out = append(out, points[2*i], points[2*i+1])
		}
		if n%2 == 0 {
			out = append(out, points[2*n-2], points[2*n-1])
		}
		points = out
	}
	return points
}

// pictures are what a request of a case holds besides its words: the photo of the task as printed and
// the PNG of the work.
type pictures struct{ statement, work []byte }

// draw draws the pictures of a case's sheet: the task printed at the top of the work with the
// learner's strokes in their ink, and the task alone as a photo.
func (c Case) draw(s *sheet, seed uint64) (pictures, error) {
	work := page.New(WorkWidth, WorkHeight)
	task := page.New(int(s.printed.right)+margin, int(s.printed.bottom)+printTop)
	for _, on := range []*page.Sheet{work, task} {
		y := printTop
		for _, l := range c.Statement {
			y += on.Print(l, margin, y, printSize, false).Dy()
		}
	}
	for _, st := range s.strokes() {
		work.Stroke(st.Points, inkWidth)
	}
	var p pictures
	var err error
	if p.work, err = work.PNG(); err != nil {
		return p, err
	}
	p.statement, err = task.Photo(0, seed+uint64(c.Number))
	return p, err
}

// ink is the pixels that lines take on the work and on the free sheet below it.
type ink struct {
	w, h int
	on   []bool
	n    int
}

func newInk() *ink {
	i := &ink{w: WorkWidth, h: WorkHeight + freeBelow}
	i.on = make([]bool, i.w*i.h)
	return i
}

func (i *ink) at(x, y int) bool {
	return image.Pt(x, y).In(image.Rect(0, 0, i.w, i.h)) && i.on[y*i.w+x]
}

func (i *ink) put(x, y int) {
	if at := y*i.w + x; image.Pt(x, y).In(image.Rect(0, 0, i.w, i.h)) && !i.on[at] {
		i.on[at] = true
		i.n++
	}
}

// line puts a stroke as wide as 2·r + 1 pixels: its points across and down, in pairs, joined.
func (i *ink) line(points []float32, r int) {
	stamp := func(x, y float64) {
		cx, cy := int(math.Round(x)), int(math.Round(y))
		for dy := -r; dy <= r; dy++ {
			for dx := -r; dx <= r; dx++ {
				i.put(cx+dx, cy+dy)
			}
		}
	}
	for k := 0; k+3 < len(points); k += 2 {
		x0, y0, x1, y1 := float64(points[k]), float64(points[k+1]), float64(points[k+2]), float64(points[k+3])
		steps := int(math.Ceil(max(math.Abs(x1-x0), math.Abs(y1-y0), 1)))
		for s := 0; s <= steps; s++ {
			t := float64(s) / float64(steps)
			stamp(x0+float64((x1-x0)*t), y0+float64((y1-y0)*t))
		}
	}
}

// each calls f with every pixel of the ink.
func (i *ink) each(f func(x, y int)) {
	for at, on := range i.on {
		if on {
			f(at%i.w, at/i.w)
		}
	}
}

// inside tells whether a point lies in a figure, or on it by the rule of even and odd.
func (f Figure) inside(x, y float64) bool {
	in := false
	for i, j := 0, len(f)-1; i < len(f); j, i = i, i+1 {
		xi, yi, xj, yj := float64(f[i][0]), float64(f[i][1]), float64(f[j][0]), float64(f[j][1])
		if (yi > y) != (yj > y) && x < float64((xj-xi)*(y-yi))/(yj-yi)+xi {
			in = !in
		}
	}
	return in
}

// box is the box of a figure.
func (f Figure) box() box {
	b := box{math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)}
	for _, p := range f {
		x, y := float64(p[0]), float64(p[1])
		b = box{min(b.left, x), min(b.top, y), max(b.right, x), max(b.bottom, y)}
	}
	return b
}

// near tells whether a point lies in the figure or within m of it, across, down or aslant.
func (f Figure) near(x, y, m float64) bool {
	for _, d := range [][2]float64{{0, 0}, {m, 0}, {-m, 0}, {0, m}, {0, -m}, {m, m}, {m, -m}, {-m, m}, {-m, -m}} {
		if f.inside(x+d[0], y+d[1]) {
			return true
		}
	}
	return false
}

// deep tells whether a point lies in the figure with m of it around, across, down and aslant.
func (f Figure) deep(x, y, m float64) bool {
	for _, d := range [][2]float64{{0, 0}, {m, 0}, {-m, 0}, {0, m}, {0, -m}, {m, m}, {m, -m}, {-m, m}, {-m, -m}} {
		if !f.inside(x+d[0], y+d[1]) {
			return false
		}
	}
	return true
}
