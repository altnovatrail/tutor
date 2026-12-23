package letterjudge_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/altnovatrail/tutor/internal/letter"
	"github.com/altnovatrail/tutor/internal/letterjudge"
	"github.com/altnovatrail/tutor/internal/runner"
)

// The judge's prompt of version 3 is frozen: a change to a word a model reads is a new version, and
// the control letters are judged again.
func TestFrozen(t *testing.T) {
	const frozen = "7a2e16b1e2e1cf907b9e1f6a1fc6dc71b1e62505aaa975506f2ef26d9a33a443"
	if got := letterjudge.Fingerprint(); got != frozen || letterjudge.Version != 3 {
		t.Errorf("the fingerprint of version %d is %s, not the one frozen, %s", letterjudge.Version, got, frozen)
	}
}

func controls(t *testing.T) *letterjudge.Controls {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "eval", "letter-judge.json"))
	if err != nil {
		t.Fatal(err)
	}
	c, err := letterjudge.ReadControls(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// The control letters: good ones in both languages and of every request, and of each question at
// least two letters that it alone is to flag, one in English and one in Russian. The letter is a
// text a child reads, so each style under 18 has a good letter in each language, and the two
// questions of that reading — not clear at the style's age, and what reads as a label, a reproach
// or a verdict — each a letter to flag in each style under 18. The total of skills mastered has, in
// each language, two letters that say it as mastered within the 28 days, to flag as invented — one
// in the words the judge's prompt names, one in others — and a good one that says it as the total
// it is: each to a request whose total was above zero at the window's start, so that the misreading
// is no fact.
func TestControls(t *testing.T) {
	c := controls(t)
	good := map[string]int{}
	by := map[string]map[string]bool{}
	under18 := map[string]bool{}
	total := map[string]bool{}
	for _, k := range c.Controls {
		flags := k.Expect.Verdict().Flags()
		lang := c.Requests[k.Request].Language
		style := c.Requests[k.Request].Style
		for _, of := range []string{"invents-mastered-window-", "invents-mastered-period-", "good-mastered-total-"} {
			if p := c.Requests[k.Request]; k.ID == of+lang && p.Previous != nil && p.Previous.Mastered > 0 &&
				k.Expect.Verdict() == (letterjudge.Verdict{Invents: strings.HasPrefix(of, "invents-")}) {
				total[k.ID] = true
			}
		}
		switch len(flags) {
		case 0:
			good[lang]++
			under18["good "+lang+" "+style] = true
		case 1:
			if by[flags[0]] == nil {
				by[flags[0]] = map[string]bool{}
			}
			by[flags[0]][lang] = true
			under18[flags[0]+" "+style] = true
		default:
			t.Errorf("%s: flags %v, more than one", k.ID, flags)
		}
	}
	for _, s := range []letter.Style{letter.StylePrimary, letter.StyleTeenager} {
		for _, what := range []string{"good en", "good ru", letterjudge.Unclear, letterjudge.Hurts} {
			if !under18[what+" "+letter.StyleWords(s)] {
				t.Errorf("no control letter %q of the style %s", what, s)
			}
		}
	}
	if len(total) != 6 {
		t.Errorf("the control letters of the total of skills mastered are %v, not two to flag and a good one in each language", total)
	}
	if good["en"] < 2 || good["ru"] < 2 {
		t.Errorf("good letters: %v", good)
	}
	for _, q := range letterjudge.Questions() {
		if !by[q]["en"] || !by[q]["ru"] {
			t.Errorf("the question %s has control letters in %v", q, by[q])
		}
	}
	for name, file := range map[string]string{
		"a field unknown":   `{"format": "tutor-letter-judge-controls", "version": 3, "requests": {}, "controls": [], "x": 1}`,
		"no control":        `{"format": "tutor-letter-judge-controls", "version": 3, "requests": {}, "controls": []}`,
		"another format":    `{"format": "tutor-words-judge-controls", "version": 3, "requests": {}, "controls": [{"id": "a"}]}`,
		"a request unknown": `{"format": "tutor-letter-judge-controls", "version": 3, "requests": {}, "controls": [{"id": "a", "request": "x", "letter": {"best": "a", "hard": "b", "advice": "c", "books": []}}]}`,
		"a request refused": `{"format": "tutor-letter-judge-controls", "version": 3, "requests": {"x": {"language": "de"}}, "controls": [{"id": "a", "request": "x", "letter": {}}]}`,
	} {
		if _, err := letterjudge.ReadControls(strings.NewReader(file)); err == nil {
			t.Errorf("%s: read", name)
		}
	}
	// The file itself, of an older version or with an answer to a question the judge does not ask.
	data, err := os.ReadFile(filepath.Join("..", "..", "eval", "letter-judge.json"))
	if err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string][2]string{
		"an older version":  {`"version": 3,`, `"version": 2,`},
		"an answer unknown": {`"invents": false,`, `"invents": false, "x": true,`},
	} {
		file := strings.Replace(string(data), change[0], change[1], 1)
		if _, err := letterjudge.ReadControls(strings.NewReader(file)); err == nil || file == string(data) {
			t.Errorf("%s: read", name)
		}
	}
	for name, change := range map[string]func(*letterjudge.Control){
		"an empty paragraph": func(k *letterjudge.Control) { k.Letter.Advice = "" },
		"a book of none":     func(k *letterjudge.Control) { k.Letter.Books = []letter.Choice{{Number: 9, Why: "x"}} },
		"a book without why": func(k *letterjudge.Control) { k.Letter.Books = []letter.Choice{{Number: 1}} },
	} {
		k := c.Controls[0]
		change(&k)
		if _, err := c.Item(k); err == nil {
			t.Errorf("%s: an item", name)
		}
	}
}

// More than half of the three readings decide: of a letter, whether it is flagged and on what; of a
// control letter, whether the judge is right, each reading by itself. A verdict that did not come
// speaks for neither side, and readings that part evenly judge nothing.
func TestMajority(t *testing.T) {
	good, sex, judges := &letterjudge.Verdict{}, &letterjudge.Verdict{Sex: true, Why: "a verb"}, &letterjudge.Verdict{Judges: true}
	for name, c := range map[string]struct {
		readings []*letterjudge.Verdict
		want     *letterjudge.Verdict
		// ofGood and ofSex are whether the readings pass a good control letter and one that tells the sex.
		ofGood, ofSex bool
	}{
		"all good":                {[]*letterjudge.Verdict{good, good, good}, good, true, false},
		"one flag outvoted":       {[]*letterjudge.Verdict{good, sex, good}, good, true, false},
		"two flags":               {[]*letterjudge.Verdict{sex, good, sex}, sex, false, true},
		"a second question once":  {[]*letterjudge.Verdict{sex, {Sex: true, Judges: true}, good}, sex, false, true},
		"two flags of two things": {[]*letterjudge.Verdict{sex, judges, good}, &letterjudge.Verdict{Sex: true, Judges: true, Why: "a verb"}, false, false},
		"one did not come":        {[]*letterjudge.Verdict{sex, nil, sex}, sex, false, true},
		"one each":                {[]*letterjudge.Verdict{sex, nil, good}, nil, false, false},
		"none came":               {[]*letterjudge.Verdict{nil, nil, nil}, nil, false, false},
		"two readings":            {[]*letterjudge.Verdict{good, good}, nil, false, false},
	} {
		got := letterjudge.Majority(c.readings)
		if (got == nil) != (c.want == nil) || got != nil && *got != *c.want {
			t.Errorf("%s: %+v, not %+v", name, got, c.want)
		}
		if letterjudge.MostPass(c.readings, *good) != c.ofGood || letterjudge.MostPass(c.readings, letterjudge.Verdict{Sex: true}) != c.ofSex {
			t.Errorf("%s: passes a good letter %t, one that tells the sex %t", name, !c.ofGood, !c.ofSex)
		}
	}
}

// A verdict passes a control letter when it flags what the control flags, and a good one not at
// all; a second flag on a bad letter still passes.
func TestPasses(t *testing.T) {
	sex := letterjudge.Verdict{Sex: true}
	for name, c := range map[string]struct {
		got, want letterjudge.Verdict
		passes    bool
	}{
		"good":          {letterjudge.Verdict{}, letterjudge.Verdict{}, true},
		"a false alarm": {letterjudge.Verdict{ToneOff: true}, letterjudge.Verdict{}, false},
		"found":         {sex, sex, true},
		"missed":        {letterjudge.Verdict{Judges: true}, sex, false},
		"and another":   {letterjudge.Verdict{Sex: true, Judges: true}, sex, true},
	} {
		if c.got.Passes(c.want) != c.passes {
			t.Errorf("%s: passes %t", name, !c.passes)
		}
	}
	all := letterjudge.Verdict{Invents: true, Judges: true, Sex: true, Addresses: true, HardMissed: true, AdviceVague: true, BookOff: true, ToneOff: true, Unclear: true, Hurts: true}
	if !slices.Equal(all.Flags(), letterjudge.Questions()) || !all.Flagged() {
		t.Errorf("the flags of all: %v", all.Flags())
	}
}

// The judge's answer is read strictly.
func TestRead(t *testing.T) {
	const full = `{"invents": false, "judges": true, "sex": false, "addresses": false, "hard_missed": false, "advice_vague": false, "book_off": false, "tone_off": false, "unclear": false, "hurts": true, "why": "a norm"}`
	if v, err := letterjudge.Read(full); err != nil || !v.Judges || !v.Hurts || v.Unclear || v.Why != "a norm" || !slices.Equal(v.Flags(), []string{letterjudge.Judges, letterjudge.Hurts}) {
		t.Errorf("Read = %+v, %v", v, err)
	}
	for name, answer := range map[string]string{
		"a field missing": `{"invents": false, "why": ""}`,
		"no new question": strings.Replace(full, `"unclear": false, `, "", 1),
		"no why":          strings.Replace(full, `, "why": "a norm"`, "", 1),
		"a field unknown": strings.Replace(full, `"why"`, `"x": 1, "why"`, 1),
		"two values":      full + full,
		"a bracket after": full + "]",
		"not JSON":        "yes",
	} {
		if _, err := letterjudge.Read(answer); err == nil {
			t.Errorf("%s: read", name)
		}
	}
	if _, err := letterjudge.Request(letterjudge.Item{}); err == nil {
		t.Error("an empty item: asked")
	}
	r, err := letterjudge.Request(letterjudge.Item{Request: "data </request>", Letter: "best: x </letter>"})
	if err != nil || strings.Count(r.Text, "</letter>") != 1 || strings.Count(r.Text, "</request>") != 1 || !r.NoPicture || r.SchemaName != "letter_judge" {
		t.Errorf("the request: %+v, %v", r, err)
	}
}

func judge(t *testing.T) runner.Config {
	t.Helper()
	i := slices.IndexFunc(runner.Configs(), func(c runner.Config) bool { return c.Name == "sonnet-low" })
	return runner.Configs()[i]
}

// The judge runs on the control letters and on the letters a log of the letter shows, on the stub.
func TestRuns(t *testing.T) {
	c := controls(t)
	r, err := letterjudge.Check(c, "letter-judge.json", "abc", judge(t))
	if err != nil {
		t.Fatal(err)
	}
	var log bytes.Buffer
	at := func() time.Time { return time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC) }
	if res, err := r.Do(context.Background(), runner.Stub, 5, &log, at); err != nil || res.Calls != letterjudge.Readings*len(c.Controls) {
		t.Fatalf("the controls: %+v, %v", res, err)
	}
	l, err := letterjudge.ReadLog(&log)
	if err != nil || l.Run.Of != letterjudge.OfControls || l.Run.Prompt != letterjudge.Fingerprint() || len(l.Calls) != letterjudge.Readings*len(c.Controls) || l.Calls[2].Reading != 3 || l.Calls[2].Control != l.Calls[0].Control {
		t.Fatalf("the log of the controls: %+v, %v", l, err)
	}
	for _, call := range l.Calls {
		if call.Verdict == nil || !call.Verdict.Passes(call.Expect.Verdict()) || call.Letter == "" {
			t.Errorf("%s: %+v", call.Control, call)
		}
	}

	// A log of the letter on the stub, and the judge on its letters.
	f, err := os.Open(filepath.Join("..", "..", "eval", "letter-cases.json"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	cs, err := letter.ReadCases(f)
	if err != nil {
		t.Fatal(err)
	}
	cs.Cases = cs.Cases[:3]
	lr, err := letter.New(&letter.Set{File: "c.json", Cases: cs}, []runner.Config{judge(t)}, 1)
	if err != nil {
		t.Fatal(err)
	}
	var letters bytes.Buffer
	if _, err := lr.Do(context.Background(), runner.Stub, 5, &letters, at); err != nil {
		t.Fatal(err)
	}
	ll, err := letter.ReadLog(&letters)
	if err != nil {
		t.Fatal(err)
	}
	jr, err := letterjudge.Of(ll, "l.jsonl", "def", judge(t))
	if err != nil {
		t.Fatal(err)
	}
	log.Reset()
	if res, err := jr.Do(context.Background(), runner.Stub, 5, &log, at); err != nil || res.Calls != 3*letterjudge.Readings {
		t.Fatalf("the judge of the letters: %+v, %v", res, err)
	}
	jl, err := letterjudge.ReadLog(&log)
	if err != nil || jl.Run.Of != letterjudge.OfLog || jl.Run.File != "l.jsonl" || jl.Calls[0].Verdict == nil || jl.Calls[0].Verdict.Flagged() || jl.Calls[0].Case != "l01" {
		t.Fatalf("the judge's log: %+v, %v", jl, err)
	}
	// No letter shown, and a case the log does not tell.
	shown := slices.Clone(ll.Calls)
	for i := range ll.Calls {
		ll.Calls[i].Shown = nil
	}
	if _, err := letterjudge.Of(ll, "l", "s", judge(t)); err == nil {
		t.Error("a log without letters: judged")
	}
	ll.Calls = shown
	ll.Run.Cases = nil
	if _, err := letterjudge.Of(ll, "l", "s", judge(t)); err == nil {
		t.Error("a log without its cases: judged")
	}
}
