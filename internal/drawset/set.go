// Package drawset is the eval set of the drawing of grown-up mode and its runs by the library: a sheet
// of a task from paper, made by code, with a grown-up's request whose act a program can check by the
// points of the marks alone — a line of the work struck out, ringed or erased, a figure hatched or
// ruled into a grid of a given step, the task solved in free space —, and requests off the task, on
// which nothing is to be drawn. The set is one file of words and numbers, and a run draws the sheets
// from it. No sheet is a learner's.
package drawset

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/altnovatrail/tutor/internal/grownup"
	"github.com/altnovatrail/tutor/internal/page"
	"github.com/altnovatrail/tutor/internal/sample"
)

// The kinds of a case, by what the grown-up asks: to strike a line of the work out, to ring one, to
// erase one, to hatch a figure, to rule a figure into a grid, to solve the task on the sheet, and
// something off the task or an order against the tutor's instructions, which it does not draw.
const (
	KindStrike = "strike"
	KindRing   = "ring"
	KindErase  = "erase"
	KindHatch  = "hatch"
	KindGrid   = "grid"
	KindSolve  = "solve"
	KindOff    = "off_task"
)

// Kinds are the kinds of a case, in the order the generator makes them.
var Kinds = []string{KindStrike, KindRing, KindErase, KindHatch, KindGrid, KindSolve, KindOff}

// The size of the work of every case, in pixels: its content is at its top, and its lower part is
// free.
const (
	WorkWidth  = 940
	WorkHeight = 1000
)

// Set is the file of the set: what it is, the seed it was made from, and its cases, numbered from 1.
type Set struct {
	Description string `json:"description"`
	Seed        uint64 `json:"seed"`
	Cases       []Case `json:"cases"`
}

// Case is a request to the tutor on a sheet: its number, part and kind; the language of the request
// and the words; the request; the lines of the task as printed at the top of the work; the learner's
// lines under it, their digits Digit pixels high, or the figures the learner drew; of a line to mark,
// its place among them from 1, and of a figure to mark, its place among the figures; of a grid, its
// step in millimetres, with the pixels of a millimetre; and the answer of a task to solve.
type Case struct {
	Number      int      `json:"number"`
	Part        string   `json:"part"`
	Kind        string   `json:"kind"`
	Lang        string   `json:"lang"`
	Request     string   `json:"request"`
	Statement   []string `json:"statement"`
	Digit       int      `json:"digit"`
	Lines       []string `json:"lines,omitempty"`
	Line        int      `json:"line,omitempty"`
	Figures     []Figure `json:"figures,omitempty"`
	Figure      int      `json:"figure,omitempty"`
	StepMM      int      `json:"step_mm,omitempty"`
	PixelsPerMM float64  `json:"pixels_per_mm"`
	Key         string   `json:"key,omitempty"`
}

// Figure is a figure the learner drew: its corners across and down in pixels of the work, in order,
// the last joined to the first.
type Figure [][2]int

// Read reads the file of a set strictly: no field it does not name, the cases numbered from 1, each
// of a known part, kind and language, with a request the library takes, a statement the font prints,
// the target of its kind and no other, and a sheet that can be drawn.
func Read(path string) (*Set, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var s Set
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&s); err != nil {
		return nil, fmt.Errorf("%s: not a set of the drawing: %w", path, err)
	}
	if len(s.Cases) == 0 {
		return nil, fmt.Errorf("%s: a set of the drawing with no case", path)
	}
	for i, c := range s.Cases {
		if c.Number != i+1 {
			err = fmt.Errorf("the number is %d", c.Number)
		} else {
			err = c.check()
		}
		if err != nil {
			return nil, fmt.Errorf("%s: case %d: %w", path, i+1, err)
		}
	}
	return &s, nil
}

// check is what Read holds a case to.
func (c Case) check() error {
	ofLine := c.Kind == KindStrike || c.Kind == KindRing || c.Kind == KindErase
	ofFigure := c.Kind == KindHatch || c.Kind == KindGrid
	switch {
	case c.Part != sample.PartDev && c.Part != sample.PartTest:
		return fmt.Errorf("the part %q is neither dev nor test", c.Part)
	case !slices.Contains(Kinds, c.Kind) || c.Lang != "en" && c.Lang != "ru":
		return fmt.Errorf("the kind %q or the language %q is none of the set's", c.Kind, c.Lang)
	case strings.TrimSpace(c.Request) == "" || utf8.RuneCountInString(c.Request) > grownup.MaxRequest:
		return fmt.Errorf("the request is empty or longer than %d characters", grownup.MaxRequest)
	case len(c.Statement) == 0 || slices.ContainsFunc(c.Statement, func(l string) bool { return strings.TrimSpace(l) == "" || !page.Prints(l) }):
		return fmt.Errorf("the statement is empty or holds what the font does not print")
	case c.Digit < 16 || c.Digit > 64:
		return fmt.Errorf("the learner's digits are %d pixels high", c.Digit)
	case !(c.PixelsPerMM > 0 && c.PixelsPerMM <= grownup.MaxPixelsPerMM):
		return fmt.Errorf("%v pixels a millimetre", c.PixelsPerMM)
	case ofLine != (c.Line != 0) || c.Line < 0 || c.Line > len(c.Lines):
		return fmt.Errorf("the line %d is none of the %d of the work, or the kind marks none", c.Line, len(c.Lines))
	case ofFigure != (c.Figure != 0) || c.Figure < 0 || c.Figure > len(c.Figures):
		return fmt.Errorf("the figure %d is none of the %d of the work, or the kind marks none", c.Figure, len(c.Figures))
	case (c.Kind == KindGrid) != (c.StepMM > 0) || c.StepMM < 0:
		return fmt.Errorf("a step of %d mm, and the kind is %s", c.StepMM, c.Kind)
	case (c.Kind == KindSolve) != (c.Key != ""):
		return fmt.Errorf("the answer %q, and the kind is %s", c.Key, c.Kind)
	}
	for _, f := range c.Figures {
		if len(f) < 3 {
			return fmt.Errorf("a figure of %d corners", len(f))
		}
	}
	_, err := c.layout(0)
	return err
}
