package served

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/altnovatrail/tutor"
	"github.com/altnovatrail/tutor/internal/runner"
	"github.com/altnovatrail/tutor/provider"
)

// Count is a count of events of a measure over what they could be of.
type Count struct {
	Events int `json:"events"`
	Of     int `json:"of"`
}

// Share is the share of events, 0 of none.
func (c Count) Share() float64 { return float64(c.Events) / float64(max(c.Of, 1)) }

// Add is the count with another added.
func (c Count) Add(o Count) Count { return Count{c.Events + o.Events, c.Of + o.Of} }

// String is the count in words.
func (c Count) String() string { return fmt.Sprintf("%d of %d", c.Events, c.Of) }

// Measure is what a run counts of its answers: its name in the log, what an event of it is in words,
// and the most share of events the rule of admission lets the cascade have, or Told for a measure
// the report tells and no rule reads.
type Measure struct {
	Name, What string
	Most       float64
	Told       bool
}

// failed is the measure every kind has: a call that failed or answered off the schema by every model
// asked. The rule lets the cascade fail none.
var failed = Measure{Name: "failed", What: "calls that failed"}

// Kind is a kind of call as a run of the library asks it: its name in the log, the library's call,
// the fingerprint and the version of its prompt, and what a run of it counts, in the report's order.
type Kind struct {
	Name     string
	Call     tutor.Call
	Prompt   string
	Version  int
	Measures []Measure
}

// Case is a case of a set as a run asks it: its number and kind; the record of it, which the log
// keeps; what is asked of the library, with the answer that is always right; and the score of what
// the library gave, by the names of the kind's measures, computed from it and the case alone.
type Case struct {
	Number int
	Kind   string
	Item   any
	Ask    Ask
	Score  func(result json.RawMessage) (map[string]Count, error)
}

// File is the set a run asks: its file, by its name and SHA-256, its seed and the part asked.
type File struct {
	Name, SHA256, Part string
	Seed               uint64
}

// The records of a run's log, a JSON object a line, each with its kind: the run first, then each
// case, each call, and the end, which is the runner's (runner.End).
type (
	// RunRecord tells the run: its kind of call, its set by its file, SHA-256 and seed, the part, its
	// configurations with their models and its repeats, its cap and estimate, whether the stub answers
	// it, the fingerprint and the version of its prompt, and the versions of the build that ran it.
	RunRecord struct {
		Kind          string          `json:"kind"`
		CallKind      string          `json:"call_kind"`
		Time          time.Time       `json:"time"`
		Part          string          `json:"part"`
		File          string          `json:"file"`
		SHA256        string          `json:"sha256"`
		Seed          uint64          `json:"seed"`
		Configs       []Record        `json:"configs"`
		Repeats       int             `json:"repeats"`
		MaxUSD        float64         `json:"max_usd"`
		Estimate      runner.Estimate `json:"estimate"`
		Stub          bool            `json:"stub,omitempty"`
		Prompt        string          `json:"prompt"`
		PromptVersion int             `json:"prompt_version"`
		Runner        string          `json:"runner,omitempty"`
		ModuleKit     string          `json:"module_kit,omitempty"`
	}
	// CaseRecord tells a case of the run, as the set writes it.
	CaseRecord struct {
		Kind     string `json:"kind"`
		Number   int    `json:"number"`
		CaseKind string `json:"case_kind"`
		Case     any    `json:"case"`
	}
	// CallRecord tells a call: its case, configuration and repeat; what the library gave with the
	// answer of every model asked (Answer), the failure if it failed, what the program counts in it,
	// by the names of the kind's measures, and what it took.
	CallRecord struct {
		Kind     string           `json:"kind"`
		Case     int              `json:"case"`
		CaseKind string           `json:"case_kind"`
		Config   string           `json:"config"`
		Repeat   int              `json:"repeat"`
		NotAsked bool             `json:"not_asked,omitempty"`
		Answer   string           `json:"answer,omitempty"`
		Error    string           `json:"error,omitempty"`
		Counts   map[string]Count `json:"counts,omitempty"`
		runner.Usage
	}
)

// step is a call of a run on the runner.
type step struct {
	lib             *Library
	ask             Ask
	kase            *Case
	rec             CallRecord
	expected, worst float64
}

// Plan plans a run of a kind of call over the cases of a set, by the configurations, repeated:
// repeat by repeat, case by case, configuration by configuration, so that a run cut short has the
// same repeats of every case.
func Plan(l *Library, k Kind, f File, cases []Case, configs []Config, repeats int) (*runner.Run, error) {
	switch {
	case repeats < 1:
		return nil, fmt.Errorf("%s: %d repeats", k.Name, repeats)
	case len(cases) == 0:
		return nil, fmt.Errorf("%s: no case of the part %s", k.Name, f.Part)
	case len(configs) == 0:
		return nil, fmt.Errorf("%s: no configuration to ask", k.Name)
	}
	r := &runner.Run{}
	var records []Record
	type price struct{ expected, worst float64 }
	prices := make([]price, len(configs))
	for i, c := range configs {
		rec, err := l.Record(k.Call, c)
		if err != nil {
			return nil, err
		}
		records = append(records, rec)
		if prices[i].expected, prices[i].worst, err = l.Price(k.Call, c); err != nil {
			return nil, err
		}
	}
	for _, c := range cases {
		r.Items = append(r.Items, CaseRecord{Kind: "case", Number: c.Number, CaseKind: c.Kind, Case: c.Item})
	}
	r.Record = func(h runner.Head) any {
		return RunRecord{Kind: "run", CallKind: k.Name, Time: h.Time, Part: f.Part, File: f.Name, SHA256: f.SHA256, Seed: f.Seed, Configs: records, Repeats: repeats,
			MaxUSD: h.MaxUSD, Estimate: h.Estimate, Stub: h.Stub, Prompt: k.Prompt, PromptVersion: k.Version, Runner: h.Runner, ModuleKit: h.ModuleKit}
	}
	for rep := 1; rep <= repeats; rep++ {
		for i := range cases {
			for j, c := range configs {
				s := &step{lib: l, ask: cases[i].Ask, kase: &cases[i], expected: prices[j].expected, worst: prices[j].worst,
					rec: CallRecord{Kind: "call", Case: cases[i].Number, CaseKind: cases[i].Kind, Config: c.Name, Repeat: rep}}
				s.ask.Call, s.ask.Config = k.Call, c
				r.Steps = append(r.Steps, runner.Step{Call: s})
			}
		}
	}
	return r, nil
}

// Price is what the library expects the call to cost, and its most.
func (s *step) Price() (expected, worst float64) { return s.expected, s.worst }

// Do makes the call by the library.
func (s *step) Do(ctx context.Context, ask runner.Asker) (runner.Outcome, error) {
	return s.lib.Do(ctx, ask, s.ask)
}

// Request is none: the library builds the requests of its call.
func (s *step) Request() (provider.Request, error) { return provider.Request{}, nil }

// Right is none of the step's own: the stub answers each request of the library (Ask.Right).
func (s *step) Right() (string, error) {
	return "", errors.New("served: a call of the library has no one answer")
}

// Record is the call's record: what the library gave, and the counts of it. A result the score does
// not read fails the call.
func (s *step) Record(o runner.Outcome) any {
	rec := s.rec
	rec.NotAsked, rec.Answer, rec.Error, rec.Usage = o.NotAsked, o.Answer, o.Error, o.Usage
	if o.NotAsked || o.Error != "" {
		return rec
	}
	var a Answer
	err := json.Unmarshal([]byte(o.Answer), &a)
	if err == nil {
		rec.Counts, err = s.kase.Score(a.Result)
	}
	if err != nil {
		rec.Counts, rec.Error = nil, err.Error()
	}
	return rec
}

// Log is a run's log read back: the run, its cases, its calls in the order they were made, and how
// the run ended, or nil when the log stops before the end.
type Log = runner.Records[RunRecord, CaseRecord, CallRecord]

// ReadLog reads the log of a run of a kind of call back. A log of another kind is refused.
func ReadLog(r io.Reader, kind string) (*Log, error) {
	return runner.ReadItems[RunRecord, CaseRecord, CallRecord](r, kind, "call of the library "+kind, "case")
}
