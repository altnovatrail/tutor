package letter_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/altnovatrail/tutor/internal/letter"
	"github.com/altnovatrail/tutor/internal/runner"
	"github.com/altnovatrail/tutor/provider"
)

// fixed answers every call with one answer.
func fixed(answer string) runner.Asker {
	return func(_ context.Context, st runner.Step, _ provider.Request) (provider.Response, error) {
		return provider.Response{JSON: answer, Model: st.Config.Model.ID, InputTokens: 100, OutputTokens: 10}, nil
	}
}

// failing fails every call.
func failing(context.Context, runner.Step, provider.Request) (provider.Response, error) {
	return provider.Response{}, errors.New("the provider is down")
}

// cases are the cases of the set of eval.
func cases(t *testing.T) *letter.Cases {
	t.Helper()
	f, err := os.Open(filepath.Join("..", "..", "eval", "letter-cases.json"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	cs, err := letter.ReadCases(f)
	if err != nil {
		t.Fatal(err)
	}
	return cs
}

// A file of cases is read strictly, and its check refuses a case that is not what it says it tries.
func TestReadCases(t *testing.T) {
	cs := cases(t)
	if len(cs.Cases) != 36 || cs.Seed != 537 || len(letter.Styles()) != 3 || len(letter.HardKinds()) != 4 {
		t.Fatalf("the set has %d cases of the seed %d", len(cs.Cases), cs.Seed)
	}
	for name, file := range map[string]string{
		"a field unknown": `{"format": "tutor-letter-cases", "version": 2, "seed": 1, "cases": [], "x": 1}`,
		"another format":  `{"format": "tutor-words-cases", "version": 2, "seed": 1, "cases": [{}]}`,
		"no case":         `{"format": "tutor-letter-cases", "version": 2, "seed": 1, "cases": []}`,
		"fit null":        `{"format": "tutor-letter-cases", "version": 2, "seed": 1, "cases": [{"id": "a"}]}`,
	} {
		if _, err := letter.ReadCases(strings.NewReader(file)); err == nil {
			t.Errorf("%s: read", name)
		}
	}
	for name, c := range map[string]struct {
		change func(*letter.Cases)
		says   string
	}{
		"an ID twice":          {func(c *letter.Cases) { c.Cases[1].ID = c.Cases[0].ID }, "given twice"},
		"a style unknown":      {func(c *letter.Cases) { c.Cases[0].Style = "toddler" }, "none of the set's"},
		"the style's words":    {func(c *letter.Cases) { c.Cases[0].Prompt.Style = "an adult" }, "not its own"},
		"a request refused":    {func(c *letter.Cases) { c.Cases[0].Prompt.Language = "de" }, "no language a letter is written in"},
		"the hardest skill":    {func(c *letter.Cases) { c.Cases[0].Hard = letter.HardNone }, "the hardest skill gives trap"},
		"a fitting book none":  {func(c *letter.Cases) { c.Cases[0].Fit = append(c.Cases[0].Fit, 40) }, "the fitting book 40"},
		"average":              {func(c *letter.Cases) { c.Cases[0].Average = !c.Cases[0].Average }, "average"},
		"falling":              {func(c *letter.Cases) { c.Cases[0].Falling = !c.Cases[0].Falling }, "the numbers fall"},
		"pictures of an adult": {func(c *letter.Cases) { c.Cases[2].Pictures = true }, "picture books fit, and the style is adult"},
		"pictures, none fits":  {func(c *letter.Cases) { c.Cases[0].Fit = []int{} }, "picture books fit, and the style is primary"},
	} {
		cs := cases(t)
		c.change(cs)
		if err := cs.Check(); err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if letter.StyleWords(letter.StyleTeenager) != "a teenager; use plain words" || letter.StyleWords(letter.StyleAdult) != "an adult" {
		t.Error("the words of the styles are not api's")
	}
}

// config is a configuration of a test, Haiku at medium.
func config(t *testing.T) runner.Config {
	t.Helper()
	for _, c := range runner.Configs() {
		if c.Name == "haiku-medium" {
			return c
		}
	}
	t.Fatal("no haiku-medium")
	return runner.Config{}
}

// A run on the stub asks every case once, by the request the library sends, and logs every letter
// shown, with its names written in; its log reads back, with the cases and the prompt.
func TestRunOnTheStub(t *testing.T) {
	cs := cases(t)
	r, err := letter.New(&letter.Set{File: "letter-cases.json", SHA256: "abc", Cases: cs}, []runner.Config{config(t)}, 1)
	if err != nil {
		t.Fatal(err)
	}
	if e := r.Estimate(); e.Calls != 36 || e.USD <= 0 || e.USD > 0.2 {
		t.Errorf("the estimate is %+v", e)
	}
	var log bytes.Buffer
	res, err := r.Do(context.Background(), runner.Stub, 3, &log, func() time.Time { return time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC) })
	if err != nil || res.Calls != 36 {
		t.Fatalf("the run: %+v, %v", res, err)
	}
	l, err := letter.ReadLog(&log)
	if err != nil {
		t.Fatal(err)
	}
	if l.Run.Prompt != letter.Fingerprint() || l.Run.Seed != 537 || len(l.Run.Cases) != 36 || len(l.Calls) != 36 || l.End == nil {
		t.Fatalf("the log: %+v", l.Run)
	}
	for _, c := range l.Calls {
		if c.Shown == nil || len(c.Form) > 0 || c.Withheld != "" || !c.Came() {
			t.Errorf("%s: %+v", c.Case, c)
		}
	}
	first := l.Calls[0]
	if text := letter.Text(first.Shown); !strings.HasPrefix(text, "best: ") || !strings.Contains(text, "\nhard: ") || !strings.Contains(text, "Books offered:\n- ") {
		t.Errorf("the text of the first letter: %s", text)
	}
	if text := letter.Text(&letter.Letter{}); !strings.HasSuffix(text, "Books offered: none.\n") {
		t.Errorf("the text of a letter without books: %s", text)
	}
	for name, c := range map[string]struct {
		set     *letter.Set
		repeats int
	}{"no repeat": {&letter.Set{Cases: cs}, 0}, "no case": {&letter.Set{Cases: &letter.Cases{}}, 1}} {
		if _, err := letter.New(c.set, []runner.Config{config(t)}, c.repeats); err == nil {
			t.Errorf("%s: planned", name)
		}
	}
	if _, err := letter.New(&letter.Set{Cases: cs}, nil, 1); err == nil {
		t.Error("no tutor: planned")
	}
}

// An answer off the schema fails the call; a letter that breaks its form is not shown, and says
// why; a call that failed shows nothing.
func TestRecord(t *testing.T) {
	cs := cases(t)
	cs.Cases = cs.Cases[:1]
	for name, c := range map[string]struct {
		answer, withheld, says string
	}{
		"off the schema": {`{"letter": "x"}`, letter.WithheldFailed, "off the schema"},
		"the form":       {`{"best": [{"kind": "text", "value": "Your work"}], "hard": [], "advice": [], "books": [], "hard_skill": ""}`, letter.WithheldForm, ""},
	} {
		r, err := letter.New(&letter.Set{Cases: cs}, []runner.Config{config(t)}, 1)
		if err != nil {
			t.Fatal(err)
		}
		var log bytes.Buffer
		if _, err := r.Do(context.Background(), fixed(c.answer), 3, &log, time.Now); err != nil {
			t.Fatal(err)
		}
		l, err := letter.ReadLog(&log)
		if err != nil {
			t.Fatal(err)
		}
		got := l.Calls[0]
		if got.Withheld != c.withheld || got.Shown != nil || !strings.Contains(got.Error, c.says) || c.withheld == letter.WithheldForm && len(got.Form) == 0 {
			t.Errorf("%s: %+v", name, got)
		}
	}
	r, _ := letter.New(&letter.Set{Cases: cs}, []runner.Config{config(t)}, 1)
	var log bytes.Buffer
	if _, err := r.Do(context.Background(), failing, 3, &log, time.Now); err != nil {
		t.Fatal(err)
	}
	data := bytes.Clone(log.Bytes())
	l, _ := letter.ReadLog(&log)
	if c := l.Calls[0]; c.Withheld != letter.WithheldFailed || c.Came() {
		t.Errorf("a failed call: %+v", c)
	}
	var head map[string]any
	if line, _, _ := bytes.Cut(data, []byte("\n")); json.Unmarshal(line, &head) != nil || head["call_kind"] != letter.CallKind {
		t.Errorf("the run's record: %s", line)
	}
}
