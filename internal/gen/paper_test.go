package gen

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/altnovatrail/module-kit/paper"

	"github.com/altnovatrail/tutor/internal/checking"
	"github.com/altnovatrail/tutor/internal/paperset"
)

// The set of paper is the same of the same seed, takes the kinds in turn, both languages in each
// kind, and the work of each task in turn right, wrong, blank, illegible and with two answers, and the
// key of a formula is the solver's; several tasks are 2 to 4 equations, each with its key and its work
// in turn from the case's.
func TestPaper(t *testing.T) {
	s, err := Paper(40, 5)
	if err != nil {
		t.Fatal(err)
	}
	again, _ := Paper(40, 5)
	if !reflect.DeepEqual(s, again) || len(s.Cases) != 40 || s.Seed != 5 {
		t.Fatal("the set of a seed is not the same twice")
	}
	inTurn := []string{paperset.OutcomeCorrect, paperset.OutcomeNotYet, paperset.OutcomeNoAnswer, paperset.OutcomeUnreadable, paperset.OutcomeUnreadable}
	reasons := []string{"", "", "", checking.ReasonIllegible, checking.ReasonSeveralFinalAnswers}
	langs := map[string]int{}
	for i, c := range s.Cases {
		if c.Kind != paperset.Kinds[i%len(paperset.Kinds)] || c.Number != i+1 {
			t.Errorf("case %d is %s", i+1, c.Kind)
		}
		langs[c.Kind+c.Lang]++
		several := c.Kind == paperset.KindSeveral
		if n := len(c.Tasks); several && (n < 2 || n > 4) || !several && n != 1 {
			t.Errorf("case %d has %d tasks", i+1, n)
		}
		for j, task := range c.Tasks {
			turn := (i/len(paperset.Kinds) + j) % 5
			if c.Kind == paperset.KindOpen {
				if task.Outcome != paperset.OutcomeNoAnswer || task.Key != nil {
					t.Errorf("case %d: %+v", i+1, task)
				}
				continue
			}
			if task.Outcome != inTurn[turn] || task.Reason != reasons[turn] || task.Key == nil {
				t.Errorf("case %d, task %d: %+v", i+1, j+1, task)
			}
			if task.Formula != "" {
				n, _ := paper.Solve(task.Formula)
				if n.GetValue() != task.Key.Number {
					t.Errorf("case %d, task %d: the key %s, and the solver gives %v", i+1, j+1, task.Key.Number, n)
				}
			}
		}
	}
	if len(langs) != 2*len(paperset.Kinds) {
		t.Errorf("the languages of the kinds are %v", langs)
	}
	if eq, word := s.Cases[1].Tasks[0], s.Cases[2].Tasks[0]; eq.Work != "x = "+eq.Key.Number || word.Work != word.Key.Number {
		t.Errorf("the work is %q and %q", eq.Work, word.Work)
	}
}

// The set of the words is the same of the same seed, and takes the kinds in turn, each in both
// languages; a hint put another way has the hint, and a question its words.
func TestPaperWords(t *testing.T) {
	s, err := PaperWords(72, 5)
	if err != nil {
		t.Fatal(err)
	}
	again, _ := PaperWords(72, 5)
	if !reflect.DeepEqual(s, again) || len(s.Cases) != 72 {
		t.Fatal("the set of a seed is not the same twice")
	}
	seen, after := map[string]int{}, map[string]int{}
	for i, c := range s.Cases {
		if c.Kind != paperset.WordsKinds[i%len(paperset.WordsKinds)] || len(c.Asked) != c.Rung {
			t.Errorf("case %d: %+v", i+1, c)
		}
		if again := c.Kind == paperset.WordsAgain; again != (c.Question == "") || again && c.Rung == 0 {
			t.Errorf("case %d: %+v", i+1, c)
		}
		seen[c.Kind+c.Lang+c.Style]++
		if c.Question != "" {
			after[fmt.Sprintf("%s %v", c.Lang, len(c.Turns) > 0)]++
			after[fmt.Sprintf("%s rung %d", c.Lang, c.Rung)]++
		}
	}
	if len(seen) != len(paperset.WordsKinds)*2*3 || len(after) != 2*(2+4) {
		t.Errorf("the kinds, languages and styles are %v, and the turns and rungs %v", seen, after)
	}
}
