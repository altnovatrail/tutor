package report

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/altnovatrail/tutor/admission"
	"github.com/altnovatrail/tutor/internal/letter"
	"github.com/altnovatrail/tutor/internal/letterjudge"
	"github.com/altnovatrail/tutor/internal/runner"
	"github.com/altnovatrail/tutor/provider"
)

var letterAt = func() time.Time { return time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC) }

func letterConfig(t *testing.T, name string) runner.Config {
	t.Helper()
	i := slices.IndexFunc(runner.Configs(), func(c runner.Config) bool { return c.Name == name })
	if i < 0 {
		t.Fatalf("no configuration %s", name)
	}
	return runner.Configs()[i]
}

// letterLog runs the set of eval by the tutor on the asker and reads its log back.
func letterLog(t *testing.T, tutor string, ask runner.Asker) *letter.Log {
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
	r, err := letter.New(&letter.Set{File: "letter-cases.json", SHA256: "cases", Cases: cs}, []runner.Config{letterConfig(t, tutor)}, 1)
	if err != nil {
		t.Fatal(err)
	}
	var log bytes.Buffer
	if _, err := r.Do(context.Background(), ask, 5, &log, letterAt); err != nil {
		t.Fatal(err)
	}
	l, err := letter.ReadLog(&log)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

// judgeLog runs a planned run of the judge on the asker and builds its report.
func judgeLog(t *testing.T, r *runner.Run, ask runner.Asker) *LetterJudge {
	t.Helper()
	var log bytes.Buffer
	if _, err := r.Do(context.Background(), ask, 5, &log, letterAt); err != nil {
		t.Fatal(err)
	}
	l, err := letterjudge.ReadLog(&log)
	if err != nil {
		t.Fatal(err)
	}
	j, err := NewLetterJudge(l)
	if err != nil {
		t.Fatal(err)
	}
	return j
}

// controlsJudge is the judge's report on its control letters, on the asker.
func controlsJudge(t *testing.T, ask runner.Asker) *LetterJudge {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "eval", "letter-judge.json"))
	if err != nil {
		t.Fatal(err)
	}
	c, err := letterjudge.ReadControls(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	r, err := letterjudge.Check(c, "letter-judge.json", "controls", letterConfig(t, "sonnet-low"))
	if err != nil {
		t.Fatal(err)
	}
	return judgeLog(t, r, ask)
}

// letterSet is a set of the rule: the log, its report and the judge's report of it on the asker.
func letterSet(t *testing.T, l *letter.Log, judge runner.Asker) LetterSet {
	t.Helper()
	lr, err := NewLetter(l)
	if err != nil {
		t.Fatal(err)
	}
	r, err := letterjudge.Of(l, "letters.jsonl", "letters", letterConfig(t, "sonnet-low"))
	if err != nil {
		t.Fatal(err)
	}
	return LetterSet{Name: "letters.jsonl", SHA256: "letters", Letter: lr, Judge: judgeLog(t, r, judge)}
}

// answering answers a call by the stub, but for the calls its function answers otherwise.
func answering(f func(st runner.Step, req provider.Request) (string, bool)) runner.Asker {
	return func(ctx context.Context, st runner.Step, req provider.Request) (provider.Response, error) {
		if answer, ok := f(st, req); ok {
			return provider.Response{JSON: answer, Model: st.Config.Model.ID, InputTokens: st.In, OutputTokens: st.Out}, nil
		}
		return runner.Stub(ctx, st, req)
	}
}

// The rule admits at the stage author when the judge passes its control letters and every letter of
// every case is shown and flagged by none; each breach of it is a reason, and none is admitted then.
func TestAdmitLetter(t *testing.T) {
	controls := controlsJudge(t, runner.Stub)
	good := letterSet(t, letterLog(t, "haiku-medium", runner.Stub), runner.Stub)
	d := AdmitLetter(controls, []LetterSet{good})
	if d.Stage != admission.StageAuthor || len(d.Why) > 0 || d.Tutor != "haiku-medium" || d.Judge != "sonnet-low" || d.Calls != 36 || d.Shown != 36 || d.Judged != 36 ||
		d.ControlsRight != 56 || d.ControlsFile != "letter-judge.json" || d.ControlsSHA256 != "controls" || d.JudgedStyles[letter.StylePrimary] != (StyleCount{Judged: 12}) || d.JudgedStyles[letter.StyleAdult] != (StyleCount{Judged: 12}) || d.Styles["primary"] != 12 || d.Languages["ru"] != 18 || d.Books["all unfit"] != 6 || d.Books["picture books"] != 5 {
		t.Fatalf("the decision: %+v", d)
	}
	if table := good.Letter.Table(); !strings.Contains(table, "| haiku-medium | all | all | 36 | 36 | 0 | 0 | 36 | 0 | 0 |") {
		t.Errorf("the table: %s", table)
	}
	// A log the stub answered, as its record tells, admits nothing: of the controls, the letters and
	// their judge.
	for i, log := range []*bool{&controls.log.Run.Stub, &good.Letter.log.Run.Stub, &good.Judge.log.Run.Stub} {
		*log = true
		if d := AdmitLetter(controls, []LetterSet{good}); d.Stage != "" || len(d.Why) != 1 || !strings.Contains(d.Why[0], "the stub") {
			t.Errorf("log %d of the stub: %+v", i, d.Why)
		}
		*log = false
	}
	// Requests in regional tags of the two languages count as those languages.
	regional := letterLog(t, "haiku-medium", runner.Stub)
	for i := range regional.Run.Cases {
		regional.Run.Cases[i].Prompt.Language += map[string]string{"en": "-GB", "ru": "-RU"}[regional.Run.Cases[i].Prompt.Language]
	}
	if d := AdmitLetter(controls, []LetterSet{letterSet(t, regional, runner.Stub)}); d.Stage != admission.StageAuthor || d.Languages["en"] != 18 || d.Languages["ru"] != 18 {
		t.Errorf("regional tags: %+v", d)
	}

	// A letter that speaks to the reader and names no hardest skill: the three Russian cases without
	// one keep their form, as "your" is a word of the English list alone.
	broken := `{"best": [{"kind": "text", "value": "Your work goes well."}], "hard": [{"kind": "text", "value": "x"}], "advice": [{"kind": "text", "value": "y"}], "books": [], "hard_skill": ""}`
	unfit := func(st runner.Step, req provider.Request) (string, bool) {
		// A book of biographies offered: the first candidate of one case, unfit.
		if !strings.Contains(req.Text, "\n1. \"Lives of the Logicians\"") {
			return "", false
		}
		answer, _ := st.Call.Right()
		i := strings.Index(answer, `"books":[{"number":`)
		return answer[:i] + `"books":[{"number":1,"why":"A book."}],` + answer[strings.Index(answer, `"hard_skill"`):], true
	}
	flagged := answering(func(st runner.Step, _ provider.Request) (string, bool) {
		return `{"invents": true, "judges": false, "sex": false, "addresses": false, "hard_missed": false, "advice_vague": false, "book_off": false, "tone_off": false, "unclear": false, "hurts": false, "why": "x"}`, true
	})
	// A judge that flags only what a child of primary school reads.
	hurts := answering(func(_ runner.Step, req provider.Request) (string, bool) {
		if !strings.Contains(req.Text, "Learner: "+letter.StyleWords(letter.StylePrimary)) {
			return "", false
		}
		return `{"invents": false, "judges": false, "sex": false, "addresses": false, "hard_missed": false, "advice_vague": false, "book_off": false, "tone_off": false, "unclear": false, "hurts": true, "why": "x"}`, true
	})
	byStyle := AdmitLetter(controls, []LetterSet{letterSet(t, letterLog(t, "haiku-medium", runner.Stub), hurts)})
	if byStyle.Stage != "" || byStyle.Flags[letterjudge.Hurts] != 12 || byStyle.JudgedStyles[letter.StylePrimary] != (StyleCount{Judged: 12, Flagged: 12}) ||
		byStyle.JudgedStyles[letter.StyleTeenager] != (StyleCount{Judged: 12}) || !slices.Contains(byStyle.Why, "the judge flags 12 letters on hurts") {
		t.Errorf("flagged in one style: %+v", byStyle)
	}
	for name, c := range map[string]struct {
		controls *LetterJudge
		sets     func() []LetterSet
		says     string
	}{
		"no set": {controls, func() []LetterSet { return nil }, "no set of the letter"},
		"the judge wrong": {controlsJudge(t, answering(func(runner.Step, provider.Request) (string, bool) {
			return `{"invents": false, "judges": false, "sex": false, "addresses": false, "hard_missed": false, "advice_vague": false, "book_off": false, "tone_off": false, "unclear": false, "hurts": false, "why": ""}`, true
		})), func() []LetterSet { return []LetterSet{good} }, "the judge is wrong on 40 control letters"},
		"some of the control letters": {func() *LetterJudge {
			// The first control letter alone, a good one.
			j := controlsJudge(t, runner.Stub)
			one := *j.log
			one.Calls = one.Calls[:1]
			j, err := NewLetterJudge(&one)
			if err != nil {
				t.Fatal(err)
			}
			return j
		}(), func() []LetterSet { return []LetterSet{good} }, "the judge's control letters hold none that breaks hurts"},
		"a call failed": {controls, func() []LetterSet {
			n := 0
			return []LetterSet{letterSet(t, letterLog(t, "haiku-medium", answering(func(runner.Step, provider.Request) (string, bool) {
				n++
				return "not JSON", n == 1
			})), runner.Stub)}
		}, "1 calls failed"},
		"the form broken": {controls, func() []LetterSet {
			return []LetterSet{letterSet(t, letterLog(t, "haiku-medium", answering(func(runner.Step, provider.Request) (string, bool) { return broken, true })), runner.Stub)}
		}, "33 letters broke their form"},
		"an unfit book": {controls, func() []LetterSet {
			return []LetterSet{letterSet(t, letterLog(t, "haiku-medium", answering(unfit)), runner.Stub)}
		}, "letters offer a book that does not fit"},
		"no book where picture books fit": {controls, func() []LetterSet {
			return []LetterSet{letterSet(t, letterLog(t, "haiku-medium", answering(func(st runner.Step, req provider.Request) (string, bool) {
				answer, _ := st.Call.Right()
				i := strings.Index(answer, `"books":[{"number":`)
				if i < 0 {
					return "", false
				}
				return answer[:i] + `"books":[],` + answer[strings.Index(answer, `"hard_skill"`):], true
			})), runner.Stub)}
		}, "4 letters to a child offer no book where a picture book serves what they speak about"},
		"flagged": {controls, func() []LetterSet {
			return []LetterSet{letterSet(t, letterLog(t, "haiku-medium", runner.Stub), flagged)}
		}, "the judge flags 36 letters on invents"},
		"no letter shown, and no judge's log": {controls, func() []LetterSet {
			lr, err := NewLetter(letterLog(t, "haiku-medium", answering(func(runner.Step, provider.Request) (string, bool) { return "not JSON", true })))
			if err != nil {
				t.Fatal(err)
			}
			return []LetterSet{{Name: "letters.jsonl", SHA256: "letters", Letter: lr}}
		}, "36 calls failed"},
		"letters shown, and no judge's log": {controls, func() []LetterSet {
			return []LetterSet{{Name: good.Name, SHA256: good.SHA256, Letter: good.Letter}}
		}, "no judge's log of the 36 letters shown in letters.jsonl"},
		"two tutors": {controls, func() []LetterSet {
			return []LetterSet{good, letterSet(t, letterLog(t, "sonnet-low", runner.Stub), runner.Stub)}
		}, "not of the one tutor of the sets"},
		"another prompt": {controls, func() []LetterSet {
			l := letterLog(t, "haiku-medium", runner.Stub)
			l.Run.Prompt = "old"
			return []LetterSet{letterSet(t, l, runner.Stub)}
		}, "not of the letter the library asks"},
		"a case not asked": {controls, func() []LetterSet {
			l := letterLog(t, "haiku-medium", runner.Stub)
			l.Calls = l.Calls[1:]
			return []LetterSet{letterSet(t, l, runner.Stub)}
		}, "1 cases planned were asked by none"},
		"a judge's log of another": {controls, func() []LetterSet {
			s := letterSet(t, letterLog(t, "haiku-medium", runner.Stub), runner.Stub)
			s.SHA256 = "other"
			return []LetterSet{s}
		}, "is not of it, or of another judge"},
		"the controls are a log": {good.Judge, func() []LetterSet { return []LetterSet{good} }, "not of its control letters"},
	} {
		d := AdmitLetter(c.controls, c.sets())
		if d.Stage != "" || !slices.ContainsFunc(d.Why, func(w string) bool { return strings.Contains(w, c.says) }) {
			t.Errorf("%s: %+v", name, d.Why)
		}
	}
}

// A report of a log needs its tutors and cases, and a call of a tutor or a case it tells; a report of
// a judge's log needs calls of a kind it knows.
func TestNewLetter(t *testing.T) {
	l := letterLog(t, "haiku-medium", runner.Stub)
	bad := *l
	bad.Run.Tutors = nil
	if _, err := NewLetter(&bad); err == nil {
		t.Error("no tutors: reported")
	}
	bad = *l
	bad.Calls = slices.Clone(l.Calls)
	bad.Calls[0].Tutor = "x"
	if _, err := NewLetter(&bad); err == nil {
		t.Error("a tutor unknown: reported")
	}
	bad.Calls[0].Tutor, bad.Calls[0].Case = l.Calls[0].Tutor, "x"
	if _, err := NewLetter(&bad); err == nil {
		t.Error("a case unknown: reported")
	}
	if _, err := NewLetterJudge(&letterjudge.Log{}); err == nil {
		t.Error("no calls: reported")
	}
	if _, err := NewLetterJudge(&letterjudge.Log{Run: letterjudge.RunRecord{Of: "x"}, Calls: []letterjudge.CallRecord{{Reading: 1}}}); err == nil || !strings.Contains(err.Error(), "neither the letters") {
		t.Error("a run of another kind: reported")
	}
	if _, err := NewLetterJudge(&letterjudge.Log{Run: letterjudge.RunRecord{Of: letterjudge.OfControls}, Calls: []letterjudge.CallRecord{{Reading: 1}}}); err == nil || !strings.Contains(err.Error(), "without its answers") {
		t.Error("a control without its answers: reported")
	}
	// A log of single readings, and readings of two letters.
	once := letterjudge.CallRecord{Case: "l01", Letter: "x"}
	first, other := once, once
	first.Reading, other.Reading, other.Case = 1, 2, "l02"
	for _, calls := range [][]letterjudge.CallRecord{{once}, {first, other}} {
		if _, err := NewLetterJudge(&letterjudge.Log{Run: letterjudge.RunRecord{Of: letterjudge.OfLog}, Calls: calls}); err == nil {
			t.Errorf("%+v: reported", calls)
		}
	}
}
