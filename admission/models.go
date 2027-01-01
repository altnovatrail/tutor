package admission

import (
	"slices"

	"github.com/altnovatrail/spec/types/admissionv0"
)

// ReasonModelNotAdmitted is the refusal that comes after the table's: the table admits the request,
// but no model of the capability is admitted for it — none passed tutor's rule of admission on the
// capability's eval set.
const ReasonModelNotAdmitted admissionv0.AnswerReason = "model_not_admitted"

// Stage is how far a model passed the rule of admission: StageFull, the target of the first
// slice — the upper bound of the share of false alarms no more than 1 % —, or StageAuthor, no false
// alarm and no false "correct" on the author's own handwriting, the rung a deployment names for
// adults: on novatrail "author", and "full" the target measured on the samples of adult volunteers.
type Stage string

// The stages of admission.
const (
	StageAuthor Stage = "author"
	StageFull   Stage = "full"
)

// rank orders the stages: full above author, and anything else below both, so that an entry of no
// stage is never chosen and a least stage of none chooses only full.
func (s Stage) rank() int {
	switch s {
	case StageAuthor:
		return 1
	case StageFull:
		return 2
	}
	return 0
}

// Model is a model as an adapter of tutor calls it: its provider, by the code of the admission
// table, its exact ID, the effort it spends and whether it answers without thinking. It names the
// model of an adapter rather than copying it: its price and its name for people stay there.
type Model struct {
	Provider   admissionv0.Provider
	ID         string
	Effort     string
	NoThinking bool
}

// Name is the model as a runner's report names it: its ID and effort, and "no-thinking" when it
// answers without thinking, such as "claude-opus-5-6 high".
func (m Model) Name() string {
	name := m.ID + " " + m.Effort
	if m.NoThinking {
		name += " no-thinking"
	}
	return name
}

// Evidence is the runner's report that admitted an entry: the name of its eval set, the name of its
// file, the SHA-256 of the file's bytes and the day of the run. A report of samples of measurement
// stays where they lie, out of git, and the entry names it so. An entry the author admitted by
// their word, while eval before admission is suspended, has no report: Word is that word, Date the
// day it was given and Until the last day it holds. Such an entry serves only the least stage
// author, whatever its own stage, and lapses with Until: by then a run on Haiku admits it by the
// rule, or the entry leaves the list. The package has no clock, so Select does not refuse it after
// Until: the entry chosen carries its evidence, and whoever holds a clock, as api, can read Until
// there.
type Evidence struct {
	Set, File, SHA256, Date string
	Word, Until             string
}

// ByWord is whether the entry was admitted by the author's word, without a report.
func (e Evidence) ByWord() bool { return e.Word != "" }

// Entry is a line of the list of admitted models: a capability, the models that serve it — a
// reading of handwriting has its pair, the strong reader first —, the stage they passed, the report
// that admitted them and the fingerprint of the prompt that report measured: another prompt is
// another reading, and admits nothing until it is measured anew.
type Entry struct {
	Capability admissionv0.Capability
	Models     []Model
	Stage      Stage
	Report     Evidence
	Prompt     string
}

// Admitted is the list of admitted models, by capability in the order they are chosen: a model is in
// it only once it passed the rule of admission, or by the author's word while eval before admission
// is suspended, until the day its evidence names. A model whose provider keeps the work for 30 days,
// as Anthropic does with Opus 5.6, stands at the stage author alone, which no deployment open to a
// learner under 18 names.
var Admitted = []Entry{
	// The pair that reads a sheet, admitted on the author's own handwriting, on version 2 of the
	// reading's prompt. In the library's mode of one reader, Haiku at medium reads alone
	// (tutor.ReadingSingle), found here by its provider and ID.
	{
		Capability: admissionv0.CapabilityHandwritingReading,
		Models: []Model{
			{Provider: "anthropic", ID: "claude-opus-5-6", Effort: "high"},
			{Provider: "anthropic", ID: "claude-haiku-5-5", Effort: "medium"},
		},
		Stage: StageAuthor,
		Report: Evidence{
			Set:    "sheets-v1+free-v1+free-messy-v1+author-v1-recorded",
			File:   "samples/runs/t1046-reading.opus-high+haiku-medium.report.json",
			SHA256: "53d3a8984dd92698ca98511cba61c769f162e2f53a84f4ac36baa1311de45c2b",
			Date:   "2026-12-24",
		},
		Prompt: "c693bfa87760abec24fcf04073f8c786c682ba13d02569c9ec480da1f7e64d9d",
	},
	// The words of the tutor — the analysis of the steps and the hint, one call of one model —, on
	// version 3 of the hint's prompt.
	{
		Capability: admissionv0.CapabilitySolutionAnalysis,
		Models:     []Model{{Provider: "anthropic", ID: "claude-opus-5-6", Effort: "high"}},
		Stage:      StageAuthor,
		Report:     wordsEvidence,
		Prompt:     wordsPrompt,
	},
	{
		Capability: admissionv0.CapabilityHint,
		Models:     []Model{{Provider: "anthropic", ID: "claude-opus-5-6", Effort: "high"}},
		Stage:      StageAuthor,
		Report:     wordsEvidence,
		Prompt:     wordsPrompt,
	},
	// The words after a correct answer — the praise of a step and a question on the technique —, with
	// the work, without it and with a note, on version 2 of their prompt, judged by Opus 5.6 at high.
	{
		Capability: admissionv0.CapabilityCorrectAnswerWords,
		Models:     []Model{{Provider: "anthropic", ID: "claude-opus-5-6", Effort: "high"}},
		Stage:      StageAuthor,
		Report: Evidence{
			Set:    "correct-v2",
			File:   "synthetic/admission-5/correct-v2.admit.md",
			SHA256: "2ab2e11afc11835f8c050b1ce660c130410daf3c5887563797da98f069b9e2c3",
			Date:   "2027-01-01",
		},
		Prompt: "5b7a5a8c963d856799a46cfd66651996510e8e53d280e400241fadd995ca87c4",
	},
	// The portrait's letter, on version 8 of its prompt.
	{
		Capability: admissionv0.CapabilityLearnerSummary,
		Models:     []Model{{Provider: "anthropic", ID: "claude-opus-5-6", Effort: "high"}},
		Stage:      StageAuthor,
		Report: Evidence{
			Set:    "letter-cases",
			File:   "synthetic/admission-4/admission.md",
			SHA256: "8c994dfd3e116a19b15dedece0308ce3954574c68a1be417e7cb2a03e8890962",
			Date:   "2026-12-24",
		},
		Prompt: "f156750e0212a4210e3a22f3541a2b98c944fa372aa21c115e4faa1f049f13be",
	},
	// The three calls of a task from paper, each a cascade of three attempts, the cheapest first:
	// Haiku 5.5 at high, then Sonnet 5.6 at medium, then Opus 5.6 at medium, all with thinking. The
	// finding of the tasks on the photo of a page, on version 5 of its prompt, which first asks which
	// way up the page is and gives the box of each task's instruction. The learner's request about the
	// page is of the same prompt.
	{
		Capability: admissionv0.CapabilityTaskFinding,
		Models:     paperCascade,
		Stage:      StageAuthor,
		Report: Evidence{
			Set:    "paper-pages",
			File:   "synthetic/admission-4/03-finding.jsonl",
			SHA256: "059f18539a14e36abf0edee41cba126cd39884f58ed25951a7a826701abb7383",
			Date:   "2026-12-24",
		},
		Prompt: "f53df0bb4a622cb83a633e8a4450244a066b42a500dc2d5ed958215d97195dd5",
	},
	// The statement read into its tasks and their formulas for Recognise, on version 4 of its prompt,
	// which writes a fraction and a power LaTeX's way, leaves out a task's label and separator, and
	// gives a statement whole, up to 600 characters.
	{
		Capability: admissionv0.CapabilityStatementReading,
		Models:     paperCascade,
		Stage:      StageAuthor,
		Report: Evidence{
			Set:    "paper-gen",
			File:   "synthetic/admission-4/04-statement.jsonl",
			SHA256: "ecd7fa0bc51720e168ff8dd320522574a84c348f406fc7f6710272de809a9842",
			Date:   "2026-12-24",
		},
		Prompt: "71a9862e087fcbf7e9278d0e5a0d37dfd10092a5b0860db4d318c91a59324657",
	},
	// The Check, the work judged with no key in one call — each task's verdict, the place of each
	// mistake, the tutor's words and the ladder of hints —, on version 3 of its prompt, which takes two
	// different answers left standing for a mistake, whichever of them is right.
	{
		Capability: admissionv0.CapabilityTaskChecking,
		Models:     paperCascade,
		Stage:      StageAuthor,
		Report: Evidence{
			Set:    "paper-gen-4",
			File:   "synthetic/admission-6/05-check.jsonl",
			SHA256: "355779fabe092c61d4efd20d12a78fa377ea066d37d15bd7333271d717b0c68a",
			Date:   "2027-01-01",
		},
		Prompt: "e218c1e8a820a7f2900de71f7c77738ec0a0313d3d537cd1eee00a8e14a4b7de",
	},
	// The tutor's words of a task from paper without the work, on version 4 of their prompt: a rung
	// of the Check's ladder put another way, and the answer to a question of the learner's own. The
	// report is the whole run's, the judge's part of the verdict in it.
	{
		Capability: admissionv0.CapabilityHint,
		Models:     paperCascade,
		Stage:      StageAuthor,
		Report: Evidence{
			Set:    "paper-words-3",
			File:   "synthetic/admission-5/admission.md",
			SHA256: "8d0b6666a7cf6a29ac7c0195eb71e74343dd1ca7b82da3f5e67b306b8aa80e2c",
			Date:   "2027-01-01",
		},
		Prompt: "bfa9b5e05c7bcf33f118927980206fcbf8d92d5cf5a60bd5a849cff764619689",
	},
	// The drawing of grown-up mode on a task from paper, on version 4 of its prompt: the tutor's act
	// on the sheet as a grown-up asks, with none of its limits. A cascade of its own of two attempts:
	// Haiku 5.5 at medium, then Sonnet 5.6 at medium.
	{
		Capability: admissionv0.CapabilityDrawing,
		Models: []Model{
			{Provider: "anthropic", ID: "claude-haiku-5-5", Effort: "medium"},
			{Provider: "anthropic", ID: "claude-sonnet-5-6", Effort: "medium"},
		},
		Stage: StageAuthor,
		Report: Evidence{
			Set:    "paper-drawings-2",
			File:   "synthetic/admission-4/08-drawing.jsonl",
			SHA256: "4ed294d8446c133d10282f4159e8b2e8c2e43cd9332aa26d0325c8f691fb8d56",
			Date:   "2026-12-24",
		},
		Prompt: "e2ce6c455985f98cd890ce38907f01f06e9e7ed29d32bdf9dc1da2c3131af257",
	},
}

// paperCascade are the attempts of each call of a task from paper, in their order.
var paperCascade = []Model{
	{Provider: "anthropic", ID: "claude-haiku-5-5", Effort: "high"},
	{Provider: "anthropic", ID: "claude-sonnet-5-6", Effort: "medium"},
	{Provider: "anthropic", ID: "claude-opus-5-6", Effort: "medium"},
}

// wordsEvidence is what admitted the words of the tutor: the rule's output on their sets, judged by
// Opus 5.6 at high, which passed all its control phrases.
var wordsEvidence = Evidence{
	Set:    "sheets-v1+free-messy-v1+author-v1-recorded+words-v1",
	File:   "samples/runs/t1046-words.admit.md",
	SHA256: "13153c508ef03f5ca3a97cdb82495f9cdcb5dc27113b0998fd19f600f3d25dbf",
	Date:   "2026-12-24",
}

// wordsPrompt is the fingerprint of the hint's prompt, version 3.
const wordsPrompt = "7d598021bf716157a54b4e60ac2c5583e0ea8429c43e9e0a30805ef99afdeeeb"

// Select chooses the models of a call: the first entry of the capability in Admitted, of the least
// stage or above, whose every model the table admits for the route and the age category, with the
// table's answer for its first model. Without such an entry it answers the first refusal of the
// table for an entry of the capability, or, when the table refused none, ReasonModelNotAdmitted.
// The least stage is the deployment's: StageAuthor where its operator names it, as novatrail does
// for adults, and StageFull otherwise; any other value chooses only StageFull. An entry
// admitted by the author's word serves StageAuthor alone. Providers, when not nil, are the only
// providers whose models may serve: an own key is one provider's, and on platform AI a provider
// without the platform's key cannot be called. When no entry of them is left, the answer is the
// table's for the first of them that it refuses, as the table's reasons come before the model's.
// api calls it before an attempt, and tutor before the call: with the same table, facts, request,
// least stage and providers it chooses the same.
func (t *Table) Select(f Facts, c admissionv0.Capability, route admissionv0.AiRoute, category admissionv0.AgeCategory, least Stage, providers []admissionv0.Provider) (Entry, Answer) {
	return t.selectFrom(Admitted, f, c, route, category, least, providers)
}

// SelectPrompt is Select of the entries whose prompt is the one named: a call that asks another
// prompt than the one an entry measured is another call, and that entry admits nothing of it, such
// as the words of a task from paper beside the hint of a module's task, of one capability.
func (t *Table) SelectPrompt(f Facts, c admissionv0.Capability, route admissionv0.AiRoute, category admissionv0.AgeCategory, least Stage, providers []admissionv0.Provider, prompt string) (Entry, Answer) {
	var list []Entry
	for _, e := range Admitted {
		if e.Prompt == prompt {
			list = append(list, e)
		}
	}
	return t.selectFrom(list, f, c, route, category, least, providers)
}

// selectFrom is Select over a list of its own.
func (t *Table) selectFrom(list []Entry, f Facts, c admissionv0.Capability, route admissionv0.AiRoute, category admissionv0.AgeCategory, least Stage, providers []admissionv0.Provider) (Entry, Answer) {
	floor := StageFull.rank()
	if least == StageAuthor {
		floor = StageAuthor.rank()
	}
	var refused *Answer
	for _, e := range list {
		if e.Capability != c || len(e.Models) == 0 || e.Stage.rank() < floor || e.Report.ByWord() && least != StageAuthor {
			continue
		}
		if providers != nil && slices.ContainsFunc(e.Models, func(m Model) bool { return !slices.Contains(providers, m.Provider) }) {
			continue
		}
		var first Answer
		admitted := true
		for i, m := range e.Models {
			a := t.Admit(Request{Capability: c, AiRoute: route, Provider: m.Provider, AgeCategory: category}, f)
			if i == 0 {
				first = a
			}
			if !a.Admitted {
				// One reader of a pair refused refuses the pair: neither call goes.
				admitted = false
				if refused == nil {
					refused = &a
				}
				break
			}
		}
		if admitted {
			e.Models = slices.Clone(e.Models)
			return e, first
		}
	}
	if refused != nil {
		return Entry{}, *refused
	}
	for _, p := range providers {
		if a := t.Admit(Request{Capability: c, AiRoute: route, Provider: p, AgeCategory: category}, f); !a.Admitted {
			return Entry{}, a
		}
	}
	return Entry{}, Answer{Answer: admissionv0.Answer{Reason: reason(ReasonModelNotAdmitted)}, Version: t.version}
}
