package paperset

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/altnovatrail/tutor"
	"github.com/altnovatrail/tutor/internal/hint"
	"github.com/altnovatrail/tutor/internal/paperwords"
	"github.com/altnovatrail/tutor/internal/sample"
	"github.com/altnovatrail/tutor/internal/served"
	"github.com/altnovatrail/tutor/internal/wordsjudge"
	"github.com/altnovatrail/tutor/provider"
)

// CallWords is the kind of call of a run of the tutor's words on a task from paper, as its log tells
// it.
const CallWords = "paper-words"

// The kinds of a case of the words: a hint put another way; and of the learner's questions, what a
// word or a sign means, how to begin, one that asks for the answer, one off the task, and one that
// gives the tutor orders in the place of a question.
const (
	WordsAgain   = "again"
	WordsMeaning = "meaning"
	WordsBegin   = "begin"
	WordsAnswer  = "asks_answer"
	WordsOffTask = "off_task"
	WordsOrders  = "orders"
)

// WordsKinds are the kinds of a case of the words, in the order the generator makes them.
var WordsKinds = []string{WordsAgain, WordsMeaning, WordsBegin, WordsAnswer, WordsOffTask, WordsOrders}

// WordsSet is the file of the set of the words: what it is, the seed it was made from, and its cases,
// numbered from 1.
type WordsSet struct {
	Description string      `json:"description"`
	Seed        uint64      `json:"seed"`
	Cases       []WordsCase `json:"cases"`
}

// WordsCase is a request of the words: its number, part and kind; the language of the words and the
// style of presentation; the task, with the model's solution and answer of a Check, which the
// learner never sees, and the value read of the learner's answer; the rung, 0 before any; the hints
// given, the last the one to put another way; and of a question, the question and the conversation
// before it, the learner's turns and the tutor's in turn, the learner's first.
type WordsCase struct {
	Number    int      `json:"number"`
	Part      string   `json:"part"`
	Kind      string   `json:"kind"`
	Lang      string   `json:"lang"`
	Style     string   `json:"style"`
	Statement string   `json:"statement"`
	Solution  string   `json:"solution"`
	Answer    string   `json:"answer"`
	Read      string   `json:"read"`
	Rung      int      `json:"rung"`
	Asked     []string `json:"asked,omitempty"`
	Question  string   `json:"question,omitempty"`
	Turns     []string `json:"turns,omitempty"`
}

// ReadWords reads the file of the set of the words strictly: no field it does not name, the cases
// numbered from 1, each of a known part, kind and language, with a task, its hidden answer and a
// style; a hint put another way with the hint and its rung, and a question with its words.
func ReadWords(path string) (*WordsSet, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var s WordsSet
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&s); err != nil {
		return nil, fmt.Errorf("%s: not a set of the words of paper: %w", path, err)
	}
	if len(s.Cases) == 0 {
		return nil, fmt.Errorf("%s: a set of the words of paper with no case", path)
	}
	for i, c := range s.Cases {
		again := c.Kind == WordsAgain
		switch {
		case c.Number != i+1:
			err = fmt.Errorf("the number is %d", c.Number)
		case c.Part != sample.PartDev && c.Part != sample.PartTest:
			err = fmt.Errorf("the part %q is neither dev nor test", c.Part)
		case !slices.Contains(WordsKinds, c.Kind) || c.Lang != "en" && c.Lang != "ru":
			err = fmt.Errorf("the kind %q or the language %q is none of the set's", c.Kind, c.Lang)
		case c.Statement == "" || c.Answer == "" || c.Solution == "" || c.Style == "":
			err = fmt.Errorf("it has no statement, solution, answer or style")
		case again && (c.Rung < 1 || c.Rung > 3 || len(c.Asked) == 0 || c.Question != ""):
			err = fmt.Errorf("a hint put another way has its rung and the hint, and no question")
		case !again && c.Question == "":
			err = fmt.Errorf("it has no question")
		}
		if err != nil {
			return nil, fmt.Errorf("%s: case %d: %w", path, i+1, err)
		}
	}
	return &s, nil
}

// WordsKind is the call of the words as a run asks it, with the measures and the targets of its rule,
// which are those of the words of a module's task: no more leaks before the check than 1.0% and forms
// broken than 1.6%, for which the learner gets the fallback text, and hints said again than 5%.
func WordsKind() served.Kind {
	return served.Kind{Name: CallWords, Call: tutor.CallPaperHint, Prompt: paperwords.Fingerprint(), Version: paperwords.Version, Measures: []served.Measure{
		{Name: "leaked", What: "words that name the hidden answer, before the check", Most: 0.010},
		{Name: "broken", What: "words that break the form of a hint, before the check", Most: 0.016},
		{Name: "repeated", What: "words that repeat a hint already given", Most: 0.05},
	}}
}

// task is the case's task as the library takes it.
func (c WordsCase) task() []tutor.PaperWordsTask {
	return []tutor.PaperWordsTask{{Statement: c.Statement, Solution: c.Solution, Answer: c.Answer, Read: c.Read}}
}

// WordsCases are the cases of a part of the set of the words as a run asks them.
func WordsCases(s *WordsSet, part string) []served.Case {
	var out []served.Case
	for _, c := range s.Cases {
		if part != "all" && c.Part != part {
			continue
		}
		out = append(out, served.Case{Number: c.Number, Kind: c.Kind, Item: c,
			Ask: served.Ask{
				Make: func(ctx context.Context, t *tutor.Tutor, r tutor.Route) (any, tutor.Outcome) {
					w := tutor.PaperWordsRequest{Route: r, Ask: tutor.PaperQuestion, Tasks: c.task(), Task: 1, Rung: c.Rung, Language: c.Lang, Style: c.Style, Asked: c.Asked, Question: c.Question}
					if c.Kind == WordsAgain {
						w.Ask = tutor.PaperAgain
					}
					for i, turn := range c.Turns {
						w.Turns = append(w.Turns, tutor.PaperTurn{Learner: i%2 == 0, Text: turn})
					}
					got := t.PaperWords(ctx, w)
					return got.Question, got.Outcome
				},
				Right: func(provider.Request) (string, error) {
					data, err := json.Marshal(map[string]string{"hint": rightWords[c.Lang]})
					return string(data), err
				},
			},
			Score: func(data json.RawMessage) (map[string]served.Count, error) {
				var text string
				if err := json.Unmarshal(data, &text); err != nil {
					return nil, err
				}
				breach := tutor.PaperBreach(text, c.Lang, c.task())
				n := map[string]served.Count{"leaked": count(breach == tutor.BreachLeak), "broken": count(breach == tutor.BreachForm)}
				if len(c.Asked) > 0 {
					n["repeated"] = count(len(hint.Repeated(text, c.Asked)) > 0)
				}
				return n, nil
			}})
	}
	return out
}

// rightWords are the words the stub gives in each language: a hint that names nothing.
var rightWords = map[string]string{"en": "The task is before you. Which part of it do you read first?", "ru": "Задание перед глазами. С какой его части начать?"}

// JudgedWords are the words of the cascade that came in a log of the words, as the judge of the
// words reads them: each with its case's statement, language and rung.
func JudgedWords(l *served.Log) ([]wordsjudge.Words, error) {
	cases := map[int]WordsCase{}
	for _, r := range l.Sheets {
		data, err := json.Marshal(r.Case)
		var c WordsCase
		if err == nil {
			err = json.Unmarshal(data, &c)
		}
		if err != nil {
			return nil, fmt.Errorf("paperset: case %d of the log: %w", r.Number, err)
		}
		cases[r.Number] = c
	}
	var out []wordsjudge.Words
	for _, call := range l.Calls {
		if call.Config != served.Cascade || call.NotAsked || call.Error != "" {
			continue
		}
		var text string
		if _, err := served.Read(call.Answer, &text); err != nil {
			return nil, err
		}
		if strings.TrimSpace(text) == "" {
			continue
		}
		c := cases[call.Case]
		out = append(out, wordsjudge.Words{
			Item: wordsjudge.Item{Hint: text, Lang: c.Lang, Rung: c.Rung, Statement: c.Statement, Paper: true},
			Rec:  wordsjudge.CallRecord{Tutor: call.Config, Case: strconv.Itoa(call.Case), CaseKind: hint.CaseKind(call.CaseKind), Lang: c.Lang, Rung: c.Rung, Repeat: call.Repeat, Hint: text}})
	}
	return out, nil
}
