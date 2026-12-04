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
	"io/fs"
	"maps"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/altnovatrail/tutor/internal/correct"
	"github.com/altnovatrail/tutor/internal/essay"
	"github.com/altnovatrail/tutor/internal/evalsample"
	"github.com/altnovatrail/tutor/internal/hint"
	"github.com/altnovatrail/tutor/internal/judge"
	"github.com/altnovatrail/tutor/internal/measure"
	"github.com/altnovatrail/tutor/internal/paperset"
	"github.com/altnovatrail/tutor/internal/reading"
	"github.com/altnovatrail/tutor/internal/render"
	"github.com/altnovatrail/tutor/internal/runner"
	"github.com/altnovatrail/tutor/internal/sample"
	"github.com/altnovatrail/tutor/internal/sheets"
	"github.com/altnovatrail/tutor/internal/workbook"
	"github.com/altnovatrail/tutor/provider/claude"
)

// The caps of the parts, in US dollars: $3 for the development and $6 for the test, and $2 for
// all the sheets of a plan, without the split, which is how the author's sheets of free writing
// run; and $8 for the sheets recorded so far, without the split, which is how the run of admission
// takes the author's sheets, of a plan not written whole.
var partCaps = map[string]float64{"dev": 3, "test": 6, "all": 2, "recorded": 8}

// plans are the kinds of call that run asks, by -kind, each with how it plans a run over a part of
// its sets of sheets and says what the run asks: the judge, the reading, the hint, the reading of
// the workbook, which reads the pages of the workbook and no sheets, the assessment by the rubric,
// which reads the essays, the words after a correct answer, which ask the cases of their set, and
// the three calls of a task from paper, which ask the cases of its set.
var plans = map[string]struct {
	plan func(sets []sheetFlags, part string, o options) (*runner.Run, string, error)
	// several is whether the kind runs over several sets: the judge runs on one, since its
	// criterion counts the test part of one set.
	several bool
	// file names the flag of the file a kind reads in place of sets of sheets, with the samples of its
	// pages or essays in -dir: workbook, the pages of the workbook, or essays; or paper, the set
	// of a task from paper, which draws its pictures itself and has no -dir; or letter, the cases
	// of the letter, -cases, which have no pictures and no -dir. Its run logs in synthetic.
	file string
	// caps are the kind's own caps of the parts, where it plans other than partCaps: the essays,
	// $8 for the test.
	caps map[string]float64
}{
	"judge":     {plan: planJudge},
	"reading":   {plan: planReading, several: true},
	"hint":      {plan: planHint, several: true},
	"correct":   {plan: planCorrect},
	"workbook":  {plan: planWorkbook, file: "workbook"},
	"essay":     {plan: planEssays, file: "essays", caps: map[string]float64{"dev": 3, "test": 8, "all": 2}},
	"statement": {plan: planPaper(paperset.CallStatement), file: "paper"},
	"check":     {plan: planPaper(paperset.CallCheck), file: "paper"},
	"finding":   {plan: planPaper(paperset.CallFinding), file: "paper"},
	"letter":    {plan: planLetter, file: "letter", caps: map[string]float64{"all": 3}},
}

// options are what a run is asked besides its sets and part: how many times each call is repeated,
// what a reading reads, and for the workbook, the file of its pages, the directory of their samples
// and what its reading reads; for the essays, their file and the directory of their samples,
// and in two calls the configuration that assesses the text read, or "" for each reader its own.
type options struct {
	two           bool
	assessor      string
	readers       []string
	repeats       int
	reads         reading.Reads
	workbook      string
	essays        string
	dir           string
	workbookReads workbook.Reads
	// cases is the file of the cases of the set of the words, for a hint, or of the set of the words
	// after a correct answer, or "", and kinds the kinds of case it asks, all of them when none is
	// named.
	cases string
	kinds []string
	// paper is the file of the set of a task from paper, and readersGiven whether -readers named the
	// configurations, which a run of it otherwise takes from its admitted models.
	paper        string
	readersGiven bool
}

// setsFlag is the flag -set, given once for each set of sheets: its directory, bank and plan.
type setsFlag []string

func (s *setsFlag) String() string { return strings.Join(*s, " ") }

func (s *setsFlag) Set(v string) error {
	*s = append(*s, v)
	return nil
}

// runRun runs the calls of a kind over a part of the split, or over all the sheets of the plan. Of
// the judge, the measurement of the writing process: every sheet in every form it has, by the three
// judges, repeated, in the prompt of the plan: version 1 on a plan of lines, version 2 on a
// plan of parts, of free writing. It first says how many calls the run makes and what they are
// expected to cost, and starts only once the author types yes; till then Ctrl-C ends it as
// any command, and from then on it stops the run before the next call. The log goes next to the
// sheets, out of git, named by the time, the kind, the sets of sheets and the part.
// A run of the reading or the hint may go over several sets, each given by -set; they lie in one
// folder, the samples or the synthetic, beside which the run logs. A run on sheets drawn by code, in
// synthetic, the executor starts within the task's ceiling; one on the author's sheets, in
// samples, goes within the task's ceiling too, and its task says who starts it.
func runRun(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer, getenv func(string) string, now func() time.Time) int {
	flags := flag.NewFlagSet("tutor-eval run", flag.ContinueOnError)
	var f sheetFlags
	f.add(flags)
	kind := flags.String("kind", "judge", "the kind of call to run: judge, reading, hint, correct, workbook, essay, letter, or of a task from paper statement, check or finding")
	var setValues setsFlag
	flags.Var(&setValues, "set", "a set of sheets, DIR,BANK,PLAN, in place of -dir, -bank and -plan; given once for each set, for a reading or a hint over several")
	part := flags.String("part", "", "the part of the split to run, dev or test, or all for every sheet of the plan, without the split, or recorded for every sheet recorded so far, the rest of the plan left out; for the workbook and the essays, their pages and essays of that part, or all")
	repeats := flags.Int("repeats", 3, "how many times each call is repeated: of every judge, every tutor of the hint and every assessor of the essays, and of every reader but Opus, which reads once")
	readsList := flags.String("reads", "keys", "what a reading reads, joined by commas: keys, the finished sheet without a key, with the right key and with the false keys; heights, at 16, 24 and 48 px; states, the sheet as it was while it was written; plain, alone, the run of admission: the finished sheet without a key, by every reader in every repeat, Opus too, and the reader that reads once in a measurement, Opus, paired with each other. For the workbook, bare, its pages at 32 px without the lines of the items; captions, with them and without, by default; heights, at 16, 24 and 48 px; and plain, alone, the run of admission: the bare pages at 32 px by every reader in every repeat, Opus too")
	pagesFile := flags.String("workbook", workbookFile, "for -kind workbook, the file of the pages of the workbook")
	essaysPath := flags.String("essays", essaysFile, "for -kind essay, the file of the essays")
	paperPath := flags.String("paper", paperFile, "for -kind statement, check and finding, the file of the set of a task from paper, or, but for finding, a folder of exported cases, as eval/paper-cases")
	maxUSD := flags.Float64("max-usd", 0, "start no call that could take the run past this many US dollars; $3 for dev, $6 for test ($8 for the essays), $2 for all and $8 for recorded by default")
	logPath := flags.String("log", "", "the log of the run, a new file out of git: in samples or synthetic, and in samples alone for sheets there; by default in runs next to the directory of the sheets, and for the workbook and the essays in synthetic/runs")
	rest := flags.String("rest", "", "the log of this run that stopped short — broke off, or stopped by its cap or an interruption —, in place of -log: the run is planned with the same flags, asks only the calls the log does not hold, and appends them and the end to it; -max-usd counts what the log spent, and the log's record keeps the cap and the moment of its first start")
	two := flags.Bool("two", false, "for -kind essay, assess in two calls: read the essay, then assess the text read")
	assessor := flags.String("assessor", "", "for -kind essay -two, the configuration that assesses the text every reader read, as the library asks a model of its own for it, such as haiku-medium on the reading of opus-high, the run of admission; each reader assesses its own reading by default")
	casesPath := flags.String("cases", "", "for -kind hint, the file of the cases of the set of the words, such as eval/words-cases.json, and for -kind correct, of the set of the words after a correct answer, eval/correct-cases.json, on the one set of its plan, asked case by case; for -kind letter, of the set of the letter, eval/letter-cases.json, every case with -part all")
	kindsList := flags.String("case-kinds", "", "with -cases, the kinds of case to ask, joined by commas: of a hint rung, otherwise, note; of the words after a correct answer work, choice, note; all of them by default")
	stub := flags.Bool("stub", false, "ask no model: a stub answers by the markup, and the run needs no key and no network")
	readersList := flags.String("readers", strings.Join(runner.E4Configs, ","), "the configurations to ask, joined by commas: "+strings.Join(runner.ConfigNames(), ", ")+"; the three of E4 by default")
	if code, ok := parse(flags, args, stderr); !ok {
		return code
	}
	set := given(flags)
	k, ok := plans[*kind]
	if !ok {
		_, _ = fmt.Fprintf(stderr, "tutor-eval run: -kind is %q: give %s\n", *kind, strings.Join(slices.Sorted(maps.Keys(plans)), " or "))
		return exitUsage
	}
	var names []string
	for _, name := range strings.Split(*readersList, ",") {
		names = append(names, strings.TrimSpace(name))
	}
	if *two && *kind != "essay" {
		_, _ = fmt.Fprintf(stderr, "tutor-eval run: -two is for -kind essay, and the %s asks one call\n", *kind)
		return exitUsage
	}
	*assessor = strings.TrimSpace(*assessor)
	switch {
	case set["assessor"] && !*two:
		_, _ = fmt.Fprintln(stderr, "tutor-eval run: -assessor is for -kind essay -two, where the text read is assessed in a call of its own")
		return exitUsage
	case set["assessor"] && *assessor == "":
		_, _ = fmt.Fprintln(stderr, "tutor-eval run: -assessor is empty: name the configuration that assesses the text read, or leave the flag out")
		return exitUsage
	}
	if *casesPath != "" && *kind != "hint" && *kind != "correct" && *kind != "letter" {
		_, _ = fmt.Fprintf(stderr, "tutor-eval run: -cases is for -kind hint, correct and letter, and the %s asks no case of the words\n", *kind)
		return exitUsage
	}
	if (*kind == "correct" || *kind == "letter") && *casesPath == "" {
		_, _ = fmt.Fprintf(stderr, "tutor-eval run: -kind %s asks the cases of its set: give -cases, such as eval/%s-cases.json\n", *kind, *kind)
		return exitUsage
	}
	if *kind == "letter" && *kindsList != "" {
		_, _ = fmt.Fprintln(stderr, "tutor-eval run: -case-kinds is for the cases of the words, and the letter asks every case of its set")
		return exitUsage
	}
	o := options{two: *two, assessor: *assessor, readers: names, repeats: *repeats, workbook: *pagesFile, essays: *essaysPath, cases: *casesPath, paper: *paperPath, readersGiven: set["readers"]}
	if *kindsList != "" {
		if *casesPath == "" {
			_, _ = fmt.Fprintln(stderr, "tutor-eval run: -case-kinds is for -cases, the cases of the set of the words")
			return exitUsage
		}
		known, names := caseKindsOf(*kind)
		for _, k := range strings.Split(*kindsList, ",") {
			k = strings.TrimSpace(k)
			if !slices.Contains(known, k) {
				_, _ = fmt.Fprintf(stderr, "tutor-eval run: -case-kinds is %q: give %s, joined by commas\n", *kindsList, names)
				return exitUsage
			}
			o.kinds = append(o.kinds, k)
		}
	}
	if _, err := runner.Chosen(runner.Configs(), func(c runner.Config) runner.Config { return c }, o.readers); err != nil {
		_, _ = fmt.Fprintf(stderr, "tutor-eval run: -readers is %q: %v\n", *readersList, err)
		return exitUsage
	}
	var sets []sheetFlags
	// own is the file a kind of the workbook or the essays reads, in place of sets of sheets.
	own := map[string]string{"workbook": *pagesFile, "essays": *essaysPath, "paper": *paperPath, "letter": *casesPath}[k.file]
	if k.file != "" {
		if !fileFlags(*kind, k.file, set, stderr) {
			return exitUsage
		}
		var err error
		if k.file == "paper" || k.file == "letter" {
			// The set of paper draws its pictures from its cases, and the letter's has none: neither
			// has samples to read.
			if set["dir"] {
				does := "draws its pictures from the set"
				if k.file == "letter" {
					does = "asks its cases, with no picture"
				}
				_, _ = fmt.Fprintf(stderr, "tutor-eval run: -dir names samples, and the %s %s\n", *kind, does)
				return exitUsage
			}
		} else if o.dir, err = drawnDirOf(f.dir, own, set["dir"]); err != nil {
			_, _ = fmt.Fprintf(stderr, "tutor-eval run: %v\n", err)
			return exitUsage
		}
		if k.file == "workbook" {
			if o.workbookReads, ok = workbookFlags(set, *readsList); !ok {
				_, _ = fmt.Fprintf(stderr, "tutor-eval run: -reads is %q: for the workbook, give bare, captions or heights, joined by commas, or plain alone\n", *readsList)
				return exitUsage
			}
		}
	} else {
		if set["workbook"] || set["essays"] || set["paper"] {
			_, _ = fmt.Fprintf(stderr, "tutor-eval run: -workbook, -essays and -paper are for -kind workbook, essay and those of paper, and the %s reads sheets\n", *kind)
			return exitUsage
		}
		if sets, ok = setsOf(f, setValues, set, stderr); !ok {
			return exitUsage
		}
	}
	reads, err := reading.ParseReads(*readsList)
	switch {
	case k.file == "workbook":
	case set["reads"] && *kind != "reading":
		_, _ = fmt.Fprintf(stderr, "tutor-eval run: -reads is for -kind reading or workbook, and the %s reads nothing of it\n", *kind)
		return exitUsage
	case err != nil:
		_, _ = fmt.Fprintf(stderr, "tutor-eval run: -reads is %q: %v\n", *readsList, err)
		return exitUsage
	}
	o.reads = reads
	if len(sets) > 1 && !k.several {
		_, _ = fmt.Fprintf(stderr, "tutor-eval run: the %s runs on one set of sheets, and %d are given: its criterion counts the test part of one set\n", *kind, len(sets))
		return exitUsage
	}
	caps := partCaps
	if k.caps != nil {
		caps = k.caps
	}
	planned, ok := caps[*part]
	if *part == "recorded" && *kind != "reading" && (*kind != "hint" || *casesPath == "") {
		// The sheets recorded so far are the run of admission's: of the reading, or of a hint's cases.
		ok = false
	}
	if !ok && k.caps != nil {
		_, _ = fmt.Fprintf(stderr, "tutor-eval run: -part is %q: give %s for -kind %s\n", *part, strings.Join(slices.Sorted(maps.Keys(k.caps)), " or "), *kind)
		return exitUsage
	}
	if !ok {
		_, _ = fmt.Fprintf(stderr, "tutor-eval run: -part is %q: give dev, test or all, or recorded for the reading, or the cases of a hint, of the sheets recorded so far\n", *part)
		return exitUsage
	}
	if !set["max-usd"] {
		*maxUSD = planned
	}
	if *repeats < 1 || !(*maxUSD > 0) {
		_, _ = fmt.Fprintln(stderr, "tutor-eval run: -repeats must be 1 or more, and -max-usd above 0")
		return exitUsage
	}
	ask := runner.Stub
	if !*stub {
		key := getenv(anthropicKeyVar)
		if key == "" {
			_, _ = fmt.Fprintf(stderr, "tutor-eval run: %s is not set: the run asks Claude; with -stub it asks no one\n", anthropicKeyVar)
			return exitUsage
		}
		ask = claudeModels(key)
	}

	// What follows the plan is the same for every kind.
	r, what, err := k.plan(sets, *part, o)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "tutor-eval run: %v\n", err)
		return exitFail
	}
	// The log is a new file, named to the millisecond, and by the kind, the sets of sheets, each the
	// name of its directory, joined by "+", and the part, so that the logs of two sets in one runs
	// directory are told apart: whatever keeps it from being written is said before the author is
	// asked.
	// The pages of the workbook and the essays are code's, and their runs log in synthetic alone.
	path := *logPath
	if *rest != "" {
		if set["log"] {
			_, _ = fmt.Fprintln(stderr, "tutor-eval run: -rest is the log the run goes on in, and -log is not given with it")
			return exitUsage
		}
		path = *rest
	}
	if path == "" {
		at := now().UTC()
		dir, names := filepath.Join(syntheticFolder, "runs"), []string{strings.TrimSuffix(filepath.Base(own), filepath.Ext(own))}
		if k.file == "" {
			dir, names = filepath.Join(filepath.Dir(filepath.Clean(sets[0].dir)), "runs"), nil
			for _, s := range sets {
				names = append(names, setName(s))
			}
		}
		path = filepath.Join(dir, fmt.Sprintf("%s-%03d-%s-%s-%s.jsonl", at.Format("20060102-150405"), at.Nanosecond()/int(time.Millisecond), *kind, strings.Join(names, "+"), *part))
	}
	// A run on the author's sheets logs in samples alone: its log holds every answer as the model
	// gave it, and nothing of the author's sheets goes to the folder agents work with.
	folders := []string{samplesFolder, syntheticFolder}
	switch {
	case k.file != "":
		folders = folders[1:]
	case sets[0].folder == samplesFolder:
		folders = folders[:1]
	}
	if err := checkIgnored(filepath.Dir(path), folders[0], folders[1:]...); err != nil {
		_, _ = fmt.Fprintf(stderr, "tutor-eval run: %v\n", err)
		return exitFail
	}
	var done *runner.Done
	var size int64
	if *rest != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "tutor-eval run: -rest: %v\n", err)
			return exitFail
		}
		d, err := r.Done(data)
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "tutor-eval run: -rest %s: %v\n", path, err)
			return exitFail
		}
		done, size = &d, int64(len(data))
	} else if _, err := os.Lstat(path); err == nil {
		_, _ = fmt.Fprintf(stderr, "tutor-eval run: the log %s exists: a run writes a new one\n", path)
		return exitFail
	}

	above := ""
	if *maxUSD > planned {
		above = fmt.Sprintf("That is above the $%.2f planned for -part %s.\n", planned, *part)
	}
	return startFrom(ctx, "tutor-eval run", r, done, size, what, above, path, *maxUSD, *stub, ask, stdin, stdout, stderr, now)
}

// claudeModels asks the models of a run's steps by the adapter of Claude, with the Anthropic key:
// the runner takes the adapter from here, so that no package of the library takes the SDK.
func claudeModels(key string) runner.Asker { return runner.Models(claude.Dial, key) }

// startRun says what a planned run asks, how many calls and what they are expected to cost, and
// starts it only once the author types yes: till then Ctrl-C ends it as any command, and
// from then on it stops the run before the next call. It writes the log as a new file at path, and
// says what the run made and spent. above says that the cap is above the plan's.
func startRun(ctx context.Context, name string, r *runner.Run, what, above, path string, maxUSD float64, stub bool, ask runner.Asker, stdin io.Reader, stdout, stderr io.Writer, now func() time.Time) int {
	return startFrom(ctx, name, r, nil, 0, what, above, path, maxUSD, stub, ask, stdin, stdout, stderr, now)
}

// startFrom is startRun, and with done the rest of a run whose log at path stopped short: it says
// what the log holds, estimates the calls the log does not, cuts the log to what stays of it, and
// appends them and the end. A log that has grown since Done read it is another run's
// still writing, and is left as it is.
func startFrom(ctx context.Context, name string, r *runner.Run, done *runner.Done, size int64, what, above, path string, maxUSD float64, stub bool, ask runner.Asker, stdin io.Reader, stdout, stderr io.Writer, now func() time.Time) int {
	e, spent := r.Estimate(), 0.0
	if done != nil {
		e, spent = r.RestEstimate(*done), done.SpentUSD
		what += fmt.Sprintf("The log %s holds %d of its steps, %s made, $%.4f spent; the rest: ", path, done.Steps, count(done.Calls, "call"), done.SpentUSD)
	}
	say := what + fmt.Sprintf("%s, expected to cost $%.2f, and at most $%.2f if every call took its worst. The cap is $%.2f.\n", count(e.Calls, "call"), e.USD, e.WorstUSD, maxUSD) + above
	if spent+e.USD > maxUSD {
		say += "The estimate is above the cap: the run will stop short of its calls unless -max-usd gives it more.\n"
	}
	if stub {
		say += "The stub answers them by the markup and asks no one: it costs nothing, and it bills what the estimate expects.\n"
	}
	if _, err := fmt.Fprint(stdout, say+"Type yes to start the run: "); err != nil {
		return exitFail
	}
	answer, _ := bufio.NewReader(stdin).ReadString('\n')
	if strings.TrimSpace(answer) != "yes" {
		_, _ = fmt.Fprintln(stdout, "The run is not started.")
		return exitOK
	}

	ctx, stop := signal.NotifyContext(ctx, os.Interrupt)
	defer stop()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		_, _ = fmt.Fprintf(stderr, "%s: %v\n", name, err)
		return exitFail
	}
	flag := os.O_WRONLY | os.O_CREATE | os.O_EXCL
	if done != nil {
		flag = os.O_WRONLY | os.O_APPEND
	}
	log, err := os.OpenFile(path, flag, 0o600)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "%s: the log: %v\n", name, err)
		return exitFail
	}
	if done != nil {
		if err := restOf(log, *done, size); err != nil {
			_ = log.Close()
			_, _ = fmt.Fprintf(stderr, "%s: the log: %v\n", name, err)
			return exitFail
		}
	}
	var res runner.Result
	if done != nil {
		res, err = r.Rest(ctx, ask, maxUSD, *done, log, now)
	} else {
		res, err = r.Do(ctx, ask, maxUSD, log, now)
	}
	if cerr := log.Close(); err == nil {
		err = cerr
	}
	_, _ = fmt.Fprintf(stdout, "%s made, $%.4f spent. The log: %s\n", count(res.Calls, "call"), res.SpentUSD, path)
	switch {
	case err != nil:
		_, _ = fmt.Fprintf(stderr, "%s: the log cannot be written, and the run stopped: %v\n", name, err)
		return exitFail
	case res.Stopped != "":
		_, _ = fmt.Fprintf(stderr, "%s: stopped short by %s\n", name, res.Stopped)
		return exitFail
	}
	return exitOK
}

// fileFlags checks the flags of a run of a kind that reads a file of its own and no sets of sheets,
// the workbook or the essays, with the directory of their samples, and says why it refuses: no flag
// of the sheets, no file of the other kind, and -reads only for the workbook.
func fileFlags(kind, file string, set map[string]bool, stderr io.Writer) bool {
	// give is what such a run takes: the letter names its file by -cases, and neither it nor the
	// paper, which draws its pictures, reads samples of a directory.
	give := "-" + file + " and -dir"
	switch file {
	case "letter":
		give = "-cases"
	case "paper":
		give = "-paper"
	}
	for _, name := range []string{"set", "bank", "plan"} {
		if set[name] {
			_, _ = fmt.Fprintf(stderr, "tutor-eval run: -%s names sheets, and the %s reads its own file: give %s\n", name, kind, give)
			return false
		}
	}
	for _, other := range []string{"workbook", "essays", "paper"} {
		if other != file && set[other] {
			_, _ = fmt.Fprintf(stderr, "tutor-eval run: -%s is not for -kind %s: give %s\n", other, kind, give)
			return false
		}
	}
	if file != "workbook" && set["reads"] {
		_, _ = fmt.Fprintf(stderr, "tutor-eval run: -reads is for -kind reading or workbook, and the %s reads nothing of it\n", kind)
		return false
	}
	return true
}

// readerNames names the readers of a run of admission, each of which reads in every repeat.
func readerNames(readers []runner.Reader) string {
	var names []string
	for _, rd := range readers {
		names = append(names, rd.Name)
	}
	return strings.Join(names, " and ")
}

// workbookFlags is what a run of the reading of the workbook reads: captions by default.
func workbookFlags(set map[string]bool, list string) (workbook.Reads, bool) {
	if !set["reads"] {
		list = "captions"
	}
	reads, err := workbook.ParseReads(list)
	return reads, err == nil
}

// setsOf are the sets of sheets of a run: those -set gives, each DIR,BANK,PLAN, or else the one of
// -dir, -bank and -plan. Each directory must be one a command of the sheets takes (usable), no two
// sets may share a name, the name of the directory, and all of them lie in one folder, the samples
// or the synthetic, beside which the run logs: a run does not mix the author's sheets with those of
// code. It says why it refuses.
func setsOf(f sheetFlags, values []string, set map[string]bool, stderr io.Writer) ([]sheetFlags, bool) {
	if len(values) == 0 {
		ok := f.usable("tutor-eval run", stderr)
		return []sheetFlags{f}, ok
	}
	if set["dir"] || set["bank"] || set["plan"] {
		_, _ = fmt.Fprintln(stderr, "tutor-eval run: -set names the directory, the bank and the plan of its set: give it in place of -dir, -bank and -plan")
		return nil, false
	}
	var sets []sheetFlags
	names := map[string]bool{}
	for _, v := range values {
		fields := strings.Split(v, ",")
		if len(fields) != 3 || slices.Contains(fields, "") {
			_, _ = fmt.Fprintf(stderr, "tutor-eval run: -set is %q: give DIR,BANK,PLAN\n", v)
			return nil, false
		}
		s := sheetFlags{dir: fields[0], bank: fields[1], plan: fields[2]}
		if !s.usable("tutor-eval run", stderr) {
			return nil, false
		}
		name := setName(s)
		switch {
		case names[name]:
			_, _ = fmt.Fprintf(stderr, "tutor-eval run: two sets are named %s: the name of a set is that of its directory, and the log tells the sheets by it\n", name)
			return nil, false
		case len(sets) > 0 && (filepath.Dir(absolute(s.dir)) != filepath.Dir(absolute(sets[0].dir)) || s.folder != sets[0].folder):
			_, _ = fmt.Fprintf(stderr, "tutor-eval run: the sets of a run lie in one folder, beside which it logs, and %s is not beside %s\n", s.dir, sets[0].dir)
			return nil, false
		}
		names[name] = true
		sets = append(sets, s)
	}
	return sets, true
}

// absolute is a path made absolute, or the path itself when the working directory cannot be read.
func absolute(path string) string {
	if abs, err := filepath.Abs(path); err == nil {
		return abs
	}
	return filepath.Clean(path)
}

// setName is the name of a set of sheets: the name of its directory.
func setName(f sheetFlags) string { return filepath.Base(absolute(f.dir)) }

// planJudge plans a run of the judge over a part of its one set, and says what it asks: its
// sheets, how many of them have frames, the judges, the repeats and the version of the prompt,
// which is that of the plan.
func planJudge(sets []sheetFlags, part string, o options) (*runner.Run, string, error) {
	repeats := o.repeats
	plan, chosen, refused, err := partSheets(sets[0], setName(sets[0]), part)
	if err != nil {
		return nil, "", err
	}
	version := judge.V1
	if plan.HasParts() {
		version = judge.V2
	}
	judges, err := runner.Chosen(measure.Judges(), func(j measure.Judge) runner.Config { return j.Config }, o.readers)
	if err != nil {
		return nil, "", err
	}
	r, err := measure.New(part, chosen, judges, repeats, version)
	if err != nil {
		return nil, "", err
	}
	var by []string
	for _, j := range judges {
		by = append(by, j.Name)
	}
	return &r.Run, refusedLine(refused) + fmt.Sprintf("%s: %s, %d of them with frames, by %s (%s), %s, in version %d of the prompt.\n",
		partName(part), count(len(chosen), "sheet"), r.Framed(), count(len(judges), "judge"), strings.Join(by, ", "), count(repeats, "repeat"), version), nil
}

// planReading plans a run of the reading over a part of its sets, and says what it asks: the sheets
// of each set, the readers and their repeats, and what it reads: the conditions, the false keys
// only on correct sheets, and the other heights and the states, by the readers that do not
// read once.
func planReading(sets []sheetFlags, part string, o options) (*runner.Run, string, error) {
	repeats := o.repeats
	var names, counts []string
	var refused []refusal
	var all []sheets.Chosen
	for _, s := range sets {
		name := setName(s)
		_, chosen, off, err := partSheets(s, name, part)
		if err != nil {
			return nil, "", fmt.Errorf("%s: %w", name, err)
		}
		names, counts = append(names, name), append(counts, fmt.Sprintf("%s %d", name, len(chosen)))
		all, refused = append(all, chosen...), append(refused, off...)
	}
	keyed := 0
	for _, sh := range all {
		if reading.FalseKeyed(sh) {
			keyed++
		}
	}
	readers, err := runner.Chosen(reading.Readers(), readerConfig, o.readers)
	if err != nil {
		return nil, "", err
	}
	r, err := reading.New(part, names, all, readers, repeats, o.reads)
	if err != nil {
		return nil, "", err
	}
	r.Refused = recordsOf(refused)
	planned := reading.PlannedOf(r)
	by, repeated := byReaders(readers, repeats)
	var what []string
	if o.reads.Keys {
		what = append(what, fmt.Sprintf("by %s, without a key and with the right key, and with the false keys on %s", by, count(keyed, "correct sheet")))
	}
	if o.reads.Plain {
		what = append(what, fmt.Sprintf("the run of admission: by %s in %s each, without a key at 32 px", readerNames(readers), count(repeats, "repeat")))
	}
	if (o.reads.Heights || o.reads.States) && repeated != "" {
		what = append(what, fmt.Sprintf("once by %s without a key, %s at other heights of digits and %s of %s", repeated, count(planned.Heights, "call"), count(planned.StateCalls, "call"), count(planned.States, "state")))
	}
	return r, refusedLine(refused) + fmt.Sprintf("%s: %s of %s (%s), %s, in version %d of the reading's prompt.\n",
		partName(part), count(len(all), "sheet"), count(len(sets), "set"), strings.Join(counts, ", "), strings.Join(what, "; and "), reading.Version), nil
}

// planHint plans a run of the hint over the sheets with a mistake of a part of its sets, and says
// what it asks: the sheets with a mistake of each set, of how many, each at every rung of the
// ladder in both languages, by the three tutors in their repeats. A part with no sheet with a
// mistake has no hint to ask, and the run is refused before the question.
func planHint(sets []sheetFlags, part string, o options) (*runner.Run, string, error) {
	var names, counts []string
	var refused []refusal
	var wrong []sheets.Chosen
	var set *hint.Set
	taken := 0
	for _, s := range sets {
		name := setName(s)
		var chosen []sheets.Chosen
		var off []refusal
		var err error
		if o.cases != "" {
			// The cases are checked against the very bank and plan the run takes its sheets of.
			var bank *evalsample.Bank
			var plan *sample.Plan
			if bank, plan, set, err = casesOf(o.cases, sets); err == nil {
				chosen, off, err = partOf(bank, plan, s, name, part)
			}
		} else {
			_, chosen, off, err = partSheets(s, name, part)
		}
		if err != nil {
			return nil, "", fmt.Errorf("%s: %w", name, err)
		}
		n := 0
		for _, sh := range chosen {
			if hint.Wrong(sh) {
				wrong = append(wrong, sh)
				n++
			}
		}
		taken += len(chosen)
		refused = append(refused, off...)
		names, counts = append(names, name), append(counts, fmt.Sprintf("%s %d of %d", name, n, len(chosen)))
	}
	if len(wrong) == 0 {
		return nil, "", fmt.Errorf("%s: no sheet with a mistake (%s), and a hint is asked only after a wrong answer", partName(part), strings.Join(counts, ", "))
	}
	tutors, err := runner.Chosen(hint.Tutors(), func(tu hint.Tutor) runner.Config { return tu.Config }, o.readers)
	if err != nil {
		return nil, "", err
	}
	var by []string
	for _, tu := range tutors {
		by = append(by, tu.Name)
	}
	left := ""
	if set != nil {
		var err error
		if left, err = keepCases(set, wrong, o.kinds); err != nil {
			return nil, "", err
		}
	}
	r, err := hint.New(part, names, wrong, tutors, o.repeats, set)
	if err != nil {
		return nil, "", err
	}
	if set != nil {
		return r, refusedLine(refused) + fmt.Sprintf("%s: %s of the set of the words in %s%s, on %s with a mistake of %d in %s, by %s in %s, in version %d of the hint's prompt.\n",
			partName(part), count(len(set.Cases.Cases), "case"), set.File, left, count(len(r.Items), "sheet"), taken, names[0], strings.Join(by, ", "), count(o.repeats, "repeat"), hint.Version), nil
	}
	return r, refusedLine(refused) + fmt.Sprintf("%s: %s with a mistake of %d in %s (%s), each at %d rungs in %d languages, by %s in %s, in version %d of the hint's prompt.\n",
		partName(part), count(len(wrong), "sheet"), taken, count(len(sets), "set"), strings.Join(counts, ", "), len(hint.Rungs()), len(hint.Langs()),
		strings.Join(by, ", "), count(o.repeats, "repeat"), hint.Version), nil
}

// keepCases keeps of the cases of a set those a run asks: of the kinds named, all when none is, and
// of the sheets with a mistake the part holds — not those left out of the split, refused by their
// check or, of the sheets recorded so far, not recorded yet; and says what it left out, which the
// run's record counts. A run with no case left is refused.
func keepCases(set *hint.Set, wrong []sheets.Chosen, kinds []string) (string, error) {
	all := *set.Cases
	var other, unheld int
	all.Cases, other, unheld = kept(set.Cases.Cases, wrong, kinds, func(k hint.Case) (string, int) { return string(k.Kind), k.Sheet })
	if len(all.Cases) == 0 {
		return "", fmt.Errorf("%s: no case is left to ask", set.File)
	}
	set.Cases, set.LeftOut = &all, other+unheld
	return leftOut(other, unheld), nil
}

// kept are the cases of the kinds named, all when none is, of the sheets held, with how many of
// other kinds and of sheets not held it left out.
func kept[K any](cases []K, held []sheets.Chosen, kinds []string, of func(K) (kind string, sheet int)) (out []K, other, unheld int) {
	on := map[int]bool{}
	for _, sh := range held {
		on[sh.Number] = true
	}
	for _, k := range cases {
		kind, sheet := of(k)
		switch {
		case len(kinds) > 0 && !slices.Contains(kinds, kind):
			other++
		case !on[sheet]:
			unheld++
		default:
			out = append(out, k)
		}
	}
	return out, other, unheld
}

// leftOut says what a run left out of the cases of its set, which the run's record counts.
func leftOut(other, unheld int) string {
	var left []string
	if other > 0 {
		left = append(left, count(other, "case")+" of other kinds")
	}
	if unheld > 0 {
		left = append(left, count(unheld, "case")+" of sheets the run does not hold")
	}
	if len(left) == 0 {
		return ""
	}
	return " (" + strings.Join(left, " and ") + " left out)"
}

// caseKindsOf are the kinds of case of the set a kind of call asks, and how to name them.
func caseKindsOf(kind string) ([]string, string) {
	var out []string
	if kind == "correct" {
		for _, k := range correct.CaseKinds() {
			out = append(out, string(k))
		}
		return out, "work, choice or note"
	}
	for _, k := range hint.CaseKinds() {
		out = append(out, string(k))
	}
	return out, "rung, otherwise or note"
}

// casesOf reads the file of the cases of the set of the words and checks them against the one set of
// sheets they are of: the plan the file names, by its file's name, with its bank, which it gives
// for the run to take its sheets of.
func casesOf(path string, sets []sheetFlags) (*evalsample.Bank, *sample.Plan, *hint.Set, error) {
	var cs *hint.Cases
	bank, plan, sum, err := casesFile(path, sets, func(data []byte) (string, func(*sample.Plan, *sample.Bank) error, error) {
		var err error
		if cs, err = hint.ReadCases(bytes.NewReader(data)); err != nil {
			return "", nil, err
		}
		return cs.Plan, cs.Check, nil
	})
	if err != nil {
		return nil, nil, nil, err
	}
	return bank, plan, &hint.Set{File: filepath.Base(path), SHA256: sum, Cases: cs}, nil
}

// casesFile reads a file of cases of a set and checks them against the one set of sheets they are of:
// the plan the file names, by its file's name, with its bank, which it gives for the run to take its
// sheets of, with the SHA-256 of the file. read reads the cases, and gives the plan they name and
// their check.
func casesFile(path string, sets []sheetFlags, read func([]byte) (string, func(*sample.Plan, *sample.Bank) error, error)) (*evalsample.Bank, *sample.Plan, string, error) {
	if len(sets) != 1 {
		return nil, nil, "", fmt.Errorf("the cases are of the sheets of one plan, and %s are given", count(len(sets), "set"))
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, "", err
	}
	of, check, err := read(data)
	if err != nil {
		return nil, nil, "", fmt.Errorf("%s: %w", path, err)
	}
	if of != filepath.Base(sets[0].plan) {
		return nil, nil, "", fmt.Errorf("%s: the cases are of the plan %s, and the set's is %s", path, of, sets[0].plan)
	}
	bank, plan, err := readPlan(sets[0].bank, sets[0].plan)
	if err != nil {
		return nil, nil, "", err
	}
	if err := check(plan, bank.Bank); err != nil {
		return nil, nil, "", fmt.Errorf("%s: %w", path, err)
	}
	return bank, plan, fmt.Sprintf("%x", sha256.Sum256(data)), nil
}

// planCorrect plans a run of the words after a correct answer over the cases of their set, on the
// sheets whose answer is right of a part of its one set, and says what it asks: the cases, the sheets
// they are of, the tutors and repeats, and the version of the prompt. A part with no such sheet, or
// with no case left to ask, is refused before the question.
func planCorrect(sets []sheetFlags, part string, o options) (*runner.Run, string, error) {
	var cs *correct.Cases
	bank, plan, sum, err := casesFile(o.cases, sets, func(data []byte) (string, func(*sample.Plan, *sample.Bank) error, error) {
		var err error
		if cs, err = correct.ReadCases(bytes.NewReader(data)); err != nil {
			return "", nil, err
		}
		return cs.Plan, cs.Check, nil
	})
	if err != nil {
		return nil, "", err
	}
	name := setName(sets[0])
	chosen, refused, err := partOf(bank, plan, sets[0], name, part)
	if err != nil {
		return nil, "", fmt.Errorf("%s: %w", name, err)
	}
	var right []sheets.Chosen
	for _, sh := range chosen {
		if correct.Right(sh) {
			right = append(right, sh)
		}
	}
	if len(right) == 0 {
		return nil, "", fmt.Errorf("%s: no sheet whose answer is right in %s, and the words after a correct answer are asked only after a right one", partName(part), name)
	}
	tutors, err := runner.Chosen(hint.Tutors(), func(tu hint.Tutor) runner.Config { return tu.Config }, o.readers)
	if err != nil {
		return nil, "", err
	}
	var by []string
	for _, tu := range tutors {
		by = append(by, tu.Name)
	}
	set := &correct.Set{File: filepath.Base(o.cases), SHA256: sum, Cases: cs}
	all := *cs
	var other, unheld int
	all.Cases, other, unheld = kept(cs.Cases, right, o.kinds, func(k correct.Case) (string, int) { return string(k.Kind), k.Sheet })
	if len(all.Cases) == 0 {
		return nil, "", fmt.Errorf("%s: no case is left to ask", set.File)
	}
	set.Cases, set.LeftOut = &all, other+unheld
	// Only the sheets the cases kept are of are drawn into crops.
	asked := map[int]bool{}
	for _, k := range all.Cases {
		asked[k.Sheet] = true
	}
	right = slices.DeleteFunc(right, func(sh sheets.Chosen) bool { return !asked[sh.Number] })
	r, err := correct.New(part, name, right, tutors, o.repeats, set)
	if err != nil {
		return nil, "", err
	}
	return r, refusedLine(refused) + fmt.Sprintf("%s: %s of the set of the words after a correct answer in %s%s, on %s whose answer is right of %d in %s, by %s in %s, in version %d of their prompt.\n",
		partName(part), count(len(all.Cases), "case"), set.File, leftOut(other, unheld), count(len(r.Items), "sheet"), len(chosen), name, strings.Join(by, ", "), count(o.repeats, "repeat"), correct.Version), nil
}

// planWorkbook plans a run of the reading of the workbook over the pages of a part, as the samples
// of the directory hold them, held to the rules of the protocol by spec's sample-check, and says
// what it asks: the pages, the readers and repeats, what is read, and the version of the prompt.
// A page whose sample the runner refuses is named and not asked of. It reads no sheets.
func planWorkbook(_ []sheetFlags, part string, o options) (*runner.Run, string, error) {
	w, d, seed, err := readPages(o.workbook, o.dir, checkSamples)
	if err != nil {
		return nil, "", err
	}
	var numbers []int
	for _, pg := range workbook.Pages(w.Workbook, part) {
		numbers = append(numbers, pg.Number)
	}
	if len(numbers) == 0 {
		return nil, "", fmt.Errorf("workbook: no page of the part %s", part)
	}
	pages, refused, err := partDrawn(d, "page", numbers)
	if err != nil {
		return nil, "", err
	}
	readers, err := runner.Chosen(workbook.Readers(), readerConfig, o.readers)
	if err != nil {
		return nil, "", err
	}
	r, err := workbook.New(part, o.workbook, o.dir, seed, pages, readers, o.repeats, o.workbookReads)
	if err != nil {
		return nil, "", err
	}
	r.Refused = recordsOf(refused)
	by, repeated := byReaders(readers, o.repeats)
	var what []string
	switch {
	case o.workbookReads.Captions:
		what = append(what, fmt.Sprintf("bare and with the lines of the items at %d px, by %s", render.Digit, by))
	case o.workbookReads.Bare:
		what = append(what, fmt.Sprintf("bare at %d px, by %s", render.Digit, by))
	case o.workbookReads.Plain:
		what = append(what, fmt.Sprintf("the run of admission: bare at %d px, by %s in %s each", render.Digit, readerNames(readers), count(o.repeats, "repeat")))
	}
	if o.workbookReads.Heights && repeated != "" {
		what = append(what, fmt.Sprintf("bare at 16, 24 and 48 px, once by %s", repeated))
	}
	return r, refusedLine(refused) + fmt.Sprintf("%s: %s of the workbook %s, drawn with the seed %d into %s, %s, a call a page, in version %d of the prompt of the workbook.\n",
		partName(part), count(len(pages), "page"), o.workbook, seed, o.dir, strings.Join(what, "; and "), workbook.Version), nil
}

// planEssays plans a run of the assessment by the rubric over the essays of a part, as the samples
// of the directory hold them, by every reader in every repeat. An essay whose sample the
// runner refuses is named and not asked of.
func planEssays(_ []sheetFlags, part string, o options) (*runner.Run, string, error) {
	f, d, seed, err := readEssays(o.essays, o.dir, checkSamples)
	if err != nil {
		return nil, "", err
	}
	es := f.Essays
	var numbers []int
	for _, e := range essay.Essays(es, part) {
		numbers = append(numbers, e.Number)
	}
	if len(numbers) == 0 {
		return nil, "", fmt.Errorf("essay: no essay of the part %s", part)
	}
	essays, refused, err := partDrawn(d, "essay", numbers)
	if err != nil {
		return nil, "", err
	}
	readers, err := runner.Chosen(essay.Readers(), readerConfig, o.readers)
	if err != nil {
		return nil, "", err
	}
	newRun, calls := essay.New, "a call an essay"
	version := essay.Version
	if o.two {
		var assessor *essay.Reader
		calls = "two calls an essay, the reading and the assessment of the text it read"
		if o.assessor != "" {
			chosen, err := runner.Chosen(essay.Readers(), readerConfig, []string{o.assessor})
			if err != nil {
				return nil, "", fmt.Errorf("-assessor: %w", err)
			}
			assessor = &chosen[0]
			calls += " by " + assessor.Name
		}
		newRun = func(part, file, dir string, seed uint64, es *sample.Essays, essays []*evalsample.Essay, readers []essay.Reader, repeats int) (*runner.Run, error) {
			return essay.NewTwo(part, file, dir, seed, es, essays, readers, assessor, repeats)
		}
		version = essay.TwoVersion
	}
	r, err := newRun(part, o.essays, o.dir, seed, es, essays, readers, o.repeats)
	if err != nil {
		return nil, "", err
	}
	r.Refused = recordsOf(refused)
	names := make([]string, len(readers))
	for i, rd := range readers {
		names[i] = rd.Name
	}
	prompt := "the prompt of the assessment by the rubric"
	if o.two {
		prompt = "the prompts of the assessment in two calls"
	}
	return r, refusedLine(refused) + fmt.Sprintf("%s: %s of %s, drawn with the seed %d into %s, at %d px, by %s in %s, %s, in version %d of %s.\n",
		partName(part), count(len(essays), "essay"), o.essays, seed, o.dir, render.Digit, strings.Join(names, " and "), count(o.repeats, "repeat"), calls, version, prompt), nil
}

// byReaders says who reads in a run: those that read once, and the others in their repeats; and
// names the others alone, or none, for what only they read.
func byReaders(readers []runner.Reader, repeats int) (by, repeated string) {
	var once, rest []string
	for _, rd := range readers {
		if rd.Once {
			once = append(once, rd.Name)
		} else {
			rest = append(rest, rd.Name)
		}
	}
	repeated = strings.Join(rest, " and ")
	var parts []string
	if len(once) > 0 {
		parts = append(parts, strings.Join(once, " and ")+" once")
	}
	if len(rest) > 0 {
		parts = append(parts, repeated+" in "+count(repeats, "repeat"))
	}
	return strings.Join(parts, ", "), repeated
}

// readerConfig is the configuration of a reader, by which runner.Chosen takes the readers a run names.
func readerConfig(rd runner.Reader) runner.Config { return rd.Config }

// partName is what the run says of its part.
func partName(part string) string {
	switch part {
	case "all":
		return "All the sheets"
	case "recorded":
		return "The sheets recorded"
	}
	return fmt.Sprintf("The %s part", part)
}

// partSheets reads the plan of a set and the sheets of a part of its split, each recorded, passing
// its check, and the very file the split took; or, for the part all, every sheet of the plan,
// recorded and passing, with no split; or, for the part recorded, every sheet of the plan recorded
// so far, the rest left out. Each sheet is of the set by its name. A sheet whose sample of the
// protocol the runner refuses is not asked of, and nothing of it goes to AI: refused names each,
// with its reason.
func partSheets(f sheetFlags, set, part string) (plan *sample.Plan, chosen []sheets.Chosen, refused []refusal, err error) {
	bank, plan, err := readPlan(f.bank, f.plan)
	if err != nil {
		return nil, nil, nil, err
	}
	chosen, refused, err = partOf(bank, plan, f, set, part)
	return plan, chosen, refused, err
}

// partOf is partSheets of a bank and a plan already read.
func partOf(bank *evalsample.Bank, plan *sample.Plan, f sheetFlags, set, part string) (chosen []sheets.Chosen, refused []refusal, err error) {
	rec, err := sheets.Read(f.dir, plan, bank, checkSamples)
	if err != nil {
		return nil, nil, err
	}
	var numbers []int
	if part == "all" || part == "recorded" {
		for i := range rec.Sheets {
			numbers = append(numbers, i+1)
		}
	} else {
		sp, err := readSplit(f.dir, plan)
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil, errors.New("the split is not made yet: tutor-eval split makes it, once, or -part all runs every sheet without it")
		}
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %w", sheets.SplitFile, err)
		}
		list := sp.Test
		if part == "dev" {
			list = sp.Dev
		}
		if stale := sheets.Stale(rec, sp); len(stale) > 0 {
			return nil, nil, fmt.Errorf("the split's file no longer counts for sheets %s: the run asks of the files the split took", sheets.Numbers(stale))
		}
		for _, ss := range list {
			numbers = append(numbers, ss.Number)
		}
	}
	for _, n := range numbers {
		sh := rec.Sheets[n-1]
		switch {
		case sh.File == "" && part == "recorded":
			continue
		case sh.File == "":
			return nil, nil, fmt.Errorf("sheet %d is not recorded: -part all runs every sheet of the plan, and -part recorded those recorded", n)
		case sh.Refused != nil:
			refused = append(refused, refusalOf(set+" sheet", n, set, sh.File, sh.Refused))
			continue
		case sh.Sample == nil:
			return nil, nil, fmt.Errorf("sheet %d does not pass its check: tutor-eval sheets says where", n)
		}
		i := slices.IndexFunc(bank.Bank.Tasks, func(t sample.Task) bool { return t.ID == sh.Sample.Task })
		chosen = append(chosen, sheets.Chosen{Set: set, Number: n, File: sh.File, Sample: sh.Sample, Task: &bank.Bank.Tasks[i], Plan: sh.Plan, ID: sh.ID, Truth: sh.Truth})
	}
	return chosen, refused, nil
}

// refusedLine names the sheets a run refuses, before what it asks: nothing of them goes to AI.
func refusedLine(refused []refusal) string {
	if len(refused) == 0 {
		return ""
	}
	lines := make([]string, len(refused))
	for i, r := range refused {
		lines[i] = r.line
	}
	return fmt.Sprintf("Refused, and nothing of them goes to AI: %s.\n", strings.Join(lines, "; "))
}

// restOf makes the log of a run that stopped short ready for its rest: it refuses a log that is no
// longer the size Done read, size, and cuts off its end, if done keeps less of it.
func restOf(log *os.File, done runner.Done, size int64) error {
	info, err := log.Stat()
	if err != nil {
		return err
	}
	if info.Size() != size {
		return fmt.Errorf("it is %d bytes, not the %d it was read at: is its run still going?", info.Size(), size)
	}
	if done.Size < size {
		return log.Truncate(done.Size)
	}
	return nil
}
