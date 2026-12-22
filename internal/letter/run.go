package letter

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/altnovatrail/tutor/internal/hint"
	"github.com/altnovatrail/tutor/internal/runner"
	"github.com/altnovatrail/tutor/provider"
)

// CallKind is the kind of call of the letter, as its log tells it (runner.CallKind).
const CallKind = "letter"

// The tokens a call is expected to take, for the estimate: the input about a token for every
// three bytes of the instructions and the text, and the output by the model — three paragraphs of
// pieces and the books in JSON, about 700 tokens, with the model's thinking beside —, outputOf any
// other. inputBudget is a generous count of the input, for the worst case: the bound of the text the
// library sends and the instructions.
const (
	bytesPerToken = 3
	outputOf      = 2000
	inputBudget   = 12000
)

// outputs are the output tokens a call is expected to take by the model.
var outputs = map[string]int64{"claude-haiku-5-5": 2000, "claude-sonnet-5-5": 1400, "claude-opus-5-5": 1200}

// Call is one call of a run: the case by its ID, its style and language, the tutor by its name and
// the repeat, from 1.
type Call struct {
	Case   string `json:"case"`
	Style  Style  `json:"style"`
	Lang   string `json:"lang"`
	Tutor  string `json:"tutor"`
	Repeat int    `json:"repeat"`
}

// step is a call of the letter on the runner, with its case.
type step struct {
	Call
	kase *Case
}

// Request is the request of the case, as the library asks it (RequestOf).
func (s *step) Request() (provider.Request, error) { return RequestOf(s.kase.Prompt) }

// Right is the answer of the model that is always right: a letter of the stub (stubOf).
func (s *step) Right() (string, error) {
	data, err := json.Marshal(stubOf(s.kase))
	return string(data), err
}

// stubAnswer is an answer as the schema has it.
type stubAnswer struct {
	Best   []Piece  `json:"best"`
	Hard   []Piece  `json:"hard"`
	Advice []Piece  `json:"advice"`
	Books  []Choice `json:"books"`
	Skill  string   `json:"hard_skill"`
}

// stubWords are the words of the stub's letter in each language, which keep its form.
var stubWords = map[string][5]string{
	"en": {" goes best: %d of %d tasks right at the first try.", " is where it is hardest: %d of %d tasks needed a hint.", "Nothing stands out as hard in these 28 days.",
		"A few tasks of the hardest skill each week help most.", "Short puzzles on this skill."},
	"ru": {" — лучше всего: %d из %d задач решены с первой попытки.", " — труднее всего: в %d из %d задач понадобилась подсказка.", "Ничего трудного за эти 28 дней не видно.",
		"Больше всего помогут несколько задач на самый трудный навык каждую неделю.", "Короткие задачи на этот навык."},
}

// stubOf is the letter of the model that is always right: the skill with the most tasks right at
// the first try first, the hardest skill by its hints, one piece of advice, and the first fitting
// book, with no word of the closed lists.
func stubOf(k *Case) stubAnswer {
	p, w := k.Prompt, stubWords[lang(k.Prompt.Language)]
	best := p.Skills[0]
	for _, s := range p.Skills {
		if s.FirstTry > best.FirstTry {
			best = s
		}
	}
	a := stubAnswer{Best: []Piece{{KindSkill, best.ID}, {KindText, fmt.Sprintf(w[0], best.FirstTry, best.Answered)}},
		Hard: []Piece{{KindText, w[2]}}, Advice: []Piece{{KindText, w[3]}}, Books: []Choice{}, Skill: p.Hard}
	for _, s := range p.Skills {
		if s.ID == p.Hard {
			a.Hard = []Piece{{KindSkill, s.ID}, {KindText, fmt.Sprintf(w[1], s.Hinted, s.Answered)}}
		}
	}
	if len(k.Fit) > 0 {
		a.Books = append(a.Books, Choice{Number: k.Fit[0], Why: w[4]})
	}
	return a
}

// The causes for which the reader reads no letter: the call failed or its answer is off the schema,
// or the letter breaks its form (Check). api then keeps the last letter.
const (
	WithheldFailed = "failed"
	WithheldForm   = "form"
)

// Record is the call's record: the answer as the model gave it; what the letter breaks of its form,
// as the library checks it before it gives the letter back (Check); and what its reader reads — the
// letter with its names written in, or none and why. An answer off the schema is a failure of the
// call, logged with the reader's error. A call not asked has none.
func (s *step) Record(o runner.Outcome) any {
	rec := CallRecord{Kind: "call", Call: s.Call, NotAsked: o.NotAsked, Answer: o.Answer, Error: o.Error, Usage: o.Usage}
	if o.NotAsked {
		return rec
	}
	if o.Error != "" {
		rec.Withheld = WithheldFailed
		return rec
	}
	a, err := Read(o.Answer)
	if err != nil {
		rec.Error, rec.Withheld = err.Error(), WithheldFailed
		return rec
	}
	l, breaches := Check(a, s.kase.Prompt)
	if rec.Form = breaches; len(breaches) > 0 {
		rec.Withheld = WithheldForm
		return rec
	}
	rec.Shown = &l
	return rec
}

// Set is the set a run asks: the file of its cases, by its name and SHA-256, and the cases.
type Set struct {
	File, SHA256 string
	Cases        *Cases
}

// New plans a run of the letter over the cases of a set by the tutors, repeated: repeat by repeat,
// case by case, tutor by tutor, so that a run cut short has the same repeats of every case.
func New(cs *Set, tutors []runner.Config, repeats int) (*runner.Run, error) {
	switch {
	case repeats < 1:
		return nil, fmt.Errorf("letter: %d repeats", repeats)
	case cs == nil || cs.Cases == nil || len(cs.Cases.Cases) == 0:
		return nil, ErrNoCase
	case len(tutors) == 0:
		return nil, fmt.Errorf("letter: no tutor to ask")
	}
	if err := cs.Cases.Check(); err != nil {
		return nil, err
	}
	var records []hint.TutorRecord
	for _, tu := range tutors {
		records = append(records, hint.TutorRecord{Name: tu.Name, Model: tu.Model.ID, Effort: tu.Effort, NoThinking: tu.NoThinking, InputUSD: tu.Model.Input, OutputUSD: tu.Model.Output})
	}
	r := &runner.Run{}
	r.Record = func(h runner.Head) any {
		return RunRecord{Kind: "run", CallKind: CallKind, Time: h.Time, Tutors: records, Repeats: repeats, MaxUSD: h.MaxUSD, Estimate: h.Estimate, Stub: h.Stub,
			Prompt: Fingerprint(), PromptVersion: Version, CasesFile: cs.File, CasesSHA256: cs.SHA256, Seed: cs.Cases.Seed, Cases: cs.Cases.Cases}
	}
	for rep := 1; rep <= repeats; rep++ {
		for i := range cs.Cases.Cases {
			k := &cs.Cases.Cases[i]
			req, err := RequestOf(k.Prompt)
			if err != nil {
				return nil, fmt.Errorf("letter: case %s: %w", k.ID, err)
			}
			in := int64(len(req.Instructions)+len(req.Text)+len(schemaProperties)) / bytesPerToken
			for _, tu := range tutors {
				out, ok := outputs[tu.Model.ID]
				if !ok {
					out = outputOf
				}
				c := Call{Case: k.ID, Style: k.Style, Lang: lang(k.Prompt.Language), Tutor: tu.Name, Repeat: rep}
				r.Steps = append(r.Steps, runner.Step{Config: tu, In: in, Out: out, WorstIn: inputBudget, Call: &step{Call: c, kase: k}})
			}
		}
	}
	return r, nil
}

// The records of a run's log, a JSON object a line, each with its kind: the run first, then each
// call, and the end, which is the runner's (runner.End). The run's record tells the kind of call,
// letter, so that a command tells its log from the others.
type (
	// RunRecord tells the run: its tutors and repeats, its cap and estimate, the fingerprint and the
	// version of its prompt, and the file of its cases, by its name and SHA-256, with their seed and
	// the cases themselves, which the judge reads the letters against.
	RunRecord struct {
		Kind          string             `json:"kind"`
		CallKind      string             `json:"call_kind"`
		Time          time.Time          `json:"time"`
		Tutors        []hint.TutorRecord `json:"tutors"`
		Repeats       int                `json:"repeats"`
		MaxUSD        float64            `json:"max_usd"`
		Estimate      runner.Estimate    `json:"estimate"`
		Stub          bool               `json:"stub,omitempty"`
		Prompt        string             `json:"prompt"`
		PromptVersion int                `json:"prompt_version"`
		CasesFile     string             `json:"cases_file"`
		CasesSHA256   string             `json:"cases_sha256"`
		Seed          uint64             `json:"seed"`
		Cases         []Case             `json:"cases"`
	}
	// CallRecord tells a call: the answer as the model gave it, the failure if it failed, and what it
	// took; what the letter breaks of its form, why its reader reads none, if so, and the letter the
	// reader reads. A call whose request could not be built was not asked, and says so.
	CallRecord struct {
		Kind string `json:"kind"`
		Call
		NotAsked bool     `json:"not_asked,omitempty"`
		Answer   string   `json:"answer,omitempty"`
		Error    string   `json:"error,omitempty"`
		Form     []string `json:"form,omitempty"`
		Withheld string   `json:"withheld,omitempty"`
		Shown    *Letter  `json:"shown,omitempty"`
		runner.Usage
	}
)

// Came is whether the call's letter came: it was asked and gave an answer on the schema.
func (c *CallRecord) Came() bool { return !c.NotAsked && c.Error == "" }

// Log is a run's log read back: the run, its calls in the order they were made, and how the run
// ended, or nil when the log stops before the end. A run of the letter has no sheets.
type Log = runner.Records[RunRecord, struct{}, CallRecord]

// ReadLog reads the log of a run of the letter back, as runner.ReadRecords reads a log.
func ReadLog(r io.Reader) (*Log, error) {
	return runner.ReadRecords[RunRecord, struct{}, CallRecord](r, CallKind, "letter")
}

// Text is a letter as its reader reads it, for the judge: each paragraph by its name, its names
// written in, and the books it offers, each with why, or none.
func Text(l *Letter) string {
	var b strings.Builder
	for i, para := range l.Paragraphs {
		fmt.Fprintf(&b, "%s: ", Paragraphs[i])
		for _, n := range para {
			b.WriteString(n.Text)
		}
		b.WriteString("\n")
	}
	if len(l.Books) == 0 {
		b.WriteString("Books offered: none.\n")
		return b.String()
	}
	b.WriteString("Books offered:\n")
	for _, o := range l.Books {
		fmt.Fprintf(&b, "- %q, by %s: %s\n", o.Book.Title, o.Book.Author, o.Why)
	}
	return b.String()
}
