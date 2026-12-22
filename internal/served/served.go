// Package served makes the calls of a run by the library itself, through its whole path: the choice
// of the models, the cascade, the requests, the reading of the answers and the program's checks. A
// run of it asks what a learner's call asks, so that a report on it says what the learner gets; the
// debug mode of the library names one model in place of the cascade, so that each model of it is
// measured alone too. The runner's asker answers each model, the stub's by the markup.
package served

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/altnovatrail/spec/types/admissionv0"

	"github.com/altnovatrail/tutor"
	"github.com/altnovatrail/tutor/admission"
	"github.com/altnovatrail/tutor/internal/runner"
	"github.com/altnovatrail/tutor/provider"
	"github.com/altnovatrail/tutor/provider/claude/catalog"
)

// Cascade is the name of the configuration that asks the models of the list, one after another, as
// the library does for a learner.
const Cascade = "cascade"

// Config is a configuration of a run of the library: the models of the list, Cascade, or one model of
// the runner's configurations alone.
type Config struct {
	Name string
	// one is the model asked alone, or nil for the models of the list.
	one *admission.Model
}

// Names are the names of the configurations: Cascade and those of the runner.
func Names() []string { return append([]string{Cascade}, runner.ConfigNames()...) }

// Configs are the configurations by their names, in the order given. A name of none, one given twice
// and no name are refused.
func Configs(names []string) ([]Config, error) {
	var out []Config
	for _, name := range names {
		if slices.ContainsFunc(out, func(c Config) bool { return c.Name == name }) {
			return nil, fmt.Errorf("the configuration %q is named twice", name)
		}
		if name == Cascade {
			out = append(out, Config{Name: name})
			continue
		}
		i := slices.IndexFunc(runner.Configs(), func(c runner.Config) bool { return c.Name == name })
		if i < 0 {
			return nil, fmt.Errorf("no configuration %q: give %s", name, strings.Join(Names(), ", "))
		}
		c := runner.Configs()[i]
		out = append(out, Config{Name: name, one: &admission.Model{Provider: "anthropic", ID: c.Model.ID, Effort: c.Effort, NoThinking: c.NoThinking}})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no configuration is named")
	}
	return out, nil
}

// Record is a configuration as the record of a run tells it: its name and the models it asks, in
// their order, each by its ID and effort.
type Record struct {
	Name   string   `json:"name"`
	Models []string `json:"models"`
}

// Attempt is one call of a model of a call of the library, in the order they were made: the model by
// its ID and effort, its answer as it gave it, what failed, and what it took.
type Attempt struct {
	Model  string `json:"model"`
	Answer string `json:"answer,omitempty"`
	Error  string `json:"error,omitempty"`
	runner.Usage
}

// Answer is what a call of the library came to, as a run's log keeps it in the place of a model's
// answer: what the library gave, and the attempts of its models.
type Answer struct {
	Result   json.RawMessage `json:"result"`
	Attempts []Attempt       `json:"attempts"`
}

// Read reads an answer of a log back, its result into result.
func Read(answer string, result any) ([]Attempt, error) {
	var a Answer
	if err := json.Unmarshal([]byte(answer), &a); err != nil {
		return nil, fmt.Errorf("served: the answer is none of the library's: %w", err)
	}
	if err := json.Unmarshal(a.Result, result); err != nil {
		return nil, fmt.Errorf("served: what the library gave: %w", err)
	}
	return a.Attempts, nil
}

// Library makes the library of a run: the platform's table, an adult's facts and the least stage
// author, as the calls of a grown-up go, with the debug mode.
type Library struct {
	dial   provider.Dial
	table  *admission.Table
	facts  admission.Facts
	priced *tutor.Tutor
}

// adults are the facts of a deployment whose adults alone learn, as every run asks.
const adults = "anthropic:\n  data_processing_agreement: [adult]\n  minimal_retention: [adult]\n"

// New is the library whose models have the prices and the bounds of pictures of the adapter dial, such
// as claude.Dial; none is asked through it but by the runner's asker.
func New(dial provider.Dial) (*Library, error) {
	table, err := admission.Platform()
	if err != nil {
		return nil, err
	}
	facts, err := admission.ReadFacts(table, []byte(adults))
	if err != nil {
		return nil, err
	}
	l := &Library{dial: dial, table: table, facts: facts}
	l.priced, err = l.with(func(id, key string) (provider.Model, error) { return dial(id, key) })
	return l, err
}

// with is the library with an adapter of its own.
func (l *Library) with(dial provider.Dial) (*tutor.Tutor, error) {
	// The key opens the route alone: the asker of the run holds the one the calls go with.
	return tutor.New(tutor.Config{Table: l.table, Facts: l.facts, Least: admission.StageAuthor, Debug: true,
		Keys: map[admissionv0.Provider]string{"anthropic": "the asker's"}, Adapters: map[admissionv0.Provider]provider.Dial{"anthropic": dial}})
}

// route is the route of a call by a configuration, each call of a model told to record.
func route(c Config, record func(tutor.DebugCall)) tutor.Route {
	return tutor.Route{AI: admissionv0.AiRoutePlatformAi, Category: admissionv0.AgeCategoryAdult, Debug: &tutor.Debug{First: c.one, Record: record}}
}

// Models are the models a kind of call asks by a configuration, in their order.
func (l *Library) Models(call tutor.Call, c Config) ([]admission.Model, error) {
	e, a, err := l.priced.ChooseCall(call, route(c, nil))
	if err != nil {
		return nil, err
	}
	if !a.Admitted {
		return nil, fmt.Errorf("served: the list admits no model to %s: %s", call, *a.Reason)
	}
	return e.Models, nil
}

// Record is the record of a configuration of a kind of call.
func (l *Library) Record(call tutor.Call, c Config) (Record, error) {
	models, err := l.Models(call, c)
	r := Record{Name: c.Name}
	for _, m := range models {
		r.Models = append(r.Models, m.Name())
	}
	return r, err
}

// Price is what a kind of call is expected to cost by a configuration and the most it can cost, by the
// library's own table (tutor.Price): of the cascade, as if every model of it were asked. A model with
// no price is an error.
func (l *Library) Price(call tutor.Call, c Config) (expected, worst float64, err error) {
	p, a, err := l.priced.Price(call, route(c, nil))
	switch {
	case err != nil:
		return 0, 0, err
	case !a.Admitted:
		return 0, 0, fmt.Errorf("served: the list admits no model to %s: %s", call, *a.Reason)
	case !p.Expected || !p.Worst:
		return 0, 0, fmt.Errorf("served: %s by %s has no price", call, c.Name)
	}
	return p.ExpectedUSD, p.WorstUSD, nil
}

// Ask is a call of the library a run makes: its kind and configuration; what it asks of the library
// on the route, and gives what the library gave, as the log keeps it, with its outcome; and the
// answer of a model that is always right to a request of it, for the stub.
type Ask struct {
	Call   tutor.Call
	Config Config
	Make   func(ctx context.Context, t *tutor.Tutor, r tutor.Route) (any, tutor.Outcome)
	Right  func(req provider.Request) (string, error)
}

// Do makes a call of the library, its models asked through ask, and gives what it came to as the
// runner logs it: the Answer in JSON, a failure's too, the tokens and the retries of every attempt
// together, and the cost of them all, an attempt whose bill is not known at the most it could cost.
// The error is a provider's refusal (runner.Refusal).
func (l *Library) Do(ctx context.Context, ask runner.Asker, a Ask) (runner.Outcome, error) {
	lib, err := l.with(func(id, _ string) (provider.Model, error) {
		m, err := l.dial(id, "")
		if err != nil {
			return nil, err
		}
		return modelOf(m, id, a, ask), nil
	})
	if err != nil {
		return runner.Outcome{NotAsked: true, Error: err.Error()}, nil
	}
	var o runner.Outcome
	attempts := []Attempt{}
	record := func(d tutor.DebugCall) {
		at := Attempt{Model: d.Model.Name(), Answer: d.Answer}
		if d.Err != nil {
			at.Error = d.Err.Error()
		}
		if d.Usage != nil {
			at.Usage = usageOf(*d.Usage)
		} else if provider.Billed(provider.Response{}, d.Err) {
			// The provider answered with a failure, which it bills nothing for.
			at.CostUSD = 0
		} else if _, worst, err := l.Price(d.Call, Config{Name: d.Model.Name(), one: &d.Model}); err == nil {
			at.CostUSD = worst
			at.Error += "; the call is counted at the most it could cost"
		}
		attempts = append(attempts, at)
	}
	result, out := a.Make(ctx, lib, route(a.Config, record))
	for _, at := range attempts {
		if at.ModelID != "" {
			o.ModelID = at.ModelID
		}
		o.InputTokens += at.InputTokens
		o.CacheWriteTokens += at.CacheWriteTokens
		o.CacheReadTokens += at.CacheReadTokens
		o.OutputTokens += at.OutputTokens
		o.ThinkingTokens += at.ThinkingTokens
		o.Retries += at.Retries
		o.CostUSD += at.CostUSD
	}
	if runner.Refusal(out.Err) {
		return o, out.Err
	}
	if out.Kind != tutor.Answered {
		o.Error = out.Kind.String()
		if out.Err != nil {
			o.Error = out.Err.Error()
		}
		o.NotAsked = len(attempts) == 0
	}
	data, err := json.Marshal(result)
	if err == nil {
		data, err = json.Marshal(Answer{Result: data, Attempts: attempts})
	}
	if err != nil {
		o.Error = err.Error()
		return o, nil
	}
	o.Answer = string(data)
	return o, nil
}

// usageOf is a record of usage of the library as the runner's log writes one.
func usageOf(u tutor.Usage) runner.Usage {
	out := runner.Usage{ModelID: u.Model, InputTokens: u.InputTokens, CacheReadTokens: u.CacheReadTokens, OutputTokens: u.OutputTokens,
		ThinkingTokens: u.ThinkingTokens, FirstTokenMs: u.FirstToken.Milliseconds(), Retries: u.Retries, LatencyMs: u.Latency.Round(time.Millisecond).Milliseconds(), CostUSD: u.USD}
	for _, w := range u.CacheWrites {
		out.CacheWriteTokens += w.Tokens
	}
	return out
}

// model is a model of the library whose requests the runner's asker answers, with the prices of its
// adapter.
type model struct {
	provider.Model
	id  string
	ask runner.Asker
	of  Ask
}

// fitting is a model that takes a photo at a size of its own, as its adapter does.
type fitting struct {
	model
	provider.Fitter
}

func modelOf(m provider.Model, id string, a Ask, ask runner.Asker) provider.Model {
	own := model{Model: m, id: id, ask: ask, of: a}
	if f, ok := m.(provider.Fitter); ok {
		return fitting{own, f}
	}
	return own
}

// Ask asks the runner's asker for the request, as a step of the model at the request's effort, with
// the tokens the library expects of the kind of call.
func (m model) Ask(ctx context.Context, req provider.Request) (provider.Response, error) {
	i := slices.IndexFunc(catalog.Models, func(c catalog.Model) bool { return c.ID == m.id })
	if i < 0 {
		return provider.Response{}, fmt.Errorf("served: no model %q of the catalog", m.id)
	}
	in, out, _ := tutor.ExpectedTokens(m.of.Call, m.id)
	st := runner.Step{Config: runner.Config{Name: m.id, Model: catalog.Models[i], Effort: req.Effort, NoThinking: req.NoThinking}, In: in, Out: out, Call: answered{req, m.of.Right}}
	return m.ask(ctx, st, req)
}

// answered is a request of the library as the stub answers it.
type answered struct {
	req   provider.Request
	right func(req provider.Request) (string, error)
}

func (a answered) Request() (provider.Request, error) { return a.req, nil }
func (a answered) Right() (string, error)             { return a.right(a.req) }
func (a answered) Record(runner.Outcome) any          { return nil }
