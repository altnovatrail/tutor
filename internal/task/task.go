// Package task gives each task of tutor's measurements, a task of a bank, solved on a sheet, the
// task of spec's module format it is, with its checks: formatv0.Task. module-kit takes a task
// of the format alone: its open view and that view's digest, by which a sample of the eval protocol
// names its task, and the verdicts on an observation, by which the runner gets the outcome and the
// trap of the truth of a sample's markup. tutor's banks are not modules, and their files keep their
// own formats: the tasks are built here.
package task

import (
	"bytes"
	"encoding/json"
	"fmt"

	"github.com/altnovatrail/spec/types/formatv0"

	"github.com/altnovatrail/tutor/internal/sample"
)

// The closed fields that task.schema.json requires of every task and that a measurement has no use
// for: no engine picks a task of tutor's by its skills, band or difficulty, and no module gives
// them. A task's skill is the kind of its task, its band Band and its difficulty Difficulty. None of
// them is in the open view, so none changes its digest.
const (
	Band formatv0.BandID = "measurement"

	Difficulty = 1
)

// Language is the language of the texts of every bank, which decides that a decimal on its sheets may
// stand with a comma.
const Language = formatv0.LanguageTag(sample.LangRussian)

// File is a file of the measurement's tasks: the language of its texts, and its tasks in its order.
type File struct {
	Language formatv0.LanguageTag
	Tasks    []formatv0.Task
}

// Read reads a file of tasks, a bank by the format it declares, as strictly as anywhere else, and
// builds its tasks. A bank whose key gives no number is refused: the check of its sheet would have
// no key.
func Read(data []byte) (*File, error) {
	var head struct {
		Format string `json:"format"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return nil, fmt.Errorf("not a JSON object: %w", err)
	}
	if head.Format != sample.BankFormat {
		return nil, fmt.Errorf("format %q is not %q", head.Format, sample.BankFormat)
	}
	bank, err := sample.ReadBank(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	f := &File{Language: Language}
	for i := range bank.Tasks {
		if sample.KeyOf(bank.Tasks[i].Key) == "" {
			return nil, fmt.Errorf("task %s: the key %q gives no number", bank.Tasks[i].ID, bank.Tasks[i].Key)
		}
		f.Tasks = append(f.Tasks, Sheet(&bank.Tasks[i]))
	}
	return f, nil
}

// Sheet is the task of a bank, solved on a sheet: its statement; a handwriting sheet, of the
// format's default grid, as the format has no sheet without one; and one item whose one answer slot
// is anywhere on the sheet, where AI finds the final answer, as the measurement's judge and reading
// find it. The slot's check is number, with the value of the bank's key, sample.KeyOf, as the
// reading's verdict takes it. The bank's traps are the task's traps, those that AI may name from the
// kind of mistake in the work: a bank gives no values of them, so the check has no trap values and
// a wrong value is not_yet with no trap. The solution is a paragraph to a line, and the leaks are the
// leak phrases.
func Sheet(t *sample.Task) formatv0.Task {
	task := formatv0.Task{
		ID:        formatv0.TaskID(t.ID),
		Statement: paragraphs(t.Statement),
		Canvas:    formatv0.Canvas{Kind: formatv0.CanvasKindHandwritingSheet},
		Items:     []formatv0.Item{SheetItem(sample.KeyOf(t.Key))},
		Solution:  paragraphs(t.Solution...),
	}
	for _, trap := range t.Traps {
		task.Traps = append(task.Traps, formatv0.TrapID(trap.ID))
	}
	for _, leak := range t.Leaks {
		task.LeakPhrases = append(task.LeakPhrases, formatv0.Text(leak))
	}
	return closed(task, formatv0.SkillID(t.Kind))
}

// SheetItem is the one item of a sheet's task: an answer slot bound anywhere, whose check is number
// with the key's value. The reading judges an observation by it, and the report of the reading
// joins the observations of a pair by it, with the key that the log tells.
func SheetItem(key string) formatv0.Item {
	return formatv0.Item{AnswerSlots: []formatv0.AnswerSlot{{
		Binding: formatv0.AnswerSlotBindingAnywhere,
		Check:   formatv0.Check{Kind: formatv0.CheckKindNumber, Key: &key},
	}}}
}

// closed gives a task the closed fields that every task has: its skill, Band and Difficulty.
func closed(t formatv0.Task, skill formatv0.SkillID) formatv0.Task {
	t.Skills = formatv0.Skills{Primary: []formatv0.SkillID{skill}}
	t.Band = Band
	t.Difficulty = Difficulty
	return t
}

// paragraphs is a paragraph to each text, or nil for none.
func paragraphs(texts ...string) []formatv0.StatementPart {
	var out []formatv0.StatementPart
	for _, text := range texts {
		t := formatv0.Text(text)
		out = append(out, formatv0.StatementPart{Text: &t})
	}
	return out
}
