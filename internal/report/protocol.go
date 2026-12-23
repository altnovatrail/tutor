package report

import (
	"cmp"
	"slices"
	"strings"

	"github.com/altnovatrail/module-kit/verdict"
	evalv1 "github.com/altnovatrail/spec/contracts/novatrail/eval/v1"
	observationv1 "github.com/altnovatrail/spec/contracts/novatrail/observation/v1"
	"github.com/altnovatrail/spec/types/formatv0"

	"github.com/altnovatrail/tutor/admission"
	"github.com/altnovatrail/tutor/internal/evalsample"
	"github.com/altnovatrail/tutor/internal/protocol"
	"github.com/altnovatrail/tutor/internal/reading"
	"github.com/altnovatrail/tutor/internal/render"
	"github.com/altnovatrail/tutor/internal/runner"
)

// The runner's report of the eval protocol: the message Report of novatrail.eval.v1, made of a
// run's log. A log tells a report for each reader alone, with all its repeats, and for each pair of
// the readers — the one that reads once, Opus, with each that reads in repeats —, joined by
// module-kit (observation.Join), repeat by repeat. Of the calls, it takes what the platform asks: a
// sheet without a key, the work as it is finished, with its digits at 32 px. A log whose records
// name no sample, or whose samples are not of the protocol, as one of the author's sheets of
// tutor-sample v0, tells none.

// Named is a runner's report with the name its file takes beside the log: the reader's, or the
// pair's, strong+fast.
type Named struct {
	Name   string
	Report *evalv1.Report
}

// modelOf is a reader as the report names it: its provider, by its code in the admission table of
// spec, anthropic, since every configuration of the runner is a model of Claude (runner.Configs),
// and its model with its setting — the model's ID, its effort and, without thinking, no-thinking —,
// as tutor's list of admitted models will name it.
func modelOf(rd runner.ReaderRecord) *evalv1.Model {
	m := admission.Model{Provider: "anthropic", ID: rd.Model, Effort: rd.Effort, NoThinking: rd.NoThinking}
	return &evalv1.Model{Provider: string(m.Provider), Model: m.Name()}
}

// head is a report of a capability, by the runner's versions as the run's record names them, of the
// capability's set of the name, read in the repeats.
func head(c evalv1.Capability, tutor, moduleKit, set string, repeats int, readers ...*evalv1.Model) *evalv1.Report {
	return &evalv1.Report{
		Protocol:   protocol.Protocol,
		Runner:     cmp.Or(tutor, runner.NoRelease),
		Capability: c,
		Readers:    readers,
		Verdicts:   &evalv1.VerdictSource{Code: evalv1.VerdictCode_VERDICT_CODE_MODULE_KIT, Version: cmp.Or(moduleKit, runner.NoRelease)},
		EvalSet:    &evalv1.Report_CapabilitySet{CapabilitySet: &evalv1.CapabilityEvalSet{Name: set}},
		Repeats:    int32(repeats),
	}
}

// withRefused gives a report the samples measured and, of those its run refused, the ones that
// name an ID, each with its reason, all ascending by ID.
func withRefused(r *evalv1.Report, measured []*evalv1.SampleResult, refused []runner.Refused) *evalv1.Report {
	out := slices.Clone(measured)
	for _, x := range refused {
		if x.Sample == "" {
			continue
		}
		out = append(out, &evalv1.SampleResult{Sample: x.Sample, Result: &evalv1.SampleResult_Refused{Refused: evalv1.Refusal(evalv1.Refusal_value[x.Reason])}})
	}
	slices.SortFunc(out, func(a, b *evalv1.SampleResult) int { return strings.Compare(a.GetSample(), b.GetSample()) })
	r.Samples = out
	return r
}

// verdictOf is a verdict as the report writes it: the verdict, its reason beside unreadable alone
// and its trap beside not_yet alone.
func verdictOf(v verdict.SlotVerdict) *evalv1.Verdict {
	out := &evalv1.Verdict{Verdict: string(v.Verdict)}
	switch v.Verdict {
	case verdict.Unreadable:
		out.Reason = string(v.Reason)
	case verdict.NotYet:
		if v.Trap != nil {
			out.Trap = string(v.Trap.Trap)
		}
	}
	return out
}

// truthOf is the truth of an answer slot as the log writes it, as a verdict of the report.
func truthOf(t evalsample.Truth) *evalv1.Verdict {
	v := verdict.SlotVerdict{Verdict: verdict.Verdict(t.Verdict), Reason: verdict.Reason(t.Reason)}
	if t.Trap != "" {
		v.Trap = &formatv0.TrapValue{Trap: formatv0.TrapID(t.Trap)}
	}
	return verdictOf(v)
}

// unchecked is a reading that gave no verdict, with its cause.
func unchecked(cause evalv1.UncheckedCause) *evalv1.Reading {
	return &evalv1.Reading{Verdict: &evalv1.Verdict{Verdict: string(verdict.Unchecked)}, Unchecked: cause}
}

// failure is the cause a call gives no verdict for, or none: not asked or failed is a failure of
// AI, and an answer off the schema no valid observation. The provider tells no limit or quota apart
// from another failure — a workspace's limit of use is a 400 invalid_request_error —, so a failed
// call is a failure; the limit is the run's own cap (notReached).
func failure(notAsked bool, err string, invalid bool) evalv1.UncheckedCause {
	switch {
	case notAsked:
		return evalv1.UncheckedCause_UNCHECKED_CAUSE_FAILURE
	case err != "" && invalid:
		return evalv1.UncheckedCause_UNCHECKED_CAUSE_INVALID
	case err != "":
		return evalv1.UncheckedCause_UNCHECKED_CAUSE_FAILURE
	}
	return evalv1.UncheckedCause_UNCHECKED_CAUSE_UNSPECIFIED
}

// checked is the reading of module-kit's verdict on a valid observation: unchecked there is the
// check's — its predicate gave an error or no bool, or ran to its bound —, the task's and not the
// model's (UNCHECKED_CAUSE_CHECK). No observation, a join that fails and a check that
// module-kit refuses give no such verdict, and their callers count them failures. tutor's own
// checks, a number or a fraction against a key, run no predicate, so it is the tasks of modules
// that give it.
func checked(v verdict.SlotVerdict) *evalv1.Reading {
	if v.Verdict == verdict.Unchecked {
		return unchecked(evalv1.UncheckedCause_UNCHECKED_CAUSE_CHECK)
	}
	return &evalv1.Reading{Verdict: verdictOf(v)}
}

// notReached is the cause of a repeat that a run did not reach: the limit when its cap stopped it,
// and a failure when it stopped otherwise — interrupted, or a log it could not write, or no end.
func notReached(end *runner.End) evalv1.UncheckedCause {
	if end != nil && strings.HasPrefix(end.Stopped, runner.StoppedByCap) {
		return evalv1.UncheckedCause_UNCHECKED_CAUSE_LIMIT
	}
	return evalv1.UncheckedCause_UNCHECKED_CAUSE_FAILURE
}

// pairsOf names the pairs of a run's readers: the one that reads once with each that reads in
// repeats, as the reading's report pairs them too.
func pairsOf(readers []runner.ReaderRecord) [][2]runner.ReaderRecord {
	var out [][2]runner.ReaderRecord
	for _, strong := range readers {
		if !strong.Once {
			continue
		}
		for _, fast := range readers {
			if !fast.Once {
				out = append(out, [2]runner.ReaderRecord{strong, fast})
			}
		}
	}
	return out
}

// repeatsOf is how many repeats a reader reads in a run of the repeats: one when it reads once, but
// in a run of admission, plain, where every reader reads in every repeat (reading.Plain).
func repeatsOf(rd runner.ReaderRecord, repeats int, plain bool) int {
	if rd.Once && !plain {
		return 1
	}
	return repeats
}

// setName is the name of a run's set of a capability, by the names of what it read and its part:
// lines+free+near-dev.
func setName(names []string, part string) string { return strings.Join(names, "+") + "-" + part }

// ReadingReports are the reports of a run of the reading of sheets, CAPABILITY_HANDWRITING_READING:
// each sheet's one answer slot, with its truth, and a reading for each repeat of the finished
// sheet without a key at 32 px.
func ReadingReports(l *reading.Log) []Named {
	type key struct {
		set           string
		sheet, repeat int
		reader        string
	}
	calls := map[key]*reading.CallRecord{}
	asked := map[string]bool{}
	for i := range l.Calls {
		c := &l.Calls[i]
		if c.Condition == reading.NoKey && c.Digit == render.Digit && c.State == 0 {
			calls[key{c.Set, c.Sheet, c.Repeat, c.Reader}] = c
			asked[c.Reader] = true
		}
	}
	var sheets []*reading.SheetRecord
	for i := range l.Sheets {
		// A sheet that shows no stroke has no answer slot a model reads: it is measured with none.
		if l.Sheets[i].Sample != "" && len(l.Sheets[i].Truth) <= 1 {
			sheets = append(sheets, &l.Sheets[i])
		}
	}
	if len(sheets) == 0 {
		return nil
	}
	set := setName(l.Run.Sets, l.Run.Part)
	report := func(name string, repeats int, read func(sh *reading.SheetRecord, rep int) *evalv1.Reading, readers ...*evalv1.Model) Named {
		var measured []*evalv1.SampleResult
		for _, sh := range sheets {
			var slots []*evalv1.AnswerSlotResult
			for _, t := range sh.Truth {
				slot := &evalv1.AnswerSlotResult{AnswerSlot: &observationv1.AnswerSlotPlace{Item: int32(t.Item), Slot: int32(t.Slot)}, Truth: truthOf(t), Mirrored: t.Mirrored, CrossedOut: t.CrossedOut}
				for rep := 1; rep <= repeats; rep++ {
					slot.Readings = append(slot.Readings, read(sh, rep))
				}
				slots = append(slots, slot)
			}
			measured = append(measured, &evalv1.SampleResult{Sample: sh.Sample, Result: &evalv1.SampleResult_Measured{Measured: &evalv1.Measurement{AnswerSlots: slots}}})
		}
		r := head(evalv1.Capability_CAPABILITY_HANDWRITING_READING, l.Run.Runner, l.Run.ModuleKit, set, repeats, readers...)
		return Named{Name: name, Report: withRefused(r, measured, l.Run.Refused)}
	}
	alone := func(c *reading.CallRecord, k string) *evalv1.Reading {
		if c == nil {
			return unchecked(notReached(l.End))
		}
		if cause := failure(c.NotAsked, c.Error, c.Invalid); cause != evalv1.UncheckedCause_UNCHECKED_CAUSE_UNSPECIFIED {
			return unchecked(cause)
		}
		obs := reading.RecordObservation(c)
		if obs == nil {
			return unchecked(evalv1.UncheckedCause_UNCHECKED_CAUSE_FAILURE)
		}
		v, err := reading.SlotVerdict(k, obs)
		if err != nil {
			return unchecked(evalv1.UncheckedCause_UNCHECKED_CAUSE_FAILURE)
		}
		return checked(v)
	}
	plain := slices.Contains(l.Run.Reads, reading.Plain)
	var out []Named
	for _, rd := range l.Run.Readers {
		if !asked[rd.Name] {
			continue
		}
		out = append(out, report(rd.Name, repeatsOf(rd, l.Run.Repeats, plain), func(sh *reading.SheetRecord, rep int) *evalv1.Reading {
			return alone(calls[key{sh.Set, sh.Sheet, rep, rd.Name}], sh.Key)
		}, modelOf(rd)))
	}
	for _, p := range pairsOf(l.Run.Readers) {
		if !asked[p[0].Name] || !asked[p[1].Name] {
			continue
		}
		repeats := min(repeatsOf(p[0], l.Run.Repeats, plain), repeatsOf(p[1], l.Run.Repeats, plain))
		out = append(out, report(p[0].Name+"+"+p[1].Name, repeats, func(sh *reading.SheetRecord, rep int) *evalv1.Reading {
			a, b := calls[key{sh.Set, sh.Sheet, rep, p[0].Name}], calls[key{sh.Set, sh.Sheet, rep, p[1].Name}]
			for _, c := range []*reading.CallRecord{a, b} {
				if r := alone(c, sh.Key); r.GetUnchecked() != evalv1.UncheckedCause_UNCHECKED_CAUSE_UNSPECIFIED {
					return r
				}
			}
			v, _, err := joinedSlot(sh.Key, a, b)
			if err != nil {
				return unchecked(evalv1.UncheckedCause_UNCHECKED_CAUSE_FAILURE)
			}
			return checked(v)
		}, modelOf(p[0]), modelOf(p[1])))
	}
	return out
}
