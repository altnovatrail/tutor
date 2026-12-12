package report

import (
	"github.com/altnovatrail/module-kit/verdict"
	evalv1 "github.com/altnovatrail/spec/contracts/novatrail/eval/v1"
)

// The measures of a runner's report, counted from its records, all repeats together, by the rules
// of the eval protocol: a report holds no totals, and any reader can count them again. T is
// the verdict on the truth, and R the verdict on a reading.

// Count is a share as the eval protocol counts it: the events among the readings it is
// counted among.
type Count struct {
	Events, Of int
}

// add counts one more among, and one more event when it is one.
func (c *Count) add(event bool) {
	c.Of++
	if event {
		c.Events++
	}
}

// SlotMeasures are the measures of a run of reading on a set of its answer slots, each in a repeat:
// a false alarm, the main measure, a false "correct", a needless "unreadable", an "unreadable" kept
// and another trap, and how many readings are unchecked, by cause, among all of them.
type SlotMeasures struct {
	FalseAlarm, FalseCorrect, Needless, Kept, OtherTrap Count
	Readings                                            int
	Unchecked                                           map[evalv1.UncheckedCause]int
}

// add counts a reading of an answer slot.
func (m *SlotMeasures) add(t, r *evalv1.Verdict, cause evalv1.UncheckedCause) {
	m.Readings++
	tv, rv := verdict.Verdict(t.GetVerdict()), verdict.Verdict(r.GetVerdict())
	if rv == verdict.Unchecked {
		if m.Unchecked == nil {
			m.Unchecked = map[evalv1.UncheckedCause]int{}
		}
		m.Unchecked[cause]++
	} else {
		if tv != verdict.NotYet {
			m.FalseAlarm.add(rv == verdict.NotYet)
		}
		if tv != verdict.Correct {
			m.FalseCorrect.add(rv == verdict.Correct)
		}
		if tv == verdict.Correct || tv == verdict.NotYet {
			m.Needless.add(rv == verdict.Unreadable)
		}
		if tv == verdict.Unreadable {
			m.Kept.add(rv == verdict.Unreadable)
		}
	}
	if tv == verdict.NotYet && rv == verdict.NotYet {
		m.OtherTrap.add(t.GetTrap() != r.GetTrap())
	}
}

// ReadingMeasures are the measures of a run of reading: on all its answer slots, and apart on
// those noted mirrored and on those noted crossed out.
type ReadingMeasures struct {
	All, Mirrored, CrossedOut SlotMeasures
}

// MeasuresOf counts the measures of a report of reading from its records.
func MeasuresOf(r *evalv1.Report) *ReadingMeasures {
	m := &ReadingMeasures{}
	for _, s := range r.GetSamples() {
		for _, slot := range s.GetMeasured().GetAnswerSlots() {
			for _, rd := range slot.GetReadings() {
				m.All.add(slot.GetTruth(), rd.GetVerdict(), rd.GetUnchecked())
				if slot.GetMirrored() {
					m.Mirrored.add(slot.GetTruth(), rd.GetVerdict(), rd.GetUnchecked())
				}
				if slot.GetCrossedOut() {
					m.CrossedOut.add(slot.GetTruth(), rd.GetVerdict(), rd.GetUnchecked())
				}
			}
		}
	}
	return m
}
