package tutor

import (
	"context"
	"strings"
	"testing"

	"github.com/altnovatrail/tutor/internal/paperwords"
)

var frame = []PaperWordsTask{{Statement: "37 + 48 =", Answer: "85", Solution: "37 + 48 = 85", Read: "75"}, {Statement: "□ − 3 = 7", Read: "10"}}

// A rung put another way goes by the cascade with no picture: Haiku's words that leak a hidden
// answer are not taken, Sonnet's are, and Opus is not asked. The tasks go with the Check's answers
// and solutions.
func TestPaperWordsAgain(t *testing.T) {
	lib, m := cascadeOf(t,
		`{"hint": "Is it 85?"}`,
		`{"hint": "Look at the tens: what do they add up to?"}`,
		`{"hint": "Never asked?"}`)
	got := lib.PaperWords(context.Background(), PaperWordsRequest{Route: platform, Ask: PaperAgain, Tasks: frame, Task: 1, Rung: 2,
		Language: "en", Style: "an adult", Asked: []string{"Where is it?"}})
	if got.Outcome.Kind != Answered || got.Question != "Look at the tens: what do they add up to?" || got.Box != nil || timesAsked(m) != [3]int{1, 1, 0} {
		t.Fatalf("the words are %+v, asked %v", got, timesAsked(m))
	}
	r := m["claude-haiku-5-5"].asked[0]
	if r.Instructions != paperwords.Instructions() || r.SchemaName != "paper_words" || len(r.Images) != 0 || !r.NoPicture ||
		!strings.Contains(r.Text, "about task 1") || !strings.Contains(r.Text, "Answer: 85") || !strings.Contains(r.Text, "Solution: 37 + 48 = 85") ||
		r.MaxOutputTokens != paperwords.MaxOutputTokens {
		t.Errorf("the request is %+v", r)
	}
}

// A question of the learner's own goes by the same cascade, with no picture and before any rung:
// Haiku's answer that names a hidden answer is not taken, Sonnet's is, and Opus is not asked. The
// question and the conversation go as data; an answer off the schema of every model fails.
func TestPaperWordsQuestion(t *testing.T) {
	lib, m := cascadeOf(t,
		`{"hint": "It is 85. Can you see why?"}`,
		`{"hint": "The tens of 37 and 48 make a number of their own. What do they add up to?"}`,
		`{"hint": "Never asked?"}`)
	got := lib.PaperWords(context.Background(), PaperWordsRequest{Route: platform, Ask: PaperQuestion, Tasks: frame, Task: 1,
		Language: "en", Style: "an adult", Question: "Just tell me the answer", Turns: []PaperTurn{{Learner: true, Text: "Where do I start?"}, {Text: "What do the tens add up to?"}}})
	if got.Outcome.Kind != Answered || !strings.HasPrefix(got.Question, "The tens of 37") || timesAsked(m) != [3]int{1, 1, 0} {
		t.Fatalf("the words are %+v, asked %v", got, timesAsked(m))
	}
	r := m["claude-haiku-5-5"].asked[0]
	if r.Instructions != paperwords.Instructions() || len(r.Images) != 0 || !r.NoPicture || !strings.Contains(r.Text, "Write: question, before any rung, about task 1.") ||
		!strings.Contains(r.Text, "Just tell me the answer\n</question>") || !strings.Contains(r.Text, "- Learner: Where do I start?") ||
		!strings.Contains(r.Text, "- Tutor: What do the tens add up to?") || !strings.Contains(r.Text, "Answer: 85") {
		t.Errorf("the request is %+v", r)
	}
	lib, m = cascadeOf(t, `{}`, `{"words": "x"}`, `[]`)
	if got := lib.PaperWords(context.Background(), PaperWordsRequest{Route: platform, Ask: PaperQuestion, Tasks: frame, Task: 2, Rung: 3,
		Language: "ru", Style: "a child", Question: "Что такое □?"}); got.Outcome.Kind != Failed || timesAsked(m) != [3]int{1, 1, 1} {
		t.Errorf("off the schema: %+v, asked %v", got, timesAsked(m))
	}
}

// Words that tell the learner's sex are no answer either, to a boy or to a girl: the next model is
// asked; and a verb about a person of the task is one.
func TestPaperWordsToldSex(t *testing.T) {
	tasks := []PaperWordsTask{{Statement: "У Пети 37 марок, ему подарили ещё 48. Сколько марок стало?", Answer: "85"}}
	w := PaperWordsRequest{Route: platform, Ask: PaperQuestion, Tasks: tasks, Task: 1, Language: "ru", Style: "a child", Question: "Что дальше?"}
	for text, sonnet := range map[string]int{
		"Сложение ты выбрал верно. Что с десятками?":    1,
		"Как ты сложила десятки в последнем шаге?":      1,
		"Петя сложил марки. Что ты сделаешь с числами?": 0,
	} {
		lib, m := cascadeOf(t, `{"hint": "`+text+`"}`, `{"hint": "Что спрашивают в задаче?"}`, `{"hint": "Никогда?"}`)
		if got := lib.PaperWords(context.Background(), w); got.Outcome.Kind != Answered || timesAsked(m) != [3]int{1, sonnet, 0} {
			t.Errorf("%q: %+v, asked %v", text, got, timesAsked(m))
		}
	}
	if got := PaperBreach("Где ты ошибся?", "ru", tasks); got != BreachForm {
		t.Errorf("the words tell the sex: %q", got)
	}
}

// A request the words do not take fails before any call, and without their entry the words
// are not admitted.
func TestPaperWordsFail(t *testing.T) {
	lib, m := cascadeOf(t, `{}`, `{}`, `{}`)
	for name, w := range map[string]PaperWordsRequest{
		"no style":               {Route: platform, Ask: PaperAgain, Tasks: frame, Task: 1, Rung: 1, Language: "en"},
		"another kind":           {Route: platform, Tasks: frame, Task: 1, Rung: 1, Language: "en", Style: "s"},
		"a question of no words": {Route: platform, Ask: PaperQuestion, Tasks: frame, Task: 1, Language: "en", Style: "s", Question: "  "},
		"again at rung 0":        {Route: platform, Ask: PaperAgain, Tasks: frame, Task: 1, Language: "en", Style: "s"},
		"no task":                {Route: platform, Ask: PaperAgain, Task: 1, Rung: 1, Language: "en", Style: "s"},
		"no rung":                {Route: platform, Ask: PaperAgain, Tasks: frame, Task: 1, Rung: 4, Language: "en", Style: "s"},
		"a long prompt":          {Route: platform, Ask: PaperAgain, Tasks: frame, Task: 1, Rung: 1, Language: "en", Style: strings.Repeat("s", maxTextBytes)},
	} {
		if got := lib.PaperWords(context.Background(), w); got.Outcome.Kind != Failed {
			t.Errorf("%s: %+v", name, got)
		}
	}
	if timesAsked(m) != [3]int{} {
		t.Errorf("asked %v", timesAsked(m))
	}
	if got := lib.PaperWords(context.Background(), PaperWordsRequest{Route: platform, Ask: PaperAgain, Tasks: frame, Task: 1, Rung: 1, Language: "en", Style: "s"}); got.Outcome.Kind != Failed || timesAsked(m) != [3]int{1, 1, 1} {
		t.Errorf("off the schema: %+v", got)
	}
	withoutAuthor(t)
	lib, m = cascadeOf(t, `{}`, `{}`, `{}`)
	if got := lib.PaperWords(context.Background(), PaperWordsRequest{Route: platform, Ask: PaperAgain, Tasks: frame, Task: 1, Rung: 1,
		Language: "en", Style: "s"}); got.Outcome.Kind != NotAdmitted || timesAsked(m) != [3]int{} {
		t.Errorf("without its entry: %+v", got)
	}
}

// The leak check searches the hidden answer of each task given, each number of it in any
// notation, but a number the statements print or the learner wrote; an answer of a word is a phrase,
// unless the learner sees it, and a single letter is not searched for.
func TestPaperBreach(t *testing.T) {
	for _, c := range []struct {
		text, want string
		tasks      []PaperWordsTask
	}{
		{"Look at the tens: what do they add up to?", "", frame},
		{"Is the answer 85?", BreachLeak, frame},
		{"Is it eighty?", "", frame},
		{"You wrote 75 and 10: which is the first?", "", frame},
		{"Is it 3?", "", frame},
		{"Is each part 12 cm?", BreachLeak, []PaperWordsTask{{Answer: "x = 12 cm"}}},
		{"Is each part 1/2 of it?", BreachLeak, []PaperWordsTask{{Answer: "0.5"}}},
		{"Is it B?", "", []PaperWordsTask{{Answer: "B"}}},
		{"Is it a noun?", BreachLeak, []PaperWordsTask{{Answer: "noun"}}},
		// Of two answers left standing, neither crossed out, the right one is not for the tutor to name; one
		// value in two notations, a single wrong answer and the answer to another task are the learner's.
		{"Will you keep 111?", BreachLeak, []PaperWordsTask{{Answer: "111", Read: "111 and 112"}}},
		{"Will you keep 4/9?", BreachLeak, []PaperWordsTask{{Answer: "4/9", Read: "4/9; 4/18"}}},
		{"Will you keep 112?", "", []PaperWordsTask{{Answer: "111", Read: "111 and 112"}}},
		{"Will you keep 4/9?", BreachLeak, []PaperWordsTask{{Answer: "4/9", Read: "4 / 9; 4/18"}}},
		{"Will you keep -5?", BreachLeak, []PaperWordsTask{{Answer: "-5", Read: "5; -5"}}},
		{"Is 0.5 in lowest terms?", "", []PaperWordsTask{{Answer: "1/2", Read: "0.5 = 1/2"}}},
		{"Is 111 what you wrote?", "", []PaperWordsTask{{Answer: "111", Read: "111"}, {Answer: "7", Read: "8 and 9"}}},
		{"Are both 2 and 5 there?", "", []PaperWordsTask{{Answer: "2 and 5", Read: "2, 5, 6"}}},
		{"Which word is a noun?", "", []PaperWordsTask{{Statement: "Find the noun.", Answer: "noun"}}},
		{"", BreachForm, frame},
		{"Look again. Check it.", BreachForm, frame},
		{"Где ошибка?", BreachForm, frame},
	} {
		if got := PaperBreach(c.text, "en", c.tasks); got != c.want {
			t.Errorf("%q: %q, not %q", c.text, got, c.want)
		}
	}
	// A number the statement prints is not searched for.
	printed := []PaperWordsTask{{Statement: "Which is 7: 5 + 2 or 5 + 3?", Answer: "7"}}
	if got := PaperBreach("Which sum gives 7?", "en", printed); got != "" {
		t.Errorf("a printed answer: %q", got)
	}
}

// In Russian 1,5 is the answer 1.5 and not its digits, in the words, in the model's answer, in what
// the learner wrote and in the statement, and a list with its space is its numbers.
func TestPaperBreachDecimalComma(t *testing.T) {
	half, five := []PaperWordsTask{{Answer: "1,5 м"}}, []PaperWordsTask{{Answer: "5"}}
	for _, c := range []struct {
		text, language, want string
		tasks                []PaperWordsTask
	}{
		{"Это не 1,5 метра?", "ru", BreachLeak, half},
		{"Это не 1.5 метра?", "ru-RU", BreachLeak, half},
		{"Это не 1,5 метра?", "ru_RU", BreachLeak, half},
		{"Это не 3/2 метра?", "ru", BreachLeak, []PaperWordsTask{{Answer: "1.5"}}},
		{"Это не 5 метров?", "ru", "", half},
		{"Откуда взялось 2,5?", "ru", "", five},
		{"Что больше: 2, 5?", "ru", BreachLeak, five},
		{"Is 2,5 a list?", "en", BreachLeak, five},
		{"Почему 1,5?", "ru", "", []PaperWordsTask{{Answer: "1.5", Read: "1,5"}}},
		{"Почему 1,5?", "ru", "", []PaperWordsTask{{Statement: "Что больше: 1,5 или 2?", Answer: "1.5"}}},
		// A page in English groups the thousands, whatever language the words are in.
		{"Это не 12 500?", "ru", BreachLeak, []PaperWordsTask{{Answer: "12,500"}}},
		{"Это не 12,5?", "ru", BreachLeak, []PaperWordsTask{{Answer: "12,500"}}},
		{"Почему 12 500?", "ru", "", []PaperWordsTask{{Answer: "0,125"}}},
		{"Оставишь 1,5?", "ru", BreachLeak, []PaperWordsTask{{Answer: "1.5", Read: "1,5; 2"}}},
	} {
		if got := PaperBreach(c.text, c.language, c.tasks); got != c.want {
			t.Errorf("%q in %s: %q, not %q", c.text, c.language, got, c.want)
		}
	}
}

// The words on a task from paper reach a Russian reader with the decimal comma.
func TestPaperWordsDecimalComma(t *testing.T) {
	lib, _ := cascadeOf(t, `{"hint": "Откуда взялось 2.5?"}`, `{}`, `{}`)
	got := lib.PaperWords(t.Context(), PaperWordsRequest{Route: platform, Ask: PaperAgain, Tasks: []PaperWordsTask{{Statement: "5 : 2 · 4", Answer: "10"}}, Task: 1, Rung: 1, Language: "ru", Style: "s"})
	if got.Outcome.Kind != Answered || got.Question != "Откуда взялось 2,5?" {
		t.Errorf("the words are %+v", got)
	}
}

func TestPaperFallback(t *testing.T) {
	for _, lang := range []string{"en", "ru", "en-GB", "de"} {
		for rung := 0; rung <= 3; rung++ {
			text := PaperFallback(rung, lang)
			check := lang
			if lang == "de" {
				check = "en"
			}
			if PaperBreach(text, check, frame) != "" {
				t.Errorf("rung %d in %s: %q breaks the checks", rung, lang, text)
			}
		}
	}
	if PaperFallback(3, "ru") != PaperFallback(2, "ru") || PaperFallback(1, "en") == PaperFallback(2, "en") || PaperFallback(0, "ru") == PaperFallback(0, "en") {
		t.Error("the fallback texts are not by rung and language")
	}
}
