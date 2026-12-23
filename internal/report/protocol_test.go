package report_test

import (
	"bytes"
	"io/fs"
	"regexp"
	"slices"
	"strings"
	"testing"

	evalv1 "github.com/altnovatrail/spec/contracts/novatrail/eval/v1"
	"google.golang.org/protobuf/proto"

	"github.com/altnovatrail/tutor/internal/evalsample"
	"github.com/altnovatrail/tutor/internal/protocol"
	"github.com/altnovatrail/tutor/internal/protocol/protocoltest"
	"github.com/altnovatrail/tutor/internal/reading"
	"github.com/altnovatrail/tutor/internal/report"
	"github.com/altnovatrail/tutor/internal/runner"
)

// tag is a tag of a release, as the eval protocol writes the runner and the code of the verdicts.
var tag = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

// holds holds a report to the rules of the eval protocol that tutor writes it by, and to its file:
// it reads back, strictly, as it was written.
func holds(t *testing.T, name string, r *evalv1.Report) {
	t.Helper()
	fail := func(format string, args ...any) { t.Errorf("%s: "+format, append([]any{name}, args...)...) }
	data, err := protocol.MarshalReport(r)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	back, err := protocol.ReadReport(bytes.NewReader(data))
	if err != nil || !proto.Equal(back, r) {
		fail("the report does not read back: %v", err)
	}
	switch {
	case !tag.MatchString(r.GetRunner()), !tag.MatchString(r.GetVerdicts().GetVersion()):
		fail("the runner %q or the version of the verdicts %q is no tag", r.GetRunner(), r.GetVerdicts().GetVersion())
	case r.GetVerdicts().GetCode() != evalv1.VerdictCode_VERDICT_CODE_MODULE_KIT:
		fail("the verdicts are %s", r.GetVerdicts().GetCode())
	case r.GetCapability() != evalv1.Capability_CAPABILITY_HANDWRITING_READING:
		fail("the capability is %s", r.GetCapability())
	case len(r.GetReaders()) < 1 || len(r.GetReaders()) > 2 || r.GetAssessor() != nil:
		fail("a run of reading has %d readers, an assessor %v", len(r.GetReaders()), r.GetAssessor())
	case strings.TrimSpace(r.GetCapabilitySet().GetName()) == "", r.GetRepeats() < 1:
		fail("the set %q, %d repeats", r.GetCapabilitySet().GetName(), r.GetRepeats())
	}
	for i, s := range r.GetSamples() {
		if i > 0 && r.GetSamples()[i-1].GetSample() >= s.GetSample() {
			fail("the sample %s comes after %s", s.GetSample(), r.GetSamples()[i-1].GetSample())
		}
		for _, slot := range s.GetMeasured().GetAnswerSlots() {
			verdictHolds(t, name, slot.GetTruth(), false)
			if len(slot.GetReadings()) != int(r.GetRepeats()) {
				fail("%s: %d readings of %d repeats", s.GetSample(), len(slot.GetReadings()), r.GetRepeats())
			}
			for _, rd := range slot.GetReadings() {
				verdictHolds(t, name, rd.GetVerdict(), true)
				if (rd.GetVerdict().GetVerdict() == "unchecked") != (rd.GetUnchecked() != evalv1.UncheckedCause_UNCHECKED_CAUSE_UNSPECIFIED) {
					fail("%s: the cause %s beside %s", s.GetSample(), rd.GetUnchecked(), rd.GetVerdict().GetVerdict())
				}
			}
		}
		if s.GetMeasured() == nil && s.GetRefused() == evalv1.Refusal_REFUSAL_UNSPECIFIED {
			fail("%s is neither measured nor refused", s.GetSample())
		}
	}
}

// verdictHolds holds a verdict to the eval protocol's form: a reason beside unreadable alone, and a
// trap beside not_yet alone; unchecked only of a reading.
func verdictHolds(t *testing.T, name string, v *evalv1.Verdict, ofReading bool) {
	t.Helper()
	ok := slices.Contains([]string{"correct", "not_yet", "unreadable"}, v.GetVerdict()) || ofReading && v.GetVerdict() == "unchecked"
	if !ok || (v.GetReason() != "") != (v.GetVerdict() == "unreadable") || v.GetTrap() != "" && v.GetVerdict() != "not_yet" {
		t.Errorf("%s: the verdict %+v", name, v)
	}
}

// spec's examples of a report give the measures counted by hand from their records.
func TestMeasuresOfSpecExamples(t *testing.T) {
	ex := protocoltest.Examples(t)
	read := func(name string) *evalv1.Report {
		data, err := fs.ReadFile(ex, name)
		if err != nil {
			t.Fatal(err)
		}
		r, err := protocol.ReadReport(bytes.NewReader(data))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		return r
	}
	m := report.MeasuresOf(read("report-reading.json"))
	all := m.All
	if all.Readings != 8 || all.FalseAlarm != (report.Count{}) || all.FalseCorrect != (report.Count{Events: 1, Of: 7}) || all.Needless != (report.Count{Events: 1, Of: 7}) ||
		all.Kept != (report.Count{}) || all.OtherTrap != (report.Count{Of: 5}) || all.Unchecked[evalv1.UncheckedCause_UNCHECKED_CAUSE_FAILURE] != 1 || m.Mirrored.Readings != 0 || m.CrossedOut.Readings != 0 {
		t.Errorf("the reading of spec's example: %+v", m)
	}

}

// capped is the end of a run that its cap stopped: what it did not reach is the limit.
var capped = &runner.End{Kind: "end", Stopped: runner.StoppedByCap + ": $0.0100 spent of $0.01, and the next call can cost up to $0.0100"}

// readers are a reader that reads once and one that reads in repeats, as the run's record tells
// them.
var readers = []runner.ReaderRecord{{Name: "opus-high", Model: "claude-opus-5-5", Effort: "high", Once: true}, {Name: "haiku-low", Model: "claude-haiku-5-5", Effort: "low", NoThinking: true}}

// A log of the reading tells a report for each reader alone and for the pair: each sheet of the
// protocol with its truth, ascending by ID, and the refused that name an ID; a reading of each
// repeat of the finished sheet without a key at 32 px, by module-kit's words; a repeat not reached
// is the limit, an answer off the schema invalid, a call not asked a failure, a value not seen in
// its part ambiguous. A sheet of tutor-sample v0, with no ID, is in none.
func TestReadingReports(t *testing.T) {
	l := &reading.Log{Run: reading.RunRecord{Kind: "run", CallKind: reading.CallKind, Part: "dev", Sets: []string{"lines", "free"}, Readers: readers, Repeats: 2,
		Runner: "v0.1.8", ModuleKit: "v0.2.3", Refused: []runner.Refused{{Set: "lines", Sample: "s-0", File: "a.json", Reason: "REFUSAL_CHILD"}, {Set: "free", File: "b.json", Reason: "REFUSAL_INVALID"}}}, End: capped}
	sheet := func(id string, n int, truth string) reading.SheetRecord {
		rec := reading.SheetRecord{Kind: "sheet", Set: "lines", Sheet: n, Key: "5", Sample: id}
		if truth != "" {
			rec.Truth = []evalsample.Truth{{Item: 1, Slot: 1, Verdict: truth}}
		}
		return rec
	}
	l.Sheets = []reading.SheetRecord{sheet("s-2", 2, "not_yet"), sheet("s-1", 1, "correct"), sheet("", 3, "")}
	call := func(n int, reader string, rep int, v string, value string) *reading.CallRecord {
		l.Calls = append(l.Calls, reading.CallRecord{Kind: "call", Call: reading.Call{Set: "lines", Sheet: n, Condition: reading.NoKey, Reader: reader, Repeat: rep, Digit: 32, Drawn: 32}, Verdict: v, Value: value})
		return &l.Calls[len(l.Calls)-1]
	}
	call(1, "opus-high", 1, "correct", "5")
	call(1, "haiku-low", 1, "correct", "5.")
	call(2, "opus-high", 1, "not_yet", "6")
	off := call(2, "haiku-low", 1, "unchecked", "")
	off.Error, off.Invalid = "reading: the answer is not an observation", true
	call(2, "haiku-low", 2, "unreadable", "7").Reason = reading.NotWritten
	call(3, "haiku-low", 1, "correct", "5")
	call(1, "haiku-low", 1, "correct", "5").Condition = reading.RightKey // a reading with a key is no reading of the platform's
	rs := report.ReadingReports(l)
	var names []string
	for _, n := range rs {
		names = append(names, n.Name)
		holds(t, n.Name, n.Report)
	}
	if strings.Join(names, " ") != "opus-high haiku-low opus-high+haiku-low" {
		t.Fatalf("the reports are %v", names)
	}
	haiku := rs[1].Report
	if haiku.GetRepeats() != 2 || haiku.GetReaders()[0].GetModel() != "claude-haiku-5-5 low no-thinking" || haiku.GetReaders()[0].GetProvider() != "anthropic" ||
		haiku.GetCapabilitySet().GetName() != "lines+free-dev" || haiku.GetRunner() != "v0.1.8" || len(haiku.GetSamples()) != 3 || haiku.GetSamples()[0].GetRefused() != evalv1.Refusal_REFUSAL_CHILD {
		t.Fatalf("haiku-low's report: %v", haiku)
	}
	var got []string
	for _, s := range haiku.GetSamples()[1:] {
		for _, rd := range s.GetMeasured().GetAnswerSlots()[0].GetReadings() {
			got = append(got, rd.GetVerdict().GetVerdict()+" "+rd.GetVerdict().GetReason()+" "+rd.GetUnchecked().String())
		}
	}
	want := []string{"correct  UNCHECKED_CAUSE_UNSPECIFIED", "unchecked  UNCHECKED_CAUSE_LIMIT", "unchecked  UNCHECKED_CAUSE_INVALID", "unreadable ambiguous UNCHECKED_CAUSE_UNSPECIFIED"}
	if !slices.Equal(got, want) {
		t.Errorf("haiku-low reads\n%q\nwant\n%q", got, want)
	}
	pair := rs[2].Report
	if pair.GetRepeats() != 1 || len(pair.GetReaders()) != 2 {
		t.Fatalf("the pair's report: %v", pair)
	}
	s1, s2 := pair.GetSamples()[1].GetMeasured().GetAnswerSlots()[0], pair.GetSamples()[2].GetMeasured().GetAnswerSlots()[0]
	if s1.GetReadings()[0].GetVerdict().GetVerdict() != "correct" || s2.GetReadings()[0].GetUnchecked() != evalv1.UncheckedCause_UNCHECKED_CAUSE_INVALID {
		t.Errorf("the pair reads %v and %v", s1, s2)
	}
	r, err := report.NewReading(l)
	if err != nil {
		t.Fatal(err)
	}
	var md, csv bytes.Buffer
	if err := r.Markdown(&md, "x.jsonl"); err != nil {
		t.Fatal(err)
	}
	if err := r.ProtocolCSV(&csv); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(md.String(), "| haiku-low | claude-haiku-5-5 low no-thinking | 2 | 2 | 1 | 2 | 4 | 0 of 1 | 0 of 1 | 1 of 2 | 0 of 0 | 0 of 0 | 0 / 1 / 1 / 0 |") ||
		!strings.Contains(md.String(), "in no report, since their files name no ID that can be read: free/b.json") || len(r.Reports()) != 3 {
		t.Errorf("the section of the reports:\n%s", md.String())
	}
	if lines := strings.Count(csv.String(), "\n"); lines != 10 || !strings.HasPrefix(csv.String(), "report,readers,repeats,") {
		t.Errorf("the CSV of the reports has %d lines:\n%s", lines, csv.String())
	}
	// A log of no sample of the protocol tells no report.
	l.Sheets = l.Sheets[2:]
	if rs := report.ReadingReports(l); rs != nil {
		t.Errorf("a log of tutor-sample v0 tells %d reports", len(rs))
	}
}

// A sheet that shows no stroke goes to no model, and its report measures it with no answer slot, as
// a page whose boxes are all empty.
func TestReadingReportsBlankSheet(t *testing.T) {
	l := &reading.Log{Run: reading.RunRecord{Kind: "run", CallKind: reading.CallKind, Part: "all", Sets: []string{"canvas"}, Readers: readers[1:], Repeats: 1, Runner: "v0.1.8", ModuleKit: "v0.2.3"}}
	l.Sheets = []reading.SheetRecord{
		{Kind: "sheet", Set: "canvas", Sheet: 1, Key: "5", Sample: "s-1", Truth: []evalsample.Truth{{Item: 1, Slot: 1, Verdict: "correct"}}},
		{Kind: "sheet", Set: "canvas", Sheet: 2, Key: "5", Sample: "s-2"},
	}
	l.Calls = []reading.CallRecord{{Kind: "call", Call: reading.Call{Set: "canvas", Sheet: 1, Condition: reading.NoKey, Reader: "haiku-low", Repeat: 1, Digit: 32, Drawn: 32}, Verdict: "correct", Value: "5"}}
	rs := report.ReadingReports(l)
	if len(rs) != 1 {
		t.Fatalf("%d reports", len(rs))
	}
	holds(t, rs[0].Name, rs[0].Report)
	got := rs[0].Report.GetSamples()
	if len(got) != 2 || len(got[0].GetMeasured().GetAnswerSlots()) != 1 || got[1].GetSample() != "s-2" || got[1].GetMeasured() == nil || len(got[1].GetMeasured().GetAnswerSlots()) != 0 {
		t.Errorf("the samples: %v", got)
	}
}

// The causes of an unchecked reading: a call not asked and a call that failed are failures, and so
// is a check that module-kit refuses, a key out of the notation, which no bank gives; a reader with
// no reading of the platform's tells no report, nor any pair with it; every reader is Anthropic's,
// as every configuration of the runner is a model of Claude. The truth keeps its trap.
func TestReadingReportsCauses(t *testing.T) {
	rds := []runner.ReaderRecord{readers[0], {Name: "gpt-low", Model: "gpt-6-luna", Effort: "low"}, {Name: "sonnet-low", Model: "claude-sonnet-5-5", Effort: "low"}}
	l := &reading.Log{Run: reading.RunRecord{Kind: "run", CallKind: reading.CallKind, Part: "all", Sets: []string{"lines"}, Readers: rds, Repeats: 1}, Sheets: []reading.SheetRecord{
		{Kind: "sheet", Set: "lines", Sheet: 1, Key: "5", Sample: "k-1", Truth: []evalsample.Truth{{Item: 1, Slot: 1, Verdict: "not_yet", Trap: "carry"}}},
		{Kind: "sheet", Set: "lines", Sheet: 2, Key: "x = 5", Sample: "k-2", Truth: []evalsample.Truth{{Item: 1, Slot: 1, Verdict: "correct"}}},
	}}
	add := func(c reading.CallRecord) {
		c.Kind, c.Condition, c.Digit, c.Drawn, c.Repeat = "call", reading.NoKey, 32, 32, 1
		l.Calls = append(l.Calls, c)
	}
	add(reading.CallRecord{Call: reading.Call{Set: "lines", Sheet: 1, Reader: "opus-high"}, NotAsked: true, Verdict: "unchecked"})
	add(reading.CallRecord{Call: reading.Call{Set: "lines", Sheet: 1, Reader: "gpt-low"}, Error: "the provider did not answer", Verdict: "unchecked"})
	add(reading.CallRecord{Call: reading.Call{Set: "lines", Sheet: 2, Reader: "opus-high"}, Verdict: "correct", Value: "5"})
	add(reading.CallRecord{Call: reading.Call{Set: "lines", Sheet: 2, Reader: "gpt-low"}, Verdict: "correct", Value: "5"})
	rs := report.ReadingReports(l)
	var names []string
	for _, n := range rs {
		names = append(names, n.Name)
		holds(t, n.Name, n.Report)
		if n.Report.GetRunner() != runner.NoRelease {
			t.Errorf("%s: the runner of a log that names none is %s", n.Name, n.Report.GetRunner())
		}
		for _, s := range n.Report.GetSamples() {
			if rd := s.GetMeasured().GetAnswerSlots()[0].GetReadings()[0]; rd.GetUnchecked() != evalv1.UncheckedCause_UNCHECKED_CAUSE_FAILURE {
				t.Errorf("%s, %s: %v", n.Name, s.GetSample(), rd)
			}
		}
	}
	if strings.Join(names, " ") != "opus-high gpt-low opus-high+gpt-low" || rs[1].Report.GetReaders()[0].GetProvider() != "anthropic" {
		t.Fatalf("the reports are %v", names)
	}
	if tr := rs[0].Report.GetSamples()[0].GetMeasured().GetAnswerSlots()[0].GetTruth(); tr.GetTrap() != "carry" {
		t.Errorf("the truth %v", tr)
	}
}

// A run of admission, plain, has every reader read in every repeat, the strong one too, and pairs the
// strong reader with each other: the pair's report has the repeats of the run, read by both.
func TestReadingReportsPlain(t *testing.T) {
	plain := []runner.ReaderRecord{{Name: "opus-high", Model: "claude-opus-5-5", Effort: "high", Once: true}, {Name: "haiku-medium", Model: "claude-haiku-5-5", Effort: "medium"}, {Name: "haiku-low", Model: "claude-haiku-5-5", Effort: "low"}}
	l := &reading.Log{Run: reading.RunRecord{Kind: "run", CallKind: reading.CallKind, Part: "all", Sets: []string{"author"}, Readers: plain, Repeats: 2, Reads: []string{reading.Plain},
		Runner: "v0.1.13", ModuleKit: "v0.2.3"}}
	l.Sheets = []reading.SheetRecord{{Kind: "sheet", Set: "author", Sheet: 1, Key: "5", Sample: "s-1", Truth: []evalsample.Truth{{Item: 1, Slot: 1, Verdict: "correct"}}}}
	for _, rd := range plain {
		for rep := 1; rep <= 2; rep++ {
			l.Calls = append(l.Calls, reading.CallRecord{Kind: "call", Call: reading.Call{Set: "author", Sheet: 1, Condition: reading.NoKey, Reader: rd.Name, Repeat: rep, Digit: 32, Drawn: 32}, Verdict: "correct", Value: "5"})
		}
	}
	var names []string
	for _, n := range report.ReadingReports(l) {
		names = append(names, n.Name)
		if n.Report.GetRepeats() != 2 || len(n.Report.GetSamples()[0].GetMeasured().GetAnswerSlots()[0].GetReadings()) != 2 {
			t.Errorf("%s: %d repeats, %v", n.Name, n.Report.GetRepeats(), n.Report.GetSamples())
		}
	}
	if strings.Join(names, " ") != "opus-high haiku-medium haiku-low opus-high+haiku-medium opus-high+haiku-low" {
		t.Errorf("the reports are %v", names)
	}
}
