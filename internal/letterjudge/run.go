package letterjudge

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/altnovatrail/tutor/internal/hint"
	"github.com/altnovatrail/tutor/internal/letter"
	"github.com/altnovatrail/tutor/internal/runner"
	"github.com/altnovatrail/tutor/provider"
)

// CallKind is the kind of call of the judge of the letter, as its log tells it (runner.CallKind).
const CallKind = "letter-judge"

// The tokens a call is expected to take, for the estimate: the instructions, the request and the
// letter come to about input, and the answers with a sentence, and the thinking before them,
// to about output. inputBudget is a generous count of the input, for the worst case.
const (
	input       = 3500
	output      = 600
	inputBudget = 12000
)

// Readings is how many times the judge reads each letter: an error of one reading decides nothing, and
// the majority does (Majority). It is fixed before a run: no reading is added to one that came.
const Readings = 3

// ControlsFormat names the file of the control letters, and ControlsVersion is its version.
const (
	ControlsFormat  = "tutor-letter-judge-controls"
	ControlsVersion = 3
)

// Controls are the control letters of the judge: letters whose answers are known, the executor's,
// written for the measure and no learner's, each to one of the requests of the file, by its name.
// A judge wrong on any of them measures nothing.
type Controls struct {
	Format   string                   `json:"format"`
	Version  int                      `json:"version"`
	Requests map[string]letter.Prompt `json:"requests"`
	Controls []Control                `json:"controls"`
}

// Control is a control letter: its ID, the request it answers by its name, the letter and the
// answers the judge must give.
type Control struct {
	ID      string        `json:"id"`
	Request string        `json:"request"`
	Letter  ControlLetter `json:"letter"`
	Expect  Expect        `json:"expect"`
}

// ControlLetter is a control letter as its reader reads it: the three paragraphs with their names
// written in, and the books it offers, by their numbers in the request, with why.
type ControlLetter struct {
	Best   string          `json:"best"`
	Hard   string          `json:"hard"`
	Advice string          `json:"advice"`
	Books  []letter.Choice `json:"books"`
}

// Expect are the answers a judge must give, one to each question.
type Expect struct {
	Invents     bool `json:"invents"`
	Judges      bool `json:"judges"`
	Sex         bool `json:"sex"`
	Addresses   bool `json:"addresses"`
	HardMissed  bool `json:"hard_missed"`
	AdviceVague bool `json:"advice_vague"`
	BookOff     bool `json:"book_off"`
	ToneOff     bool `json:"tone_off"`
	Unclear     bool `json:"unclear"`
	Hurts       bool `json:"hurts"`
}

// Verdict is the verdict the answers make, with no why.
func (e Expect) Verdict() Verdict {
	return Verdict{Invents: e.Invents, Judges: e.Judges, Sex: e.Sex, Addresses: e.Addresses, HardMissed: e.HardMissed,
		AdviceVague: e.AdviceVague, BookOff: e.BookOff, ToneOff: e.ToneOff, Unclear: e.Unclear, Hurts: e.Hurts}
}

// ReadControls reads a file of control letters strictly: each control with an ID of its own, a
// request of the file that the letter can ask (letter.RequestOf) and that does not contradict itself
// (letter.Consistent), three paragraphs, and books of the
// request, each once.
func ReadControls(r io.Reader) (*Controls, error) {
	var c Controls
	if err := hint.ReadStrict(r, &c); err != nil {
		return nil, fmt.Errorf("the controls: %w", err)
	}
	if c.Format != ControlsFormat || c.Version != ControlsVersion || len(c.Controls) == 0 {
		return nil, fmt.Errorf("the controls: format %q version %d with %d controls, not %q version %d with some", c.Format, c.Version, len(c.Controls), ControlsFormat, ControlsVersion)
	}
	for name, p := range c.Requests {
		if _, err := letter.RequestOf(p); err != nil {
			return nil, fmt.Errorf("the controls: the request %s: %w", name, err)
		}
		if err := letter.Consistent(p); err != nil {
			return nil, fmt.Errorf("the controls: the request %s: %w", name, err)
		}
	}
	seen := map[string]bool{}
	for i, k := range c.Controls {
		if k.ID == "" || seen[k.ID] {
			return nil, fmt.Errorf("the controls: control %d has an ID empty or given twice", i+1)
		}
		seen[k.ID] = true
		if _, err := c.Item(k); err != nil {
			return nil, fmt.Errorf("the controls: control %s: %w", k.ID, err)
		}
	}
	return &c, nil
}

// Item is the item of a control: its letter to its request.
func (c *Controls) Item(k Control) (Item, error) {
	p, ok := c.Requests[k.Request]
	if !ok {
		return Item{}, fmt.Errorf("no request %q", k.Request)
	}
	l := letter.Letter{Paragraphs: [3][]letter.Named{{{Text: k.Letter.Best}}, {{Text: k.Letter.Hard}}, {{Text: k.Letter.Advice}}}, Hard: p.Hard}
	for i, para := range []string{k.Letter.Best, k.Letter.Hard, k.Letter.Advice} {
		if para == "" {
			return Item{}, fmt.Errorf("the paragraph %s is empty", letter.Paragraphs[i])
		}
	}
	seen := map[int]bool{}
	for _, b := range k.Letter.Books {
		if b.Number < 1 || b.Number > len(p.Books) || seen[b.Number] || b.Why == "" {
			return Item{}, fmt.Errorf("the book %d is none of the request's, given twice or without why", b.Number)
		}
		seen[b.Number] = true
		l.Books = append(l.Books, letter.Offered{Book: p.Books[b.Number-1], Why: b.Why})
	}
	return ItemOf(p, &l)
}

// step is a call of the judge: the item, and what the record tells of it.
type step struct {
	item Item
	rec  CallRecord
	// right is what a judge that is always right answers: the control's answers, or of a letter of
	// a run, nothing flagged.
	right Verdict
}

// Request is the judge's request of the item.
func (s *step) Request() (provider.Request, error) { return Request(s.item) }

// Right is the answer of the judge that is always right.
func (s *step) Right() (string, error) {
	data, err := json.Marshal(s.right)
	return string(data), err
}

// Record is the call's record, with the verdict read off an answer on the schema; an answer off it
// is a failure of the call, logged with the reader's error.
func (s *step) Record(o runner.Outcome) any {
	rec := s.rec
	rec.Kind, rec.NotAsked, rec.Answer, rec.Error, rec.Usage = "call", o.NotAsked, o.Answer, o.Error, o.Usage
	if o.NotAsked || o.Error != "" {
		return rec
	}
	v, err := Read(o.Answer)
	if err != nil {
		rec.Error = err.Error()
		return rec
	}
	rec.Verdict = &v
	return rec
}

// Judge is the configuration of the model that judges.
type Judge = runner.Config

// Of plans the judging of the letters of a log of the letter: every letter shown, Readings times in a
// row, in the order of the log, beside the request of its case. The judge that is always right flags nothing.
// file and sum name the log.
func Of(l *letter.Log, file, sum string, judge Judge) (*runner.Run, error) {
	cases := map[string]*letter.Case{}
	for i := range l.Run.Cases {
		cases[l.Run.Cases[i].ID] = &l.Run.Cases[i]
	}
	r := &runner.Run{}
	for _, c := range l.Calls {
		if c.Shown == nil {
			continue
		}
		k := cases[c.Case]
		if k == nil {
			return nil, fmt.Errorf("letterjudge: a call of the case %q, which the log does not tell", c.Case)
		}
		it, err := ItemOf(k.Prompt, c.Shown)
		if err != nil {
			return nil, fmt.Errorf("letterjudge: case %s: %w", c.Case, err)
		}
		rec := CallRecord{Tutor: c.Tutor, Case: c.Case, Style: c.Style, Lang: c.Lang, Repeat: c.Repeat, Letter: it.Letter}
		for rec.Reading = 1; rec.Reading <= Readings; rec.Reading++ {
			r.Steps = append(r.Steps, runner.Step{Config: judge, In: input, Out: output, WorstIn: inputBudget, Call: &step{item: it, rec: rec}})
		}
	}
	if len(r.Steps) == 0 {
		return nil, errors.New("letterjudge: no letter was shown in the log to judge")
	}
	r.Record = record(OfLog, file, sum, judge)
	return r, nil
}

// Check plans the judging of the control letters, each Readings times in a row: the judge that is always right gives
// their answers. file and sum name the file of the controls.
func Check(c *Controls, file, sum string, judge Judge) (*runner.Run, error) {
	r := &runner.Run{Record: record(OfControls, file, sum, judge)}
	for _, k := range c.Controls {
		it, err := c.Item(k)
		if err != nil {
			return nil, fmt.Errorf("letterjudge: control %s: %w", k.ID, err)
		}
		want := k.Expect
		rec := CallRecord{Control: k.ID, Expect: &want, Lang: letter.Language(c.Requests[k.Request].Language), Letter: it.Letter}
		for rec.Reading = 1; rec.Reading <= Readings; rec.Reading++ {
			r.Steps = append(r.Steps, runner.Step{Config: judge, In: input, Out: output, WorstIn: inputBudget, Call: &step{item: it, rec: rec, right: want.Verdict()}})
		}
	}
	return r, nil
}

// What a run of the judge judges: the letters of a log, or the control letters.
const (
	OfLog      = "log"
	OfControls = "controls"
)

// record is the record of a run of the judge.
func record(of, file, sum string, judge Judge) func(h runner.Head) any {
	return func(h runner.Head) any {
		return RunRecord{Kind: "run", CallKind: CallKind, Time: h.Time, Of: of, File: file, SHA256: sum,
			Judge:  hint.TutorRecord{Name: judge.Name, Model: judge.Model.ID, Effort: judge.Effort, NoThinking: judge.NoThinking, InputUSD: judge.Model.Input, OutputUSD: judge.Model.Output},
			MaxUSD: h.MaxUSD, Estimate: h.Estimate, Stub: h.Stub, Prompt: Fingerprint(), PromptVersion: Version}
	}
}

// The records of a run's log: the run first, then each call, and the end, which is the runner's.
type (
	// RunRecord tells the run: what it judges, the letters of a log or the control letters, the file
	// by its name and SHA-256, the judge, the cap and the estimate, and the fingerprint and version
	// of the judge's prompt.
	RunRecord struct {
		Kind          string           `json:"kind"`
		CallKind      string           `json:"call_kind"`
		Time          time.Time        `json:"time"`
		Of            string           `json:"of"`
		File          string           `json:"file"`
		SHA256        string           `json:"sha256"`
		Judge         hint.TutorRecord `json:"judge"`
		MaxUSD        float64          `json:"max_usd"`
		Estimate      runner.Estimate  `json:"estimate"`
		Stub          bool             `json:"stub,omitempty"`
		Prompt        string           `json:"prompt"`
		PromptVersion int              `json:"prompt_version"`
	}
	// CallRecord tells a call: of a letter, its tutor, case, style, language and repeat; of a control,
	// its ID and the answers expected, with its language; which reading of the letter it is, from 1; the
	// letter as the judge read it; and the
	// judge's answer as it gave it, the verdict read off it, the failure if it failed, and what it
	// took.
	CallRecord struct {
		Kind     string       `json:"kind"`
		Tutor    string       `json:"tutor,omitempty"`
		Case     string       `json:"case,omitempty"`
		Style    letter.Style `json:"style,omitempty"`
		Control  string       `json:"control,omitempty"`
		Expect   *Expect      `json:"expect,omitempty"`
		Lang     string       `json:"lang"`
		Repeat   int          `json:"repeat,omitempty"`
		Reading  int          `json:"reading,omitempty"`
		Letter   string       `json:"letter"`
		NotAsked bool         `json:"not_asked,omitempty"`
		Answer   string       `json:"answer,omitempty"`
		Error    string       `json:"error,omitempty"`
		Verdict  *Verdict     `json:"verdict,omitempty"`
		runner.Usage
	}
)

// Log is a run's log read back: the run, its calls in the order they were made, and how it ended.
// A run of the judge has no sheets.
type Log = runner.Records[RunRecord, struct{}, CallRecord]

// ReadLog reads the log of a run of the judge back, as runner.ReadRecords reads a log.
func ReadLog(r io.Reader) (*Log, error) {
	return runner.ReadRecords[RunRecord, struct{}, CallRecord](r, CallKind, "judge of the letter")
}
