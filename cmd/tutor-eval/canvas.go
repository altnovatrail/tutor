package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	evalv1 "github.com/altnovatrail/spec/contracts/novatrail/eval/v1"

	"github.com/altnovatrail/tutor/internal/evalsample"
	"github.com/altnovatrail/tutor/internal/protocol"
	"github.com/altnovatrail/tutor/internal/reading"
	"github.com/altnovatrail/tutor/internal/runner"
	"github.com/altnovatrail/tutor/internal/sheets"
)

// setNamePattern is the form of the name of a set of canvas's, which names its log and reports, and
// which finds them again: no character a pattern of filepath.Glob reads.
var setNamePattern = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

// canvasSample is a file of a directory of canvas's samples as the check read it: its name, the
// sample's ID, and why the runner refuses it, or what keeps the runner from reading it.
type canvasSample struct {
	file, id string
	what     string
	refused  *evalsample.Refusal
	problem  string
}

// runCanvas checks that tutor's runner reads canvas's synthetic samples, as CI does with those of a
// pinned release of canvas: every JSON file of -dir is held to the rules of the protocol by spec's
// sample-check, read by the task it names, at the tag of tutor it names, from the trees of those
// tags under -at, and read on the stub, which asks no model and costs nothing, in a run of the
// reading, with its log in -runs and its runner's reports beside it. The check fails when a sample
// breaks a rule, is refused for any reason but a child's (П-3), cannot be read, or a report does
// not measure a sample read; and says so, each sample by its file, its ID and its task, and nothing
// of the handwriting.
func runCanvas(ctx context.Context, args []string, stdout, stderr io.Writer, now func() time.Time) int {
	flags := flag.NewFlagSet("tutor-eval canvas", flag.ContinueOnError)
	dir := flags.String("dir", "", "the directory of canvas's samples, a file of JSON each, in synthetic")
	at := flags.String("at", "", "the trees of tutor's tags the samples name, <at>/<tag>/eval/…, as just canvas-fetch writes them with git archive")
	name := flags.String("name", "", "the name of the set in the logs and the reports; the directory's name by default")
	runs := flags.String("runs", syntheticFolder+"/runs", "the directory of the logs of the runs, in synthetic")
	repeats := flags.Int("repeats", 1, "how many times each call is repeated, on the stub")
	if code, ok := parse(flags, args, stderr); !ok {
		return code
	}
	if *dir == "" || *at == "" || *repeats < 1 {
		_, _ = fmt.Fprintln(stderr, "tutor-eval canvas: -dir and -at are needed, and -repeats 1 or more")
		return exitUsage
	}
	for _, d := range []string{*dir, *runs} {
		if err := checkIgnored(d, syntheticFolder); err != nil {
			_, _ = fmt.Fprintf(stderr, "tutor-eval canvas: %v\n", err)
			return exitUsage
		}
	}
	if *name == "" {
		*name = filepath.Base(absolute(*dir))
	}
	if !setNamePattern.MatchString(*name) {
		_, _ = fmt.Fprintf(stderr, "tutor-eval canvas: the name of the set is %q: give -name of letters, digits, dots, dashes and underscores\n", *name)
		return exitUsage
	}
	fail := func(err error) int {
		_, _ = fmt.Fprintf(stderr, "tutor-eval canvas: %v\n", err)
		return exitFail
	}

	read, chosen, err := readCanvas(*dir, *at, *name)
	if err != nil {
		return fail(err)
	}
	var b strings.Builder
	failed := 0
	var refused []refusal
	for i, s := range read {
		switch {
		case s.problem != "":
			failed++
			fmt.Fprintf(&b, "%s: %s, not read: %s.\n", s.file, s.what, s.problem)
		case s.refused != nil:
			if s.refused.Reason != evalv1.Refusal_REFUSAL_CHILD {
				failed++
			}
			refused = append(refused, refusalOf("sample", i+1, *name, s.file, s.refused))
			fmt.Fprintf(&b, "%s: %s, refused as %s: %s.\n", s.file, s.what, evalsample.Reason(s.refused.Reason), s.refused.Detail)
		default:
			fmt.Fprintf(&b, "%s: %s: read.\n", s.file, s.what)
		}
	}
	fmt.Fprintf(&b, "Samples: %d; read %s; refused %d; not read or refused for more than a child's, %d.\n",
		len(read), count(len(chosen), "sheet"), len(refused), failed)
	_, _ = io.WriteString(stdout, b.String())

	if len(chosen) == 0 {
		return fail(errors.New("no sample of the directory is read, and the runner measures nothing"))
	}
	r, err := reading.New("all", []string{*name}, chosen, runner.E4(reading.Readers(), readerConfig), *repeats, reading.Reads{Keys: true})
	if err != nil {
		return fail(err)
	}
	r.Refused = recordsOf(refused)
	stamp := now().UTC()
	log := filepath.Join(*runs, fmt.Sprintf("%s-%03d-%s.jsonl", stamp.Format("20060102-150405"), stamp.Nanosecond()/int(time.Millisecond), *name))
	if err := stubRun(ctx, r, log, now); err != nil {
		return fail(err)
	}
	if code := runReport([]string{log}, stdout, stderr); code != exitOK {
		return code
	}
	reports, err := filepath.Glob(strings.TrimSuffix(log, ".jsonl") + ".*.report.json")
	if err == nil && len(reports) == 0 {
		err = errors.New("the run wrote no runner's report")
	}
	if err != nil {
		return fail(err)
	}
	if err := checkReports(reports, read); err != nil {
		return fail(err)
	}
	if failed > 0 {
		_, _ = fmt.Fprintf(stdout, "The canvas check fails: %s of %s cannot be read, or the runner refuses them for more than a child's.\n", count(failed, "sample"), *dir)
		return exitFail
	}
	_, _ = fmt.Fprintf(stdout, "The canvas check passes: the runner reads every sample of %s, or refuses it as a child's, and its reports measure each it reads.\n", *dir)
	return exitOK
}

// readCanvas reads the samples of a directory of canvas's: each JSON file held to the rules by
// sample-check, then read as a sheet of the bank it names at its tag of tutor
// (evalsample.Releases, evalsample.ReadSheet). It gives each file as it was read, in the order of
// their names, and the sheets the runner asks of. The error is a directory with no sample, a check
// that cannot run, or a tree of a tag that is not there.
func readCanvas(dir, at, name string) ([]canvasSample, []sheets.Chosen, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, nil, err
	}
	var paths []string
	for _, e := range entries {
		if e.Type().IsRegular() && strings.HasSuffix(e.Name(), ".json") {
			paths = append(paths, filepath.Join(dir, e.Name()))
		}
	}
	if len(paths) == 0 {
		return nil, nil, fmt.Errorf("%s holds no sample, a file of JSON", dir)
	}
	broken, err := checkSamples(paths)
	if err != nil {
		return nil, nil, err
	}
	rs := evalsample.NewReleases(at)
	var out []canvasSample
	var chosen []sheets.Chosen
	for _, path := range paths {
		s := canvasSample{file: filepath.Base(path), what: "a sample"}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, nil, err
		}
		es, refused := evalsample.ReadChecked(data, broken[path])
		if refused != nil {
			s.refused, s.id = refused, refused.Sample
			out = append(out, s)
			continue
		}
		s.id = es.GetId()
		ref := es.GetTask()
		s.what = fmt.Sprintf("%s, of the task %s", s.id, ref.GetTask())
		if src := ref.GetTutor(); src != nil {
			s.what += fmt.Sprintf(" in %s of tutor %s", src.GetBank(), src.GetTag())
		}
		bank, r, err := rs.Of(ref)
		switch {
		case errors.Is(err, evalsample.ErrOtherFile):
			s.problem = err.Error()
		case err != nil:
			return nil, nil, err
		case r != nil:
			s.refused = r
		default:
			sh, plan, r, err := evalsample.ReadSheet(es, bank)
			switch {
			case err != nil:
				s.problem = err.Error()
			case r != nil:
				s.refused = r
			default:
				plan.Number = len(chosen) + 1
				t := bank.Bank.Task(sh.Sample.Task)
				chosen = append(chosen, sheets.Chosen{Set: name, Number: plan.Number, File: s.file, Sample: sh.Sample, Task: t, Plan: plan, ID: sh.ID, Truth: sh.Truth})
			}
		}
		if s.refused != nil {
			s.refused.Sample = s.id
		}
		out = append(out, s)
	}
	return out, chosen, nil
}

// stubRun runs a run on the stub, which asks no model, into a new log at path, with a cap above its
// worst estimate, so that no call is left out.
func stubRun(ctx context.Context, r *runner.Run, path string, now func() time.Time) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	log, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("the log: %w", err)
	}
	res, err := r.Do(ctx, runner.Stub, r.Estimate().WorstUSD+1, log, now)
	if cerr := log.Close(); err == nil {
		err = cerr
	}
	if err == nil && res.Stopped != "" {
		err = fmt.Errorf("it stopped short by %s", res.Stopped)
	}
	if err != nil {
		return fmt.Errorf("the run of %s: %w", path, err)
	}
	return nil
}

// checkReports holds the runner's reports of the set to the samples the check read: every sample
// read is measured in each, and every one refused is refused for its reason; and no reading of the
// stub, which reads by the markup, is unchecked, since one would be tutor's runner failing on a
// sample of canvas.
func checkReports(files []string, read []canvasSample) error {
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		rep, err := protocol.ReadReport(bytes.NewReader(data))
		if err != nil {
			return fmt.Errorf("%s: %w", f, err)
		}
		results := map[string]*evalv1.SampleResult{}
		for _, sr := range rep.GetSamples() {
			results[sr.GetSample()] = sr
			for _, slot := range sr.GetMeasured().GetAnswerSlots() {
				for _, rd := range slot.GetReadings() {
					if rd.GetUnchecked() != evalv1.UncheckedCause_UNCHECKED_CAUSE_UNSPECIFIED {
						return fmt.Errorf("%s: a reading of the sample %s is unchecked, %s: the stub reads by the markup, so the runner failed on it", filepath.Base(f), sr.GetSample(), rd.GetUnchecked())
					}
				}
			}
		}
		for _, s := range read {
			if s.problem != "" || s.id == "" {
				continue
			}
			sr := results[s.id]
			switch {
			case sr == nil:
				return fmt.Errorf("%s does not name the sample %s of %s", filepath.Base(f), s.id, s.file)
			case s.refused != nil && sr.GetRefused() != s.refused.Reason:
				return fmt.Errorf("%s does not refuse the sample %s as %s", filepath.Base(f), s.id, evalsample.Reason(s.refused.Reason))
			case s.refused == nil && sr.GetMeasured() == nil:
				return fmt.Errorf("%s does not measure the sample %s, which the runner read", filepath.Base(f), s.id)
			}
		}
	}
	return nil
}
