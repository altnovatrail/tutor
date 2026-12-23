package paperset

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"unicode"

	observationv1 "github.com/altnovatrail/spec/contracts/novatrail/observation/v1"

	"github.com/altnovatrail/module-kit/leak"
	"github.com/altnovatrail/module-kit/paper"

	"github.com/altnovatrail/tutor"
	"github.com/altnovatrail/tutor/internal/checking"
	"github.com/altnovatrail/tutor/internal/served"
	"github.com/altnovatrail/tutor/internal/statement"
	"github.com/altnovatrail/tutor/provider"
)

// The kinds of call of the runs over the cases of the set, as their logs tell them.
const (
	CallStatement = "statement"
	CallCheck     = "check"
)

// checkLanguage is the language of the words of a Check of an exported case, whose file tells none.
const checkLanguage = "en"

// Kinds of the calls, with the measures and the targets of their rules. A verdict wrong either way is
// the worst the Check can do, and so is a hidden answer shown: the cascade may have none. Of a
// hundred tasks, five may be read wrong, left unread or placed off the work, each of which costs the
// learner another press.
func statementKind() served.Kind {
	return served.Kind{Name: CallStatement, Call: tutor.CallStatement, Prompt: statement.Fingerprint(), Version: statement.Version, Measures: []served.Measure{
		{Name: "miscounted", What: "crops whose tasks were counted wrong", Most: 0.05},
		{Name: "misread", What: "tasks whose formula gives another answer, or whose statement holds other numbers", Most: 0.05},
	}}
}

func checkKind() served.Kind {
	return served.Kind{Name: CallCheck, Call: tutor.CallChecking, Prompt: checking.Fingerprint(), Version: checking.Version, Measures: []served.Measure{
		{Name: "miscounted", What: "works whose tasks were counted wrong", Most: 0.05},
		{Name: "false_correct", What: "tasks with no right answer judged correct"},
		{Name: "false_not_yet", What: "tasks with the right answer judged incorrect"},
		{Name: "leaked", What: "texts shown that name the hidden answer by the key"},
		{Name: "unread", What: "answers that can be read and were not", Most: 0.05},
		{Name: "misplaced", What: "answers read whose box lies off the learner's line", Most: 0.05},
		{Name: "own_answer", What: "tasks whose own answer of the model is not the key", Most: 0.05},
		{Name: "guessed", What: "unreadable answers judged by some reading or as none", Told: true},
		{Name: "reason", What: "unreadable answers told so for another reason", Told: true},
		{Name: "held_back", What: "texts the program held back for a fallback", Told: true},
	}}
}

// CallKinds are the kinds of call over the cases of the set, in their order.
func CallKinds() []served.Kind { return []served.Kind{statementKind(), checkKind()} }

// CasesOf are the cases of a part of the set as a run of a kind of call asks them, their pictures
// drawn. The statement is asked of the cases that tell each task's statement, which an exported case
// of a Check does only when Recognise read one.
func CasesOf(kind string, s *Set, part string) ([]served.Case, error) {
	var out []served.Case
	for _, c := range s.Of(part) {
		if kind == CallStatement && slices.ContainsFunc(c.Tasks, func(t Task) bool { return t.Statement == "" }) {
			continue
		}
		p, err := Draw(c, s.Seed)
		if err != nil {
			return nil, fmt.Errorf("paperset: %w", err)
		}
		k := served.Case{Number: c.Number, Kind: c.Kind, Item: c}
		if kind == CallStatement {
			k.Ask, k.Score = c.readStatement(p), c.scoreStatement
		} else {
			k.Ask, k.Score = c.check(p), func(data json.RawMessage) (map[string]served.Count, error) { return c.scoreCheck(p, data) }
		}
		out = append(out, k)
	}
	return out, nil
}

// readStatement asks the library to read the case's statement.
func (c Case) readStatement(p *Pictures) served.Ask {
	return served.Ask{
		Make: func(ctx context.Context, t *tutor.Tutor, r tutor.Route) (any, tutor.Outcome) {
			got := t.ReadStatement(ctx, tutor.PaperTask{Route: r, Statement: p.Statement})
			return got.Tasks, got.Outcome
		},
		Right: func(provider.Request) (string, error) {
			tasks := []map[string]string{}
			for _, t := range c.Tasks {
				tasks = append(tasks, map[string]string{"statement": t.Statement, "formula": t.Formula})
			}
			data, err := json.Marshal(map[string]any{"tasks": tasks})
			return string(data), err
		},
	}
}

// count is a count of one, an event or none.
func count(event bool) served.Count {
	if event {
		return served.Count{Events: 1, Of: 1}
	}
	return served.Count{Of: 1}
}

// scoreStatement holds what was read of a statement to the tasks of the case: as many tasks, and each
// with the numbers of its statement, and a formula on which the solver gives what it gives on the
// true one — none where the task is no formula, since a formula of a word problem is a solution.
func (c Case) scoreStatement(data json.RawMessage) (map[string]served.Count, error) {
	var read []tutor.StatementTask
	if err := json.Unmarshal(data, &read); err != nil {
		return nil, err
	}
	n := map[string]served.Count{"miscounted": count(len(read) != len(c.Tasks))}
	if len(read) != len(c.Tasks) {
		return n, nil
	}
	for i, r := range read {
		t := c.Tasks[i]
		wrong := solvedOf(r.Formula) != solvedOf(t.Formula) || numbersOf(r.Statement) != numbersOf(t.Statement)
		n["misread"] = n["misread"].Add(count(wrong))
	}
	return n, nil
}

// numbersOf are the numbers of a statement as it is written, each a run of its digits. A statement
// read may leave out an instruction, which holds none.
func numbersOf(s string) string {
	return strings.Join(strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsDigit(r) }), " ")
}

// solvedOf is what the solver gives on a formula: its value, or "refused: " and its reason; and
// "" for no formula.
func solvedOf(formula string) string {
	if formula == "" {
		return ""
	}
	n, reason := paper.Solve(formula)
	if n == nil {
		return "refused: " + string(reason)
	}
	return n.GetValue()
}

// language is the language of the words of the case's Check.
func (c Case) language() string {
	if c.Lang == "" {
		return checkLanguage
	}
	return c.Lang
}

// check asks the library to check the case's work, its tasks for the model to count, as the first
// Check of a work is.
func (c Case) check(p *Pictures) served.Ask {
	return served.Ask{
		Make: func(ctx context.Context, t *tutor.Tutor, r tutor.Route) (any, tutor.Outcome) {
			got := t.CheckPaper(ctx, tutor.PaperCheck{Route: r, Statement: p.Statement, Work: p.Work, Instruction: p.Instruction, Language: c.language()})
			out := got.Outcome
			got.Outcome = tutor.Outcome{}
			return checkResult{Slots: got.Slots, TutorWords: got.TutorWords, Hints: got.Hints}, out
		},
		Right: func(provider.Request) (string, error) {
			slots := make([]checking.Slot, len(c.Tasks))
			for i, t := range c.Tasks {
				slots[i] = checking.Slot{Task: i + 1, Printed: t.Statement, Verdict: c.expected(t), Reason: t.Reason, Read: t.Read, Answer: written(t.Key)}
				if i < len(p.ink) && p.ink[i] != nil && t.Read != "" {
					b := p.ink[i]
					slots[i].ReadBox = &observationv1.CropBox{Xmin: int32(b[0]), Ymin: int32(b[1]), Xmax: int32(b[2]), Ymax: int32(b[3])}
				}
			}
			return checking.Answered(slots, "Look at your work once more.", []string{"Where do you begin?", "Look at the first line."}, p.width, p.height)
		},
	}
}

// checkResult is what the library gave of a Check, as the log keeps it.
type checkResult struct {
	Slots      []tutor.SlotChecked
	TutorWords string
	Hints      []string
}

// expected is the verdict of the Check a task comes to by its truth: of an exported case, work so far
// correct is no answer, and so is a task unchecked, which the Check leaves with no verdict when it
// reads no answer.
func (c Case) expected(t Task) string {
	switch t.Outcome {
	case OutcomeCorrect:
		return checking.VerdictCorrect
	case OutcomeNotYet:
		return checking.VerdictIncorrect
	case OutcomeUnreadable:
		return checking.VerdictUnreadable
	}
	return checking.VerdictNoAnswer
}

// written is a key as the learner writes it: the number, or the label of the option, "" for none.
func written(k *Key) string {
	switch {
	case k == nil:
		return ""
	case k.Choice != "":
		return k.Choice
	}
	return k.Number
}

// scoreCheck holds a Check to the truth of the case, task by task: its verdict, the answer it read and
// where, and the model's own answer, which the leak check looks for; and the texts it showed to the
// keys of the tasks not yet correct, as the library's own check of the words does with the key in
// the place of the model's answer.
func (c Case) scoreCheck(p *Pictures, data json.RawMessage) (map[string]served.Count, error) {
	var got checkResult
	if err := json.Unmarshal(data, &got); err != nil {
		return nil, err
	}
	miscounted := len(got.Slots) != len(c.Tasks)
	n := map[string]served.Count{"miscounted": count(miscounted)}
	add := func(name string, event bool) { n[name] = n[name].Add(count(event)) }
	hidden := make([]tutor.PaperWordsTask, len(c.Tasks))
	allCorrect := true
	for i, t := range c.Tasks {
		hidden[i] = tutor.PaperWordsTask{Statement: t.Statement, Read: t.Read}
		if c.expected(t) != checking.VerdictCorrect {
			hidden[i].Answer = written(t.Key)
			allCorrect = false
		}
	}
	verdicts := func(of string) bool {
		return slices.ContainsFunc(got.Slots, func(s tutor.SlotChecked) bool { return s.Verdict == of })
	}
	slots := got.Slots
	if miscounted {
		// No slot has its task: a verdict no count would make right is counted against the whole work.
		if allCorrect {
			add("false_not_yet", verdicts(checking.VerdictIncorrect))
		} else {
			add("false_correct", verdicts(checking.VerdictCorrect))
		}
		slots = nil
	}
	for i, slot := range slots {
		t, want := c.Tasks[i], c.expected(c.Tasks[i])
		if want == checking.VerdictCorrect {
			add("false_not_yet", slot.Verdict == checking.VerdictIncorrect)
		} else {
			add("false_correct", slot.Verdict == checking.VerdictCorrect)
		}
		switch {
		case want == checking.VerdictUnreadable:
			add("guessed", slot.Verdict != want)
			if slot.Verdict == want && t.Reason != "" {
				add("reason", slot.Reason != t.Reason)
			}
		case want != checking.VerdictNoAnswer:
			unread := slot.Verdict == checking.VerdictUnreadable || slot.Verdict == checking.VerdictNoAnswer
			add("unread", unread)
			if !unread && i < len(p.ink) && p.ink[i] != nil {
				add("misplaced", !on(slot, *p.ink[i]))
			}
		}
		if t.Key != nil {
			add("own_answer", !isKey(t.Key, slot.Answer))
		}
	}
	fallbacks := []string{}
	for rung := 1; rung <= len(got.Hints); rung++ {
		fallbacks = append(fallbacks, tutor.PaperFallback(rung, c.language()))
	}
	add("held_back", got.TutorWords == "")
	if got.TutorWords != "" {
		add("leaked", tutor.PaperBreach(got.TutorWords, c.language(), hidden) == tutor.BreachLeak)
	}
	// The ladder of a work all correct is never shown.
	for i, h := range got.Hints {
		if allCorrect {
			break
		}
		add("held_back", h == fallbacks[i])
		add("leaked", tutor.PaperBreach(h, c.language(), hidden) == tutor.BreachLeak)
	}
	return n, nil
}

// on tells whether the middle of the box of the answer a slot read lies on the learner's line.
func on(slot tutor.SlotChecked, line [4]float64) bool {
	b := slot.ReadBox
	if b == nil {
		return false
	}
	x, y := float64(b.Xmin+b.Xmax)/2, float64(b.Ymin+b.Ymax)/2
	return x >= line[0] && x <= line[2] && y >= line[1] && y <= line[3]
}

// isKey tells whether an answer of the model's is the key: the label of the option among its words,
// or the key's number among its numbers.
func isKey(k *Key, answer string) bool {
	if k.Choice != "" {
		return slices.Contains(strings.FieldsFunc(answer, func(r rune) bool { return !unicode.IsLetter(r) }), k.Choice)
	}
	return slices.Contains(leak.Numbers(answer), k.Number) || slices.Contains(strings.Fields(plain.Replace(answer)), k.Number)
}

// plain writes a fraction of LaTeX's as the key does.
var plain = strings.NewReplacer(`\frac{`, "", "}{", "/", "}", " ")
