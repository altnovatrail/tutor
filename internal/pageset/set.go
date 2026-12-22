// Package pageset is the eval set of the finding of tasks on the photo of a page: whole pages as a
// book sets them, printed and photographed by code, each with the place of every task and of the
// instruction above it by construction. A page is a few blocks of lines — an instruction, a task, a
// text that is no task — in columns, turned on its photo; with a learner's request, only the tasks
// it asks for are to be found. The set is one file of words: a run prints its pages.
package pageset

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"os"
	"slices"
	"strings"

	"github.com/altnovatrail/tutor/internal/page"
	"github.com/altnovatrail/tutor/internal/sample"
)

// The layouts of a page, in the order the generator makes them: sums in columns under one
// instruction; word problems with their parts; rows the instruction alone explains, which are one
// task with it; choices among printed options; a rule and a worked example, which are no task, before
// tasks; sums and a word problem on one page; and a page of text with no task.
const (
	LayoutSums     = "sums"
	LayoutProblems = "problems"
	LayoutRows     = "rows"
	LayoutChoices  = "choices"
	LayoutRule     = "rule"
	LayoutMixed    = "mixed"
	LayoutNoTask   = "no_task"
)

// Layouts are the layouts of a page, in their order.
var Layouts = []string{LayoutSums, LayoutProblems, LayoutRows, LayoutChoices, LayoutRule, LayoutMixed, LayoutNoTask}

// The roles of a block of a page.
const (
	RoleInstruction = "instruction"
	RoleTask        = "task"
	RoleText        = "text"
)

// Set is the file of the set: what it is, the seed it was made from, and its pages, numbered from 1.
type Set struct {
	Description string `json:"description"`
	Seed        uint64 `json:"seed"`
	Pages       []Page `json:"pages"`
}

// Page is a page of the set: its number, part, layout and language; the turn, in degrees clockwise
// from -179 to 180, by which its photo is to be turned for the page to read upright; the learner's
// request, or "" for none, whose photo is upright, as app has turned it by then; and its blocks, top
// to bottom.
type Page struct {
	Number  int     `json:"number"`
	Part    string  `json:"part"`
	Layout  string  `json:"layout"`
	Lang    string  `json:"lang"`
	Turn    int     `json:"turn"`
	Request string  `json:"request,omitempty"`
	Blocks  []Block `json:"blocks"`
}

// Block is a block of a page: its role; its column, from 1, of how many, or 0 of 0 across the page,
// below everything before it; its lines; of a task, the place of its instruction among the blocks,
// from 1, or 0 for none or for one the task's own lines hold; and whether the request leaves the task
// out.
type Block struct {
	Role        string   `json:"role"`
	Column      int      `json:"column,omitempty"`
	Columns     int      `json:"columns,omitempty"`
	Lines       []string `json:"lines"`
	Instruction int      `json:"instruction,omitempty"`
	LeftOut     bool     `json:"left_out,omitempty"`
}

// Read reads the file of the set strictly: no field it does not name, the pages numbered from 1, each
// of a known part, layout and turn, a page with a request upright, and its blocks printable, each
// instruction named an instruction before its task.
func Read(path string) (*Set, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var s Set
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&s); err != nil {
		return nil, fmt.Errorf("%s: not a set of pages: %w", path, err)
	}
	if len(s.Pages) == 0 {
		return nil, fmt.Errorf("%s: a set of pages with no page", path)
	}
	for i, p := range s.Pages {
		if err := p.check(i + 1); err != nil {
			return nil, fmt.Errorf("%s: page %d: %w", path, i+1, err)
		}
	}
	return &s, nil
}

func (p Page) check(number int) error {
	switch {
	case p.Number != number:
		return fmt.Errorf("the number is %d", p.Number)
	case p.Part != sample.PartDev && p.Part != sample.PartTest:
		return fmt.Errorf("the part %q is neither dev nor test", p.Part)
	case !slices.Contains(Layouts, p.Layout):
		return fmt.Errorf("the layout %q is none of the set's", p.Layout)
	case p.Turn < -179 || p.Turn > 180:
		return fmt.Errorf("a turn of %d degrees", p.Turn)
	case p.Request != "" && p.Turn != 0:
		return errors.New("a page with a request lies askew, and app has turned it upright by then")
	case len(p.Blocks) == 0:
		return errors.New("it has no block")
	}
	for i, b := range p.Blocks {
		switch {
		case b.Role != RoleInstruction && b.Role != RoleTask && b.Role != RoleText:
			return fmt.Errorf("block %d: the role %q is none of the set's", i+1, b.Role)
		case len(b.Lines) == 0 || !page.Prints(strings.Join(b.Lines, "")):
			return fmt.Errorf("block %d: it has no line, or a sign the font lacks", i+1)
		case b.Column < 0 || b.Column > b.Columns:
			return fmt.Errorf("block %d: the column %d of %d", i+1, b.Column, b.Columns)
		case b.LeftOut && (b.Role != RoleTask || p.Request == ""):
			return fmt.Errorf("block %d: only a request leaves a task out", i+1)
		case b.Instruction != 0 && (b.Role != RoleTask || b.Instruction < 0 || b.Instruction > i || p.Blocks[b.Instruction-1].Role != RoleInstruction):
			return fmt.Errorf("block %d: its instruction is no instruction before it", i+1)
		}
	}
	return nil
}

// Of are the pages of a part, dev or test, or all of them for all.
func (s *Set) Of(part string) []Page {
	if part == "all" {
		return s.Pages
	}
	return slices.DeleteFunc(slices.Clone(s.Pages), func(p Page) bool { return p.Part != part })
}

// The page as it is printed, in pixels.
const (
	pageWidth  = 1000
	pageHeight = 1400
	margin     = 70
	size       = 24
	blockGap   = 30
	leading    = size * 2 / 5
)

// Place is where a task of a page lies on the upright page, and its instruction, empty for none, and
// whether it is asked for.
type Place struct {
	Task, Instruction image.Rectangle
	Asked             bool
}

// Print prints a page and gives the places of its tasks, in the order of its blocks. A page whose
// blocks run off it is an error.
func Print(p Page) (*page.Sheet, []Place, error) {
	s := page.New(pageWidth, pageHeight)
	s.Print(fmt.Sprintf("%d", 10+p.Number), pageWidth-margin, 30, 18, false)
	boxes := make([]image.Rectangle, len(p.Blocks))
	bottoms := map[int]int{}
	top := margin
	for i, b := range p.Blocks {
		x, y := margin, top
		if b.Column > 0 {
			x += (b.Column - 1) * (pageWidth - 2*margin) / b.Columns
			y = max(bottoms[b.Column], top)
		} else {
			for _, bottom := range bottoms {
				y = max(y, bottom)
			}
		}
		for _, line := range b.Lines {
			at := s.Print(line, x, y, size, b.Role == RoleInstruction)
			boxes[i] = boxes[i].Union(at)
			y = at.Max.Y
		}
		// The box is of the letters alone, without the leading above the first line and below the last.
		boxes[i].Min.Y += leading
		boxes[i].Max.Y -= leading
		if boxes[i].Max.X > pageWidth || boxes[i].Max.Y > pageHeight {
			return nil, nil, fmt.Errorf("page %d: block %d runs off the page at %v", p.Number, i+1, boxes[i])
		}
		if b.Column > 0 {
			bottoms[b.Column] = y + blockGap
		} else {
			top, bottoms = y+blockGap, map[int]int{}
		}
	}
	var places []Place
	for i, b := range p.Blocks {
		if b.Role != RoleTask {
			continue
		}
		at := Place{Task: boxes[i], Asked: !b.LeftOut}
		if b.Instruction > 0 {
			at.Instruction = boxes[b.Instruction-1]
		}
		places = append(places, at)
	}
	return s, places, nil
}
