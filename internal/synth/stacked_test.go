package synth_test

import (
	"math"
	"os"
	"reflect"
	"slices"
	"testing"

	"github.com/altnovatrail/tutor/internal/sample"
	"github.com/altnovatrail/tutor/internal/sheets"
	"github.com/altnovatrail/tutor/internal/synth"
)

// A sheet drawn stacked has the plan's markup and the hand of the sheet drawn in the line, whose
// strokes it shares up to the first fraction; the fraction has a flat bar with the numerator above it
// and the denominator below, both within its width.
func TestSheetStacked(t *testing.T) {
	f, err := os.Open("../../eval/fractions-sheets.json")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	plan, err := sample.ReadPlan(f)
	if err != nil {
		t.Fatal(err)
	}
	// The first sheet ends in x = 13/6, its only fraction.
	sh := &plan.Sheets[0]
	if last := sh.Lines[len(sh.Lines)-1]; last != "x = 13/6" {
		t.Fatalf("the sheet ends in %q", last)
	}
	for _, seed := range []uint64{1, 2, 77} {
		s, inLine := synth.SheetStacked(sh, seed), synth.Sheet(sh, seed)
		if err := s.Check(); err != nil {
			t.Fatalf("seed %d: %v", seed, err)
		}
		if diffs := sheets.Differences(sh, s); len(diffs) > 0 {
			t.Errorf("seed %d: off the plan: %+v", seed, diffs)
		}
		answer := s.Lines[len(s.Lines)-1].Strokes
		before := len(s.Strokes) - len(answer)
		if !reflect.DeepEqual(s.Strokes[:before], inLine.Strokes[:before]) {
			t.Errorf("seed %d: the lines without a fraction are drawn anew", seed)
		}

		strokes := s.Strokes[before:]
		boxes := make([]extent, len(strokes))
		bar := 0
		for i, st := range strokes {
			boxes[i] = extentOf(st)
			if b := boxes[i]; b.x1-b.x0 > 8*(b.y1-b.y0) && b.x1-b.x0 > boxes[bar].x1-boxes[bar].x0 {
				bar = i
			}
		}
		b := boxes[bar]
		within := func(e extent) bool { return e.x0 >= b.x0-5 && e.x1 <= b.x1+5 }
		middle := func(e extent) float64 { return (e.y0 + e.y1) / 2 }
		if bar == 0 || bar == len(strokes)-1 || !within(boxes[bar-1]) || middle(boxes[bar-1]) >= middle(b) {
			t.Fatalf("seed %d: no numerator over the bar %+v: %+v", seed, b, boxes)
		}
		for _, under := range boxes[bar+1:] {
			if !within(under) || middle(under) <= middle(b) {
				t.Errorf("seed %d: the denominator %+v is not under the bar %+v", seed, under, b)
			}
		}
		tall := func(of []sample.Stroke) float64 {
			top, bottom := math.Inf(1), math.Inf(-1)
			for _, st := range of {
				e := extentOf(st)
				top, bottom = min(top, e.y0), max(bottom, e.y1)
			}
			return bottom - top
		}
		if stacked, line := tall(strokes), tall(inLine.Strokes[before:]); stacked <= line {
			t.Errorf("seed %d: the stacked line is %.0f high, that in the line %.0f", seed, stacked, line)
		}
	}
	// Without a fraction nothing is stacked.
	whole := *sh
	whole.Lines = slices.Clone(sh.Lines)
	whole.Lines[len(whole.Lines)-1] = "x = 13"
	if !reflect.DeepEqual(synth.SheetStacked(&whole, 1).Strokes, synth.Sheet(&whole, 1).Strokes) {
		t.Error("a sheet of no fraction is drawn otherwise")
	}
}

// extent is the frame of a stroke's points: its least and greatest x and y.
type extent struct{ x0, y0, x1, y1 float64 }

func extentOf(s sample.Stroke) extent {
	e := extent{s.Points[0].X, s.Points[0].Y, s.Points[0].X, s.Points[0].Y}
	for _, p := range s.Points {
		e.x0, e.y0, e.x1, e.y1 = min(e.x0, p.X), min(e.y0, p.Y), max(e.x1, p.X), max(e.y1, p.Y)
	}
	return e
}
