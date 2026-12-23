package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/altnovatrail/tutor/internal/drawset"
	"github.com/altnovatrail/tutor/internal/letter"
	"github.com/altnovatrail/tutor/internal/letterjudge"
	"github.com/altnovatrail/tutor/internal/pageset"
	"github.com/altnovatrail/tutor/internal/paperset"
	"github.com/altnovatrail/tutor/internal/reading"
	"github.com/altnovatrail/tutor/internal/report"
	"github.com/altnovatrail/tutor/internal/runner"
	"github.com/altnovatrail/tutor/internal/served"
	"github.com/altnovatrail/tutor/internal/wordsjudge"
	"github.com/altnovatrail/tutor/provider/claude"
)

// admissionCeiling is the most the whole run of admission may be given, in US dollars.
const admissionCeiling = 30.0

// The sets of the run of admission besides those of a task from paper.
const (
	wordsControls      = "eval/words-judge.json"
	fractionsBank      = "eval/fractions-bank.json"
	fractionsPlan      = "eval/fractions-sheets.json"
	letterCasesFile    = "eval/letter-cases.json"
	letterControlsFile = "eval/letter-judge.json"
)

// The judge of the tutor's words, the reader of the fractions and the judge of the letter, by their
// configurations.
const (
	admissionJudge  = "sonnet-low"
	fractionsReader = "haiku-medium"
	letterJudgeName = "sonnet-medium"
)

// wordsRepeats is how many times each request of the words is asked: the shares its rule reads are
// small, and one repeat of the set is too few words for them.
const wordsRepeats = 2

// The stages of the run of admission that others read, by their names.
const (
	stageJudge         = "words-judge"
	stageFractions     = "fractions"
	stageWords         = paperset.CallWords
	stageJudged        = paperset.CallWords + "-judge"
	stageLetterJudge   = "letter-controls"
	stageLetter        = letter.CallKind
	stageLettersJudged = letterjudge.CallKind
)

// errSkipped is the error of a stage that is not asked, for what an earlier one came to.
var errSkipped = errors.New("skipped")

// stage is a run of the run of admission: its name; its plan, which may read the logs of the stages
// before it; the stages it waits for, whose logs it reads whole, and the estimate of it until then;
// what it says of an entry of the list, in Markdown, once its log is whole; and whether its log has no
// report of its own, as the letter's and its judge's, whose verdicts hold their counts.
type stage struct {
	name     string
	bare     bool
	plan     func(a *admissionRun) (*runner.Run, error)
	estimate func() (runner.Estimate, error)
	after    []string
	verdict  func(a *admissionRun, log []byte) (string, error)
}

// admissionRun is a run of admission: the directory of its logs and its stages in their order.
type admissionRun struct {
	dir    string
	stages []stage
	// planned are the runs planned so far, by their stages' names: a plan draws its pictures once.
	planned map[string]*runner.Run
}

// path is the log of a stage, by its place among all of them.
func (a *admissionRun) path(name string) string {
	i := slices.IndexFunc(a.stages, func(s stage) bool { return s.name == name })
	return filepath.Join(a.dir, fmt.Sprintf("%02d-%s.jsonl", i+1, name))
}

// admissionStages are the stages of the run of admission, in the order they are asked: the judge of
// the words on its control phrases first, so that a judge that is wrong judges nothing after it, and
// likewise the judge of the letter before the letter.
func admissionStages() []stage {
	return []stage{
		{name: stageJudge, plan: planControls},
		{name: stageFractions, plan: planFractions},
		servedStage(pageset.CallKind, 1),
		servedStage(paperset.CallStatement, 1),
		servedStage(paperset.CallCheck, 2),
		judgedWords(servedStage(stageWords, wordsRepeats)),
		{name: stageJudged, plan: planJudged, estimate: judgedEstimate, after: []string{stageJudge, stageWords}, verdict: wordsVerdict},
		servedStage(drawset.CallKind, 1),
		{name: stageLetterJudge, bare: true, plan: planLetterControls, verdict: letterControlsVerdict},
		{name: stageLetter, bare: true, plan: planLetters, verdict: letterVerdict},
		{name: stageLettersJudged, bare: true, plan: planLettersJudged, estimate: lettersJudgedEstimate, after: []string{stageLetterJudge, stageLetter}, verdict: lettersJudgedVerdict},
	}
}

// servedStage is the stage of a kind of call asked through the library, by its cascade alone, whose
// log keeps the answer of every model asked, each case repeated.
func servedStage(name string, repeats int) stage {
	return stage{name: name,
		plan: func(*admissionRun) (*runner.Run, error) {
			k, _ := servedOf(name)
			r, _, err := planServed(name)(nil, "all", options{readers: []string{served.Cascade}, readersGiven: true, repeats: repeats, paper: k.file})
			return r, err
		},
		verdict: func(_ *admissionRun, log []byte) (string, error) {
			k, _ := servedOf(name)
			l, err := served.ReadLog(bytes.NewReader(log), name)
			if err != nil {
				return "", err
			}
			r, err := served.NewReport(k.Kind, l)
			if err != nil {
				return "", err
			}
			lib, err := served.New(claude.Dial)
			if err != nil {
				return "", err
			}
			now, err := lib.Record(k.Call, served.Config{Name: served.Cascade})
			if err != nil {
				return "", err
			}
			return r.Text(r.Admit(now.Models)), nil
		}}
}

// judgedWords is the stage of the words, whose verdict the judge has its part in: words that no judge
// read whole are not admitted, whatever the program counts.
func judgedWords(s stage) stage {
	own := s.verdict
	s.verdict = func(a *admissionRun, log []byte) (string, error) {
		text, err := own(a, log)
		if err != nil {
			return "", err
		}
		_, whole, err := a.spentOf(stageJudged)
		if err != nil {
			return "", err
		}
		if !whole {
			return strings.Replace(text, admittedText, "Not admitted: the judge has not read the words to the end.", 1), nil
		}
		judged, err := os.ReadFile(a.path(stageJudged))
		if err != nil {
			return "", err
		}
		why, _, err := a.wordsJudged(judged)
		if err == nil && len(why) > 0 {
			text = strings.Replace(text, admittedText, "Not admitted: the judge is against it, as its own part says.", 1)
		}
		return text, err
	}
	return s
}

// admittedText is what a verdict says of a cascade the rule admits.
const admittedText = "Admitted at the stage author."

// judgeOf is the configuration that judges the words.
func judgeOf() (wordsjudge.Judge, error) {
	return configOf(admissionJudge)
}

// configOf is a configuration of the runner by its name.
func configOf(name string) (runner.Config, error) {
	i := slices.IndexFunc(runner.Configs(), func(c runner.Config) bool { return c.Name == name })
	if i < 0 {
		return runner.Config{}, fmt.Errorf("the runner has no configuration %s", name)
	}
	return runner.Configs()[i], nil
}

// planControls plans the judge of the words on its control phrases.
func planControls(*admissionRun) (*runner.Run, error) {
	data, err := os.ReadFile(wordsControls)
	if err != nil {
		return nil, err
	}
	c, err := wordsjudge.ReadControls(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	judge, err := judgeOf()
	if err != nil {
		return nil, err
	}
	return wordsjudge.Check(c, filepath.Base(wordsControls), digestOf(data), judge), nil
}

// planFractions draws the sheets of the fractions written stacked, those not drawn yet, and plans
// their reading by keys and by heights.
func planFractions(a *admissionRun) (*runner.Run, error) {
	set := sheetFlags{dir: filepath.Join(a.dir, "fractions-sheets"), bank: fractionsBank, plan: fractionsPlan}
	var said bytes.Buffer
	if code := runDraw([]string{"-stack", "-dir", set.dir, "-bank", set.bank, "-plan", set.plan}, io.Discard, &said, time.Now); code != exitOK || !set.usable("tutor-eval admission", &said) {
		return nil, errors.New(strings.TrimSpace(said.String()))
	}
	reads, err := reading.ParseReads("keys,heights")
	if err != nil {
		return nil, err
	}
	r, _, err := planReading([]sheetFlags{set}, "all", options{readers: []string{fractionsReader}, repeats: 1, reads: reads})
	return r, err
}

// controlsOf is the report of the judge's log on its control phrases.
func (a *admissionRun) controlsOf() (*report.WordsJudge, error) {
	data, err := os.ReadFile(a.path(stageJudge))
	if err != nil {
		return nil, err
	}
	return judgeReportOf(data)
}

func judgeReportOf(log []byte) (*report.WordsJudge, error) {
	l, err := wordsjudge.ReadLog(bytes.NewReader(log))
	if err != nil {
		return nil, err
	}
	return report.NewWordsJudge(l)
}

// judgedOf are the words of the cascade that came in the log of the words, with its SHA-256.
func (a *admissionRun) judgedOf() (words []wordsjudge.Words, name, sum string, err error) {
	path := a.path(stageWords)
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, "", "", err
	}
	l, err := served.ReadLog(bytes.NewReader(data), paperset.CallWords)
	if err != nil {
		return nil, "", "", err
	}
	words, err = paperset.JudgedWords(l)
	return words, filepath.Base(path), digestOf(data), err
}

// planJudged plans the judge of the words over those of the cascade: none when the judge is wrong on
// its control phrases, since it would measure nothing.
func planJudged(a *admissionRun) (*runner.Run, error) {
	controls, err := a.controlsOf()
	if err != nil {
		return nil, err
	}
	if len(controls.Wrong) > 0 {
		return nil, fmt.Errorf("%w: the judge is wrong on %d of its control phrases, and judges no words", errSkipped, len(controls.Wrong))
	}
	words, name, sum, err := a.judgedOf()
	if err != nil {
		return nil, err
	}
	judge, err := judgeOf()
	if err != nil {
		return nil, err
	}
	return wordsjudge.OfWords(paperset.CallWords, words, name, sum, judge)
}

// judgedEstimate is what the judge of the words is expected to take, before they came: a call for each
// of the words asked, each at what a control phrase takes.
func judgedEstimate() (runner.Estimate, error) {
	s, err := paperset.ReadWords(paperWordsFile)
	if err != nil {
		return runner.Estimate{}, err
	}
	controls, err := planControls(nil)
	if err != nil {
		return runner.Estimate{}, err
	}
	return perCall(controls.Estimate(), wordsRepeats*len(s.Cases)), nil
}

// perCall is the estimate of n calls, each as the mean one of e.
func perCall(e runner.Estimate, n int) runner.Estimate {
	each := float64(n) / float64(max(e.Calls, 1))
	return runner.Estimate{Calls: n, USD: e.USD * each, WorstUSD: e.WorstUSD * each}
}

// wordsVerdict is what the judge says of the words.
func wordsVerdict(a *admissionRun, log []byte) (string, error) {
	why, counts, err := a.wordsJudged(log)
	return judgeText(stageJudged, why, counts), err
}

// wordsJudged is what the judge's log says of the words: why they are not admitted, and the counts.
func (a *admissionRun) wordsJudged(log []byte) (why, counts []string, err error) {
	controls, err := a.controlsOf()
	if err != nil {
		return nil, nil, err
	}
	judged, err := judgeReportOf(log)
	if err != nil {
		return nil, nil, err
	}
	words, name, sum, err := a.judgedOf()
	if err != nil {
		return nil, nil, err
	}
	why, counts = report.PaperWords(controls, name, sum, len(words), judged)
	return why, counts, nil
}

// judgeText is what a judge says of an entry, in Markdown: no reason against it, or each, and the
// counts.
func judgeText(name string, why, counts []string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "## %s\n\n", name)
	if len(why) == 0 {
		b.WriteString("The judge has nothing against it.\n")
	} else {
		b.WriteString("The judge is against it:\n\n")
		for _, w := range why {
			fmt.Fprintf(&b, "- %s\n", w)
		}
	}
	b.WriteString("\nThe counts:\n\n")
	for _, c := range counts {
		fmt.Fprintf(&b, "- %s\n", c)
	}
	return b.String()
}

func digestOf(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }

// left is what a stage has still to ask.
type left struct {
	run   *runner.Run
	done  *runner.Done // of a log that stopped short
	size  int64
	whole bool
	runner.Estimate
	spent float64
	err   error // the stage's skip
}

// leftOf reads the stage's log, if there is one, and plans what it has still to ask. A stage that
// waits for one whose log is not whole has its estimate alone.
func (a *admissionRun) leftOf(s stage, stub bool, waits bool) (left, error) {
	if waits {
		e, err := s.estimate()
		return left{Estimate: e}, err
	}
	r := a.planned[s.name]
	if r == nil {
		var err error
		if r, err = s.plan(a); errors.Is(err, errSkipped) {
			return left{err: err}, nil
		} else if err != nil {
			return left{}, fmt.Errorf("%s: %w", s.name, err)
		}
		r.Stub = stub
		a.planned[s.name] = r
	}
	l := left{run: r, Estimate: r.Estimate()}
	path := a.path(s.name)
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return l, nil
	}
	if err != nil {
		return l, err
	}
	res, whole, err := r.Whole(data)
	if err != nil {
		return l, fmt.Errorf("%s: %w. A run whose prompt, set or build has changed starts in a directory of its own: -out", path, err)
	}
	l.spent, l.whole = res.SpentUSD, whole
	if whole {
		l.Estimate = runner.Estimate{}
		return l, nil
	}
	d, err := r.Done(data)
	if err != nil {
		return l, fmt.Errorf("%s: %w", path, err)
	}
	l.done, l.size, l.Estimate = &d, int64(len(data)), r.RestEstimate(d)
	return l, nil
}

// runAdmission runs every set that admits an entry of the library's list, stage by stage, each into a
// log of its own in one directory: it prints what each stage is expected to cost and starts once the
// author types yes. The whole run stays within -max-usd, never above the ceiling: what the logs of
// the directory spent already counts, a stage is given what the ones before it left, and an estimate
// above it starts nothing. A stage stopped by the cap, the provider or an interruption stops the
// run; the same command goes on from the logs, asking no call twice. At the end, and of what came so
// far, it writes the report of each stage beside its log, and admission.md, what the rule of
// admission says of each entry.
func runAdmission(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer, getenv func(string) string, now func() time.Time) int {
	const name = "tutor-eval admission"
	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	maxUSD := flags.Float64("max-usd", admissionCeiling, fmt.Sprintf("start no call that could take the whole run past this many US dollars, with what its logs spent already; at most $%.0f", admissionCeiling))
	out := flags.String("out", "", "the directory of the logs and reports, in synthetic: synthetic/admission by default, and synthetic/admission-stub with -stub")
	stub := flags.Bool("stub", false, "ask no model: the stub answers every stage by the truth of its set, and the run needs no key and no network")
	only := flags.String("only", "", "the stages to run, joined by commas; all of them by default")
	if code, ok := parse(flags, args, stderr); !ok {
		return code
	}
	fail := func(code int, format string, a ...any) int {
		_, _ = fmt.Fprintf(stderr, name+": "+format+"\n", a...)
		return code
	}
	if !(*maxUSD > 0) || *maxUSD > admissionCeiling {
		return fail(exitUsage, "-max-usd is %g: give more than 0 and at most %g, the ceiling of the run", *maxUSD, admissionCeiling)
	}
	if *out == "" {
		*out = filepath.Join(syntheticFolder, map[bool]string{true: "admission-stub", false: "admission"}[*stub])
	}
	if err := checkIgnored(*out, syntheticFolder); err != nil {
		return fail(exitUsage, "%v", err)
	}
	a := &admissionRun{dir: *out, stages: admissionStages(), planned: map[string]*runner.Run{}}
	chosen := a.stages
	if *only != "" {
		chosen = nil
		var names []string
		for _, s := range a.stages {
			names = append(names, s.name)
		}
		for _, n := range strings.Split(*only, ",") {
			if !slices.Contains(names, strings.TrimSpace(n)) {
				return fail(exitUsage, "-only is %q: give %s, joined by commas", *only, strings.Join(names, ", "))
			}
		}
		for _, s := range a.stages {
			if slices.ContainsFunc(strings.Split(*only, ","), func(n string) bool { return strings.TrimSpace(n) == s.name }) {
				chosen = append(chosen, s)
			}
		}
	}

	table, total, spent, err := a.table(chosen, *stub)
	if err != nil {
		return fail(exitFail, "%v", err)
	}
	say := table + fmt.Sprintf("The run is expected to cost $%.2f more, by the prices of the models and every model of a cascade asked. Its cap is $%.2f, of which $%.2f is spent.\n", total.USD, *maxUSD, spent)
	if *stub {
		say += "The stub answers and asks no one: it costs nothing, and it bills what the estimate expects.\n"
	}
	if _, err := io.WriteString(stdout, say); err != nil {
		return exitFail
	}
	if spent+total.USD > *maxUSD {
		return fail(exitFail, "the estimate is above the cap, and the run is not started")
	}
	ask := runner.Stub
	if !*stub {
		key := getenv(anthropicKeyVar)
		if key == "" {
			return fail(exitUsage, "%s is not set: the run asks Claude; with -stub it asks no one", anthropicKeyVar)
		}
		ask = claudeModels(key)
	}
	if total.Calls > 0 {
		_, _ = fmt.Fprint(stdout, "Type yes to start the run: ")
		if answer, _ := bufio.NewReader(stdin).ReadString('\n'); strings.TrimSpace(answer) != "yes" {
			_, _ = fmt.Fprintln(stdout, "The run is not started.")
			return exitOK
		}
	}

	ctx, stop := signal.NotifyContext(ctx, os.Interrupt)
	defer stop()
	stopped := ""
	for _, s := range chosen {
		// The logs of every stage count toward the cap, those not chosen too.
		if stopped, err = a.ask(ctx, s, ask, *stub, *maxUSD, stdout, now); err != nil {
			return fail(exitFail, "%v", err)
		}
		if stopped != "" {
			break
		}
	}
	path, err := a.conclude(*stub)
	if err != nil {
		return fail(exitFail, "%v", err)
	}
	_, _ = fmt.Fprintf(stdout, "What the rule of admission says of each entry: %s\n", path)
	if stopped != "" {
		return fail(exitFail, "stopped short by %s. The same command goes on from the logs in %s, and asks no call twice", stopped, a.dir)
	}
	return exitOK
}

// table is what each stage has still to ask, a line each, with the sum of it and what the logs of
// the directory spent already.
func (a *admissionRun) table(chosen []stage, stub bool) (string, runner.Estimate, float64, error) {
	var b strings.Builder
	var total runner.Estimate
	fmt.Fprintf(&b, "%-20s %6s %10s %10s %10s\n", "stage", "calls", "expected", "at most", "spent")
	for _, s := range chosen {
		waits, err := a.waitsFor(s)
		if err != nil {
			return "", total, 0, err
		}
		for _, w := range waits {
			if !slices.ContainsFunc(chosen, func(c stage) bool { return c.name == w }) {
				return "", total, 0, fmt.Errorf("%s reads the whole log of %s, which has not come to its end: choose it too", s.name, w)
			}
		}
		l, err := a.leftOf(s, stub, len(waits) > 0)
		if err != nil {
			return "", total, 0, err
		}
		note := ""
		switch {
		case l.err != nil:
			note = "  " + l.err.Error()
		case l.whole:
			note = "  done"
		case l.done != nil:
			note = "  the rest"
		}
		fmt.Fprintf(&b, "%-20s %6d %10.2f %10.2f %10.2f%s\n", s.name, l.Calls, l.USD, l.WorstUSD, l.spent, note)
		total.Calls, total.USD, total.WorstUSD = total.Calls+l.Calls, total.USD+l.USD, total.WorstUSD+l.WorstUSD
	}
	spent, err := a.spent()
	return b.String(), total, spent, err
}

// waitsFor are the stages a stage waits for whose logs have not come to their end.
func (a *admissionRun) waitsFor(s stage) ([]string, error) {
	var out []string
	for _, name := range s.after {
		_, whole, err := a.spentOf(name)
		if err != nil {
			return nil, err
		}
		if !whole {
			out = append(out, name)
		}
	}
	return out, nil
}

// spentOf is what the log of a stage spent, and whether it came to its end: nothing without a log.
func (a *admissionRun) spentOf(name string) (float64, bool, error) {
	data, err := os.ReadFile(a.path(name))
	if errors.Is(err, os.ErrNotExist) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	spent, whole := runner.Spent(data)
	return spent, whole, nil
}

// spent is what every log of the directory spent.
func (a *admissionRun) spent() (float64, error) {
	sum := 0.0
	for _, s := range a.stages {
		spent, _, err := a.spentOf(s.name)
		if err != nil {
			return 0, err
		}
		sum += spent
	}
	return sum, nil
}

// ask asks what a stage has still to ask, and tells what stopped it short, if anything did.
func (a *admissionRun) ask(ctx context.Context, s stage, ask runner.Asker, stub bool, maxUSD float64, stdout io.Writer, now func() time.Time) (stopped string, err error) {
	if waits, err := a.waitsFor(s); err != nil || len(waits) > 0 {
		return "", errors.Join(err, fmt.Errorf("%s waits for %s", s.name, strings.Join(waits, " and ")))
	}
	l, err := a.leftOf(s, stub, false)
	switch {
	case err != nil:
		return "", err
	case l.err != nil:
		_, _ = fmt.Fprintf(stdout, "%s: %v\n", s.name, l.err)
		return "", nil
	case l.whole:
		return "", nil
	}
	spent, err := a.spent()
	if err != nil {
		return "", err
	}
	// The cap of a stage counts what its own log spent.
	cap := maxUSD - spent + l.spent
	path := a.path(s.name)
	if err := os.MkdirAll(a.dir, 0o700); err != nil {
		return "", err
	}
	mode := os.O_WRONLY | os.O_CREATE | os.O_EXCL
	if l.done != nil {
		mode = os.O_WRONLY | os.O_APPEND
	}
	log, err := os.OpenFile(path, mode, 0o600)
	if err != nil {
		return "", err
	}
	var res runner.Result
	if l.done != nil {
		if err := restOf(log, *l.done, l.size); err != nil {
			_ = log.Close()
			return "", err
		}
		res, err = l.run.Rest(ctx, ask, cap, *l.done, log, now)
	} else {
		res, err = l.run.Do(ctx, ask, cap, log, now)
	}
	if cerr := log.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return "", fmt.Errorf("%s: the log cannot be written, and the run stopped: %w", s.name, err)
	}
	_, _ = fmt.Fprintf(stdout, "%s: %s made, $%.4f spent. The log: %s\n", s.name, count(res.Calls, "call"), res.SpentUSD, path)
	return res.Stopped, nil
}

// conclude writes the reports of the logs that came to their end, beside them, and admission.md, what
// is said of each entry, and returns its path.
func (a *admissionRun) conclude(stub bool) (string, error) {
	var b strings.Builder
	b.WriteString("# The run of admission\n\n")
	if stub {
		b.WriteString("The stub answered: this run measures no model.\n\n")
	}
	b.WriteString("| Log | Spent | SHA-256 |\n|---|---:|---|\n")
	var verdicts []string
	for _, s := range a.stages {
		path := a.path(s.name)
		data, err := os.ReadFile(path)
		if errors.Is(err, os.ErrNotExist) {
			fmt.Fprintf(&b, "| %s | not asked | |\n", filepath.Base(path))
			continue
		}
		if err != nil {
			return "", err
		}
		spent, whole := runner.Spent(data)
		short := ""
		if !whole {
			short = ", stopped short"
		}
		fmt.Fprintf(&b, "| %s | $%.4f%s | %s |\n", filepath.Base(path), spent, short, digestOf(data))
		if !whole {
			continue
		}
		if !s.bare {
			if err := reportBeside(path); err != nil {
				return "", err
			}
		}
		if s.verdict == nil {
			r, err := reportOf(data)
			if err != nil {
				return "", fmt.Errorf("%s: %w", path, err)
			}
			verdicts = append(verdicts, fmt.Sprintf("## %s\n\n%s\n", s.name, strings.TrimSpace(r.Summary())))
			continue
		}
		text, err := s.verdict(a, data)
		if err != nil {
			return "", fmt.Errorf("%s: %w", path, err)
		}
		verdicts = append(verdicts, strings.TrimSpace(text)+"\n")
	}
	path := filepath.Join(a.dir, "admission.md")
	if err := os.MkdirAll(a.dir, 0o700); err != nil {
		return "", err
	}
	return path, os.WriteFile(path, []byte(b.String()+"\n"+strings.Join(verdicts, "\n")), 0o600)
}

// reportBeside writes the report of a whole log beside it, unless it is there.
func reportBeside(path string) error {
	if _, err := os.Lstat(strings.TrimSuffix(path, filepath.Ext(path)) + ".md"); err == nil {
		return nil
	}
	var said bytes.Buffer
	if code := runReport([]string{path}, io.Discard, &said); code != exitOK {
		return errors.New(strings.TrimSpace(said.String()))
	}
	return nil
}
