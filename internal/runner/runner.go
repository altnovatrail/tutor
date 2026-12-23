// Package runner runs the calls of a measurement, whatever their kind. A kind plans the calls of
// its run and says how each is asked and logged. The runner estimates the run before it starts,
// starts no call whose worst case could take the run past its cap, asks the calls in order, bills
// them, and logs every answer, a JSON object a line, outside git.
package runner

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/altnovatrail/tutor/provider"
	"github.com/altnovatrail/tutor/provider/claude/catalog"
)

const (
	// MaxOutputTokens is the most a call may write, thinking included: the same for every
	// configuration, as on the board, so that they are compared under one limit.
	MaxOutputTokens = 16000
	// callTimeout is how long one call may take, as on the board.
	callTimeout = 10 * time.Minute
	// servedTimeout is how long a call of the library may take, with every model of its cascade.
	servedTimeout = 3 * callTimeout
)

// Config is a configuration of a model that a run asks: a Claude model at an effort level,
// thinking or not.
type Config struct {
	Name       string
	Model      catalog.Model
	Effort     string
	NoThinking bool
}

// Configs are the configurations of the measurements, in their order: the three a run asks by
// default first (E4Configs), then the four the extended measurement adds, Haiku at
// medium, and the two of the cascade of a task from paper not among them yet.
func Configs() []Config {
	model := func(id string) catalog.Model {
		i := slices.IndexFunc(catalog.Models, func(m catalog.Model) bool { return m.ID == id })
		return catalog.Models[i]
	}
	return []Config{
		{Name: "opus-high", Model: model("claude-opus-5-5"), Effort: "high"},
		{Name: "haiku-low", Model: model("claude-haiku-5-5"), Effort: "low"},
		{Name: "haiku-low-no-thinking", Model: model("claude-haiku-5-5"), Effort: "low", NoThinking: true},
		{Name: "opus-medium", Model: model("claude-opus-5-5"), Effort: "medium"},
		{Name: "sonnet-low", Model: model("claude-sonnet-5-5"), Effort: "low"},
		{Name: "sonnet-low-no-thinking", Model: model("claude-sonnet-5-5"), Effort: "low", NoThinking: true},
		{Name: "haiku-medium", Model: model("claude-haiku-5-5"), Effort: "medium"},
		{Name: "haiku-high", Model: model("claude-haiku-5-5"), Effort: "high"},
		{Name: "sonnet-medium", Model: model("claude-sonnet-5-5"), Effort: "medium"},
	}
}

// E4Configs are the names of the configurations a run asks unless it names others.
var E4Configs = []string{"opus-high", "haiku-low", "haiku-low-no-thinking"}

// ConfigNames are the names of the configurations, in their order.
func ConfigNames() []string {
	var names []string
	for _, c := range Configs() {
		names = append(names, c.Name)
	}
	return names
}

// E4 are the members of all whose configurations E4Configs names: the readers, judges or tutors of
// a kind that a run asks by default, and those the tests of the kinds were written for.
func E4[T any](all []T, config func(T) Config) []T {
	out, err := Chosen(all, config, E4Configs)
	if err != nil {
		panic(err)
	}
	return out
}

// Chosen are the members of all whose configurations names names, in the order of all: the readers,
// judges or tutors of a kind that a run asks. A name of no configuration is a mistake, and the error
// says which names there are.
func Chosen[T any](all []T, config func(T) Config, names []string) ([]T, error) {
	known := ConfigNames()
	seen := map[string]bool{}
	for _, name := range names {
		if !slices.Contains(known, name) {
			return nil, fmt.Errorf("no configuration %q: give %s", name, strings.Join(known, ", "))
		}
		if seen[name] {
			return nil, fmt.Errorf("the configuration %q is named twice", name)
		}
		seen[name] = true
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("no configuration is named")
	}
	var out []T
	for _, m := range all {
		if seen[config(m).Name] {
			out = append(out, m)
		}
	}
	return out, nil
}

// Cost is what a call of the configuration costs for its tokens, in US dollars.
func (c Config) Cost(in, out int64) float64 {
	return (float64(in)*c.Model.Input + float64(out)*c.Model.Output) / 1e6
}

// CostOf is what a call that came back as resp costs, in US dollars: the input without the cache,
// the writes to the cache at the price of their lifetime — an hour's for any but 5 minutes — and the
// read from it, as the words' instructions are cached, and the output.
func (c Config) CostOf(resp provider.Response) float64 {
	m := c.Model
	usd := float64(resp.InputTokens)*m.Input + float64(resp.CacheReadTokens)*m.CacheRead + float64(resp.OutputTokens)*m.Output
	for _, w := range resp.CacheWrites {
		price := m.Write1h
		if w.TTL == catalog.TTL5m {
			price = m.Write5m
		}
		usd += float64(w.Tokens) * price
	}
	return usd / 1e6
}

// Step is a call of a run, in the order the run makes it: the configuration it asks, the input
// and output tokens the estimate expects it to take, the most input tokens it can take, for its
// worst case, and the call. How big a request can grow is the kind's to say: a request of the
// judge comes to about 4 000 tokens at most, and another kind's, with more pictures or a longer
// text, to more. A step that another call stands for, as form D of the judge stands on form B on a
// sheet without frames, has no call: the run writes its Note in its place in the log, and asks
// nothing.
type Step struct {
	Config           Config
	In, Out, WorstIn int64
	Call             Call
	Note             any
	// MaxOut is the most output tokens of the call, for a kind whose bound is its own; 0 is
	// MaxOutputTokens.
	MaxOut int64
}

// Served is a call the library makes itself, through its whole path — the request it builds, the
// cascade of its models and its checks —, rather than the runner by one request. Its step gives the
// call alone: its price is the library's.
type Served interface {
	Call
	// Price is what the call is expected to cost and the most it can cost, in US dollars.
	Price() (expected, worst float64)
	// Do makes the call, each model of it asked through ask, and gives what it came to, its cost
	// that of every model asked. The error is a provider's refusal (Refusal), and nothing else.
	Do(ctx context.Context, ask Asker) (Outcome, error)
}

// maxOut is the most output tokens of the step's call.
func (st Step) maxOut() int64 {
	if st.MaxOut > 0 {
		return st.MaxOut
	}
	return MaxOutputTokens
}

// Expected is what the step's call is expected to cost.
func (st Step) Expected() float64 {
	if s, ok := st.Call.(Served); ok {
		usd, _ := s.Price()
		return usd
	}
	return st.Config.Cost(st.In, st.Out)
}

// Worst is the most the step's call can cost: its most input tokens, or the expected ones if the
// kind gave fewer, each at the higher of the input's price and that of a write to the cache for 5
// minutes, which a request that caches its instructions pays for them on a miss, and the most
// the call may write; of a call the library makes, the library's worst.
func (st Step) Worst() float64 {
	if s, ok := st.Call.(Served); ok {
		_, worst := s.Price()
		return worst
	}
	m := st.Config.Model
	return (float64(max(st.WorstIn, st.In))*max(m.Input, m.Write5m) + float64(st.maxOut())*m.Output) / 1e6
}

// Call is what a kind says of a call of its run.
type Call interface {
	// Request is the call's request, built when the run comes to the call. A call whose request
	// cannot be built is not asked, and its record says so.
	Request() (provider.Request, error)
	// Right is the answer, in JSON, that a model which is always right would give, by the markup:
	// what Stub answers. A call that has no such answer fails on the stub.
	Right() (string, error)
	// Record is the call's record in the log, from what the call came to.
	Record(o Outcome) any
}

// Outcome is what a call came to: the answer as the model gave it, the failure if it failed, and
// what the call took. A call whose request could not be built was not asked, and says so.
type Outcome struct {
	NotAsked bool
	Answer   string
	Error    string
	Usage
}

// Usage is what a call took, under the names a kind's record of it gives them in the log: the
// model that answered, the tokens and the thinking, the time to the first token, the retries of
// the SDK, the time of the call and its cost.
type Usage struct {
	ModelID     string `json:"model_id,omitempty"`
	InputTokens int64  `json:"input_tokens,omitempty"`
	// CacheWriteTokens and CacheReadTokens are the input written to the cache, of every lifetime, and
	// read from it, beside InputTokens, which holds the input without them.
	CacheWriteTokens int64   `json:"cache_write_tokens,omitempty"`
	CacheReadTokens  int64   `json:"cache_read_tokens,omitempty"`
	OutputTokens     int64   `json:"output_tokens,omitempty"`
	ThinkingTokens   int64   `json:"thinking_tokens,omitempty"`
	FirstTokenMs     int64   `json:"first_token_ms,omitempty"`
	Retries          int     `json:"retries,omitempty"`
	LatencyMs        int64   `json:"latency_ms,omitempty"`
	CostUSD          float64 `json:"cost_usd,omitempty"`
}

// Estimate is what a run takes before it starts: the calls, what they are expected to cost, and
// the most they could cost, in US dollars.
type Estimate struct {
	Calls    int     `json:"calls"`
	USD      float64 `json:"usd"`
	WorstUSD float64 `json:"worst_usd"`
}

// Head is what the runner knows of a run as it starts it, for the run's record: the time, the cap
// and the estimate.
type Head struct {
	Time     time.Time
	MaxUSD   float64
	Estimate Estimate
	// Runner and ModuleKit are the versions of the build that runs (Versions), and Refused the
	// samples the run refuses, as Run names them: the record of the run keeps them for the
	// runner's report.
	Runner, ModuleKit string
	Refused           []Refused
	// Stub is whether the stub answers the run: no rule of admission takes its log.
	Stub bool
}

// Run is a run as its kind planned it: the record that tells the run, the first line of its log,
// from what the runner knows as it starts; the records of its items, its sheets, which follow it;
// and its steps, in the order it makes them. The kind plans them repeat by repeat, so that a run
// cut short has the same repeats of every item. The record of a run of any kind but the judge
// tells its kind in a field call_kind; a log without one is the judge's (CallKind).
type Run struct {
	Record func(h Head) any
	Items  []any
	Steps  []Step
	// Refused are the samples the run refuses, which its record names; the command that plans the
	// run sets them.
	Refused []Refused
	// Stub is whether the stub answers the run, which its record tells; the command that starts the
	// run sets it.
	Stub bool
}

// Estimate is what the run is expected to take.
func (r *Run) Estimate() Estimate {
	var e Estimate
	for _, st := range r.Steps {
		if st.Call == nil {
			continue
		}
		e.Calls++
		e.USD += st.Expected()
		e.WorstUSD += st.Worst()
	}
	return e
}

// Result is how a run ended: the calls it made and what they cost, and why it stopped short, if it
// did: the cap, an interruption, or a provider's refusal.
type Result struct {
	Calls    int     `json:"calls"`
	SpentUSD float64 `json:"spent_usd"`
	Stopped  string  `json:"stopped,omitempty"`
}

// End is the last record of a run's log: how the run ended.
type End struct {
	Kind string    `json:"kind"`
	Time time.Time `json:"time"`
	Result
}

// Do runs the steps in order, asking each call of ask, and logs every answer to log as it comes:
// the run's record first, then those of its items, one each step, and the end. Before each call it
// reserves the call's worst case: a call that could take what the run has spent past maxUSD is not
// started, and the run stops there. A context that ends stops the run too, and so does a provider's
// refusal for a limit or of the key, which every later call would meet: its call is not logged, so
// that the rest of the run asks it again; nor is a call the interruption cut off. Any other failed
// call is logged
// with its error and counts as an answer, and its tokens are billed; a call whose bill is not known
// counts at its worst. The error is a log that cannot be written: the run stops then, since an
// answer it cannot keep is lost. The time of the run and of its calls is that of now: time.Now in
// a run, whose monotonic reading times the calls, and a fixed clock in a test.
func (r *Run) Do(ctx context.Context, ask Asker, maxUSD float64, log io.Writer, now func() time.Time) (Result, error) {
	w := &writer{log: log}
	w.put(r.Record(r.head(now().UTC(), maxUSD)))
	for _, it := range r.Items {
		w.put(it)
	}
	return r.steps(ctx, ask, maxUSD, w, Done{}, now)
}

// Rest runs the steps of the run that a log of it which stopped short has not come to, as Do runs
// them, and appends their records and the end to log, the same log: done is what the log holds, as
// Done reads it, and log is the log cut to done.Size. What the log spent counts toward maxUSD, and
// the end tells the calls and the money of the whole run.
func (r *Run) Rest(ctx context.Context, ask Asker, maxUSD float64, done Done, log io.Writer, now func() time.Time) (Result, error) {
	return r.steps(ctx, ask, maxUSD, &writer{log: log}, done, now)
}

func (r *Run) steps(ctx context.Context, ask Asker, maxUSD float64, w *writer, done Done, now func() time.Time) (Result, error) {
	res := Result{Calls: done.Calls, SpentUSD: done.SpentUSD}
	for _, st := range r.Steps[done.Steps:] {
		if w.err != nil {
			break
		}
		if st.Call == nil {
			w.put(st.Note)
			continue
		}
		if ctx.Err() != nil {
			res.Stopped = "interrupted"
			break
		}
		if worst := st.Worst(); res.SpentUSD+worst > maxUSD {
			res.Stopped = fmt.Sprintf("%s: $%.4f spent of $%.2f, and the next call can cost up to $%.4f", StoppedByCap, res.SpentUSD, maxUSD, worst)
			break
		}
		o, err := call(ctx, ask, st, now)
		if err != nil {
			res.SpentUSD += o.CostUSD
			res.Stopped = fmt.Sprintf("the provider: %v", err)
			break
		}
		if ctx.Err() != nil && o.Error != "" {
			// The interruption cut the call off: it is no answer, and the rest of the run asks it again.
			res.SpentUSD += o.CostUSD
			res.Stopped = "interrupted"
			break
		}
		if !o.NotAsked {
			res.Calls++
		}
		res.SpentUSD += o.CostUSD
		w.put(st.Call.Record(o))
	}
	w.put(End{Kind: "end", Time: now().UTC(), Result: res})
	return res, w.err
}

func (r *Run) head(at time.Time, maxUSD float64) Head {
	tutor, moduleKit := Versions()
	return Head{Time: at, MaxUSD: maxUSD, Estimate: r.Estimate(), Runner: tutor, ModuleKit: moduleKit, Refused: r.Refused, Stub: r.Stub}
}

// Done is what a log of a run that stopped short holds of it: how many of its steps it came to,
// the calls it made of them and what they cost, and how many of its bytes stay — all of them for a
// log that broke off, and those before its end for one that its cap or an interruption stopped.
type Done struct {
	Steps    int
	Calls    int
	SpentUSD float64
	Size     int64
}

// RestEstimate is what the steps that done has not come to are expected to take.
func (r *Run) RestEstimate(done Done) Estimate {
	return (&Run{Steps: r.Steps[done.Steps:]}).Estimate()
}

// Done reads what a log holds of this run, which stopped short, so that Rest asks the rest of it
// into the same log. The log must be this very run's: its record the one the run writes at
// the moment and with the cap the log tells; its items, byte for byte, those of the run; and every
// record after them that of the run's step in its place — the note itself for a note, and for a
// call the record its call gives again for the outcome the record holds, so that a kind whose step
// takes what an earlier one came to has it again.
// An end that tells the run stopped short, by its cap or an interruption, is dropped from what
// stays; a log that ended whole, one whose last line is cut off, one that broke off before its
// items were written and one that holds more steps than the run has are refused.
func (r *Run) Done(log []byte) (Done, error) {
	d, end, err := r.held(log)
	if err == nil && end != nil && end.Stopped == "" {
		err = errors.New("the log has its end: the run did not stop short, and there is no rest to ask")
	}
	return d, err
}

// Whole tells whether a log of this run, held to it as Done holds one, came to its end, and how it
// ended: every step made, and nothing that stopped it. The error is of a log of another run.
func (r *Run) Whole(log []byte) (Result, bool, error) {
	d, end, err := r.held(log)
	if err != nil || end == nil || end.Stopped != "" {
		return Result{Calls: d.Calls, SpentUSD: d.SpentUSD}, false, err
	}
	if d.Steps != len(r.Steps) {
		return end.Result, false, fmt.Errorf("the log ended with %d of the run's %d steps", d.Steps, len(r.Steps))
	}
	return end.Result, true, nil
}

// held reads what a log holds of this run and its end, or none, as Done tells.
func (r *Run) held(log []byte) (Done, *End, error) {
	var ended *End
	if len(log) == 0 || log[len(log)-1] != '\n' {
		return Done{}, nil, errors.New("the log is empty, or its last line is cut off: a log the run broke off while writing it is trimmed to its last whole line first")
	}
	lines := bytes.Split(log[:len(log)-1], []byte("\n"))
	d := Done{Size: int64(len(log))}
	var told struct {
		Time   time.Time `json:"time"`
		MaxUSD float64   `json:"max_usd"`
	}
	_ = json.Unmarshal(lines[0], &told)
	want, err := json.Marshal(r.Record(r.head(told.Time, told.MaxUSD)))
	if err != nil {
		return d, nil, err
	}
	if !bytes.Equal(lines[0], want) {
		return d, nil, errors.New("the record of the run in the log is not this run's: it was planned with other flags, sheets or prompt")
	}
	if len(lines) < 1+len(r.Items) {
		return d, nil, fmt.Errorf("the log holds %d of the run's %d items and no call: start the run anew", len(lines)-1, len(r.Items))
	}
	for i, it := range r.Items {
		if err := same(lines[1+i], it); err != nil {
			return d, nil, fmt.Errorf("line %d of the log is not the run's item %d: the sheets are not those of the log", 2+i, 1+i)
		}
	}
	rest := lines[1+len(r.Items):]
	for i, line := range rest {
		n := 2 + len(r.Items) + i
		var rec struct {
			Kind     string `json:"kind"`
			NotAsked bool   `json:"not_asked"`
			Answer   string `json:"answer"`
			Error    string `json:"error"`
			Usage
		}
		if err := json.Unmarshal(line, &rec); err != nil {
			return d, nil, fmt.Errorf("line %d of the log is not a record: %w", n, err)
		}
		if rec.Kind == "end" {
			var end End
			if err := json.Unmarshal(line, &end); err != nil || i != len(rest)-1 {
				return d, nil, fmt.Errorf("the log has its end at line %d, amid its records", n)
			}
			ended = &end
			d.Size -= int64(len(line) + 1)
			// The models a refused call asked before the refusal are in the end's sum alone.
			d.SpentUSD = max(d.SpentUSD, end.SpentUSD)
			break
		}
		if i == len(r.Steps) {
			return d, nil, fmt.Errorf("the log holds more steps than the run has, %d", len(r.Steps))
		}
		st := r.Steps[i]
		if st.Call == nil {
			if err := same(line, st.Note); err != nil {
				return d, nil, fmt.Errorf("line %d of the log is not the note of the run's step %d", n, 1+i)
			}
		} else {
			// The step's request is built again, as the run built it, for what its kind keeps of it;
			// it is not asked.
			_, _ = st.Call.Request()
			o := Outcome{NotAsked: rec.NotAsked, Answer: rec.Answer, Error: rec.Error, Usage: rec.Usage}
			if err := same(line, st.Call.Record(o)); err != nil {
				return d, nil, fmt.Errorf("line %d of the log is not the record of the run's step %d", n, 1+i)
			}
			if !o.NotAsked {
				d.Calls++
			}
		}
		d.SpentUSD += rec.CostUSD
		d.Steps++
	}
	return d, ended, nil
}

// same tells, by an error, whether a line of a log is the record v, byte for byte.
func same(line []byte, v any) error {
	data, err := json.Marshal(v)
	if err == nil && !bytes.Equal(line, data) {
		err = errors.New("another record")
	}
	return err
}

// Refusal tells whether an error is a provider's refusal that every later call would meet: a limit,
// a balance or billing, or the key.
func Refusal(err error) bool {
	var limit *provider.LimitError
	return errors.As(err, &limit) || errors.Is(err, provider.ErrKeyRefused)
}

func call(ctx context.Context, ask Asker, st Step, now func() time.Time) (Outcome, error) {
	if s, ok := st.Call.(Served); ok {
		ctx, cancel := context.WithTimeout(ctx, servedTimeout)
		defer cancel()
		start := now()
		o, err := s.Do(ctx, ask)
		o.LatencyMs = now().Sub(start).Milliseconds()
		return o, err
	}
	req, err := st.Call.Request()
	if err != nil {
		return Outcome{NotAsked: true, Error: err.Error()}, nil
	}
	req.MaxOutputTokens, req.Effort, req.NoThinking = st.maxOut(), st.Config.Effort, st.Config.NoThinking
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	start := now()
	resp, err := ask(ctx, st, req)
	var o Outcome
	o.LatencyMs = now().Sub(start).Milliseconds()
	o.ModelID, o.InputTokens, o.OutputTokens, o.ThinkingTokens = resp.Model, resp.InputTokens, resp.OutputTokens, resp.ThinkingTokens
	o.FirstTokenMs, o.Retries = resp.FirstToken.Milliseconds(), resp.Retries
	o.CacheReadTokens = resp.CacheReadTokens
	for _, w := range resp.CacheWrites {
		o.CacheWriteTokens += w.Tokens
	}
	o.CostUSD = st.Config.CostOf(resp)
	if Refusal(err) {
		return o, err
	}
	if err != nil {
		o.Error = err.Error()
		if !provider.Billed(resp, err) {
			// The bill of such a call is not known, though the model may have spent tokens, as on
			// the board: it counts at the most it could cost, so that the cap still holds.
			o.CostUSD = st.Worst()
			o.Error += "; the call is counted at the most it could cost"
		}
		return o, nil
	}
	o.Answer = resp.JSON
	return o, nil
}

// writer writes the records of the log, a JSON object a line, and keeps the first error.
type writer struct {
	log io.Writer
	err error
}

func (w *writer) put(v any) {
	if w.err != nil {
		return
	}
	data, err := json.Marshal(v)
	if err == nil {
		_, err = w.log.Write(append(data, '\n'))
	}
	w.err = err
}
