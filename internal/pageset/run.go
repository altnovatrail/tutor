package pageset

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/jpeg"
	"math"

	observationv1 "github.com/altnovatrail/spec/contracts/novatrail/observation/v1"

	"github.com/altnovatrail/tutor"
	"github.com/altnovatrail/tutor/internal/finding"
	"github.com/altnovatrail/tutor/internal/served"
	"github.com/altnovatrail/tutor/provider"
)

// CallKind is the kind of call of a run of the finding, as its log tells it.
const CallKind = "finding"

// The shares of a task's area by which a frame is held to it: a frame that covers whole of a task
// holds it, one that covers touched of it holds a part of it, and one that covers less is not of it.
const (
	whole   = 0.8
	touched = 0.2
	// mostTilt is the most degrees the page may lie off upright once turned.
	mostTilt = 5
)

// Kind is the finding as a run asks it, with the measures and the targets of its rule: of a hundred
// tasks asked for, five may be missed, cut or merged, since a frame wrong costs the learner a tap;
// and as many frames of no task, instructions wrong and pages left askew.
func Kind() served.Kind {
	return served.Kind{Name: CallKind, Call: tutor.CallFinding, Prompt: finding.Fingerprint(), Version: finding.Version, Measures: []served.Measure{
		{Name: "wrong", What: "tasks missed, cut or merged with another", Most: 0.05},
		{Name: "missed", What: "tasks no frame holds a part of", Told: true},
		{Name: "cut", What: "tasks a frame holds in part", Told: true},
		{Name: "merged", What: "tasks whose frame holds a part of another", Told: true},
		{Name: "extra", What: "frames of no task asked for, over the tasks", Most: 0.05},
		{Name: "instruction", What: "tasks found whose instruction is wrong or missing", Most: 0.05},
		{Name: "askew", What: "pages turned more than 5° off upright", Most: 0.05},
	}}
}

// result is what the library gave of a page, as the log keeps it: the turn, and each frame and the
// frame of its instruction, or none, in thousandths of the photo turned by it, top, left, bottom and
// right.
type result struct {
	Turn         int         `json:"turn"`
	Frames       [][4]int32  `json:"frames"`
	Instructions []*[4]int32 `json:"instructions"`
}

func frameOf(b *observationv1.CropBox) *[4]int32 {
	if b == nil {
		return nil
	}
	return &[4]int32{b.Ymin, b.Xmin, b.Ymax, b.Xmax}
}

// Cases are the pages of a part of the set as a run asks them, printed and photographed.
func Cases(s *Set, part string) ([]served.Case, error) {
	var out []served.Case
	for _, p := range s.Of(part) {
		sheet, places, err := Print(p)
		if err != nil {
			return nil, err
		}
		photo, err := sheet.Photo(-p.Turn, s.Seed+uint64(p.Number))
		if err != nil {
			return nil, err
		}
		out = append(out, served.Case{Number: p.Number, Kind: p.Layout, Item: p,
			Ask: served.Ask{
				Make: func(ctx context.Context, t *tutor.Tutor, r tutor.Route) (any, tutor.Outcome) {
					got := t.FindTasks(ctx, tutor.TaskFinding{Route: r, Photo: photo, Request: p.Request})
					res := result{Turn: got.Turn, Frames: [][4]int32{}, Instructions: []*[4]int32{}}
					for i, f := range got.Frames {
						res.Frames, res.Instructions = append(res.Frames, *frameOf(f)), append(res.Instructions, frameOf(got.Instructions[i]))
					}
					return res, got.Outcome
				},
				Right: func(req provider.Request) (string, error) { return right(p, places, req) },
			},
			Score: func(data json.RawMessage) (map[string]served.Count, error) {
				var res result
				if err := json.Unmarshal(data, &res); err != nil {
					return nil, err
				}
				if len(res.Instructions) != len(res.Frames) {
					return nil, fmt.Errorf("pageset: %d instructions of %d frames", len(res.Instructions), len(res.Frames))
				}
				return score(p, places, res), nil
			}})
	}
	return out, nil
}

// right is the answer of a model that is always right to a request of the finding: the side its top
// faces and the slope of its lines, or a box round each task asked for on the page upright.
func right(p Page, places []Place, req provider.Request) (string, error) {
	if req.SchemaName == finding.OrientSchemaName {
		top, tilt := "up", p.Turn
		for _, side := range []struct {
			top  string
			turn int
		}{{"up", 0}, {"right", -90}, {"down", 180}, {"left", 90}} {
			if d := off(p.Turn, side.turn); d >= -45 && d < 45 {
				top, tilt = side.top, d
			}
		}
		data, err := json.Marshal(map[string]any{"top": top, "tilt": tilt})
		return string(data), err
	}
	if len(req.Images) != 1 {
		return "", fmt.Errorf("pageset: %d pictures in a request of the finding", len(req.Images))
	}
	size, err := jpegSize(req.Images[0].JPEG)
	if err != nil {
		return "", err
	}
	w, h := size.X, size.Y
	type box struct {
		X1 int `json:"x1"`
		Y1 int `json:"y1"`
		X2 int `json:"x2"`
		Y2 int `json:"y2"`
	}
	type task struct {
		box
		Instruction box `json:"instruction"`
	}
	on := func(r image.Rectangle) box {
		f := onPhoto(r, p.Turn, p.Turn)
		px := func(v float64, size int) int { return int(math.Round(v * float64(size) / 1000)) }
		return box{px(f.x1, w), px(f.y1, h), px(f.x2, w), px(f.y2, h)}
	}
	tasks := []task{}
	for _, at := range places {
		if !at.Asked {
			continue
		}
		t := task{box: on(at.Task)}
		if !at.Instruction.Empty() {
			t.Instruction = on(at.Instruction)
		}
		tasks = append(tasks, t)
	}
	data, err := json.Marshal(map[string]any{"tasks": tasks})
	return string(data), err
}

// off is how far the turn a lies from b, in degrees from -180 to 179.
func off(a, b int) int { return ((a-b+180)%360+360)%360 - 180 }

// rect is a box in thousandths of a picture.
type rect struct{ x1, y1, x2, y2 float64 }

func (r rect) area() float64 { return max(r.x2-r.x1, 0) * max(r.y2-r.y1, 0) }

// covers is the share of r that o covers.
func (o rect) covers(r rect) float64 {
	shared := rect{max(o.x1, r.x1), max(o.y1, r.y1), min(o.x2, r.x2), min(o.y2, r.y2)}
	if r.area() == 0 {
		return 0
	}
	return shared.area() / r.area()
}

// onPhoto is a box of the upright page as it lies on its photo, which the page's turn puts upright,
// once the photo is turned by turned, in thousandths of the picture: the box round its corners.
func onPhoto(r image.Rectangle, turn, turned int) rect {
	out := rect{math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)}
	for _, c := range [][2]int{{r.Min.X, r.Min.Y}, {r.Max.X, r.Min.Y}, {r.Min.X, r.Max.Y}, {r.Max.X, r.Max.Y}} {
		x, y, w, h := float64(c[0]), float64(c[1]), float64(pageWidth), float64(pageHeight)
		for _, degrees := range []int{-turn, turned} {
			x, y, w, h = turnedPoint(x, y, w, h, degrees)
		}
		x, y = 1000*x/w, 1000*y/h
		out = rect{min(out.x1, x), min(out.y1, y), max(out.x2, x), max(out.y2, y)}
	}
	return out
}

// turnedPoint is where a point of a picture of w × h goes when provider.Turn turns the picture by
// degrees clockwise, with the size of the picture turned.
func turnedPoint(x, y, w, h float64, degrees int) (tx, ty, tw, th float64) {
	theta := float64(degrees) * math.Pi / 180
	sin, cos := math.Sin(theta), math.Cos(theta)
	tw, th = w*math.Abs(cos)+h*math.Abs(sin), w*math.Abs(sin)+h*math.Abs(cos)
	dx, dy := x-w/2, y-h/2
	return dx*cos - dy*sin + tw/2, dx*sin + dy*cos + th/2, tw, th
}

// score holds the frames found to the places of a page's tasks: a task is found when a frame covers
// the whole of it and touches no other task; else it is merged when such a frame touches another,
// cut when some frame covers a part, and missed otherwise. A frame that touches no task asked for is
// extra. The instruction of a task found is right when its frame covers it whole, or the task's own
// frame does, and, of a task with none, when none is given but one its own frame holds. A page is askew
// when its photo was turned off upright, but for a page on which nothing was found and nothing is to
// be, which tells no turn.
func score(p Page, places []Place, res result) map[string]served.Count {
	n := map[string]served.Count{}
	add := func(name string, event bool, of int) {
		c := served.Count{Of: of}
		if event {
			c.Events = 1
		}
		n[name] = n[name].Add(c)
	}
	thousandths := func(f [4]int32) rect {
		return rect{float64(f[1]), float64(f[0]), float64(f[3]), float64(f[2])}
	}
	tasks := make([]rect, len(places))
	asked := 0
	for i, at := range places {
		tasks[i] = onPhoto(at.Task, p.Turn, res.Turn)
		if at.Asked {
			asked++
		}
	}
	touches := func(f rect, but int) bool {
		for i, t := range tasks {
			if i != but && f.covers(t) >= touched {
				return true
			}
		}
		return false
	}
	for i, at := range places {
		if !at.Asked {
			continue
		}
		found, merged, part := -1, false, false
		for j, f := range res.Frames {
			switch share := thousandths(f).covers(tasks[i]); {
			case share >= whole && !touches(thousandths(f), i):
				found = j
			case share >= whole:
				merged = true
			case share >= touched:
				part = true
			}
		}
		ok := found >= 0
		add("wrong", !ok, 1)
		add("merged", !ok && merged, 1)
		add("cut", !ok && !merged && part, 1)
		add("missed", !ok && !merged && !part, 1)
		if !ok {
			continue
		}
		var given rect
		if of := res.Instructions[found]; of != nil {
			given = thousandths(*of)
		}
		own := thousandths(res.Frames[found])
		wrong := given.area() > 0 && own.covers(given) < whole
		if !at.Instruction.Empty() {
			want := onPhoto(at.Instruction, p.Turn, res.Turn)
			wrong = given.covers(want) < whole && own.covers(want) < whole
		}
		add("instruction", wrong, 1)
	}
	extra := served.Count{Of: asked}
	for _, f := range res.Frames {
		of := false
		for i, t := range tasks {
			of = of || places[i].Asked && thousandths(f).covers(t) >= touched
		}
		if !of {
			extra.Events++
		}
	}
	n["extra"] = extra
	if p.Request == "" && (asked > 0 || len(res.Frames) > 0) {
		d := off(res.Turn, p.Turn)
		add("askew", d > mostTilt || d < -mostTilt, 1)
	}
	return n
}

// jpegSize is the size of a JPEG, in pixels.
func jpegSize(data []byte) (image.Point, error) {
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return image.Point{}, fmt.Errorf("pageset: the photo of a request: %w", err)
	}
	return image.Pt(cfg.Width, cfg.Height), nil
}
