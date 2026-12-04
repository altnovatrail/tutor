package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/altnovatrail/tutor/internal/correct"
	"github.com/altnovatrail/tutor/internal/essay"
	"github.com/altnovatrail/tutor/internal/hint"
	"github.com/altnovatrail/tutor/internal/measure"
	"github.com/altnovatrail/tutor/internal/newfile"
	"github.com/altnovatrail/tutor/internal/paperset"
	"github.com/altnovatrail/tutor/internal/protocol"
	"github.com/altnovatrail/tutor/internal/reading"
	"github.com/altnovatrail/tutor/internal/report"
	"github.com/altnovatrail/tutor/internal/runner"
	"github.com/altnovatrail/tutor/internal/wordsjudge"
	"github.com/altnovatrail/tutor/internal/workbook"
)

// runReport turns the log of a run into its report, asking no model, by the kind of call the log is
// of. Of the judge, whose log tells no kind: the criterion and its numbers in Markdown, and
// the answers by judge and form in CSV. Of the reading: the threshold of one call with the key a reader each, the
// readings by reader and condition and the rule of two readers in Markdown, and the readings in
// CSV. Of the hint: the leaks before the check and after it, the form, the fallback texts and the
// place by tutor, language and rung in Markdown and CSV, and about 30 hints for the author to read
// in a third file, .hints.md. Of the workbook: the boxes by reader, condition and group, the items,
// the line of the item against none and the other heights in Markdown, and the boxes in CSV. Of the
// essays: the criteria by reader, the reading and the feedback in Markdown, every judgement in CSV,
// and the feedback for the author to read in a third file, .feedback.md. They go next to the log
// under its name, as new files. A report holds no handwriting: numbers, sheets by their sets,
// numbers and scenarios, the names of judges, forms, readers, conditions and tutors, and of the
// hint the tasks' statements, the plan's texts and the words the models wrote.
func runReport(args []string, stdout, stderr io.Writer) int {
	const use = "usage: tutor-eval report LOG"
	switch {
	case len(args) == 1 && (args[0] == "-h" || args[0] == "-help" || args[0] == "--help"):
		_, _ = fmt.Fprintln(stderr, use)
		return exitOK
	case len(args) != 1 || strings.HasPrefix(args[0], "-"):
		_, _ = fmt.Fprintln(stderr, use)
		return exitUsage
	}
	path := args[0]
	data, err := os.ReadFile(path)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "tutor-eval report: %v\n", err)
		return exitFail
	}
	r, err := reportOf(data)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "tutor-eval report: %s: %v\n", path, err)
		return exitFail
	}
	var md, table bytes.Buffer
	if err := r.Markdown(&md, filepath.Base(path)); err != nil {
		_, _ = fmt.Fprintf(stderr, "tutor-eval report: %v\n", err)
		return exitFail
	}
	if err := r.CSV(&table); err != nil {
		_, _ = fmt.Fprintf(stderr, "tutor-eval report: %v\n", err)
		return exitFail
	}
	base := strings.TrimSuffix(path, filepath.Ext(path))
	outputs := []struct {
		path string
		data []byte
	}{{base + ".md", md.Bytes()}, {base + ".csv", table.Bytes()}}
	var toRead, what string
	if x, ok := r.(withReading); ok {
		var text bytes.Buffer
		suffix, label, write := x.Readable()
		what = label
		if err := write(&text, filepath.Base(path)); err != nil {
			_, _ = fmt.Fprintf(stderr, "tutor-eval report: %v\n", err)
			return exitFail
		}
		toRead = base + suffix
		outputs = append(outputs, struct {
			path string
			data []byte
		}{toRead, text.Bytes()})
	}
	var reports []string
	if x, ok := r.(withProtocol); ok && len(x.Reports()) > 0 {
		var table bytes.Buffer
		if err := x.ProtocolCSV(&table); err != nil {
			_, _ = fmt.Fprintf(stderr, "tutor-eval report: %v\n", err)
			return exitFail
		}
		outputs = append(outputs, struct {
			path string
			data []byte
		}{base + ".protocol.csv", table.Bytes()})
		for _, n := range x.Reports() {
			data, err := protocol.MarshalReport(n.Report)
			if err != nil {
				_, _ = fmt.Fprintf(stderr, "tutor-eval report: %s: %v\n", n.Name, err)
				return exitFail
			}
			p := report.ReportFile(base, n.Name)
			reports = append(reports, p)
			outputs = append(outputs, struct {
				path string
				data []byte
			}{p, data})
		}
	}
	for _, o := range outputs {
		if _, err := os.Lstat(o.path); err == nil {
			_, _ = fmt.Fprintf(stderr, "tutor-eval report: %s exists: a report is written once, beside its log\n", o.path)
			return exitFail
		}
	}
	for i, o := range outputs {
		if err := newfile.Write(o.path, o.data, 0o644); err != nil {
			// A report is all its files or none: the next try finds no part of it.
			for _, done := range outputs[:i] {
				_ = os.Remove(done.path)
			}
			_, _ = fmt.Fprintf(stderr, "tutor-eval report: %v\n", err)
			return exitFail
		}
	}
	var b strings.Builder
	b.WriteString(r.Summary())
	fmt.Fprintf(&b, "The report: %s and %s\n", outputs[0].path, outputs[1].path)
	if toRead != "" {
		fmt.Fprintf(&b, "%s: %s\n", what, toRead)
	}
	if len(reports) > 0 {
		fmt.Fprintf(&b, "The runner's reports of the protocol, and their measures in %s.protocol.csv: %s\n", base, strings.Join(reports, ", "))
	}
	if _, err := io.WriteString(stdout, b.String()); err != nil {
		return exitFail
	}
	return exitOK
}

// written is a report as the command writes it: its Markdown, its CSV and what it says on the
// terminal.
type written interface {
	Markdown(w io.Writer, logName string) error
	CSV(w io.Writer) error
	Summary() string
}

// withReading is a report with a third file for the author to read, beside the log under the
// suffix it names, which the terminal names by its label: the hints of the hint's, .hints.md, and
// the feedback of the essays', .feedback.md.
type withReading interface {
	Readable() (suffix, label string, write func(w io.Writer, logName string) error)
}

// withProtocol is a report whose log tells the runner's reports of the protocol, which the command
// writes beside the log, each a file, with the CSV of their measures.
type withProtocol interface {
	Reports() []report.Named
	ProtocolCSV(w io.Writer) error
}

// reportOf builds the report of a log by the kind of call it is of: the judge's, whose log tells no
// kind, the reading's, the hint's, the workbook's, the essays', the words' after a correct answer,
// or one of the three calls of a task from paper.
func reportOf(data []byte) (written, error) {
	switch kind := runner.CallKind(data); kind {
	case "":
		l, err := measure.ReadLog(bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		r, err := report.New(l)
		if err != nil {
			return nil, err
		}
		return judgeReport{r}, nil
	case reading.CallKind:
		l, err := reading.ReadLog(bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		return report.NewReading(l)
	case hint.CallKind:
		l, err := hint.ReadLog(bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		return report.NewHint(l)
	case correct.CallKind:
		l, err := correct.ReadLog(bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		return report.NewCorrect(l)
	case wordsjudge.CallKind:
		l, err := wordsjudge.ReadLog(bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		return report.NewWordsJudge(l)
	case workbook.CallKind:
		l, err := workbook.ReadLog(bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		return report.NewWorkbook(l)
	case essay.CallKind:
		l, err := essay.ReadLog(bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		return report.NewEssays(l)
	case paperset.CallStatement, paperset.CallCheck, paperset.CallFinding:
		l, err := paperset.ReadLog(bytes.NewReader(data), kind)
		if err != nil {
			return nil, err
		}
		return paperset.NewReport(l)
	default:
		return nil, fmt.Errorf("a log of the kind of call %q, and the report knows the judge, the reading, the hint, the words after a correct answer, the workbook, the essays, the judge of the words and the three calls of a task from paper; the logs of the letter and its judge are read by admit-letter", kind)
	}
}

// judgeReport is the judge's report with what it says on the terminal: each judge's criterion and
// whether the writing process helps.
type judgeReport struct{ *report.Report }

func (r judgeReport) Summary() string {
	var b strings.Builder
	for _, c := range r.Main {
		fmt.Fprintf(&b, "%s: %s; D against A, Σd %+.2f over %d sheets with d ≠ 0, p %.4g.\n", c.Judge, c.Outcome, c.Sum, c.Nonzero, c.Helps)
	}
	if r.Helps {
		b.WriteString("The writing process helps Claude.\n")
	} else {
		b.WriteString("That the writing process helps Claude is not shown.\n")
	}
	return b.String()
}
