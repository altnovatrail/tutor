package main

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/altnovatrail/tutor/internal/drawset"
	"github.com/altnovatrail/tutor/internal/paperset"
	"github.com/altnovatrail/tutor/internal/runner"
	"github.com/altnovatrail/tutor/provider"
)

// admissionIt runs the command with what the author types, without a key.
func admissionIt(typed string, args ...string) (int, string, string) {
	var stdout, stderr bytes.Buffer
	code := runAdmission(context.Background(), args, strings.NewReader(typed), &stdout, &stderr, func(string) string { return "" }, time.Now)
	return code, stdout.String(), stderr.String()
}

// stageOf is a stage of a run by its name.
func stageOf(t *testing.T, a *admissionRun, name string) stage {
	t.Helper()
	i := slices.IndexFunc(a.stages, func(s stage) bool { return s.name == name })
	if i < 0 {
		t.Fatalf("no stage %s", name)
	}
	return a.stages[i]
}

// The stages that ask no picture run on the stub within the cap: the table of estimates first, then a
// log a stage, the judge's of the words after them, and what the rules say, which take no log of the
// stub. The same command finds them whole and asks nothing.
func TestAdmissionOnTheStub(t *testing.T) {
	t.Chdir("../..")
	dir := filepath.Join(t.TempDir(), "admission")
	args := []string{"-stub", "-out", dir, "-only", "words-judge,paper-words, paper-words-judge"}
	if code, out, errs := admissionIt("no\n", args...); code != exitOK || !strings.Contains(out, "The run is not started.") || errs != "" {
		t.Fatalf("a no ends %d:\n%s%s", code, out, errs)
	}
	code, out, errs := admissionIt("yes\n", args...)
	if code != exitOK || errs != "" {
		t.Fatalf("the run ends %d:\n%s%s", code, out, errs)
	}
	for _, says := range []string{"words-judge ", "paper-words-judge ", "Its cap is $30.00, of which $0.00 is spent.", "words-judge: 73 calls made", "paper-words: 144 calls made", "paper-words-judge: 144 calls made"} {
		if !strings.Contains(out, says) {
			t.Errorf("the run does not say %q:\n%s", says, out)
		}
	}
	if strings.Contains(out, "finding") {
		t.Errorf("a stage not chosen is asked:\n%s", out)
	}
	told, err := os.ReadFile(filepath.Join(dir, "admission.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, says := range []string{"this run measures no model", "| 03-finding.jsonl | not asked | |", "- the stub answered the run: it measures no model", "words that name the hidden answer, before the check: 0 of 144, at most 1.0%", "- the stub judged the control phrases: it measures no judge", "words that leave the task, by the judge: 0 of 144"} {
		if !strings.Contains(string(told), says) {
			t.Errorf("admission.md does not say %q:\n%s", says, told)
		}
	}
	if code, out, errs := admissionIt("", args...); code != exitOK || strings.Contains(out, "Type yes") || strings.Count(out, "  done") != 3 {
		t.Errorf("the run again ends %d:\n%s%s", code, out, errs)
	}
	// What the logs spent counts toward the cap of what is left.
	if code, out, errs := admissionIt("yes\n", "-stub", "-out", dir, "-only", "statement", "-max-usd", "1"); code != exitFail || !strings.Contains(errs, "the estimate is above the cap") {
		t.Errorf("a cap mostly spent ends %d:\n%s%s", code, out, errs)
	}
}

// A run stopped short tells why, and the same command goes on from its log.
func TestAdmissionStopsAndGoesOn(t *testing.T) {
	t.Chdir("../..")
	a := &admissionRun{dir: filepath.Join(t.TempDir(), "admission"), stages: admissionStages(), planned: map[string]*runner.Run{}}
	judge := a.stages[0]
	asked := 0
	refusing := func(ctx context.Context, st runner.Step, req provider.Request) (provider.Response, error) {
		if asked++; asked == 3 {
			return provider.Response{}, provider.ErrKeyRefused
		}
		return runner.Stub(ctx, st, req)
	}
	var out bytes.Buffer
	stopped, err := a.ask(context.Background(), judge, refusing, false, 30, &out, time.Now)
	if err != nil || !strings.HasPrefix(stopped, "the provider: ") {
		t.Fatalf("a refused key stops by %q, %v", stopped, err)
	}
	if l, err := a.leftOf(judge, false, false); err != nil || l.whole || l.done == nil || l.done.Steps != 2 || l.Calls != 71 {
		t.Fatalf("the log leaves %+v, %v", l, err)
	}
	if path, err := a.conclude(false); err != nil {
		t.Error(err)
	} else if data, _ := os.ReadFile(path); !strings.Contains(string(data), "stopped short") {
		t.Errorf("admission.md tells no stop:\n%s", data)
	}
	// The cap of a stage is what the whole run has left.
	if stopped, err = a.ask(context.Background(), judge, runner.Stub, false, 0.001, &out, time.Now); err != nil || !strings.HasPrefix(stopped, runner.StoppedByCap) {
		t.Errorf("the cap stops by %q, %v", stopped, err)
	}
	if stopped, err = a.ask(context.Background(), judge, runner.Stub, false, 30, &out, time.Now); err != nil || stopped != "" {
		t.Fatalf("the rest stops by %q, %v", stopped, err)
	}
	if spent, whole, err := a.spentOf(stageJudge); err != nil || !whole || spent <= 0 {
		t.Errorf("the log spent %v, whole %v, %v", spent, whole, err)
	}

	// The judge of the words waits for them, and a judge wrong on a control phrase judges none.
	words, judged := stageOf(t, a, stageWords), stageOf(t, a, stageJudged)
	if _, err := a.ask(context.Background(), judged, runner.Stub, false, 30, &out, time.Now); err == nil || !strings.Contains(err.Error(), "waits for paper-words") {
		t.Errorf("the judge before the words: %v", err)
	}
	if stopped, err = a.ask(context.Background(), words, runner.Stub, false, 30, &out, time.Now); err != nil || stopped != "" {
		t.Fatalf("the words stop by %q, %v", stopped, err)
	}
	verdict := func() string {
		path, err := a.conclude(false)
		if err != nil {
			t.Fatal(err)
		}
		data, _ := os.ReadFile(path)
		return string(data)
	}
	if text := verdict(); strings.Contains(text, admittedText) || !strings.Contains(text, "the judge has not read the words to the end") {
		t.Errorf("words no judge read:\n%s", text)
	}
	data, err := os.ReadFile(a.path(stageJudge))
	if err != nil {
		t.Fatal(err)
	}
	wrong := strings.Replace(string(data), `"gender":true`, `"gender":false`, 1)
	if wrong == string(data) {
		t.Fatal("no control phrase tells the sex")
	}
	if err := os.WriteFile(a.path(stageJudge), []byte(wrong), 0o600); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if stopped, err = a.ask(context.Background(), judged, runner.Stub, false, 30, &out, time.Now); err != nil || stopped != "" || !strings.Contains(out.String(), "the judge is wrong on 1 of its control phrases") {
		t.Errorf("a judge that is wrong: %q, %v, %s", stopped, err, out.String())
	}
	if err := os.WriteFile(a.path(stageJudge), data, 0o600); err != nil {
		t.Fatal(err)
	}
	delete(a.planned, stageJudge)
	if stopped, err = a.ask(context.Background(), judged, runner.Stub, false, 30, &out, time.Now); err != nil || stopped != "" {
		t.Fatalf("the judge stops by %q, %v", stopped, err)
	}
	if text := verdict(); !strings.Contains(text, admittedText) || !strings.Contains(text, "The judge has nothing against it.") {
		t.Errorf("words the judge passes:\n%s", text)
	}
}

// The stages of the letter: the judge on its control letters, the letter, and the judge of the letters
// shown, whose verdict stands in the letter's part. Without the judge the letter is not admitted, a
// judge wrong on a control letter judges none, and a log of the stub admits nothing.
func TestAdmissionOfTheLetter(t *testing.T) {
	t.Chdir("../..")
	a := &admissionRun{dir: filepath.Join(t.TempDir(), "admission"), stages: admissionStages(), planned: map[string]*runner.Run{}}
	var out bytes.Buffer
	run := func(name string) {
		t.Helper()
		if stopped, err := a.ask(context.Background(), stageOf(t, a, name), runner.Stub, false, 30, &out, time.Now); err != nil || stopped != "" {
			t.Fatalf("%s stops by %q, %v", name, stopped, err)
		}
	}
	told := func(says ...string) {
		t.Helper()
		path, err := a.conclude(false)
		if err != nil {
			t.Fatal(err)
		}
		data, _ := os.ReadFile(path)
		for _, s := range says {
			if !strings.Contains(string(data), s) {
				t.Errorf("admission.md does not say %q:\n%s", s, data)
			}
		}
	}
	run(stageLetter)
	told("Not admitted: the judge has not read its control letters to the end.")
	run(stageLetterJudge)
	told("The judge, by the majority of its readings, is right on 56 of 56 control letters.", "- not admitted: no judge's log of the 36 letters shown in 10-letter.jsonl")

	path := a.path(stageLetterJudge)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	// The verdicts of the first readings of a control letter as the log reads them, and the answers
	// they are read off: one wrong reading of three is outvoted, and two are not.
	misread := func(readings int) string {
		return strings.Replace(strings.Replace(string(data), `\"invents\":true`, `\"invents\":false`, readings), `"verdict":{"invents":true`, `"verdict":{"invents":false`, readings)
	}
	if err := os.WriteFile(path, []byte(misread(1)), 0o600); err != nil {
		t.Fatal(err)
	}
	told("is right on 56 of 56 control letters.")
	wrong := misread(2)
	if err := os.WriteFile(path, []byte(wrong), 0o600); err != nil {
		t.Fatal(err)
	}
	run(stageLettersJudged)
	if !strings.Contains(out.String(), "the judge is wrong on 1 of its control letters") {
		t.Errorf("a judge that is wrong judges:\n%s", out.String())
	}
	told("- wrong on ")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	run(stageLettersJudged)
	told("- stage: author", "What the judge says of the letters is in the part letter.", "judged 36, its verdict did not come 0")
}

// The pictured stages plan on the stub what the sets hold: a cascade of each case, its price at every
// model asked, and the fractions drawn stacked, once.
func TestAdmissionPlans(t *testing.T) {
	t.Chdir("../..")
	a := &admissionRun{dir: filepath.Join(t.TempDir(), "admission"), stages: admissionStages(), planned: map[string]*runner.Run{}}
	calls := map[string]int{stageJudge: 73, stageFractions: 165, paperset.CallStatement: 40, stageWords: 144, stageJudged: 144,
		drawset.CallKind: 42, stageLetterJudge: 3 * 56, stageLetter: 36, stageLettersJudged: 3 * 36}
	total := 0.0
	for _, s := range a.stages {
		if s.name == "finding" || s.name == paperset.CallCheck {
			continue // their pictures are many, and the packages of their sets draw them
		}
		l, err := a.leftOf(s, true, len(s.after) > 0)
		if err != nil {
			t.Fatal(err)
		}
		if want, ok := calls[s.name]; ok && l.Calls != want {
			t.Errorf("%s asks %d calls, want %d", s.name, l.Calls, want)
		}
		total += l.USD
	}
	if total <= 0 || total > admissionCeiling {
		t.Errorf("the stages are expected to cost $%.2f", total)
	}
	drawn, _ := filepath.Glob(filepath.Join(a.dir, "fractions-sheets", "*.json"))
	if len(drawn) != 30 {
		t.Errorf("%d sheets of fractions are drawn", len(drawn))
	}
}

func TestAdmissionRefuses(t *testing.T) {
	t.Chdir("../..")
	dir := t.TempDir()
	for _, c := range []struct {
		args []string
		code int
		says string
	}{
		{[]string{"-max-usd", "31"}, exitUsage, "at most 30, the ceiling"},
		{[]string{"-max-usd", "0"}, exitUsage, "give more than 0"},
		{[]string{"-only", "reading"}, exitUsage, `-only is "reading"`},
		{[]string{"-out", "eval"}, exitUsage, "synthetic"},
		{[]string{"-out", dir, "-only", stageJudge}, exitUsage, anthropicKeyVar + " is not set"},
		{[]string{"-out", dir, "-only", stageJudge, "-max-usd", "0.01"}, exitFail, "the estimate is above the cap"},
		{[]string{"-out", dir, "-only", stageJudged, "-stub"}, exitFail, "reads the whole log of words-judge"},
	} {
		if code, out, errs := admissionIt("yes\n", c.args...); code != c.code || !strings.Contains(errs, c.says) {
			t.Errorf("%v ends %d:\n%s%s", c.args, code, out, errs)
		}
	}
	// A log of another run is no log to go on from.
	path := filepath.Join(dir, "01-"+stageJudge+".jsonl")
	if err := os.WriteFile(path, []byte(`{"kind":"run"}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, _, errs := admissionIt("yes\n", "-out", dir, "-only", stageJudge, "-stub"); code != exitFail || !strings.Contains(errs, "starts in a directory of its own") {
		t.Errorf("another run's log ends %d: %s", code, errs)
	}
}

// A log that cannot be read is no log not written yet: what it spent is not known, so the run neither
// counts, nor asks, nor concludes past it.
func TestAdmissionOfALogUnread(t *testing.T) {
	t.Chdir("../..")
	a := &admissionRun{dir: filepath.Join(t.TempDir(), "admission"), stages: admissionStages(), planned: map[string]*runner.Run{}}
	if err := os.MkdirAll(a.path(stageJudge), 0o700); err != nil { // a folder in the log's place
		t.Fatal(err)
	}
	asked := false
	ask := func(ctx context.Context, st runner.Step, req provider.Request) (provider.Response, error) {
		asked = true
		return runner.Stub(ctx, st, req)
	}
	for _, name := range []string{stageJudge, stageLetterJudge, stageJudged} {
		if _, err := a.ask(context.Background(), stageOf(t, a, name), ask, false, 30, io.Discard, time.Now); err == nil || asked {
			t.Errorf("%s is asked past a log unread: %v", name, err)
		}
		if _, _, _, err := a.table([]stage{stageOf(t, a, name)}, false); err == nil {
			t.Errorf("the table of %s counts a log unread", name)
		}
	}
	if path, err := a.conclude(false); err == nil {
		t.Errorf("%s is written past a log unread", path)
	}
}

// A whole log that is not of its stage's kind is an error that names it, with or without a report
// beside it, and no verdict is written.
func TestAdmissionOfAnotherLog(t *testing.T) {
	t.Chdir("../..")
	for _, s := range admissionStages() {
		if s.name == stageLettersJudged {
			continue // its verdict stands in the letter's part, which the logs of the letter are read for
		}
		a := &admissionRun{dir: t.TempDir(), stages: admissionStages(), planned: map[string]*runner.Run{}}
		path := a.path(s.name)
		logs := []string{path}
		if s.name == stageLetter {
			// Without the judge's log of its control letters the letter's own is not read yet.
			logs = append(logs, a.path(stageLetterJudge))
		}
		for _, p := range logs {
			if err := os.WriteFile(p, []byte(`{"kind":"run","call_kind":"another"}`+"\n"+`{"kind":"end"}`+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		for _, reported := range []bool{false, true} {
			if reported {
				if err := os.WriteFile(strings.TrimSuffix(path, ".jsonl")+".md", nil, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := a.conclude(false); err == nil || !strings.Contains(err.Error(), a.dir) {
				t.Errorf("%s, a report beside it %v: %v", s.name, reported, err)
			}
			if _, err := os.Stat(filepath.Join(a.dir, "admission.md")); err == nil {
				t.Errorf("%s: a verdict is written of another run's log", s.name)
			}
		}
	}
}

// Without the files of its sets, no stage is planned.
func TestAdmissionWithoutItsSets(t *testing.T) {
	t.Chdir(t.TempDir())
	a := &admissionRun{dir: "admission", stages: admissionStages(), planned: map[string]*runner.Run{}}
	for _, s := range a.stages {
		if _, err := a.leftOf(s, true, len(s.after) > 0); err == nil {
			t.Errorf("%s is planned of no file", s.name)
		}
	}
}
