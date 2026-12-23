package served

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
)

// Row is a line of a report: a configuration, a kind of case or all, the calls made, the count of each
// measure of the kind, in its order, the failed calls first, and the cost.
type Row struct {
	Config, Kind string
	Calls        int
	Counts       []Count
	USD          float64
}

// Tokens are what a model took over the calls that asked it, as the prices of the library expect it
// (tutor.ExpectedTokens): its calls, and the mean input, the cache counted in, and output.
type Tokens struct {
	Model   string
	Calls   int
	In, Out float64
}

// Report is the report of a run of a kind of call of the library: a row for each configuration and
// kind of case, and what each model took a call.
type Report struct {
	kind   Kind
	log    *Log
	rows   []Row
	tokens []Tokens
}

// every is the kind of case of a row of them all.
const every = "all"

// measures are what a report of the kind counts: the failed calls, then its own.
func (k Kind) measures() []Measure { return append([]Measure{failed}, k.Measures...) }

// NewReport counts a log read back. A call of a case or a configuration the log does not tell is an
// error.
func NewReport(k Kind, l *Log) (*Report, error) {
	if len(l.Run.Configs) == 0 || len(l.Sheets) == 0 {
		return nil, errors.New("served: the log has no configurations or no cases")
	}
	r := &Report{kind: k, log: l}
	kinds, known := []string{}, map[int]string{}
	for _, c := range l.Sheets {
		known[c.Number] = c.CaseKind
		if !slices.Contains(kinds, c.CaseKind) {
			kinds = append(kinds, c.CaseKind)
		}
	}
	for _, c := range l.Run.Configs {
		for _, kind := range append(slices.Clone(kinds), every) {
			r.rows = append(r.rows, Row{Config: c.Name, Kind: kind, Counts: make([]Count, len(k.measures()))})
		}
	}
	for i := range l.Calls {
		c := &l.Calls[i]
		if kind, ok := known[c.Case]; !ok || kind != c.CaseKind || !slices.ContainsFunc(l.Run.Configs, func(r Record) bool { return r.Name == c.Config }) {
			return nil, fmt.Errorf("served: a call of case %d by %q, which the log does not tell", c.Case, c.Config)
		}
		for j := range r.rows {
			row := &r.rows[j]
			if row.Config != c.Config || row.Kind != c.CaseKind && row.Kind != every {
				continue
			}
			row.Calls++
			row.USD += c.CostUSD
			for m, of := range k.measures() {
				n := c.Counts[of.Name]
				if m == 0 {
					n = Count{Of: 1}
					if c.NotAsked || c.Error != "" {
						n.Events = 1
					}
				}
				row.Counts[m] = row.Counts[m].Add(n)
			}
		}
		if err := r.took(c); err != nil {
			return nil, err
		}
	}
	return r, nil
}

// took adds what the models of a call took. A finding asks a model twice, its page's orientation and
// its tasks, which are one call of it, as the library's prices take them.
func (r *Report) took(c *CallRecord) error {
	if c.Answer == "" {
		return nil
	}
	var result any
	attempts, err := Read(c.Answer, &result)
	if err != nil {
		return err
	}
	var last string
	for _, a := range attempts {
		if a.InputTokens+a.CacheReadTokens+a.CacheWriteTokens == 0 {
			continue
		}
		i := slices.IndexFunc(r.tokens, func(t Tokens) bool { return t.Model == a.Model })
		if i < 0 {
			i = len(r.tokens)
			r.tokens = append(r.tokens, Tokens{Model: a.Model})
		}
		t := &r.tokens[i]
		if a.Model != last {
			t.Calls++
		}
		last = a.Model
		t.In += float64(a.InputTokens + a.CacheReadTokens + a.CacheWriteTokens)
		t.Out += float64(a.OutputTokens)
	}
	return nil
}

// Rows are the lines of the report, configuration by configuration, the kinds of case in the order of
// the set and all of them last.
func (r *Report) Rows() []Row { return r.rows }

// Tokens are the mean tokens a call of each model took.
func (r *Report) Tokens() []Tokens {
	out := slices.Clone(r.tokens)
	for i := range out {
		out[i].In, out[i].Out = out[i].In/float64(out[i].Calls), out[i].Out/float64(out[i].Calls)
	}
	return out
}

// of is the row of a configuration over every kind of case, or nil.
func (r *Report) of(config string) *Row {
	i := slices.IndexFunc(r.rows, func(row Row) bool { return row.Config == config && row.Kind == every })
	if i < 0 {
		return nil
	}
	return &r.rows[i]
}

// Summary is what the terminal says: the counts of each configuration over all its cases.
func (r *Report) Summary() string {
	var b strings.Builder
	for _, row := range r.rows {
		if row.Kind != every {
			continue
		}
		fmt.Fprintf(&b, "%s, %s: %d calls, $%.4f", r.kind.Name, row.Config, row.Calls, row.USD)
		for i, m := range r.kind.measures() {
			fmt.Fprintf(&b, "; %s %s", m.Name, row.Counts[i])
		}
		b.WriteString(".\n")
	}
	return b.String()
}

// Markdown writes the report for the author: the run, a table of its rows, what each measure is, and
// the mean tokens of each model.
func (r *Report) Markdown(w io.Writer, logName string) error {
	run := r.log.Run
	var b strings.Builder
	fmt.Fprintf(&b, "# The call %s of the library\n\nThe log %s: the part %s of %s, seed %d, prompt version %d (%s), %d repeats.%s\n\n| Configuration | Kind | Calls |",
		run.CallKind, logName, run.Part, run.File, run.Seed, run.PromptVersion, run.Prompt, run.Repeats, stubbed(run.Stub))
	for _, m := range r.kind.measures() {
		fmt.Fprintf(&b, " %s |", m.Name)
	}
	b.WriteString(" USD |\n|---|---|---|" + strings.Repeat("---|", len(r.kind.measures())) + "---|\n")
	for _, row := range r.rows {
		fmt.Fprintf(&b, "| %s | %s | %d |", row.Config, row.Kind, row.Calls)
		for _, c := range row.Counts {
			fmt.Fprintf(&b, " %s |", c)
		}
		fmt.Fprintf(&b, " %.4f |\n", row.USD)
	}
	b.WriteString("\nEach count is of events over what they could be of:\n\n")
	for _, m := range r.kind.measures() {
		fmt.Fprintf(&b, "- %s: %s.\n", m.Name, m.What)
	}
	b.WriteString("\n" + r.tokensTable())
	_, err := io.WriteString(w, b.String())
	return err
}

// stubbed says that a log is the stub's.
func stubbed(stub bool) string {
	if stub {
		return " The stub answered it by the markup: it measures no model."
	}
	return ""
}

func (r *Report) tokensTable() string {
	b := "| Model | Calls | Mean input tokens | Mean output tokens |\n|---|---|---|---|\n"
	for _, t := range r.Tokens() {
		b += fmt.Sprintf("| %s | %d | %.0f | %.0f |\n", t.Model, t.Calls, t.In, t.Out)
	}
	return b
}

// CSV writes the rows of the report, a header first.
func (r *Report) CSV(w io.Writer) error {
	out := csv.NewWriter(w)
	head := []string{"call_kind", "config", "kind", "calls"}
	for _, m := range r.kind.measures() {
		head = append(head, m.Name, m.Name+"_of")
	}
	_ = out.Write(append(head, "usd"))
	for _, row := range r.rows {
		line := []string{r.kind.Name, row.Config, row.Kind, strconv.Itoa(row.Calls)}
		for _, c := range row.Counts {
			line = append(line, strconv.Itoa(c.Events), strconv.Itoa(c.Of))
		}
		_ = out.Write(append(line, strconv.FormatFloat(row.USD, 'f', 6, 64)))
	}
	out.Flush()
	return out.Error()
}

// Verdict is what the rule of admission says of a run: every reason why the cascade is not admitted,
// none when it is, at the stage author, and the counts the rule read, a line each.
type Verdict struct {
	Reasons []string
	Counts  []string
}

// Admitted tells whether the rule admits the cascade.
func (v Verdict) Admitted() bool { return len(v.Reasons) == 0 }

// Admit applies the rule of admission of the stage author to a run: the log is a model's and no
// stub's, whole — it has its end, was not stopped short, and holds every call planned —, over the
// whole set, on the prompt the library has now, and its cascade, as the list has it now (models),
// keeps the share of each measure within its most.
func (r *Report) Admit(models []string) Verdict {
	var v Verdict
	refuse := func(format string, args ...any) { v.Reasons = append(v.Reasons, fmt.Sprintf(format, args...)) }
	run := r.log.Run
	if run.Stub {
		refuse("the stub answered the run: it measures no model")
	}
	if run.Part != every {
		refuse("the run is of the part %s, and the rule reads the whole set", run.Part)
	}
	if run.Prompt != r.kind.Prompt {
		refuse("the run is of the prompt %s, and the library's is %s now", run.Prompt, r.kind.Prompt)
	}
	switch planned := len(r.log.Sheets) * len(run.Configs) * run.Repeats; {
	case r.log.End == nil || r.log.End.Stopped != "":
		refuse("the run did not come to its end")
	case len(r.log.Calls) != planned:
		refuse("the log holds %d calls of %d", len(r.log.Calls), planned)
	}
	row := r.of(Cascade)
	if row == nil {
		refuse("the run did not ask the cascade")
		return v
	}
	for _, c := range run.Configs {
		if c.Name == Cascade && !slices.Equal(c.Models, models) {
			refuse("the cascade of the run is %s, and the list's is %s now", strings.Join(c.Models, ", "), strings.Join(models, ", "))
		}
	}
	for i, m := range r.kind.measures() {
		c := row.Counts[i]
		switch {
		case m.Told:
			v.Counts = append(v.Counts, fmt.Sprintf("%s: %s, told alone", m.What, c))
			continue
		case c.Of == 0:
			refuse("%s: the run counted none", m.What)
		case c.Share() > m.Most:
			refuse("%s: %s, above %.1f%%", m.What, c, 100*m.Most)
		}
		v.Counts = append(v.Counts, fmt.Sprintf("%s: %s, at most %.1f%%", m.What, c, 100*m.Most))
	}
	return v
}

// Text is the verdict as the command prints it, in Markdown: what the run was, the stage or every
// reason why none, the counts, and the mean tokens of each model. It names no case.
func (r *Report) Text(v Verdict) string {
	run := r.log.Run
	var b strings.Builder
	fmt.Fprintf(&b, "## %s\n\nPrompt version %d (%s), %s, SHA-256 %s, run on %s.%s\n\n", r.kind.Name, run.PromptVersion, run.Prompt, run.File, run.SHA256, run.Time.Format("2006-01-02"), stubbed(run.Stub))
	if v.Admitted() {
		b.WriteString("Admitted at the stage author.\n")
	} else {
		b.WriteString("Not admitted:\n\n")
		for _, reason := range v.Reasons {
			fmt.Fprintf(&b, "- %s\n", reason)
		}
	}
	b.WriteString("\nThe counts of the cascade:\n\n")
	for _, c := range v.Counts {
		fmt.Fprintf(&b, "- %s\n", c)
	}
	b.WriteString("\n" + r.tokensTable())
	return b.String()
}
