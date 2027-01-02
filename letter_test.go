package tutor

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/altnovatrail/spec/types/admissionv0"

	"github.com/altnovatrail/tutor/admission"
	"github.com/altnovatrail/tutor/internal/letter"
	"github.com/altnovatrail/tutor/provider"
)

// withLetter puts in place of the list's entry of the letter, for a test, one of Opus 5.6 at high
// with the prompt named, or none when the prompt is empty.
func withLetter(t *testing.T, prompt string) {
	t.Helper()
	old := admission.Admitted
	t.Cleanup(func() { admission.Admitted = old })
	list := slices.DeleteFunc(slices.Clone(old), func(e admission.Entry) bool {
		return e.Capability == admissionv0.CapabilityLearnerSummary
	})
	if prompt != "" {
		list = append(list, admission.Entry{Capability: admissionv0.CapabilityLearnerSummary, Stage: admission.StageAuthor, Prompt: prompt,
			Models: []admission.Model{{Provider: "anthropic", ID: "claude-opus-5-6", Effort: "high"}}})
	}
	admission.Admitted = list
}

const (
	gapsSkill   = "example/number-puzzles/skill/counting-gaps"
	columnSkill = "example/number-puzzles/skill/column-addition"
)

func letterOf() LetterRequest {
	return LetterRequest{
		Route:    platform,
		Window:   LetterCounts{Mastered: 4, DueForReview: 1, Answered: 20, FirstTry: 12, Hinted: 5, PracticeDays: 9, PracticeMinutes: 180},
		Previous: &LetterCounts{Mastered: 3, Answered: 14, FirstTry: 6, Hinted: 6, PracticeDays: 7, PracticeMinutes: 120},
		Skills: []LetterSkill{
			{ID: columnSkill, Title: "Adding in a column", Area: "numbers", State: SkillMastered, MasteredInWindow: true, Answered: 11, FirstTry: 10},
			{ID: gapsSkill, Title: "Counting the gaps", Area: "numbers", State: SkillLearning, Answered: 9, FirstTry: 2, Hinted: 5,
				Traps: []LetterTrap{{Description: "counts the posts instead of the gaps", Advice: "number the gaps", Seen: 4}}},
		},
		Hard:     gapsSkill,
		Areas:    []LetterArea{{Code: "numbers", Words: "Numbers"}},
		Goal:     []LetterGoal{{Area: "numbers"}},
		Books:    []BookCandidate{{Module: "example/number-puzzles", Title: "Fences and Posts", Author: "A. Writer", Helps: "Puzzles on gaps.", Skills: []string{gapsSkill}}},
		Language: "en",
		Style:    "an adult",
	}
}

const written = `{"best": [{"kind": "skill", "value": "example/number-puzzles/skill/column-addition"}, {"kind": "text", "value": " goes best: 10 of 11 tasks right at the first try, in "}, {"kind": "area", "value": "numbers"}, {"kind": "text", "value": "."}],
	"hard": [{"kind": "skill", "value": "example/number-puzzles/skill/counting-gaps"}, {"kind": "text", "value": " is hard: the posts get counted in place of the gaps."}],
	"advice": [{"kind": "text", "value": "Numbering the gaps on a drawing helps most."}],
	"books": [{"number": 1, "why": "Short puzzles on the gaps between posts."}],
	"hard_skill": "example/number-puzzles/skill/counting-gaps"}`

func TestWriteLetter(t *testing.T) {
	lib, opus := tutorOf(t, written)
	got := lib.WriteLetter(context.Background(), letterOf())
	if got.Outcome.Kind != Answered || len(got.Outcome.Usage) != 1 || len(got.Paragraphs) != 3 || got.HardSkill != gapsSkill {
		t.Fatalf("the letter is %+v", got)
	}
	if got.Paragraphs[0][0] != (LetterPiece{Text: "Adding in a column", Skill: columnSkill}) || got.Paragraphs[0][2] != (LetterPiece{Text: "Numbers", Area: "numbers"}) ||
		got.Paragraphs[2][0] != (LetterPiece{Text: "Numbering the gaps on a drawing helps most."}) {
		t.Errorf("the paragraphs are %+v", got.Paragraphs)
	}
	if want := []LetterBook{{Module: "example/number-puzzles", Title: "Fences and Posts", Author: "A. Writer", Why: "Short puzzles on the gaps between posts."}}; !slices.Equal(got.Books, want) {
		t.Errorf("the books are %+v", got.Books)
	}
	r := opus.asked[0]
	if !r.NoPicture || len(r.Images) != 0 || r.Effort != "high" || r.MaxOutputTokens != wordsMaxOutput || r.SchemaName != "learner_summary" || !r.CacheInstructions ||
		!strings.Contains(r.Text, "Language: English.\nWords: no more than 70 in each paragraph.\nLearner: an adult.") ||
		!strings.Contains(r.Text, "The 28 days before them: tasks answered 14,") || !strings.Contains(r.Text, "  - trap: \"counts the posts instead of the gaps\"; seen 4 times; advice: \"number the gaps\"") {
		t.Errorf("the request is %+v", r)
	}
}

// An answer off the schema and a letter that breaks its form fail the call, with what it took, and
// give no letter; the breach names what failed.
func TestWriteLetterFails(t *testing.T) {
	for name, c := range map[string]struct{ answer, says string }{
		"off the schema":  {`{"letter": "Dear reader"}`, "off the schema"},
		"no field":        {`{}`, "lacks a field"},
		"the sex told":    {strings.Replace(written, "Numbering the gaps", "Her numbering of the gaps", 1), `breaks its form: advice: "her"`},
		"a skill unknown": {strings.Replace(written, `"value": "example/number-puzzles/skill/column-addition"`, `"value": "novatrail/x/skill/y"`, 1), "best: a skill not of the request"},
		"a book of none":  {strings.Replace(written, `"number": 1`, `"number": 2`, 1), "the book 2 is none"},
	} {
		lib, _ := tutorOf(t, c.answer)
		got := lib.WriteLetter(context.Background(), letterOf())
		if got.Outcome.Kind != Failed || len(got.Outcome.Usage) != 1 || got.Paragraphs != nil || got.Books != nil || got.Outcome.Err == nil || !strings.Contains(got.Outcome.Err.Error(), c.says) {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

// With no entry of the letter, or one of another prompt, the call, ChooseCall and Price answer
// model_not_admitted, and nothing is asked.
func TestWriteLetterNotAdmitted(t *testing.T) {
	lib, opus := tutorOf(t, written)
	check := func(name string) {
		if got := lib.WriteLetter(context.Background(), letterOf()); got.Outcome.Kind != NotAdmitted || *got.Outcome.Admission.Reason != admission.ReasonModelNotAdmitted {
			t.Errorf("%s: %+v", name, got)
		}
		if _, a, err := lib.ChooseCall(CallLetter, platform); err != nil || a.Admitted {
			t.Errorf("%s: ChooseCall = %+v, %v", name, a, err)
		}
		if p, a, err := lib.Price(CallLetter, platform); err != nil || a.Admitted || p != (CallPrice{}) {
			t.Errorf("%s: Price = %+v, %+v, %v", name, p, a, err)
		}
	}
	withLetter(t, "")
	check("no entry")
	withLetter(t, "old")
	check("another prompt")
	if len(opus.asked) != 0 {
		t.Errorf("%d calls asked though not admitted", len(opus.asked))
	}
}

// What the letter cannot ask fails before any call.
func TestWriteLetterRefuses(t *testing.T) {
	lib, opus := tutorOf(t, written)
	for name, change := range map[string]func(*LetterRequest){
		"no style":             func(r *LetterRequest) { r.Style = "" },
		"German":               func(r *LetterRequest) { r.Language = "de" },
		"no skill":             func(r *LetterRequest) { r.Skills, r.Hard, r.Books = nil, "", nil },
		"a hard skill unknown": func(r *LetterRequest) { r.Hard = "novatrail/x/skill/y" },
		"thirteen books": func(r *LetterRequest) {
			for range 12 {
				r.Books = append(r.Books, r.Books[0])
			}
		},
		"a long style": func(r *LetterRequest) { r.Style = strings.Repeat("a", 2*maxTextBytes) },
		"no key": func(r *LetterRequest) {
			r.Route = Route{AI: admissionv0.AiRouteOwnKey, Category: admissionv0.AgeCategoryAdult}
		},
	} {
		r := letterOf()
		change(&r)
		if got := lib.WriteLetter(context.Background(), r); got.Outcome.Kind != Failed || got.Outcome.Err == nil || len(got.Outcome.Usage) != 0 {
			t.Errorf("%s: %+v", name, got)
		}
	}
	if len(opus.asked) != 0 {
		t.Errorf("%d calls asked for requests refused", len(opus.asked))
	}
	// Check tells api the same before the call, and passes a request the call takes.
	r := letterOf()
	r.Language = "de"
	if err := r.Check(); err == nil || !strings.Contains(err.Error(), "no language a letter is written in") {
		t.Errorf("Check of German: %v", err)
	}
	r = letterOf()
	r.Style = strings.Repeat("a", 2*maxTextBytes)
	if err := r.Check(); err == nil || !strings.Contains(err.Error(), "bytes of text") {
		t.Errorf("Check of a long style: %v", err)
	}
	if err := letterOf().Check(); err != nil || !slices.Equal(LetterLanguages(), []string{"en", "ru"}) {
		t.Errorf("Check of a good request: %v; languages %v", err, LetterLanguages())
	}
}

// The letter is one model's: ChooseCall takes its entry, and Price is one call of it, expected by the
// estimate of its tokens and at worst the bound of the text with no picture and the words' output.
func TestWriteLetterCall(t *testing.T) {
	opus := &fake{resp: provider.Response{JSON: written, Model: "claude-opus-5-6"}, prices: opusPrices}
	lib := library(t, adultFacts, &fakes{models: map[string]*fake{"claude-opus-5-6": opus}})
	if e, a, err := lib.ChooseCall(CallLetter, platform); err != nil || !a.Admitted || e.Prompt != letter.Fingerprint() || len(e.Models) != 1 {
		t.Errorf("ChooseCall(CallLetter) = %+v, %+v, %v", e, a, err)
	}
	if p, a, err := lib.Price(CallLetter, platform); err != nil || !a.Admitted || !p.Expected || !near(p.ExpectedUSD, (4901*4+820*20)/1e6) || !p.Worst || !near(p.WorstUSD, (24000*5+16000*20)/1e6) {
		t.Errorf("Price(CallLetter) = %+v, %+v, %v", p, a, err)
	}
}

// offByOne is a trap's description as long as the longest of olympiad-tasks-1.
const offByOne = "Lands one place, step or thing too far or too short. Counts the starting day, hour or square as a step, gives every post of a line a gap, or misses or adds one when counting on."

// bigLetter is a request in Russian of the skills given, each with three traps of the words given,
// the first the hardest and the last of the goal, and of the books given, those of even number
// serving a skill and the others the areas.
func bigLetter(skills, books int, trap string) LetterRequest {
	r := LetterRequest{
		Route:    platform,
		Window:   LetterCounts{Mastered: 2, Answered: 3, FirstTry: 2, Hinted: 1, PracticeDays: 5, PracticeMinutes: 120},
		Areas:    []LetterArea{{Code: "numbers", Words: "Числа и счёт"}, {Code: "logic", Words: "Логика"}},
		Language: "ru",
		Style:    "an adult",
	}
	for i := range skills {
		s := LetterSkill{ID: "novatrail/olympiad-tasks-1/skill/s" + strings.Repeat("x", i+1), Title: "Счёт предметов на картинке",
			Area: "numbers", State: SkillLearning, Answered: 1}
		for range 3 {
			s.Traps = append(s.Traps, LetterTrap{Seen: 1, Description: trap, Advice: "Count again slowly, one step at a time. Does the start count?"})
		}
		r.Skills = append(r.Skills, s)
	}
	r.Hard = r.Skills[0].ID
	r.Goal = []LetterGoal{{Skill: r.Skills[skills-1].ID}, {Area: "logic"}}
	for i := range books {
		b := BookCandidate{Module: "novatrail/olympiad-tasks-1", Title: "Book " + strings.Repeat("b", i+1), Author: "An Author",
			Helps: "Picture riddles that ask how many things there are, and show how to count them fast by seeing groups instead of counting one by one."}
		if i%2 == 0 {
			b.Skills = []string{r.Skills[i%skills].ID}
		} else {
			b.Areas = []string{"numbers", "logic"}
		}
		r.Books = append(r.Books, b)
	}
	return r
}

// The most api asks — twenty skills with three long traps each and twelve books — is over the
// bound of the text; fitted, it is under it, with fewer skills, the hardest and the goal's among
// them, and r as it was.
func TestFittedBringsTheMostUnderTheBound(t *testing.T) {
	r := bigLetter(20, 12, strings.Repeat("Считает лишний шаг. ", 20))
	if err := r.Check(); err == nil || !strings.Contains(err.Error(), "bytes of text") {
		t.Fatalf("Check of the most api asks = %v, want the text over the bound", err)
	}
	f := r.Fitted()
	if err := f.Check(); err != nil {
		t.Fatalf("Check of the fitted request = %v", err)
	}
	ids := map[string]LetterSkill{}
	for _, s := range f.Skills {
		ids[s.ID] = s
	}
	if hard, ok := ids[r.Hard]; !ok || len(hard.Traps) == 0 {
		t.Errorf("the hardest skill = %+v, %v; want it with a trap", hard, ok)
	}
	if _, ok := ids[r.Goal[0].Skill]; !ok {
		t.Errorf("the goal's skill is dropped")
	}
	if len(f.Skills) == len(r.Skills) || len(f.Books) > 3 {
		t.Errorf("fitted: %d skills, %d books; want fewer skills, at most 3 books, before the books go", len(f.Skills), len(f.Books))
	}
	if len(r.Skills) != 20 || len(r.Books) != 12 || len(r.Skills[19].Traps) != 3 || len(r.Books[0].Skills) != 1 {
		t.Errorf("Fitted changed r: %d skills, %d books", len(r.Skills), len(r.Books))
	}
}

// A request a little over the bound, as ten skills with three traps each and twelve books, loses
// books from the end alone.
func TestFittedDropsTheLastBooksFirst(t *testing.T) {
	r := bigLetter(10, 12, offByOne)
	if r.Check() == nil {
		t.Fatal("the request fits already; the test needs one over the bound")
	}
	f := r.Fitted()
	if err := f.Check(); err != nil {
		t.Fatalf("Check of the fitted request = %v", err)
	}
	if len(f.Books) < 3 || len(f.Books) == 12 || !slices.EqualFunc(f.Books, r.Books[:len(f.Books)], func(a, b BookCandidate) bool { return a.Title == b.Title }) {
		t.Errorf("the books = %d of 12; want the first of them, some dropped, at least 3", len(f.Books))
	}
	for _, s := range f.Skills {
		if len(s.Traps) != 3 {
			t.Errorf("the skill %s lost traps before the books went", s.ID)
		}
	}
	if len(f.Skills) != 10 {
		t.Errorf("%d skills; want 10", len(f.Skills))
	}
}

// A request that fits, or that Check refuses for another reason, is r itself.
func TestFittedLeavesWhatFitsOrFailsOtherwise(t *testing.T) {
	r := letterOf()
	if f := r.Fitted(); !reflect.DeepEqual(f, r) {
		t.Errorf("a request that fits, fitted = %+v", f)
	}
	r = bigLetter(20, 12, offByOne)
	r.Style = ""
	if f := r.Fitted(); len(f.Skills) != 20 || len(f.Books) != 12 {
		t.Errorf("a request with no style lost %d skills and %d books", 20-len(f.Skills), 12-len(f.Books))
	}
}

// When the hardest skill and the goal's alone are over the bound, they stay, and the books go
// before their last traps.
func TestFittedKeepsTheHardestAndTheGoal(t *testing.T) {
	r := bigLetter(2, 12, strings.Repeat("Считает лишний шаг. ", 200))
	f := r.Fitted()
	if err := f.Check(); err != nil {
		t.Fatalf("Check of the fitted request = %v", err)
	}
	if len(f.Skills) != 2 || len(f.Books) != 0 || len(f.Skills[0].Traps) != 1 || len(f.Skills[1].Traps) != 0 {
		t.Errorf("fitted: %d skills, %d books, traps %d and %d; want both skills, no book, the hardest's first trap alone",
			len(f.Skills), len(f.Books), len(f.Skills[0].Traps), len(f.Skills[1].Traps))
	}
}

// As api asks it — no hardest skill, a goal of an area alone —, the skills of the goal's area go
// after the others, and the first skill stays, however far over the bound the rest is.
func TestFittedKeepsTheGoalsAreaAndASkill(t *testing.T) {
	r := bigLetter(20, 12, strings.Repeat("Считает лишний шаг. ", 20))
	r.Hard, r.Goal = "", []LetterGoal{{Area: "logic"}}
	r.Skills[18].Area, r.Skills[19].Area = "logic", "logic"
	f := r.Fitted()
	if err := f.Check(); err != nil {
		t.Fatalf("Check of the fitted request = %v", err)
	}
	if n := len(f.Skills); n == 20 || f.Skills[n-1].ID != r.Skills[19].ID || f.Skills[n-2].ID != r.Skills[18].ID {
		t.Errorf("fitted: %d skills, the last %s; want skills of numbers dropped before those of logic", n, f.Skills[n-1].ID)
	}

	r = bigLetter(3, 12, strings.Repeat("Считает лишний шаг. ", 200))
	r.Hard, r.Goal = "", []LetterGoal{{Area: "logic"}}
	f = r.Fitted()
	if err := f.Check(); err != nil {
		t.Fatalf("Check of the fitted request = %v", err)
	}
	if len(f.Skills) != 1 || f.Skills[0].ID != r.Skills[0].ID {
		t.Errorf("fitted: %d skills; want the first alone", len(f.Skills))
	}
}

// In Russian the letter's own words stand with the decimal comma, and a name as its author wrote it.
func TestWriteLetterDecimalComma(t *testing.T) {
	r := letterOf()
	r.Language, r.Skills[0].Title = "ru", "Сложение 1.5"
	answer := strings.NewReplacer(" goes best: 10 of 11 tasks right at the first try, in ", " — 1.5 часа, область: ", " is hard: the posts get counted in place of the gaps.", ": столбы вместо промежутков.",
		"Numbering the gaps on a drawing helps most.", "Помогает рисунок.", "Short puzzles on the gaps between posts.", "Задачи на 0.5 часа.").Replace(written)
	lib, _ := tutorOf(t, answer)
	got := lib.WriteLetter(t.Context(), r)
	if got.Outcome.Kind != Answered {
		t.Fatalf("the letter is %+v", got.Outcome.Err)
	}
	if best := got.Paragraphs[0]; best[0].Text != "Сложение 1.5" || best[1].Text != " — 1,5 часа, область: " || got.Books[0].Why != "Задачи на 0,5 часа." {
		t.Errorf("the letter is %+v, %+v", best, got.Books)
	}
}
