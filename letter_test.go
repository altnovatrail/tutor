package tutor

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/altnovatrail/spec/types/admissionv0"

	"github.com/altnovatrail/tutor/admission"
	"github.com/altnovatrail/tutor/internal/letter"
	"github.com/altnovatrail/tutor/provider"
)

// withLetter puts in place of the list's entry of the letter, for a test, one of Opus 5.5 at high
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
			Models: []admission.Model{{Provider: "anthropic", ID: "claude-opus-5-5", Effort: "high"}}})
	}
	admission.Admitted = list
}

const (
	gapsSkill   = "novatrail/olympiad-math/skill/counting-gaps"
	columnSkill = "novatrail/olympiad-math/skill/column-addition"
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
		Books:    []BookCandidate{{Module: "novatrail/olympiad-math", Title: "Fences and Posts", Author: "A. Writer", Helps: "Puzzles on gaps.", Skills: []string{gapsSkill}}},
		Language: "en",
		Style:    "an adult",
	}
}

const written = `{"best": [{"kind": "skill", "value": "novatrail/olympiad-math/skill/column-addition"}, {"kind": "text", "value": " goes best: 10 of 11 tasks right at the first try, in "}, {"kind": "area", "value": "numbers"}, {"kind": "text", "value": "."}],
	"hard": [{"kind": "skill", "value": "novatrail/olympiad-math/skill/counting-gaps"}, {"kind": "text", "value": " is hard: the posts get counted in place of the gaps."}],
	"advice": [{"kind": "text", "value": "Numbering the gaps on a drawing helps most."}],
	"books": [{"number": 1, "why": "Short puzzles on the gaps between posts."}],
	"hard_skill": "novatrail/olympiad-math/skill/counting-gaps"}`

func TestWriteLetter(t *testing.T) {
	withLetter(t, letter.Fingerprint())
	lib, opus := tutorOf(t, written)
	got := lib.WriteLetter(context.Background(), letterOf())
	if got.Outcome.Kind != Answered || len(got.Outcome.Usage) != 1 || len(got.Paragraphs) != 3 || got.HardSkill != gapsSkill {
		t.Fatalf("the letter is %+v", got)
	}
	if got.Paragraphs[0][0] != (LetterPiece{Text: "Adding in a column", Skill: columnSkill}) || got.Paragraphs[0][2] != (LetterPiece{Text: "Numbers", Area: "numbers"}) ||
		got.Paragraphs[2][0] != (LetterPiece{Text: "Numbering the gaps on a drawing helps most."}) {
		t.Errorf("the paragraphs are %+v", got.Paragraphs)
	}
	if want := []LetterBook{{Module: "novatrail/olympiad-math", Title: "Fences and Posts", Author: "A. Writer", Why: "Short puzzles on the gaps between posts."}}; !slices.Equal(got.Books, want) {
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
	withLetter(t, letter.Fingerprint())
	for name, c := range map[string]struct{ answer, says string }{
		"off the schema":  {`{"letter": "Dear reader"}`, "off the schema"},
		"no field":        {`{}`, "lacks a field"},
		"the sex told":    {strings.Replace(written, "Numbering the gaps", "Her numbering of the gaps", 1), `breaks its form: advice: "her"`},
		"a skill unknown": {strings.Replace(written, `"value": "novatrail/olympiad-math/skill/column-addition"`, `"value": "novatrail/x/skill/y"`, 1), "best: a skill not of the request"},
		"a book of none":  {strings.Replace(written, `"number": 1`, `"number": 2`, 1), "the book 2 is none"},
	} {
		lib, _ := tutorOf(t, c.answer)
		got := lib.WriteLetter(context.Background(), letterOf())
		if got.Outcome.Kind != Failed || len(got.Outcome.Usage) != 1 || got.Paragraphs != nil || got.Books != nil || got.Outcome.Err == nil || !strings.Contains(got.Outcome.Err.Error(), c.says) {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

// The list admits no model of the letter until its eval does: the call, ChooseCall and Price
// answer model_not_admitted, and nothing is asked. Neither does an entry of another prompt.
func TestWriteLetterNotAdmitted(t *testing.T) {
	lib, opus := tutorOf(t, written)
	if slices.ContainsFunc(admission.Admitted, func(e admission.Entry) bool { return e.Capability == admissionv0.CapabilityLearnerSummary }) {
		t.Skip("the list admits a model of the letter")
	}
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
	check("the list")
	withLetter(t, "old")
	check("another prompt")
	if len(opus.asked) != 0 {
		t.Errorf("%d calls asked though not admitted", len(opus.asked))
	}
}

// What the letter cannot ask fails before any call.
func TestWriteLetterRefuses(t *testing.T) {
	withLetter(t, letter.Fingerprint())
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
	withLetter(t, letter.Fingerprint())
	opus := &fake{resp: provider.Response{JSON: written, Model: "claude-opus-5-5"}, prices: opusPrices}
	lib := library(t, adultFacts, &fakes{models: map[string]*fake{"claude-opus-5-5": opus}})
	if e, a, err := lib.ChooseCall(CallLetter, platform); err != nil || !a.Admitted || e.Prompt != letter.Fingerprint() || len(e.Models) != 1 {
		t.Errorf("ChooseCall(CallLetter) = %+v, %+v, %v", e, a, err)
	}
	if p, a, err := lib.Price(CallLetter, platform); err != nil || !a.Admitted || !p.Expected || !near(p.ExpectedUSD, (3000*4+1200*20)/1e6) || !p.Worst || !near(p.WorstUSD, (24000*5+16000*20)/1e6) {
		t.Errorf("Price(CallLetter) = %+v, %+v, %v", p, a, err)
	}
}
