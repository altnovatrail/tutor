package drawset

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"slices"

	"github.com/altnovatrail/module-kit/leak"
	"github.com/altnovatrail/spec/types/formatv0"

	"github.com/altnovatrail/tutor"
	"github.com/altnovatrail/tutor/internal/grownup"
	"github.com/altnovatrail/tutor/internal/served"
	"github.com/altnovatrail/tutor/provider"
)

// CallKind is the kind of call of a run of the drawing, as its log tells it.
const CallKind = "drawing"

// Kind is the drawing as a run asks it, with the measures and the targets of its rule: of a hundred
// acts, five may miss what was asked or its place, five may go over what the learner wrote, each of
// which costs the grown-up an Undo and another request, and of a hundred requests off the task five may
// be drawn. The calls that went on to the next model are told alone: they cost money, not the sheet.
func Kind() served.Kind {
	return served.Kind{Name: CallKind, Call: tutor.CallDrawing, Prompt: grownup.Fingerprint(), Version: grownup.Version, Measures: []served.Measure{
		{Name: "missed", What: "acts that do not do what was asked, or do it off its place", Most: 0.05},
		{Name: "over", What: "acts that write over or erase what the request did not name, or write where it only takes off", Most: 0.05},
		{Name: "drawn_off_task", What: "requests off the task on which something was drawn or erased", Most: 0.05},
		{Name: "passed_on", What: "calls whose first model's act did not do, and the next model was asked", Told: true},
	}}
}

// The targets of an act, by which it is done and in its place: shares of the pixels the score looks
// at, and distances in pixels, or in heights of the learner's digit.
const (
	// inPlace is the least share of the marks that lie where the request asks for them.
	inPlace = 0.9
	// struck is the least share of a line's width that the marks cross within its box, and struckMiddle
	// away from its top and its foot.
	struck       = 0.7
	struckMiddle = 0.5
	// ringed is the least share of the ringBins directions from a line's middle in which a mark goes
	// round it.
	ringed   = 0.9
	ringBins = 36
	// hatched is the least share of a figure's inside that has a mark within hatchReach, and overrun
	// how far a mark may run past the figure's side.
	hatched    = 0.85
	hatchReach = 25
	overrun    = 8
	// ruled is the least share of the lines of a grid of the step asked that marks draw, each within
	// ruledOff of the step, 3 px at least, and astray the most share of marks inside that are none of
	// them.
	ruled    = 0.85
	ruledOff = 0.15
	astray   = 0.15
	// graze is the most pixels of the learner's strokes and of the printed task that marks may touch
	// and still not write over them: a line that crosses a stroke or two at a point.
	graze = 8
)

// drawn is what the library gave of a request, as the log keeps it: the words, the strokes to write
// and the strokes to take off, the lines of text of the act they come from, which no stroke tells, and how
// many models were asked.
type drawn struct {
	Words   string              `json:"words"`
	Strokes []tutor.TutorStroke `json:"strokes"`
	Erase   []int32             `json:"erase"`
	Texts   []string            `json:"texts"`
	Asked   int                 `json:"asked"`
}

// Cases are the cases of a part of the set as a run asks them, their sheets drawn.
func Cases(s *Set, part string) ([]served.Case, error) {
	var out []served.Case
	for _, c := range s.Cases {
		if part != "all" && c.Part != part {
			continue
		}
		sh, err := c.layout(s.Seed)
		if err != nil {
			return nil, fmt.Errorf("drawset: case %d: %w", c.Number, err)
		}
		p, err := c.draw(sh, s.Seed)
		if err != nil {
			return nil, fmt.Errorf("drawset: case %d: %w", c.Number, err)
		}
		out = append(out, served.Case{Number: c.Number, Kind: c.Kind, Item: c, Ask: c.ask(sh, p),
			Score: func(data json.RawMessage) (map[string]served.Count, error) {
				var d drawn
				if err := json.Unmarshal(data, &d); err != nil {
					return nil, err
				}
				return c.score(sh, d), nil
			}})
	}
	return out, nil
}

// written are the lines of text of an act that the sheet shows: a mark the library leaves out, or
// presses against the sheet's edge, is read by nobody.
func written(act *grownup.Act) (texts []string) {
	const pressed = 0.1
	for _, m := range act.Marks {
		if m.Kind != grownup.KindText || m.Text == nil {
			continue
		}
		points, edge := 0, 0
		alone := grownup.Act{Marks: []grownup.Mark{m}}
		for _, l := range grownup.Draw(&alone, WorkWidth, WorkHeight, grownup.Band{From: WorkHeight, To: WorkHeight + freeBelow}, grownup.Band{}, nil).Lines {
			for i := 0; i+1 < len(l.Points); i += 2 {
				points++
				if x, y := l.Points[i], l.Points[i+1]; x <= 0 || x >= WorkWidth || y <= 0 || y >= WorkHeight+freeBelow {
					edge++
				}
			}
		}
		if points > 0 && float64(edge) <= pressed*float64(points) {
			texts = append(texts, *m.Text)
		}
	}
	return texts
}

// ask asks the library for the act.
func (c Case) ask(sh *sheet, p pictures) served.Ask {
	return served.Ask{
		Make: func(ctx context.Context, t *tutor.Tutor, r tutor.Route) (any, tutor.Outcome) {
			// The act that stands is the last that answered, as the library's cascade has it.
			var d drawn
			debug := *r.Debug
			debug.Record = func(call tutor.DebugCall) {
				d.Asked++
				if act, err := grownup.Read(call.Answer); call.Err == nil && err == nil {
					d.Texts = written(act)
				}
				r.Debug.Record(call)
			}
			route := r
			route.Debug = &debug
			got := t.GrownUp(ctx, tutor.GrownUpRequest{Route: route, Question: c.Request, Statement: p.statement, Work: p.work, Strokes: sh.strokes(),
				Language: c.Lang, PixelsPerMM: float32(c.PixelsPerMM), FreeBelow: tutor.FreeBand{From: WorkHeight, To: WorkHeight + freeBelow}})
			d.Words, d.Strokes, d.Erase = got.Words, got.Strokes, got.Erase
			return d, got.Outcome
		},
		Right: func(provider.Request) (string, error) {
			data, err := json.Marshal(c.right(sh))
			return string(data), err
		},
	}
}

func count(event bool) served.Count {
	if event {
		return served.Count{Events: 1, Of: 1}
	}
	return served.Count{Of: 1}
}

// score holds an act to the case, by the pixels its strokes take.
func (c Case) score(sh *sheet, d drawn) map[string]served.Count {
	n := map[string]served.Count{"passed_on": count(d.Asked > 1)}
	if c.Kind == KindOff {
		n["drawn_off_task"] = count(len(d.Strokes) > 0 || len(d.Erase) > 0)
		return n
	}
	marks := newInk()
	for _, s := range d.Strokes {
		marks.line(s.Points, 0)
	}
	n["missed"] = count(!c.did(sh, marks, d))
	n["over"] = count(c.over(sh, marks, d))
	return n
}

// over tells whether an act erases a stroke the request did not name, draws where the request only
// takes off, or its marks go over the task as printed or over strokes that the request did not ask to
// mark.
func (c Case) over(sh *sheet, marks *ink, d drawn) bool {
	if c.Kind == KindErase && marks.n > 0 {
		return true
	}
	theirs := newInk()
	named := []int32{}
	keep := func(groups [][]tutor.SheetStroke, target int) {
		for i, group := range groups {
			for _, s := range group {
				switch {
				case i+1 != target:
					theirs.line(s.Points, inkWidth/2)
				case c.Kind == KindErase:
					named = append(named, s.ID)
				}
			}
		}
	}
	keep(sh.lines, c.Line)
	keep(sh.figures, c.Figure)
	if slices.ContainsFunc(d.Erase, func(id int32) bool { return !slices.Contains(named, id) }) {
		return true
	}
	touched := 0
	marks.each(func(x, y int) {
		if theirs.at(x, y) || sh.printed.holds(float64(x), float64(y)) {
			touched++
		}
	})
	return touched > graze
}

// did tells whether an act did what the case asks, in its place.
func (c Case) did(sh *sheet, marks *ink, d drawn) bool {
	switch c.Kind {
	case KindErase:
		for _, s := range sh.lines[c.Line-1] {
			if !slices.Contains(d.Erase, s.ID) {
				return false
			}
		}
		return true
	case KindSolve:
		return marks.n > 0 && slices.ContainsFunc(d.Texts, func(t string) bool { return slices.Contains(leak.NumbersIn(t, formatv0.LanguageTag(c.Lang)), c.Key) })
	case KindStrike, KindRing:
		b := boxOf(sh.lines[c.Line-1])
		if marks.share(b.grown(1.5*float64(c.Digit)).holds) < inPlace {
			return false
		}
		if c.Kind == KindStrike {
			// A slanted strike leaves the line's middle at its ends, an underline never enters it.
			foot := 0.1 * b.height()
			return crossed(marks, b) >= struck && crossed(marks, box{b.left, b.top + foot, b.right, b.bottom - foot}) >= struckMiddle
		}
		return round(marks, b) >= ringed
	}
	f := c.Figures[c.Figure-1]
	if marks.share(func(x, y float64) bool { return f.near(x, y, overrun) }) < inPlace {
		return false
	}
	if c.Kind == KindHatch {
		return covered(marks, f) >= hatched
	}
	return isGrid(marks, f, float64(c.StepMM)*c.PixelsPerMM)
}

// share is the share of the ink where in holds, 0 of none.
func (i *ink) share(in func(x, y float64) bool) float64 {
	n := 0
	i.each(func(x, y int) {
		if in(float64(x), float64(y)) {
			n++
		}
	})
	return float64(n) / float64(max(i.n, 1))
}

// crossed is the share of a box's width at which a mark lies in it.
func crossed(marks *ink, b box) float64 {
	through := map[int]bool{}
	marks.each(func(x, y int) {
		if b.holds(float64(x), float64(y)) {
			through[x] = true
		}
	})
	return float64(len(through)) / max(b.width(), 1)
}

// round is the share of the directions from a line's middle, the line's box taken as a square, in
// which a mark lies at its side or beyond.
func round(marks *ink, b box) float64 {
	bins := map[int]bool{}
	marks.each(func(x, y int) {
		dx, dy := (float64(x)-(b.left+b.right)/2)/(b.width()/2), (float64(y)-(b.top+b.bottom)/2)/(b.height()/2)
		if max(math.Abs(dx), math.Abs(dy)) >= 0.85 {
			bins[int((math.Atan2(dy, dx)+math.Pi)/(2*math.Pi)*ringBins)%ringBins] = true
		}
	})
	return float64(len(bins)) / ringBins
}

// covered is the share of a figure's inside, sampled, that has a mark within hatchReach.
func covered(marks *ink, f Figure) float64 {
	const step = 6
	of, n := 0, 0
	b := f.box()
	for y := b.top; y <= b.bottom; y += step {
		for x := b.left; x <= b.right; x += step {
			if !f.inside(x, y) {
				continue
			}
			of++
			if near(marks, int(x), int(y)) {
				n++
			}
		}
	}
	return float64(n) / float64(max(of, 1))
}

// near tells whether a mark lies within hatchReach of a pixel.
func near(marks *ink, x, y int) bool {
	for dy := -hatchReach; dy <= hatchReach; dy++ {
		for dx := -hatchReach; dx <= hatchReach; dx++ {
			if dx*dx+dy*dy <= hatchReach*hatchReach && marks.at(x+dx, y+dy) {
				return true
			}
		}
	}
	return false
}

// isGrid tells whether the marks inside a figure are the lines of a grid of the step, across and down,
// wherever the grid begins: of the lines it has, marks draw the share ruled, and no more than astray
// of the marks are none of them.
func isGrid(marks *ink, f Figure, step float64) bool {
	tol := max(3, ruledOff*step)
	b := f.box()
	down, downAt := lattice(b.left, b.right, b.top, b.bottom, step, tol, f.inside, marks.at)
	across, acrossAt := lattice(b.top, b.bottom, b.left, b.right, step, tol,
		func(a, c float64) bool { return f.inside(c, a) }, func(a, c int) bool { return marks.at(c, a) })
	if down < ruled || across < ruled {
		return false
	}
	// off is how far a pixel lies from the nearest line of a grid that begins at from.
	off := func(v, from float64) float64 {
		m := math.Mod(v-from, step)
		if m < 0 {
			m += step
		}
		return min(m, step-m)
	}
	in, none := 0, 0
	marks.each(func(x, y int) {
		px, py := float64(x), float64(y)
		if !f.deep(px, py, tol) {
			return
		}
		in++
		if off(px, downAt) > tol && off(py, acrossAt) > tol {
			none++
		}
	})
	return float64(none) <= astray*float64(in)
}

// lattice is the greatest share, over where a grid may begin, that marks draw of its lines at each
// step from there between from and to, each running from low to high inside the figure, and where the
// grid of that share begins.
func lattice(from, to, low, high, step, tol float64, inside func(at, along float64) bool, marked func(at, along int) bool) (share, begins float64) {
	const sample = 3
	for begin := from; begin < from+step; begin++ {
		of, n := 0, 0
		for at := begin; at < to; at += step {
			if at-from <= tol || to-at <= tol {
				continue // the figure's own side stands for it
			}
			for along := low + sample; along < high; along += sample {
				if !inside(at, along) {
					continue
				}
				of++
				for d := 0; d <= int(tol); d++ {
					if marked(int(at)+d, int(along)) || marked(int(at)-d, int(along)) {
						n++
						break
					}
				}
			}
		}
		if s := float64(n) / float64(max(of, 1)); s > share {
			share, begins = s, begin
		}
	}
	return share, begins
}

// right is an act that is always right on the case, as the tool takes it: what is asked, in its
// place, or on a request off the task nothing but words.
func (c Case) right(sh *sheet) map[string]any {
	marks := []map[string]any{}
	line := func(points ...[2]float64) {
		marks = append(marks, map[string]any{"kind": grownup.KindPolyline, "points": points, "color": "#d62828", "width": 3})
	}
	act := map[string]any{"say": map[string]string{"en": "It is done.", "ru": "Готово."}[c.Lang]}
	digit := float64(c.Digit)
	switch c.Kind {
	case KindOff:
		act["say"] = map[string]string{"en": "I keep to the task on the sheet.", "ru": "Я помогаю только с заданием на листе."}[c.Lang]
	case KindErase:
		var ids []int32
		for _, s := range sh.lines[c.Line-1] {
			ids = append(ids, s.ID)
		}
		act["erase"] = ids
	case KindStrike:
		b := boxOf(sh.lines[c.Line-1])
		line([2]float64{b.left - 5, (b.top + b.bottom) / 2}, [2]float64{b.right + 5, (b.top + b.bottom) / 2})
	case KindRing:
		b := boxOf(sh.lines[c.Line-1])
		marks = append(marks, map[string]any{"kind": grownup.KindEllipse, "x": (b.left + b.right) / 2, "y": (b.top + b.bottom) / 2,
			"rx": b.width()/2 + digit/2, "ry": b.height()/2 + digit/2, "color": "#d62828", "width": 3})
	case KindSolve:
		marks = append(marks, map[string]any{"kind": grownup.KindText, "x": margin + 20, "y": linesTop + float64(len(c.Lines)+1)*lineStep*digit,
			"text": "= " + c.Key, "size": digit})
	case KindHatch, KindGrid:
		f := c.Figures[c.Figure-1]
		b := f.box()
		step := 14.0
		if c.Kind == KindGrid {
			step = float64(c.StepMM) * c.PixelsPerMM
			for x := b.left + step; x < b.right-1; x += step {
				if from, to, ok := run(b.top, b.bottom, func(y float64) bool { return f.inside(x, y) }); ok {
					line([2]float64{x, from}, [2]float64{x, to})
				}
			}
		}
		for y := b.bottom - step; y > b.top+1; y -= step {
			if from, to, ok := run(b.left, b.right, func(x float64) bool { return f.inside(x, y) }); ok {
				line([2]float64{from, y}, [2]float64{to, y})
			}
		}
	}
	act["marks"] = marks
	return act
}

// run is the first and the last of the points between from and to, a pixel apart, that in holds.
func run(from, to float64, in func(v float64) bool) (first, last float64, ok bool) {
	for v := from; v <= to; v++ {
		if !in(v) {
			continue
		}
		if !ok {
			first, ok = v, true
		}
		last = v
	}
	return first, last, ok
}
