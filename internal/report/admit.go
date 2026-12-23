package report

import (
	"fmt"

	"github.com/altnovatrail/module-kit/verdict"
	evalv1 "github.com/altnovatrail/spec/contracts/novatrail/eval/v1"

	"github.com/altnovatrail/tutor/admission"
)

// The rule of admission: which stage a runner's report admits its readers to. Only a report of
// reading handwriting is ruled on.
const (
	// FullTarget is the target of the stage full: the upper bound of the share of false alarms, and
	// of false "correct", no more than 1 %.
	FullTarget = 0.01
	// AuthorSlots is how many answer slots of the stage author at least have a truth that is not
	// "not yet", so that a false alarm could happen on them: 30, whose bound with no event is near
	// 10 %.
	AuthorSlots = 30
	// AuthorWrongSlots is how many at least have a truth that is not "correct", so that a false
	// "correct" could happen on them: without them the stage would pass that share on nothing.
	AuthorWrongSlots = 20
)

// SlotShare is a share counted over answer slots rather than readings: a slot is an event when any
// of its readings that is not unchecked is one, and it is counted when one of them at least is.
// The readings of one slot are repeats of one work, not draws of their own, so the bound counts
// each slot once, conservatively: with no event at all report.Upper could not widen it for them.
type SlotShare struct {
	Events, Of int
	Upper      float64
}

// Decision is what the rule makes of a report: the stage it admits its readers to, none when it
// admits them to nothing, and why not; the readers and the set, as the report names them; the
// shares of false alarms and of false "correct" over the answer slots, with their bounds; and the
// measures of the readings, needless "unreadable" and unchecked among them, which are shown beside
// and have no target.
type Decision struct {
	Stage    admission.Stage
	Why      string
	Readers  []string
	Set      string
	Repeats  int
	Alarm    SlotShare
	Correct  SlotShare
	Measures *ReadingMeasures
}

// Admit applies the rule of admission to a report. It admits nothing on a report whose verdicts
// module-kit did not give, on one of another capability than reading handwriting, on one that
// refused a sample — a run that refuses a sample does not pass — and on one that is not of a pair.
// Then the stage full is both bounds within FullTarget, and the stage author no false alarm and no
// false "correct" on AuthorSlots and AuthorWrongSlots slots at least. The measures of the first
// error, which a synthetic sample's code chose, a run of reading does not hold, and the rule counts
// none.
func Admit(r *evalv1.Report) Decision {
	d, ok := admissible(r)
	if !ok {
		return d
	}
	refused, alarm, correct := admitSlots(r)
	d.Alarm, d.Correct = alarm.share(), correct.share()
	d.Measures = MeasuresOf(r)
	d.Stage, d.Why = stageOf(refused, d.Alarm, d.Correct)
	return d
}

// admissible is the head of a decision on a report — its readers, set and repeats — and whether the
// report may be ruled on at all: not when its verdicts are not module-kit's, when it is of another
// capability than reading handwriting, or when it is not of a pair, and then why not.
func admissible(r *evalv1.Report) (Decision, bool) {
	d := Decision{Set: setOf(r), Repeats: int(r.GetRepeats())}
	for _, m := range r.GetReaders() {
		d.Readers = append(d.Readers, m.GetProvider()+" "+m.GetModel())
	}
	switch {
	case r.GetVerdicts().GetCode() != evalv1.VerdictCode_VERDICT_CODE_MODULE_KIT:
		d.Why = "its verdicts are not module-kit's"
	case r.GetCapability() != evalv1.Capability_CAPABILITY_HANDWRITING_READING:
		d.Why = "it is not a run of reading handwriting"
	case len(d.Readers) != 2:
		// A sheet's answer slots are read by a pair, and a reading of one reader is no reading of the
		// platform's.
		d.Why = fmt.Sprintf("it names %d readers, not the pair of a reading", len(d.Readers))
	default:
		return d, true
	}
	return d, false
}

// admitSlots counts each answer slot of the report's measured samples, once over its readings, into
// the shares of false alarms and of false "correct", and how many samples the report refused.
func admitSlots(r *evalv1.Report) (refused int, alarm, correct slotCounts) {
	for _, s := range r.GetSamples() {
		if _, ok := s.GetResult().(*evalv1.SampleResult_Refused); ok {
			refused++
			continue
		}
		for _, slot := range s.GetMeasured().GetAnswerSlots() {
			t := verdict.Verdict(slot.GetTruth().GetVerdict())
			var read, isAlarm, isCorrect bool
			for _, rd := range slot.GetReadings() {
				v := verdict.Verdict(rd.GetVerdict().GetVerdict())
				if v == verdict.Unchecked {
					continue
				}
				read = true
				isAlarm = isAlarm || v == verdict.NotYet
				isCorrect = isCorrect || v == verdict.Correct
			}
			if !read {
				continue
			}
			if t != verdict.NotYet {
				alarm.add(isAlarm)
			}
			if t != verdict.Correct {
				correct.add(isCorrect)
			}
		}
	}
	return refused, alarm, correct
}

// stageOf is the stage the shares of a report admit its readers to, or none and why
// not: none on a report that refused a sample.
func stageOf(refused int, alarm, correct SlotShare) (admission.Stage, string) {
	switch {
	case refused > 0:
		return "", fmt.Sprintf("it refused %d samples", refused)
	case alarm.Upper <= FullTarget && correct.Upper <= FullTarget:
		return admission.StageFull, ""
	case alarm.Events == 0 && correct.Events == 0 && alarm.Of >= AuthorSlots && correct.Of >= AuthorWrongSlots:
		return admission.StageAuthor, ""
	case alarm.Events > 0 || correct.Events > 0:
		return "", fmt.Sprintf("%d false alarms and %d false correct", alarm.Events, correct.Events)
	case alarm.Of < AuthorSlots:
		return "", fmt.Sprintf("%d slots a false alarm could happen on, fewer than %d", alarm.Of, AuthorSlots)
	}
	return "", fmt.Sprintf("%d slots a false correct could happen on, fewer than %d", correct.Of, AuthorWrongSlots)
}

// slotCounts are the events and the totals of a share by answer slot, one each.
type slotCounts struct{ events, totals []int }

func (c *slotCounts) add(event bool) {
	e := 0
	if event {
		e = 1
	}
	c.events, c.totals = append(c.events, e), append(c.totals, 1)
}

func (c slotCounts) share() SlotShare {
	s := SlotShare{Of: len(c.totals), Upper: Upper(c.events, c.totals)}
	for _, e := range c.events {
		s.Events += e
	}
	return s
}

// setOf is the name of a report's eval set: a capability's set by its name, or a module's by its ID
// and commit.
func setOf(r *evalv1.Report) string {
	if m := r.GetModule(); m != nil {
		return m.GetModule() + "@" + m.GetCommit()
	}
	return r.GetCapabilitySet().GetName()
}
