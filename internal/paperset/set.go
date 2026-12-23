// Package paperset is the eval set of a task from paper and its runs by the library: the reading of a
// statement into its tasks and their formulas, the Check of the work on a task, and the tutor's words
// on it beyond the Check. A case of the first two is the crop of one task of one of seven kinds, or
// of several tasks framed together, with the truth of each task by construction — the formula, the
// key, what the learner writes and the verdict it comes to —, and its pictures are made from it when
// a run asks them: the statement printed in a font and photographed by code, and on it the learner's
// ink by synth's hand. The set is one file and no folder of samples; a folder of the cases the debug
// mode exported holds its pictures instead.
package paperset

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"os"
	"slices"
	"strings"

	paperv1 "github.com/altnovatrail/spec/contracts/novatrail/paper/v1"

	"github.com/altnovatrail/tutor/internal/checking"
	"github.com/altnovatrail/tutor/internal/page"
	"github.com/altnovatrail/tutor/internal/sample"
)

// The kinds of a case: an expression and an equation, which are formulas; a word problem with a
// number for its answer, a choice among printed options, and two printed numbers of which to tell the
// larger, whose answer the page prints, no formula; an expression of stacked fractions; an open
// task, a drawing, which has no one answer and so no key; a crop of several tasks framed together,
// each with an answer of its own and a key of its own; and a case the debug mode exported whose truth
// names no key, so no kind of these.
const (
	KindExpression = "expression"
	KindEquation   = "equation"
	KindWord       = "word"
	KindChoice     = "choice"
	KindCompare    = "compare"
	KindFraction   = "fraction"
	KindOpen       = "open"
	KindSeveral    = "several"
	KindExported   = "exported"
)

// Kinds are the kinds of a case, in the order the generator makes them.
var Kinds = []string{KindExpression, KindEquation, KindWord, KindChoice, KindCompare, KindFraction, KindOpen, KindSeveral}

// The outcomes a task's work comes to: the verdicts by the key; no answer for a task with no work; and
// of an exported case, unchecked for a task with no key, and so far correct for work with no answer
// and no mistake.
const (
	OutcomeCorrect      = "correct"
	OutcomeNotYet       = "not_yet"
	OutcomeUnreadable   = "unreadable"
	OutcomeNoAnswer     = "no_answer"
	OutcomeUnchecked    = "unchecked"
	OutcomeSoFarCorrect = "so_far_correct"
)

// Set is the file of the set: what it is, the seed it was made from, and its cases, numbered from 1.
type Set struct {
	Description string `json:"description"`
	Seed        uint64 `json:"seed"`
	Cases       []Case `json:"cases"`
}

// Case is a crop of the set: its number, its part of the measurement, its kind, the
// language of its page, the lines of its statement as printed — of several tasks, the instruction
// above them, a crop of its own —, and its tasks, one, or each
// of several from 2 to 20, in the order of the page.
type Case struct {
	Number    int      `json:"number"`
	Part      string   `json:"part"`
	Kind      string   `json:"kind"`
	Lang      string   `json:"lang,omitempty"`
	Statement []string `json:"statement"`
	Tasks     []Task   `json:"tasks"`
	// pictures are those of a case the debug mode exported, which no code draws.
	pictures *Pictures
}

// Task is a task of a case: its statement as the reading of the statement gives it, the formula it
// gives — empty for no formula —, the key — none for an open task —, the line the learner writes
// under it — empty for none, several lines for several answers —, the value a reader who is always
// right reads in it, or none, the verdict it comes to by the key, and why work is unreadable
// (checking's reasons): illegible, its line written over by others, or several final answers. Of several tasks, the statement is printed on its line too.
type Task struct {
	Statement string `json:"statement"`
	Formula   string `json:"formula"`
	Key       *Key   `json:"key"`
	Work      string `json:"work"`
	Read      string `json:"read"`
	Outcome   string `json:"outcome"`
	Reason    string `json:"reason,omitempty"`
}

// maxTasks is the most tasks of a case, as of a crop.
const maxTasks = 20

// Key is a case's key as the file writes it: a number with its units and the letter of its
// unknown, or a choice with its options and the right one.
type Key struct {
	Number  string   `json:"number,omitempty"`
	Units   []string `json:"units,omitempty"`
	Unknown string   `json:"unknown,omitempty"`
	Options []string `json:"options,omitempty"`
	Choice  string   `json:"choice,omitempty"`
}

// Answer is the key as the contract's Answer, or nil for none.
func (k *Key) Answer() *paperv1.Answer {
	switch {
	case k == nil:
		return nil
	case k.Choice != "":
		return &paperv1.Answer{Kind: &paperv1.Answer_Choice{Choice: &paperv1.Choice{Options: slices.Clone(k.Options), Key: k.Choice}}}
	}
	return &paperv1.Answer{Kind: &paperv1.Answer_Number{Number: &paperv1.Number{Value: k.Number, Units: slices.Clone(k.Units), Unknown: k.Unknown}}}
}

// Read reads the file of a set strictly, or a folder of the cases the debug mode exported (exported):
// no field it does not name, the cases numbered from 1 in order, each of a known kind, part and
// outcome, in a known language with a
// statement the font prints, or the pictures of an exported case; one task, or of several tasks from
// 2 to 20; each task of a case drawn by code with a statement, a key exactly when it is not
// open, a formula exactly of a formula's kind, work exactly when it is answered, a value read exactly
// when it can be, and a reason exactly when it cannot. An exported case's truth is the developer's, which
// may name no statement and no key.
func Read(path string) (*Set, error) {
	var s Set
	if info, err := os.Stat(path); err != nil {
		return nil, err
	} else if info.IsDir() {
		e, err := exported(path)
		if err != nil {
			return nil, err
		}
		s = *e
	} else {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		dec := json.NewDecoder(bytes.NewReader(data))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&s); err != nil {
			return nil, fmt.Errorf("%s: not a set of paper: %w", path, err)
		}
	}
	if len(s.Cases) == 0 {
		return nil, fmt.Errorf("%s: a set of paper with no case", path)
	}
	for i, c := range s.Cases {
		var problems []string
		if c.Number != i+1 {
			problems = append(problems, fmt.Sprintf("the number is %d", c.Number))
		}
		if exported := c.pictures != nil; !slices.Contains(Kinds, c.Kind) && (!exported || c.Kind != KindExported) {
			problems = append(problems, fmt.Sprintf("the kind %q is none of the set's", c.Kind))
		}
		if c.Part != sample.PartDev && c.Part != sample.PartTest {
			problems = append(problems, fmt.Sprintf("the part %q is neither dev nor test", c.Part))
		}
		if c.pictures == nil && (len(c.Statement) == 0 || !page.Prints(strings.Join(c.Statement, "")) || c.Lang != "en" && c.Lang != "ru") {
			problems = append(problems, "it has no language, no statement or a sign the font lacks")
		}
		if several := c.Kind == KindSeveral; len(c.Tasks) == 0 || len(c.Tasks) > maxTasks || several != (len(c.Tasks) > 1) {
			problems = append(problems, fmt.Sprintf("it has %d tasks, and only several tasks have more than one, at most %d", len(c.Tasks), maxTasks))
		}
		for j, t := range c.Tasks {
			var of []string
			outcomes := []string{OutcomeCorrect, OutcomeNotYet, OutcomeUnreadable, OutcomeNoAnswer}
			if c.pictures != nil {
				outcomes = []string{OutcomeCorrect, OutcomeNotYet, OutcomeUnreadable, OutcomeUnchecked, OutcomeSoFarCorrect}
			}
			if !slices.Contains(outcomes, t.Outcome) {
				of = append(of, fmt.Sprintf("the outcome %q is none of the set's", t.Outcome))
			}
			if c.pictures != nil {
				if len(of) > 0 {
					problems = append(problems, fmt.Sprintf("task %d: %s", j+1, strings.Join(of, ", ")))
				}
				continue
			}
			if t.Statement == "" || !page.Prints(t.Statement) {
				of = append(of, "it has no statement or a sign the font lacks")
			}
			if (t.Work == "") != (t.Outcome == OutcomeNoAnswer) || (t.Read == "") != (t.Outcome == OutcomeNoAnswer || t.Outcome == OutcomeUnreadable) {
				of = append(of, "it has work exactly when it is answered, and a value read exactly when it can be")
			}
			if reasoned := t.Reason == checking.ReasonIllegible || t.Reason == checking.ReasonSeveralFinalAnswers; reasoned != (t.Outcome == OutcomeUnreadable) || !reasoned && t.Reason != "" {
				of = append(of, "it has a reason exactly when it is unreadable")
			}
			if (t.Key == nil) != (c.Kind == KindOpen) {
				of = append(of, "it has a key exactly when it is not open")
			}
			if (t.Formula != "") != slices.Contains([]string{KindExpression, KindEquation, KindFraction, KindSeveral}, c.Kind) {
				of = append(of, "it has a formula exactly when it is an expression or an equation")
			}
			if len(of) > 0 {
				problems = append(problems, fmt.Sprintf("task %d: %s", j+1, strings.Join(of, ", ")))
			}
		}
		if len(problems) > 0 {
			return nil, fmt.Errorf("%s: case %d: %s", path, i+1, strings.Join(problems, "; "))
		}
	}
	return &s, nil
}

// Of are the cases of a part, dev or test, or all of them for all.
func (s *Set) Of(part string) []Case {
	if part == "all" {
		return s.Cases
	}
	var out []Case
	for _, c := range s.Cases {
		if c.Part == part {
			out = append(out, c)
		}
	}
	return out
}

// The crop of a case as it is printed, in pixels.
const (
	size   = 30
	margin = 30
	// besideGap is how far the learner's line starts from the print it stands beside, and digit the
	// height of its digits.
	besideGap = 40
	digit     = 34
)

// Pictures are what a run shows of a case: the photo of the task's crop, the statement alone; the
// work, the same crop with the learner's line at each task, a PNG; and the crop of the instruction
// above the frame, or none.
type Pictures struct {
	Statement, Work, Instruction []byte
	// ink is where the learner's line of each task lies on the work, in thousandths of it, left, top,
	// right and bottom; none for a task with no work and of an exported case.
	ink []*[4]float64
	// width and height are the size of a work code draws, in pixels.
	width, height int
}

// beside is whether the learner's line of a kind stands beside the print rather than below it.
func beside(kind string) bool {
	return kind == KindExpression || kind == KindFraction || kind == KindSeveral
}

// Draw draws a case's pictures from the set's seed: the statement printed and photographed — of
// several tasks, each on its line, with the instruction above them on a photo of its own —, and the
// work, the same photo with the learner's ink at each task.
func Draw(c Case, seed uint64) (*Pictures, error) {
	if c.pictures != nil {
		return c.pictures, nil
	}
	seed += uint64(c.Number) * 100
	fail := func(err error) (*Pictures, error) { return nil, fmt.Errorf("case %d: %w", c.Number, err) }
	type line struct {
		text string
		task int
	}
	var lines []line
	if c.Kind == KindSeveral {
		for i, t := range c.Tasks {
			lines = append(lines, line{t.Statement, i})
		}
	} else {
		for i, text := range c.Statement {
			at := -1
			if i == len(c.Statement)-1 {
				at = 0
			}
			lines = append(lines, line{text, at})
		}
	}
	// The writing comes first: the crop has the room it takes.
	inks := make([][]*page.Written, len(c.Tasks))
	inkWidth, inkHeight := make([]int, len(c.Tasks)), make([]int, len(c.Tasks))
	for i, t := range c.Tasks {
		if t.Work == "" {
			continue
		}
		var err error
		if inks[i], err = writing(t, seed+uint64(i)*10); err != nil {
			return fail(err)
		}
		for _, w := range inks[i] {
			wide, high := w.Size()
			inkWidth[i], inkHeight[i] = max(inkWidth[i], wide), max(inkHeight[i], high)
		}
	}
	width, height := 0, margin
	at := make([]image.Point, len(c.Tasks))
	tops := make([]int, len(lines))
	for i, l := range lines {
		wide, high := page.Width(l.text, size, false), page.LineHeight(l.text, size)
		tops[i] = height
		width = max(width, wide)
		if l.task >= 0 && beside(c.Kind) {
			row := max(high, inkHeight[l.task])
			tops[i] += (row - high) / 2
			at[l.task] = image.Pt(margin+wide+besideGap, height+(row-inkHeight[l.task])/2)
			width, high = max(width, wide+besideGap+inkWidth[l.task]), row
		} else if l.task >= 0 {
			at[l.task] = image.Pt(margin+besideGap, height+high+margin/2)
			width, high = max(width, besideGap+inkWidth[l.task]), high+margin+inkHeight[l.task]
		}
		height += high
	}
	printed := page.New(width+2*margin, height+margin)
	for i, l := range lines {
		printed.Print(l.text, margin, tops[i], size, false)
	}
	p := &Pictures{ink: make([]*[4]float64, len(c.Tasks))}
	var err error
	if p.Statement, err = printed.Photo(0, seed); err != nil {
		return fail(err)
	}
	if c.Kind == KindSeveral {
		above := page.New(page.Width(c.Statement[0], size, true)+2*margin, page.LineHeight(c.Statement[0], size)+margin)
		above.Print(c.Statement[0], margin, margin/2, size, true)
		if p.Instruction, err = above.Photo(0, seed+1); err != nil {
			return fail(err)
		}
	}
	work, err := page.Of(p.Statement)
	if err != nil {
		return fail(err)
	}
	w, h := work.Size()
	p.width, p.height = w, h
	for i, of := range inks {
		for _, ink := range of {
			b := work.Put(ink, at[i].X, at[i].Y)
			p.ink[i] = &[4]float64{1000 * float64(b.Min.X) / float64(w), 1000 * float64(b.Min.Y) / float64(h), 1000 * float64(b.Max.X) / float64(w), 1000 * float64(b.Max.Y) / float64(h)}
		}
	}
	if p.Work, err = work.PNG(); err != nil {
		return fail(err)
	}
	return p, nil
}

// over are the lines written over an illegible answer, so that none of them can be read.
var over = []string{"86", "35", "492"}

// writing is a task's work as ink: its lines in one hand, and of an illegible one other numbers over
// them.
func writing(t Task, seed uint64) ([]*page.Written, error) {
	texts := [][]string{strings.Split(t.Work, "\n")}
	if t.Reason == checking.ReasonIllegible {
		for _, line := range over {
			texts = append(texts, []string{line})
		}
	}
	var out []*page.Written
	for i, lines := range texts {
		w, err := page.Write(lines, seed+uint64(i), digit)
		if err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, nil
}
