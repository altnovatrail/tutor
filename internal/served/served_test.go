package served_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/altnovatrail/tutor"
	"github.com/altnovatrail/tutor/internal/runner"
	"github.com/altnovatrail/tutor/internal/served"
	"github.com/altnovatrail/tutor/provider"
	"github.com/altnovatrail/tutor/provider/claude"
)

// words is a kind of the tests: a hint of a task from paper, whose event is a hint that shouts.
func words() served.Kind {
	return served.Kind{Name: "words", Call: tutor.CallPaperHint, Prompt: "abc", Version: 3, Measures: []served.Measure{
		{Name: "loud", What: "words that shout", Most: 0.25}, {Name: "long", What: "words that are long", Told: true}}}
}

// wordsCases are n cases of the kind, whose right answers are the texts in turn.
func wordsCases(n int, texts ...string) []served.Case {
	var out []served.Case
	for i := range n {
		text := texts[i%len(texts)]
		out = append(out, served.Case{Number: i + 1, Kind: []string{"even", "odd"}[(i+1)%2], Item: map[string]string{"text": text},
			Ask: served.Ask{
				Make: func(ctx context.Context, t *tutor.Tutor, r tutor.Route) (any, tutor.Outcome) {
					got := t.PaperWords(ctx, tutor.PaperWordsRequest{Route: r, Ask: tutor.PaperQuestion, Tasks: []tutor.PaperWordsTask{{Statement: "2 + 3 =", Solution: "2 + 3 = 5", Answer: "5"}}, Task: 1, Language: "en", Style: "an adult", Question: "How do I begin?"})
					return got.Question, got.Outcome
				},
				Right: func(provider.Request) (string, error) {
					data, err := json.Marshal(map[string]string{"hint": text})
					return string(data), err
				},
			},
			Score: func(data json.RawMessage) (map[string]served.Count, error) {
				var got string
				if err := json.Unmarshal(data, &got); err != nil {
					return nil, err
				}
				n := map[string]served.Count{"loud": {Of: 1}, "long": {Of: 1}}
				if strings.Contains(got, "!") {
					n["loud"] = served.Count{Events: 1, Of: 1}
				}
				return n, nil
			}})
	}
	return out
}

func library(t *testing.T) *served.Library {
	t.Helper()
	lib, err := served.New(claude.Dial)
	if err != nil {
		t.Fatal(err)
	}
	return lib
}

// asked runs the cases by the configurations, asking ask, and gives how the run ended and its log.
func asked(t *testing.T, cases []served.Case, ask runner.Asker, configs ...string) (runner.Result, []byte) {
	t.Helper()
	of, err := served.Configs(configs)
	if err != nil {
		t.Fatal(err)
	}
	r, err := served.Plan(library(t), words(), served.File{Name: "w.json", SHA256: "0", Part: "all", Seed: 7}, cases, of, 1)
	if err != nil {
		t.Fatal(err)
	}
	var log bytes.Buffer
	res, err := r.Do(context.Background(), ask, 10, &log, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	return res, log.Bytes()
}

func reportOf(t *testing.T, log []byte) (*served.Report, *served.Log) {
	t.Helper()
	l, err := served.ReadLog(bytes.NewReader(log), "words")
	if err != nil {
		t.Fatal(err)
	}
	r, err := served.NewReport(words(), l)
	if err != nil {
		t.Fatal(err)
	}
	return r, l
}

// The cascade asks its later models only for what the earlier did not answer, and a model alone is
// asked by itself; the log keeps the answer, the tokens and the failure of each, and the report counts
// by the configuration and the kind of case.
func TestCascade(t *testing.T) {
	haikuFails := func(ctx context.Context, st runner.Step, req provider.Request) (provider.Response, error) {
		if st.Config.Name == "claude-haiku-5-5" {
			return provider.Response{}, errors.New("overloaded")
		}
		return runner.Stub(ctx, st, req)
	}
	res, log := asked(t, wordsCases(2, "What do you add first?"), haikuFails, served.Cascade, "sonnet-medium")
	if res.Calls != 4 || res.Stopped != "" || res.SpentUSD <= 0 {
		t.Fatalf("the run ends %+v", res)
	}
	rep, l := reportOf(t, log)
	if len(l.Calls) != 4 || len(l.Sheets) != 2 {
		t.Fatalf("the log holds %d calls of %d cases", len(l.Calls), len(l.Sheets))
	}
	var text string
	attempts, err := served.Read(l.Calls[0].Answer, &text)
	if err != nil || text != "What do you add first?" || len(attempts) != 2 || !strings.Contains(attempts[0].Error, "overloaded") || attempts[1].Error != "" || !strings.HasPrefix(attempts[1].Model, "claude-sonnet-5-6") {
		t.Errorf("the cascade's answer is %q of %+v, %v", text, attempts, err)
	}
	if attempts[0].CostUSD != 0 {
		t.Errorf("a failure the provider bills nothing for costs $%v", attempts[0].CostUSD)
	}
	if attempts, _ = served.Read(l.Calls[1].Answer, &text); len(attempts) != 1 {
		t.Errorf("Sonnet alone asks %+v", attempts)
	}
	var md, csv bytes.Buffer
	if rep.Markdown(&md, "x.jsonl") != nil || rep.CSV(&csv) != nil || !strings.Contains(md.String(), "sonnet-medium") || !strings.Contains(csv.String(), "cascade") {
		t.Errorf("the report is\n%s\n%s", md.String(), csv.String())
	}
	if _, err := served.Read("x", &text); err == nil {
		t.Error("an answer off the form is read")
	}

	// A refused key stops the run at once, and its call is not logged.
	refused := func(context.Context, runner.Step, provider.Request) (provider.Response, error) {
		return provider.Response{}, provider.ErrKeyRefused
	}
	res, log = asked(t, wordsCases(2, "x"), refused, served.Cascade)
	if res.Calls != 0 || !strings.HasPrefix(res.Stopped, "the provider: ") || strings.Contains(string(log), `"kind":"call"`) {
		t.Errorf("a refused key ends %+v:\n%s", res, log)
	}
	// Every model failing is a failure of the call.
	fails := func(context.Context, runner.Step, provider.Request) (provider.Response, error) {
		return provider.Response{}, errors.New("overloaded")
	}
	_, log = asked(t, wordsCases(1, "x"), fails, served.Cascade)
	if rep, l := reportOf(t, log); l.Calls[0].Error == "" || rep.Rows()[0].Counts[0].Events != 1 {
		t.Errorf("a failed call is %+v", l.Calls[0])
	}
}

// The rule admits the cascade by a whole run of the list's models over the whole set on the library's
// prompt, each measure within its most, and says every reason why not.
func TestAdmit(t *testing.T) {
	cascade := []string{"claude-haiku-5-5 high", "claude-sonnet-5-6 medium", "claude-opus-5-6 medium"}
	quiet := []string{"What do you add first?", "Where do you begin?"}
	verdict := func(change func(l *served.Log), models []string, texts ...string) (served.Verdict, string) {
		t.Helper()
		_, log := asked(t, wordsCases(4, texts...), runner.Stub, served.Cascade)
		l, err := served.ReadLog(bytes.NewReader(log), "words")
		if err != nil {
			t.Fatal(err)
		}
		change(l)
		r, err := served.NewReport(words(), l)
		if err != nil {
			t.Fatal(err)
		}
		v := r.Admit(models)
		return v, r.Text(v)
	}
	keep := func(*served.Log) {}
	if v, text := verdict(keep, cascade, quiet...); !v.Admitted() || !strings.Contains(text, "Admitted at the stage author.") || !strings.Contains(text, "words that shout: 0 of 4, at most 25.0%") || !strings.Contains(text, "words that are long: 0 of 4, told alone") {
		t.Errorf("the verdict is %+v:\n%s", v, text)
	}
	// The most is taken in: one of four of 25%.
	if v, _ := verdict(keep, cascade, "Begin!", quiet[0], quiet[0], quiet[1]); !v.Admitted() {
		t.Errorf("one of four: %+v", v)
	}
	for name, c := range map[string]struct {
		change func(l *served.Log)
		models []string
		text   string
		says   string
	}{
		"too many":       {keep, cascade, "Begin!", "words that shout: 2 of 4, above 25.0%"},
		"the stub":       {func(l *served.Log) { l.Run.Stub = true }, cascade, quiet[1], "the stub answered the run"},
		"a part":         {func(l *served.Log) { l.Run.Part = "dev" }, cascade, quiet[1], "of the part dev"},
		"another prompt": {func(l *served.Log) { l.Run.Prompt = "def" }, cascade, quiet[1], "of the prompt def"},
		"broken off":     {func(l *served.Log) { l.End = nil }, cascade, quiet[1], "did not come to its end"},
		"a call missing": {func(l *served.Log) { l.Calls = l.Calls[1:] }, cascade, quiet[1], "holds 3 calls of 4"},
		"another list":   {keep, cascade[:2], quiet[1], "the cascade of the run is"},
		"a call failed":  {func(l *served.Log) { l.Calls[0].Error = "overloaded" }, cascade, quiet[1], "calls that failed: 1 of 4, above 0.0%"},
	} {
		v, text := verdict(c.change, c.models, quiet[0], c.text)
		if len(v.Reasons) != 1 || !strings.Contains(v.Reasons[0], c.says) || !strings.Contains(text, "Not admitted:") {
			t.Errorf("%s: %q, want %q", name, v.Reasons, c.says)
		}
	}
	_, log := asked(t, wordsCases(1, quiet[0]), runner.Stub, "haiku-high")
	if rep, _ := reportOf(t, log); !strings.Contains(strings.Join(rep.Admit(cascade).Reasons, "; "), "did not ask the cascade") {
		t.Error("a run without the cascade is admitted")
	}
}

// A run is planned of cases, configurations and repeats, and a log is of its kind.
func TestPlanRefuses(t *testing.T) {
	configs, err := served.Configs([]string{served.Cascade})
	if err != nil {
		t.Fatal(err)
	}
	lib := library(t)
	for name, plan := range map[string]func() (*runner.Run, error){
		"no repeat": func() (*runner.Run, error) {
			return served.Plan(lib, words(), served.File{}, wordsCases(1, "x"), configs, 0)
		},
		"no case": func() (*runner.Run, error) { return served.Plan(lib, words(), served.File{}, nil, configs, 1) },
		"no model": func() (*runner.Run, error) {
			return served.Plan(lib, words(), served.File{}, wordsCases(1, "x"), nil, 1)
		},
	} {
		if _, err := plan(); err == nil {
			t.Errorf("%s: planned", name)
		}
	}
	if _, err := served.Configs([]string{"haiku"}); err == nil {
		t.Error("an unknown configuration is chosen")
	}
	if names := served.Names(); names[0] != served.Cascade || len(names) != len(runner.ConfigNames())+1 {
		t.Errorf("the names are %v", names)
	}
	_, log := asked(t, wordsCases(1, "Where do you begin?"), runner.Stub, served.Cascade)
	if _, err := served.ReadLog(bytes.NewReader(log), "finding"); err == nil {
		t.Error("a log of another kind is read")
	}
}

// The report tells what each model took a call: the calls that asked it, and its mean tokens, those of
// the cache counted in; a model that gave no usage has none.
func TestTokens(t *testing.T) {
	n := int64(0)
	took := func(ctx context.Context, st runner.Step, req provider.Request) (provider.Response, error) {
		if st.Config.Name == "claude-haiku-5-5" {
			return provider.Response{}, errors.New("overloaded")
		}
		r, err := runner.Stub(ctx, st, req)
		n++
		r.InputTokens, r.CacheReadTokens, r.CacheWrites, r.OutputTokens = 100*n, 10, nil, 20*n
		return r, err
	}
	_, log := asked(t, wordsCases(2, "What do you add first?"), took, served.Cascade)
	rep, _ := reportOf(t, log)
	tokens := rep.Tokens()
	if len(tokens) != 1 || !strings.HasPrefix(tokens[0].Model, "claude-sonnet-5-6") || tokens[0].Calls != 2 || tokens[0].In != 160 || tokens[0].Out != 30 {
		t.Errorf("the models took %+v", tokens)
	}
	if again := rep.Tokens(); again[0] != tokens[0] {
		t.Errorf("asked again, they took %+v", again)
	}
	if s := rep.Summary(); !strings.HasPrefix(s, "words, cascade: 2 calls, $") || !strings.Contains(s, "loud 0 of 2") || strings.Count(s, "\n") != 1 {
		t.Errorf("the summary is %q", s)
	}
}
