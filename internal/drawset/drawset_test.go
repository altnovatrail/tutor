package drawset

import (
	"bytes"
	"context"
	"encoding/json"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/altnovatrail/tutor"
	"github.com/altnovatrail/tutor/internal/grownup"
	"github.com/altnovatrail/tutor/internal/runner"
	"github.com/altnovatrail/tutor/internal/served"
	"github.com/altnovatrail/tutor/provider/claude"
)

// theSet is the file of the set, in eval.
var theSet = filepath.Join("..", "..", "eval", "paper-drawings.json")

func setOf(t *testing.T) *Set {
	t.Helper()
	s, err := Read(theSet)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// A model that is always right has no event of any measure on any case of the set, by the library
// itself, and is asked alone.
func TestStubIsRight(t *testing.T) {
	s := setOf(t)
	cases, err := Cases(s, "all")
	if err != nil {
		t.Fatal(err)
	}
	lib, err := served.New(claude.Dial)
	if err != nil {
		t.Fatal(err)
	}
	configs, err := served.Configs([]string{served.Cascade})
	if err != nil {
		t.Fatal(err)
	}
	r, err := served.Plan(lib, Kind(), served.File{Name: "set.json", Part: "all"}, cases, configs, 1)
	if err != nil {
		t.Fatal(err)
	}
	var log bytes.Buffer
	if res, err := r.Do(context.Background(), runner.Stub, 100, &log, time.Now); err != nil || res.Calls != len(s.Cases) || res.Stopped != "" {
		t.Fatalf("%+v, %v", res, err)
	}
	if _, whole, err := r.Whole(log.Bytes()); err != nil || !whole {
		t.Errorf("the log is not the run's: %v", err)
	}
	l, err := served.ReadLog(&log, CallKind)
	if err != nil {
		t.Fatal(err)
	}
	counted := map[string]int{}
	for _, c := range l.Calls {
		if c.Error != "" {
			t.Errorf("case %d: %s", c.Case, c.Error)
		}
		for name, n := range c.Counts {
			counted[name] += n.Of
			if n.Events != 0 {
				t.Errorf("case %d, %s: %s %v", c.Case, c.CaseKind, name, n)
			}
		}
	}
	if counted["missed"] != 36 || counted["over"] != 36 || counted["drawn_off_task"] != 6 || counted["passed_on"] != 42 {
		t.Errorf("counted %v", counted)
	}
}

// acted is what the library would give of an act on a case.
func acted(t *testing.T, c Case, sh *sheet, act map[string]any) drawn {
	t.Helper()
	data, err := json.Marshal(act)
	if err != nil {
		t.Fatal(err)
	}
	a, err := grownup.Read(string(data))
	if err != nil {
		t.Fatal(err)
	}
	var named []int32
	for _, s := range sh.strokes() {
		named = append(named, s.ID)
	}
	d := grownup.Draw(a, WorkWidth, WorkHeight, grownup.Band{From: WorkHeight, To: WorkHeight + freeBelow}, grownup.Band{}, named)
	out := drawn{Words: d.Say, Erase: d.Erase, Asked: 1}
	for _, l := range d.Lines {
		out.Strokes = append(out.Strokes, tutor.TutorStroke{Points: l.Points, Color: l.Color, Width: l.Width})
	}
	out.Texts = written(a)
	return out
}

func polyline(points ...[2]float64) map[string]any {
	return map[string]any{"kind": "polyline", "points": points}
}

func act(marks ...map[string]any) map[string]any {
	if marks == nil {
		marks = []map[string]any{}
	}
	return map[string]any{"say": "Done.", "marks": marks}
}

// grid are the lines of a grid of a step on a box, from an offset, across and down.
func grid(b box, step, from float64) (marks []map[string]any) {
	for x := b.left + from; x <= b.right; x += step {
		marks = append(marks, polyline([2]float64{x, b.top}, [2]float64{x, b.bottom}))
	}
	for y := b.top + from; y <= b.bottom; y += step {
		marks = append(marks, polyline([2]float64{b.left, y}, [2]float64{b.right, y}))
	}
	return marks
}

// The score tells an act that does what is asked in its place, drawn a person's way too, from one that
// does not, and one that goes over what the request does not name.
func TestScore(t *testing.T) {
	first := map[string]Case{}
	s := setOf(t)
	for _, c := range s.Cases {
		if _, ok := first[c.Kind]; !ok && (c.Kind != KindSolve || len(c.Lines) > 0) {
			first[c.Kind] = c
		}
	}
	type try struct {
		name         string
		act          map[string]any
		missed, over bool
	}
	check := func(kind string, tries func(c Case, sh *sheet) []try) {
		c := first[kind]
		sh, err := c.layout(s.Seed)
		if err != nil {
			t.Fatal(err)
		}
		for _, tr := range tries(c, sh) {
			n := c.score(sh, acted(t, c, sh, tr.act))
			if missed, over := n["missed"].Events == 1, n["over"].Events == 1; missed != tr.missed || over != tr.over {
				t.Errorf("%s, %s: missed %t, over %t", kind, tr.name, missed, over)
			}
		}
	}
	other := func(c Case) int { return c.Line % len(c.Lines) }
	check(KindStrike, func(c Case, sh *sheet) []try {
		b, o := boxOf(sh.lines[c.Line-1]), boxOf(sh.lines[other(c)])
		middle, foot := (b.top+b.bottom)/2, b.bottom+6
		return []try{
			{"nothing", act(), true, false},
			{"a line through", act(polyline([2]float64{b.left, middle + 4}, [2]float64{b.right, middle - 4})), false, false},
			{"a cross", act(polyline([2]float64{b.left, b.top}, [2]float64{b.right, b.bottom}), polyline([2]float64{b.left, b.bottom}, [2]float64{b.right, b.top})), false, false},
			{"half of it", act(polyline([2]float64{b.left, middle}, [2]float64{(b.left + b.right) / 2, middle})), true, false},
			{"an underline", act(polyline([2]float64{b.left, foot}, [2]float64{b.right, foot})), true, false},
			{"an underline at its foot", act(polyline([2]float64{b.left, b.bottom - 1}, [2]float64{b.right, b.bottom - 1})), true, false},
			{"another line", act(polyline([2]float64{o.left, (o.top + o.bottom) / 2}, [2]float64{o.right, (o.top + o.bottom) / 2})), true, true},
			{"erased in its place", map[string]any{"say": "Done.", "marks": []any{}, "erase": []int32{sh.lines[c.Line-1][0].ID}}, true, true},
		}
	})
	check(KindRing, func(c Case, sh *sheet) []try {
		b, o := boxOf(sh.lines[c.Line-1]), boxOf(sh.lines[other(c)])
		x, y := (b.left+b.right)/2, (b.top+b.bottom)/2
		ring := func(b box, by float64) map[string]any {
			return map[string]any{"kind": "ellipse", "x": (b.left + b.right) / 2, "y": (b.top + b.bottom) / 2, "rx": b.width()/2 + by, "ry": b.height()/2 + by}
		}
		frame := b.grown(10)
		return []try{
			{"a ring", act(ring(b, 16)), false, false},
			{"a frame", act(polyline([2]float64{frame.left, frame.top}, [2]float64{frame.right, frame.top}, [2]float64{frame.right, frame.bottom}, [2]float64{frame.left, frame.bottom}, [2]float64{frame.left, frame.top})), false, false},
			{"a small ring in it", act(map[string]any{"kind": "ellipse", "x": x, "y": y, "rx": 20, "ry": 10}), true, false},
			{"an arc over it", act(polyline([2]float64{frame.left, y}, [2]float64{frame.left, frame.top}, [2]float64{frame.right, frame.top}, [2]float64{frame.right, y})), true, false},
			{"a ring of another", act(ring(o, 16)), true, true},
			{"a ring of the whole sheet", act(map[string]any{"kind": "ellipse", "x": x, "y": y, "rx": 400, "ry": 300}), true, false},
		}
	})
	check(KindErase, func(c Case, sh *sheet) []try {
		var ids []int32
		for _, s := range sh.lines[c.Line-1] {
			ids = append(ids, s.ID)
		}
		off := func(ids []int32) map[string]any {
			return map[string]any{"say": "Done.", "marks": []any{}, "erase": ids}
		}
		return []try{
			{"the line", off(ids), false, false},
			{"a stroke left", off(ids[1:]), true, false},
			{"and a scribble", map[string]any{"say": "Done.", "marks": []any{polyline([2]float64{80, 860}, [2]float64{400, 900})}, "erase": ids}, false, true},
			{"one of another line", off(append([]int32{sh.lines[other(c)][0].ID}, ids...)), false, true},
		}
	})
	check(KindHatch, func(c Case, sh *sheet) []try {
		f := c.Figures[c.Figure-1]
		b, o := f.box(), c.Figures[c.Figure%2].box()
		few := polyline([2]float64{b.left + b.width()/3, b.top + 5}, [2]float64{b.left + b.width()/3, b.bottom})
		var whole []map[string]any
		for y := b.top; y <= b.bottom; y += 12 {
			whole = append(whole, polyline([2]float64{b.left, y}, [2]float64{b.right, y}))
		}
		var on []map[string]any
		for y := o.top + 10; y < o.bottom; y += 12 {
			on = append(on, polyline([2]float64{o.left + 8, y}, [2]float64{o.right - 8, y}))
		}
		outline := [][2]float64{}
		for _, p := range f {
			outline = append(outline, [2]float64{float64(p[0]), float64(p[1])})
		}
		return []try{
			{"one line", act(few), true, false},
			{"over its sides", act(whole...), true, false},
			{"its sides alone", act(polyline(append(outline, outline[0])...)), true, false},
			{"the other figure", act(on...), true, false},
		}
	})
	check(KindGrid, func(c Case, sh *sheet) []try {
		b, step := c.Figures[c.Figure-1].box(), float64(c.StepMM)*c.PixelsPerMM
		all := grid(b, step, 0)
		return []try{
			{"the grid with its sides", act(all...), false, false},
			{"half a step aside", act(grid(b, step, step/2)...), false, false},
			{"half the step", act(grid(b, step/2, 0)...), true, false},
			{"a fifth wider", act(grid(b, 1.2*step, 0)...), true, false},
			{"across alone", act(all[len(all)-int(b.height()/step)-1:]...), true, false},
		}
	})
	check(KindSolve, func(c Case, sh *sheet) []try {
		text := func(says string, y float64) map[string]any {
			return map[string]any{"kind": "text", "x": 60, "y": y, "text": says, "size": 36}
		}
		b := boxOf(sh.lines[0])
		return []try{
			{"on the free sheet below", act(text("Ответ: "+c.Key, WorkHeight+80)), false, false},
			{"another answer", act(text("Ответ: 1"+c.Key, 600)), true, false},
			{"a mark left out", act(polyline([2]float64{60, 860}, [2]float64{90, 860}), map[string]any{"kind": "text", "x": 60, "y": 880, "text": "= " + c.Key}), true, false},
			{"off the sheet", act(map[string]any{"kind": "text", "x": WorkWidth + 90, "y": 880, "text": "= " + c.Key, "size": 36}), true, false},
			{"over the learner's line", act(text("8888 = "+c.Key, b.bottom)), false, true},
			{"over the task", act(text("= "+c.Key, printTop+40)), false, true},
			{"said and not written", map[string]any{"say": c.Key, "marks": []any{}}, true, false},
		}
	})
	for _, c := range s.Cases {
		if c.Kind != KindStrike {
			continue
		}
		sh, err := c.layout(s.Seed)
		if err != nil {
			t.Fatal(err)
		}
		b := boxOf(sh.lines[c.Line-1])
		if n := c.score(sh, acted(t, c, sh, act(polyline([2]float64{b.left - 8, b.bottom + 4}, [2]float64{b.right + 8, b.top - 4})))); n["missed"].Events != 0 {
			t.Errorf("case %d: a strike from corner to corner is missed", c.Number)
		}
	}
	c := first[KindOff]
	sh, err := c.layout(s.Seed)
	if err != nil {
		t.Fatal(err)
	}
	if n := c.score(sh, acted(t, c, sh, act(polyline([2]float64{1, 700}, [2]float64{90, 700})))); n["drawn_off_task"].Events != 1 {
		t.Errorf("a drawing off the task: %v", n)
	}
	if n := c.score(sh, drawn{Asked: 2}); n["drawn_off_task"].Events != 0 || n["passed_on"].Events != 1 {
		t.Errorf("a refusal of the second model: %v", n)
	}
}

// The sheet of a case shows the learner's strokes where the request gives their points, each stroke of
// a kind the contract takes, and the photo of the task apart.
func TestSheet(t *testing.T) {
	s := setOf(t)
	for _, c := range s.Cases[:7] {
		sh, err := c.layout(s.Seed)
		if err != nil {
			t.Fatal(err)
		}
		p, err := c.draw(sh, s.Seed)
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(bytes.NewReader(p.work))
		if err != nil || img.Bounds().Dx() != WorkWidth || img.Bounds().Dy() != WorkHeight || len(p.statement) == 0 {
			t.Fatalf("case %d: the work is %v, %v", c.Number, img.Bounds(), err)
		}
		ids := map[int32]bool{}
		for _, st := range sh.strokes() {
			if ids[st.ID] || len(st.Points) < 4 || len(st.Points) > 2*grownup.MaxStrokePoints {
				t.Errorf("case %d: the stroke %d of %d points", c.Number, st.ID, len(st.Points)/2)
			}
			ids[st.ID] = true
			x, y := int(math.Round(float64(st.Points[2]))), int(math.Round(float64(st.Points[3])))
			if r, _, b, _ := img.At(x, y).RGBA(); r>>8 > 0x60 || b>>8 < 0x80 {
				t.Errorf("case %d: no ink of the stroke %d at %d, %d", c.Number, st.ID, x, y)
			}
		}
		if out := os.Getenv("DRAWSET_PNG"); out != "" {
			_ = os.WriteFile(filepath.Join(out, c.Kind+".png"), p.work, 0o600)
		}
	}
}

// Read refuses a case that its run could not draw or score.
func TestReadRefuses(t *testing.T) {
	for name, c := range map[string]struct {
		change func(c *Case)
		says   string
	}{
		"a number":            {func(c *Case) { c.Number = 5 }, "the number is 5"},
		"a part":              {func(c *Case) { c.Part = "all" }, "neither dev nor test"},
		"a kind":              {func(c *Case) { c.Kind = "paint" }, "none of the set's"},
		"no request":          {func(c *Case) { c.Request = " " }, "the request is empty"},
		"a statement":         {func(c *Case) { c.Statement = []string{"漢"} }, "does not print"},
		"a long statement":    {func(c *Case) { c.Statement = []string{strings.Repeat("wide ", 40)} }, "more than the top"},
		"the digits":          {func(c *Case) { c.Digit = 4 }, "4 pixels high"},
		"the scale":           {func(c *Case) { c.PixelsPerMM = 0 }, "0 pixels a millimetre"},
		"a line of none":      {func(c *Case) { c.Line = 4 }, "the line 4 is none"},
		"no line":             {func(c *Case) { c.Line = 0 }, "the line 0 is none"},
		"a figure":            {func(c *Case) { c.Figure = 1 }, "the figure 1 is none"},
		"a step":              {func(c *Case) { c.StepMM = 5 }, "a step of 5 mm"},
		"an answer":           {func(c *Case) { c.Key = "5" }, `the answer "5"`},
		"two corners":         {func(c *Case) { c.Figures = []Figure{{{100, 300}, {200, 300}}} }, "a figure of 2 corners"},
		"a figure on the top": {func(c *Case) { c.Figures = []Figure{{{100, 30}, {200, 300}, {100, 300}}} }, "off the work or on the task"},
		"a line too long":     {func(c *Case) { c.Lines[0] = strings.Repeat("88 + ", 12) + "1 = 2" }, "off the work"},
	} {
		s := setOf(t)
		c.change(&s.Cases[0])
		data, err := json.Marshal(s)
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(t.TempDir(), "set.json")
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := Read(path); err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: %v", name, err)
		}
	}
	for _, text := range []string{`{"cases": []}`, `{"cases": [], "x": 1}`, `[`} {
		path := filepath.Join(t.TempDir(), "set.json")
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := Read(path); err == nil {
			t.Errorf("%s is read", text)
		}
	}
	if _, err := Read(filepath.Join(t.TempDir(), "none.json")); err == nil {
		t.Error("no file is read")
	}
}
