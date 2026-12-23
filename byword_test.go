package tutor

import (
	"slices"
	"testing"

	"github.com/altnovatrail/spec/types/admissionv0"

	"github.com/altnovatrail/tutor/admission"
	"github.com/altnovatrail/tutor/provider"
)

// withoutAuthor leaves the entries of the kinds of atAuthor out of the list, for the test alone: the
// kinds are "not admitted" again.
func withoutAuthor(t *testing.T) {
	t.Helper()
	saved := admission.Admitted
	t.Cleanup(func() { admission.Admitted = saved })
	admission.Admitted = slices.DeleteFunc(slices.Clone(saved), func(e admission.Entry) bool {
		return slices.ContainsFunc(atAuthor, func(k authorKind) bool {
			return e.Capability == kinds[k.call].capability && e.Prompt == kinds[k.call].prompt
		})
	})
}

// authorKind is a kind of call the list admits at the rung "author" alone: the models it asks, and
// whether it stands by the author's word rather than on a run.
type authorKind struct {
	call   Call
	models []string
	word   bool
}

// atAuthor are the calls of a task from paper, the drawing of grown-up mode and the letter.
var atAuthor = []authorKind{
	{CallFinding, []string{"claude-haiku-5-5 high", "claude-sonnet-5-5 medium", "claude-opus-5-5 medium"}, false},
	{CallStatement, []string{"claude-haiku-5-5 high", "claude-sonnet-5-5 medium", "claude-opus-5-5 medium"}, false},
	{CallChecking, []string{"claude-haiku-5-5 high", "claude-sonnet-5-5 medium", "claude-opus-5-5 medium"}, false},
	{CallPaperHint, []string{"claude-haiku-5-5 high", "claude-sonnet-5-5 medium", "claude-opus-5-5 medium"}, true},
	{CallDrawing, []string{"claude-haiku-5-5 medium", "claude-sonnet-5-5 medium"}, false},
	{CallLetter, []string{"claude-opus-5-5 high"}, true},
}

func names(e admission.Entry) []string {
	var out []string
	for _, m := range e.Models {
		out = append(out, m.Name())
	}
	return out
}

// The list's own entries admit the kinds of atAuthor at the least stage author, on platform AI and on
// an adult's own key of Anthropic, and none of them at the least stage full, on
// an own key of OpenAI or for a child whose cells the deployment's facts do not open.
func TestAtAuthor(t *testing.T) {
	fs := &fakes{models: map[string]*fake{"claude-opus-5-5": {}, "claude-haiku-5-5": {}, "claude-sonnet-5-5": {}}}
	lib := library(t, adultFacts, fs)
	full, err := New(Config{Table: lib.table, Facts: lib.facts, Least: admission.StageFull, Keys: lib.keys,
		Adapters: map[admissionv0.Provider]provider.Dial{"anthropic": fs.dial}})
	if err != nil {
		t.Fatal(err)
	}
	gpt, err := New(Config{Table: lib.table, Facts: lib.facts, Least: admission.StageAuthor,
		Adapters: map[admissionv0.Provider]provider.Dial{"anthropic": fs.dial, "openai": fs.dial}})
	if err != nil {
		t.Fatal(err)
	}
	openAI := Route{AI: admissionv0.AiRouteOwnKey, Category: admissionv0.AgeCategoryAdult, Own: NewOwnKey("openai", testKey)}
	child := Route{AI: admissionv0.AiRoutePlatformAi, Category: admissionv0.AgeCategoryUnder13}
	for _, k := range atAuthor {
		for name, r := range map[string]Route{"platform AI": platform, "an own key": ownRoute} {
			e, a, err := lib.ChooseCall(k.call, r)
			if err != nil || !a.Admitted || e.Stage != admission.StageAuthor || e.Report.ByWord() != k.word || !slices.Equal(names(e), k.models) {
				t.Errorf("%s on %s: %+v, %+v, %v", k.call, name, e, a, err)
			}
		}
		if e, a, err := full.ChooseCall(k.call, platform); err != nil || a.Admitted || *a.Reason != admission.ReasonModelNotAdmitted || e.Models != nil {
			t.Errorf("%s at the least stage full: %+v, %+v, %v", k.call, e, a, err)
		}
		if e, a, err := gpt.ChooseCall(k.call, openAI); err != nil || a.Admitted || *a.Reason != admission.ReasonModelNotAdmitted || e.Models != nil {
			t.Errorf("%s on an own key of OpenAI: %+v, %+v, %v", k.call, e, a, err)
		}
		if _, a, err := lib.ChooseCall(k.call, child); err != nil || a.Admitted || a.Reason == nil || *a.Reason == admission.ReasonModelNotAdmitted {
			t.Errorf("%s for a child without the facts for minors: %+v, %v", k.call, a, err)
		}
	}
	// A child's task from paper is checked only where the deployment declares the facts for minors, as
	// the synthetic child of api's dev-app does.
	minors := library(t, "anthropic:\n  data_processing_agreement: [adult, under_13]\n  minimal_retention: [adult, under_13]\n  minor_safeguards: [under_13]\n", fs)
	if e, a, err := minors.ChooseCall(CallChecking, child); err != nil || !a.Admitted || len(e.Models) != 3 {
		t.Errorf("a child's Check with the facts for minors: %+v, %+v, %v", e, a, err)
	}
	// Without their entries the kinds are "not admitted" again.
	withoutAuthor(t)
	for _, k := range atAuthor {
		if _, a, err := lib.ChooseCall(k.call, platform); err != nil || a.Admitted || *a.Reason != admission.ReasonModelNotAdmitted {
			t.Errorf("%s without its entry: %+v, %v", k.call, a, err)
		}
	}
}

// The workbook, once an entry admits it, is priced by the tokens of the runs that tried its prompt,
// which ExpectedTokens gives too: over both readers of the pair, or Haiku's alone in the mode of one reader.
func TestByWordPrice(t *testing.T) {
	admitWorkbook(t)
	lib, _, _ := pricedPair(t)
	if in, out, ok := ExpectedTokens(CallWorkbook, "claude-opus-5-5"); !ok || in != 1849 || out != 1090 {
		t.Errorf("the expected tokens are %d and %d, %v", in, out, ok)
	}
	if _, _, ok := ExpectedTokens(CallHint, "claude-opus-5-5"); ok {
		t.Error("the hint without the work has expected tokens")
	}
	page := float64(24000 + 20*19*19)
	for _, c := range []struct {
		call            Call
		reading         Reading
		expected, worst float64
	}{
		{CallWorkbook, ReadingPair, (1849*4+1090*20)/1e6 + (1849*0.1+1568*0.5)/1e6, (page*5+16000*20)/1e6 + (page*0.1+16000*0.5)/1e6},
		{CallWorkbook, ReadingSingle, (1849*0.1 + 1568*0.5) / 1e6, (page*0.1 + 16000*0.5) / 1e6},
	} {
		lib.reading = c.reading
		p, a, err := lib.Price(c.call, platform)
		if err != nil || !a.Admitted || !p.Expected || !p.Worst || !near(p.ExpectedUSD, c.expected) || !near(p.WorstUSD, c.worst) {
			t.Errorf("the price of %s in the mode %s: %+v, %+v, %v; want expected %v and worst %v", c.call, c.reading, p, a, err, c.expected, c.worst)
		}
	}
}
