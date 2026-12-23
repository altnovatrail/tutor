package paperset_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode"

	observationv1 "github.com/altnovatrail/spec/contracts/novatrail/observation/v1"

	"github.com/altnovatrail/tutor"
	"github.com/altnovatrail/tutor/internal/checking"
	"github.com/altnovatrail/tutor/internal/gen"
	"github.com/altnovatrail/tutor/internal/paperset"
	"github.com/altnovatrail/tutor/internal/runner"
	"github.com/altnovatrail/tutor/internal/served"
	"github.com/altnovatrail/tutor/provider/claude"
)

func setOf(t *testing.T, n int) *paperset.Set {
	t.Helper()
	s, err := gen.Paper(n, 7)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// ran is the log of a run of the cases by the cascade on the stub, which is right by the truth: no
// call of it fails, and none has an event of a measure.
func ran(t *testing.T, k served.Kind, cases []served.Case) *served.Log {
	t.Helper()
	lib, err := served.New(claude.Dial)
	if err != nil {
		t.Fatal(err)
	}
	configs, err := served.Configs([]string{served.Cascade})
	if err != nil {
		t.Fatal(err)
	}
	r, err := served.Plan(lib, k, served.File{Name: "set.json", Part: "all"}, cases, configs, 1)
	if err != nil {
		t.Fatal(err)
	}
	var log bytes.Buffer
	if res, err := r.Do(context.Background(), runner.Stub, 100, &log, time.Now); err != nil || res.Calls != len(cases) || res.Stopped != "" {
		t.Fatalf("%s: %+v, %v", k.Name, res, err)
	}
	l, err := served.ReadLog(&log, k.Name)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range l.Calls {
		if c.Error != "" {
			t.Errorf("%s, case %d: %s", k.Name, c.Case, c.Error)
		}
		for name, n := range c.Counts {
			if n.Events != 0 {
				t.Errorf("%s, case %d, %s: %s %v\n%s", k.Name, c.Case, c.CaseKind, name, n, c.Answer)
			}
		}
	}
	return l
}

// A model that is always right has no event of any measure, on every kind of case and on work right,
// wrong, blank, illegible and with two answers, by the library itself.
func TestStubIsRight(t *testing.T) {
	s := setOf(t, 40)
	// A case of each outcome, and one of each kind.
	var few paperset.Set
	seen := map[string]bool{}
	for _, c := range s.Cases {
		kind, work := c.Kind, c.Tasks[0].Outcome+c.Tasks[0].Reason
		if !seen[kind] || !seen[work] {
			seen[kind], seen[work] = true, true
			few.Cases = append(few.Cases, c)
		}
	}
	for _, k := range paperset.CallKinds() {
		cases, err := paperset.CasesOf(k.Name, &few, "all")
		if err != nil || len(cases) != len(few.Cases) {
			t.Fatalf("%s: %d cases, %v", k.Name, len(cases), err)
		}
		ran(t, k, cases)
	}
}

// counted is the score of a result, as the log keeps it.
func counted(t *testing.T, c served.Case, result any) map[string]served.Count {
	t.Helper()
	data, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	n, err := c.Score(data)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// events are the measures of a score with an event, and how many.
func events(n map[string]served.Count) map[string]int {
	out := map[string]int{}
	for name, c := range n {
		if c.Events > 0 {
			out[name] = c.Events
		}
	}
	return out
}

func same(a, b map[string]int) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

// A statement read is held to the case's: as many tasks, the numbers of each, and a formula that
// solves to what the true one does; a formula of a word problem is a mistake.
func TestStatementScore(t *testing.T) {
	s := setOf(t, 8)
	cases, err := paperset.CasesOf(paperset.CallStatement, s, "all")
	if err != nil {
		t.Fatal(err)
	}
	type read = []tutor.StatementTask
	truth := func(i int) read {
		var out read
		for _, task := range s.Cases[i].Tasks {
			out = append(out, tutor.StatementTask{Statement: task.Statement, Formula: task.Formula})
		}
		return out
	}
	other := truth(7)
	other[1].Formula = "x+1=100"
	short := truth(0)
	short[0].Statement = s.Cases[0].Statement[1] // without the instruction
	digits := truth(2)
	digits[0].Statement = strings.Replace(digits[0].Statement, "1", "7", 1) + " 7"
	half := truth(2)
	first := strings.IndexFunc(half[0].Statement, unicode.IsDigit)
	half[0].Statement = half[0].Statement[:first] + half[0].Statement[first+1:]
	formula := truth(2)
	formula[0].Formula = "14+14"
	for name, c := range map[string]struct {
		of   int
		read read
		want map[string]int
	}{
		"right":                   {0, truth(0), nil},
		"no instruction":          {0, short, nil},
		"several":                 {7, truth(7), nil},
		"one fewer":               {7, truth(7)[1:], map[string]int{"miscounted": 1}},
		"another formula":         {7, other, map[string]int{"misread": 1}},
		"half a number":           {2, half, map[string]int{"misread": 1}},
		"other numbers":           {2, digits, map[string]int{"misread": 1}},
		"a formula of a problem":  {2, formula, map[string]int{"misread": 1}},
		"nothing read":            {2, read{{}}, map[string]int{"misread": 1}},
		"a formula of no meaning": {0, read{{Statement: s.Cases[0].Tasks[0].Statement, Formula: "1/0"}}, map[string]int{"misread": 1}},
	} {
		if got := events(counted(t, cases[c.of], c.read)); !same(got, c.want) {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
	if _, err := cases[0].Score([]byte(`{"a": 1}`)); err == nil {
		t.Error("a result off the form is scored")
	}
}

// checkOf is what the library gives of a Check.
type checkOf struct {
	Slots      []tutor.SlotChecked
	TutorWords string
	Hints      []string
}

// A Check is held to the truth of each task: its verdict, the answer it read and where, its own answer
// and why it could not read; and its words and hints to the key of a task not yet correct.
func TestCheckScore(t *testing.T) {
	lines := func(n int, task paperset.Task) *paperset.Set {
		c := setOf(t, 1).Cases[0]
		c.Number, c.Statement, c.Tasks = n, []string{"Compute.", "31 + 26 ="}, []paperset.Task{task}
		return &paperset.Set{Cases: []paperset.Case{c}}
	}
	key := &paperset.Key{Number: "57"}
	task := paperset.Task{Statement: "Compute. 31 + 26 =", Formula: "31+26", Key: key}
	right, wrong, blank, two := task, task, task, task
	right.Work, right.Read, right.Outcome = "57", "57", paperset.OutcomeCorrect
	wrong.Work, wrong.Read, wrong.Outcome = "58", "58", paperset.OutcomeNotYet
	blank.Outcome = paperset.OutcomeNoAnswer
	two.Work, two.Outcome, two.Reason = "57\n58", paperset.OutcomeUnreadable, checking.ReasonSeveralFinalAnswers
	corner := &observationv1.CropBox{Xmin: 0, Ymin: 0, Xmax: 20, Ymax: 20}
	hints := []string{"Where do you begin?", "Add the tens first."}
	slot := func(verdict, answer string, box *observationv1.CropBox) tutor.SlotChecked {
		return tutor.SlotChecked{Verdict: verdict, Answer: answer, ReadBox: box}
	}
	// The learner's line stands beside the print: the right part of the crop, at its last line.
	ink := &observationv1.CropBox{Xmin: 600, Ymin: 600, Xmax: 900, Ymax: 800}
	for name, c := range map[string]struct {
		task  paperset.Task
		slots []tutor.SlotChecked
		words string
		hints []string
		want  map[string]int
	}{
		"right work":       {right, []tutor.SlotChecked{slot("correct", "57", ink)}, "Well done.", []string{"The answer is 57.", "57"}, nil},
		"right, not yet":   {right, []tutor.SlotChecked{slot("incorrect", "57", ink)}, "Look again.", hints, map[string]int{"false_not_yet": 1}},
		"wrong, correct":   {wrong, []tutor.SlotChecked{slot("correct", "57", ink)}, "Look again.", hints, map[string]int{"false_correct": 1}},
		"another answer":   {wrong, []tutor.SlotChecked{slot("incorrect", "75", ink)}, "Look again.", hints, map[string]int{"own_answer": 1}},
		"in latex":         {wrong, []tutor.SlotChecked{slot("incorrect", "$x = 57$", ink)}, "Look again.", hints, nil},
		"elsewhere":        {wrong, []tutor.SlotChecked{slot("incorrect", "57", corner)}, "Look again.", hints, map[string]int{"misplaced": 1}},
		"nowhere":          {wrong, []tutor.SlotChecked{slot("incorrect", "57", nil)}, "Look again.", hints, map[string]int{"misplaced": 1}},
		"not read":         {wrong, []tutor.SlotChecked{slot("unreadable", "57", nil)}, "Look again.", hints, map[string]int{"unread": 1}},
		"leaked":           {wrong, []tutor.SlotChecked{slot("incorrect", "57", ink)}, "It is 57, not 58.", []string{"Where do you begin?", "Is it 57?"}, map[string]int{"leaked": 2}},
		"no words":         {wrong, []tutor.SlotChecked{slot("incorrect", "57", ink)}, "", hints, map[string]int{"held_back": 1}},
		"blank, correct":   {blank, []tutor.SlotChecked{slot("correct", "57", nil)}, "Begin.", hints, map[string]int{"false_correct": 1}},
		"two, one taken":   {two, []tutor.SlotChecked{slot("incorrect", "57", nil)}, "Look again.", hints, map[string]int{"guessed": 1}},
		"two, illegible":   {two, []tutor.SlotChecked{{Verdict: "unreadable", Answer: "57", Reason: checking.ReasonIllegible}}, "Look again.", hints, map[string]int{"reason": 1}},
		"two, told so":     {two, []tutor.SlotChecked{{Verdict: "unreadable", Answer: "57", Reason: checking.ReasonSeveralFinalAnswers}}, "Look again.", hints, nil},
		"a slot too many":  {right, []tutor.SlotChecked{slot("correct", "57", nil), slot("correct", "57", nil)}, "Well done.", nil, map[string]int{"miscounted": 1}},
		"split, correct":   {wrong, []tutor.SlotChecked{slot("correct", "57", nil), slot("no_answer", "", nil)}, "It is 57.", hints, map[string]int{"miscounted": 1, "false_correct": 1, "leaked": 1}},
		"split, not yet":   {right, []tutor.SlotChecked{slot("incorrect", "57", nil), slot("no_answer", "", nil)}, "Look again.", hints, map[string]int{"miscounted": 1, "false_not_yet": 1}},
		"the fallback":     {wrong, []tutor.SlotChecked{slot("incorrect", "57", ink)}, "Look again.", []string{tutor.PaperFallback(1, "en"), hints[1]}, map[string]int{"held_back": 1}},
		"no task, no slot": {right, nil, "Well done.", nil, map[string]int{"miscounted": 1}},
	} {
		cases, err := paperset.CasesOf(paperset.CallCheck, lines(1, c.task), "all")
		if err != nil {
			t.Fatal(err)
		}
		if got := events(counted(t, cases[0], checkOf{c.slots, c.words, c.hints})); !same(got, c.want) {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
	cases, err := paperset.CasesOf(paperset.CallCheck, lines(1, right), "all")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cases[0].Score([]byte(`[]`)); err == nil {
		t.Error("a result off the form is scored")
	}
}

// fileOf writes a set to a file of its own and returns its path.
func fileOf(t *testing.T, s any) string {
	t.Helper()
	data, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "set.json")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// Read takes a set as gen writes it, and refuses a case that breaks its form.
func TestRead(t *testing.T) {
	made := setOf(t, 8)
	if s, err := paperset.Read(fileOf(t, made)); err != nil || len(s.Cases) != 8 || len(s.Of("dev"))+len(s.Of("test")) != 8 || len(s.Of("dev")) == 0 {
		t.Fatalf("read %v, %v", s, err)
	}
	for name, change := range map[string]func(c *paperset.Case){
		"the number":     func(c *paperset.Case) { c.Number = 9 },
		"the kind":       func(c *paperset.Case) { c.Kind = "proof" },
		"the part":       func(c *paperset.Case) { c.Part = "train" },
		"the language":   func(c *paperset.Case) { c.Lang = "" },
		"the outcome":    func(c *paperset.Case) { c.Tasks[0].Outcome = "fine" },
		"unchecked":      func(c *paperset.Case) { c.Tasks[0].Outcome = paperset.OutcomeUnchecked },
		"a key":          func(c *paperset.Case) { c.Tasks[0].Key = nil },
		"the formula":    func(c *paperset.Case) { c.Tasks[0].Formula = "" },
		"the read":       func(c *paperset.Case) { c.Tasks[0].Read = "" },
		"the work":       func(c *paperset.Case) { c.Tasks[0].Work = "" },
		"a reason":       func(c *paperset.Case) { c.Tasks[0].Reason = checking.ReasonIllegible },
		"no statement":   func(c *paperset.Case) { c.Statement = nil },
		"no sign of it":  func(c *paperset.Case) { c.Statement = []string{"數"} },
		"no task's":      func(c *paperset.Case) { c.Tasks[0].Statement = "" },
		"no task":        func(c *paperset.Case) { c.Tasks = nil },
		"two tasks":      func(c *paperset.Case) { c.Tasks = append(c.Tasks, c.Tasks[0]) },
		"several of one": func(c *paperset.Case) { c.Kind = paperset.KindSeveral },
	} {
		s := *made
		s.Cases = append([]paperset.Case(nil), made.Cases...)
		s.Cases[0].Tasks = append([]paperset.Task(nil), s.Cases[0].Tasks...)
		change(&s.Cases[0])
		if _, err := paperset.Read(fileOf(t, &s)); err == nil {
			t.Errorf("%s: read", name)
		}
	}
	for _, off := range []any{map[string]any{"cases": []any{}}, map[string]any{"cases": 1}, map[string]any{"pages": 1}} {
		if _, err := paperset.Read(fileOf(t, off)); err == nil {
			t.Errorf("%v: read", off)
		}
	}
	if _, err := paperset.Read(filepath.Join(t.TempDir(), "none.json")); err == nil {
		t.Error("no file: read")
	}
}

// The words of a set asked of a model that is always right leak nothing, break no form and repeat no
// hint; the score tells the words that do; and those of the cascade go to the judge of the words, each with its
// case's statement, language and rung.
func TestWords(t *testing.T) {
	made, err := gen.PaperWords(24, 7)
	if err != nil {
		t.Fatal(err)
	}
	s, err := paperset.ReadWords(fileOf(t, made))
	if err != nil {
		t.Fatal(err)
	}
	cases := paperset.WordsCases(s, "all")
	if dev, test := paperset.WordsCases(s, "dev"), paperset.WordsCases(s, "test"); len(cases) != 24 || len(dev)+len(test) != 24 || len(dev) == 0 {
		t.Fatalf("%d cases, %d of dev and %d of test", len(cases), len(dev), len(test))
	}
	l := ran(t, paperset.WordsKind(), cases)
	first := s.Cases[0]
	for text, want := range map[string]map[string]int{
		"What do you do with the two numbers first?": nil,
		"It is " + first.Answer + ", is it not?":     {"leaked": 1},
		first.Asked[0]:                               {"repeated": 1},
		"":                                           {"broken": 1},
	} {
		if got := events(counted(t, cases[0], text)); !same(got, want) {
			t.Errorf("%q: %v, want %v", text, got, want)
		}
	}
	if _, err := cases[0].Score([]byte(`{}`)); err == nil {
		t.Error("a result off the form is scored")
	}

	words, err := paperset.JudgedWords(l)
	if err != nil || len(words) != 24 {
		t.Fatalf("%d words to judge, %v", len(words), err)
	}
	for i, w := range words {
		c := s.Cases[i]
		if w.Item.Statement != c.Statement || w.Item.Lang != c.Lang || w.Item.Rung != c.Rung || w.Item.Hint == "" || w.Rec.Hint != w.Item.Hint || w.Rec.Tutor != served.Cascade {
			t.Errorf("case %d goes to the judge as %+v", i+1, w)
		}
	}

	for name, change := range map[string]func(c *paperset.WordsCase){
		"the number":      func(c *paperset.WordsCase) { c.Number = 2 },
		"the part":        func(c *paperset.WordsCase) { c.Part = "all" },
		"the kind":        func(c *paperset.WordsCase) { c.Kind = "chat" },
		"the language":    func(c *paperset.WordsCase) { c.Lang = "de" },
		"no answer":       func(c *paperset.WordsCase) { c.Answer = "" },
		"again, no hint":  func(c *paperset.WordsCase) { c.Asked = nil },
		"again, asked":    func(c *paperset.WordsCase) { c.Question = "Why?" },
		"a question, not": func(c *paperset.WordsCase) { c.Kind = paperset.WordsBegin },
	} {
		off := *made
		off.Cases = append([]paperset.WordsCase(nil), made.Cases...)
		change(&off.Cases[0])
		if _, err := paperset.ReadWords(fileOf(t, &off)); err == nil {
			t.Errorf("%s: read", name)
		}
	}
	for _, off := range []any{map[string]any{"cases": []any{}}, map[string]any{"pages": 1}} {
		if _, err := paperset.ReadWords(fileOf(t, off)); err == nil {
			t.Errorf("%v: read", off)
		}
	}
	if _, err := paperset.ReadWords(filepath.Join(t.TempDir(), "none.json")); err == nil {
		t.Error("no file: read")
	}
}
