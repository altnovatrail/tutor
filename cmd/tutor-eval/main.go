// Command tutor-eval is tutor's eval runner: it runs the AI capabilities on eval samples, on the
// same code that api calls, and reports how they did. Its run command runs the calls of a kind on
// the runner: the judge of the measurement of the writing process, the reading of a sheet
// into an observation, the hint, which the run checks for leaks and its form, the reading of the
// boxes of a page of the workbook, and its report command reports on a run by the kind of its log;
// its other commands serve the board, check the files of banks, sheet plans and the workbook,
// convert the sheets of tutor-sample v0
// to samples of spec's eval protocol, write the open views of the measurement's tasks for canvas's
// sample page, and make and judge the set of the tutor's words: run it without arguments for its
// commands.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime/debug"
	"time"

	"github.com/altnovatrail/tutor/internal/sample"
	"github.com/altnovatrail/tutor/internal/sheets"
	"github.com/altnovatrail/tutor/internal/synth"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// The exit codes.
const (
	exitOK    = 0
	exitFail  = 1 // a file is invalid or cannot be read or written, or the output cannot be written
	exitUsage = 2
)

const usage = `usage:
  tutor-eval board [-addr A] [-dir D] [-max-usd N]   the check board: solve tasks by hand, the models
                                                      judge, you mark whether they were right
  tutor-eval board -record [-addr A] [-dir D] [-bank F] [-plan F]
                                                      the record mode: write the sheets of the plan,
                                                      and each is saved as a sample of the protocol
  tutor-eval canvas -dir D -at D [-name N] [-runs D] [-repeats N]
                             check that the runner reads canvas's synthetic samples in -dir, by
                             the tasks of tutor's tags they name, whose trees are in -at: each
                             held to spec's rules, read, and run on the stub with its reports;
                             it fails on a sample it cannot read or refuses but as a child's
  tutor-eval check FILE...   check banks, sheet plans and the pages of the workbook;
                             plans against a bank given with them
  tutor-eval convert -from D [-to D] [-bank F] [-plan F] [-seed N] [-shift S] [-writer-code F]
                             write the sheets of tutor-sample v0 in -from as samples of the
                             protocol, under the same names, into -to, -from and -v1 by default:
                             the author's with their writer's code, the sheets of code as draw
                             draws them from the seed; the split is copied, the old files stay
  tutor-eval draw [-seed N] [-shift S] [-stack] [-png D] [-dir D] [-bank F] [-plan F]
                             draw by code every sheet of the plan not recorded yet, and save it
                             as a sample of spec's eval protocol drawn from the seed, which
                             just sample-check checks; with -png, its pictures too, in a
                             directory of their own; -shift, how far the answer's last digit
                             of a near sheet leans toward its pair, 0.1 by default; -stack,
                             every fraction of a line written stacked
  tutor-eval draw -workbook F [-seed N] [-dir D] [-png D]
                             draw by code every page of the workbook of the file not
                             drawn yet, as page-NN.json, a sample of the
                             protocol, into -dir, synthetic/ and the file's name by default;
                             with -png, the crops at 32 px, what a model sees, in synthetic
  tutor-eval gen sheets|near|fractions [-tasks N] [-seed N] [-prefix P] -bank F -plan F
  tutor-eval gen workbook [-n N] [-seed N] -file F
                             make, with their truth by construction, a bank of tasks and a plan
                             of their sheets — sheets of lines, six a task, or sheets of the
                             near key or of answers that are fractions, two a task — or pages of the workbook; new
                             files only
  tutor-eval gen paper [-n N] [-seed N] -file F
                             make the set of a task from paper: the cases of eight kinds, each
                             with its formula, key, the learner's line and its verdict, whose
                             pictures a run draws; a new file only
  tutor-eval gen pages [-n N] [-seed N] -file F
                             make the set of the finding of tasks: pages of a book of several
                             layouts, some photographed askew or on their side, with the place
                             of each task; a new file only
  tutor-eval gen paper-words [-n N] [-seed N] -file F
                             make the set of the tutor's words on a task from paper: hints to
                             put another way and a learner's questions; a new file only
  tutor-eval gen paper-drawings [-n N] [-seed N] -file F
                             make the set of the drawing of grown-up mode: a learner's lines or
                             figures and what a grown-up asks of the tutor, which a program can
                             check by the marks, and requests off the task; a new file only
  tutor-eval gen words [-seed N] -bank F -from F -plan F -cases F
                             make the set of the tutor's words of a plan of lines: a plan of
                             parts of its sheets with a mistake, ten again with a note at the
                             side, and the cases of the words on it; new files only
  tutor-eval gen words-cases [-seed N] -bank F -plan F -cases F
                             make the cases of the words on the sheets with a mistake of a plan
                             whose sheets are written already, such as yours; a new file only
  tutor-eval gen letter [-seed N] -cases F
                             make the set of the portrait's letter: requests of the letter in
                             the three presentation styles and in English and Russian, of a
                             rich log and a poor one, with a goal and without, with candidates
                             of books, some unfit, and without, and the hardest skill with its
                             trap or none; a new file only
  tutor-eval sheets [-dir D] [-bank F] [-plan F]
                             the summary of the recorded sheets against the plan, without the
                             handwriting
  tutor-eval split -seed N [-dev K] [-dir D] [-bank F] [-plan F]
                             divide the recorded sheets into development and test, once
  tutor-eval run -part dev|test|all|recorded [-kind judge|reading|hint|correct|workbook|letter|finding|statement|check|paper-words|drawing]
                 [-repeats N] [-max-usd N] [-log F] [-stub] [-dir D] [-bank F] [-plan F] [-set D,B,P]...
                 [-reads LIST] [-workbook F] [-paper F] [-readers LIST]
                 [-cases F] [-case-kinds LIST]
                             run the calls of a kind on a part of the split, or on all the
                             sheets, of one set or, for a reading or a hint, of each -set: the
                             estimate first, then calls to Claude once you type yes, and a log of
                             every answer; -readers names the configurations asked, the three of
                             E4 by default; a reading reads what -reads names, keys by default,
                             and a hint is asked of the sheets with a mistake, at every rung in
                             Russian and English, and checked for leaks and its form; the
                             workbook reads the pages of a part of -workbook, as their samples
                             in -dir hold them, a call a page, captions by default or bare
                             alone, and logs in synthetic/runs; -dir is synthetic/ and the file's name by
                             default; a hint with -cases asks the cases of the set of the words
                             on the one set of their plan, those of the kinds -case-kinds names,
                             and with -part recorded those of the sheets recorded so far; the
                             finding, the statement, the check, the words and the drawing of
                             a task from paper ask the library itself the cases of a part of
                             -paper, by default the set of the kind in eval, or for the statement and the
                             check a folder of the cases the debug mode exported, as
                             eval/paper-cases, by the cascade of the library and each of its
                             models alone unless -readers names others, and log in
                             synthetic/runs; the letter, with -part all, asks every case of
                             -cases, eval/letter-cases.json, by opus-high unless -readers
                             names others, checks each letter's form as the library does, and
                             logs in synthetic/runs
  tutor-eval admission [-max-usd N] [-out D] [-only LIST] [-stub]
                             run every set that admits an entry of the library's list, stage
                             by stage, each into its log in -out, synthetic/admission by
                             default: what each is expected to cost first, then calls once you
                             type yes; the whole run, with what its logs spent already, stays
                             within -max-usd, at most $30; stopped, it goes on by the same
                             command; at the end, the reports, and what the rules of admission
                             say of each entry in admission.md
  tutor-eval judge-words -log F|-controls F [-judge C] [-max-usd N] [-out F] [-stub]
                             judge the hints of a log of the set of the words, the words
                             of a log of the words after a correct answer, or the judge's
                             control phrases: whether each tells the learner's sex, keeps to
                             the task, suits a child and takes up the note at the side; the
                             estimate first, then calls once you type yes, and a log beside
                             the hints' log, .judge.jsonl, or in synthetic/runs
  tutor-eval admit-words -controls LOG HINT-LOG...
                             the rule of admission of the words on the judge's control
                             phrases and logs of the hint with their judges' logs: the stage
                             author, or every reason why not, with the counts and every file's
                             SHA-256; no hint is printed
  tutor-eval judge-letter -log F|-controls F [-judge C] [-max-usd N] [-out F] [-stub]
                             judge the letters shown in a log of the letter, or the judge's
                             control letters, as a text its learner reads at any age: whether
                             each invents, judges, tells the sex, speaks to someone, misses
                             the hardest skill or its trap, gives vague advice, offers a book
                             off its use, misses the tone, is unclear at the style's age or
                             holds what reads as a label, a reproach or a verdict; the
                             estimate first, then calls once you type yes, and a log beside
                             the letters' log, .judge.jsonl, or in synthetic/runs
  tutor-eval admit-letter -controls LOG LETTER-LOG...
                             the rule of admission of the letter on the judge's control
                             letters and logs of the letter with their judges' logs: the stage
                             author, or every reason why not, with the counts, the judge's by
                             presentation style, the tokens and every file's SHA-256; no
                             letter is printed
  tutor-eval report LOG      the report of a run from its log, by its kind, asking no model:
                             of the judge, the criterion, and of the reading, the threshold of
                             the key, with the numbers in Markdown and CSV; of the hint, the leaks,
                             the form, the fallback texts and the place in Markdown and CSV, and
                             about 30 hints to read in .hints.md; of the workbook, the boxes, the
                             items, the line of the item and the heights; of a call of a task from paper, the share right by
                             the configurations and the kinds of case; beside the log; the
                             logs of the letter and its judge are read by admit-letter. A run of
                             the reading or the workbook on samples of the
                             protocol gets the runner's reports too, .<reader>.report.json for
                             each reader and pair, and their measures in .protocol.csv
  tutor-eval admit [-kind sheet|workbook] REPORT...
                             the rule of admission on runners' reports: the stage each
                             admits its readers to, full or author, or why none, with the
                             false alarms and false correct by answer slot, their bounds, and
                             the SHA-256 of the file; -kind workbook, the rule of the workbook:
                             the stage author on the boxes an adult writes, and the
                             mirrored and crossed-out boxes beside; no sample is named
  tutor-eval workbook [-file F] [-dir D]
                             check the pages of the workbook, read the samples of them that
                             draw drew, and sum up their boxes, the samples read and refused,
                             and the crops of the filled boxes at each height
  tutor-eval open -file F FILE...
                             write the open views of the tasks of banks and the workbook,
                             without their keys, solutions, traps or checks, into a new
                             file for canvas's sample page; run it from the repository's root
  tutor-eval -version        print the version
`

// run is the command without the process around it, so that a test can drive it. It returns
// the exit code.
func run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("tutor-eval", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() {
		_, _ = fmt.Fprint(stderr, usage)
		flags.PrintDefaults()
	}
	showVersion := flags.Bool("version", false, "print the version and exit")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return exitOK
		}
		return exitUsage
	}
	rest := flags.Args()
	if *showVersion {
		if len(rest) > 0 {
			_, _ = fmt.Fprintf(stderr, "tutor-eval: unexpected arguments: %q\n", rest)
			return exitUsage
		}
		if _, err := fmt.Fprintf(stdout, "tutor-eval %s\n", version()); err != nil {
			return exitFail
		}
		return exitOK
	}
	if len(rest) == 0 {
		// A message that stderr does not take has nowhere else to go: the exit code still says it.
		_, _ = fmt.Fprint(stderr, usage)
		return exitUsage
	}
	switch cmd, operands := rest[0], rest[1:]; cmd {
	case "board":
		return runBoard(operands, stdout, stderr, os.Getenv, serveHTTP)
	case "convert":
		return runConvert(operands, stdout, stderr)
	case "canvas":
		return runCanvas(context.Background(), operands, stdout, stderr, time.Now)
	case "check":
		if len(operands) == 0 {
			_, _ = fmt.Fprintln(stderr, "tutor-eval check: no files given")
			return exitUsage
		}
		return check(operands, stdout, stderr)
	case "draw":
		return runDraw(operands, stdout, stderr, time.Now)
	case "gen":
		return runGen(operands, stdout, stderr)
	case "sheets":
		return runSheets(operands, stdout, stderr)
	case "split":
		return runSplit(operands, stdout, stderr)
	case "run":
		return runRun(context.Background(), operands, os.Stdin, stdout, stderr, os.Getenv, time.Now)
	case "report":
		return runReport(operands, stdout, stderr)
	case "admit":
		return runAdmit(operands, stdout, stderr)
	case "admit-words":
		return runAdmitWords(operands, stdout, stderr)
	case "judge-letter":
		return runJudgeLetter(context.Background(), operands, os.Stdin, stdout, stderr, os.Getenv, time.Now)
	case "admit-letter":
		return runAdmitLetter(operands, stdout, stderr)
	case "admission":
		return runAdmission(context.Background(), operands, os.Stdin, stdout, stderr, os.Getenv, time.Now)
	case "judge-words":
		return runJudgeWords(context.Background(), operands, os.Stdin, stdout, stderr, os.Getenv, time.Now)
	case "workbook":
		return runWorkbook(operands, stdout, stderr)
	case "open":
		return runOpen(operands, stdout, stderr)
	default:
		_, _ = fmt.Fprintf(stderr, "tutor-eval: unknown command %q\n%s", cmd, usage)
		return exitUsage
	}
}

// check reads every file, tells a sample, a bank and a plan apart by the "format" field, and
// checks each. A sample or a plan is also checked against a bank given in the same call; with no
// bank, its tasks are not.
func check(paths []string, stdout, stderr io.Writer) int {
	// A read is a sample or a plan that passed its own check. What in it depends on the bank is
	// checked once every file is read, wherever the bank stands among them.
	type read struct {
		path      string
		what      string                   // what it is, for the line that says it is ok
		withBank  func(*sample.Bank) error // its check against the bank
		inBank    string                   // what that line says once the bank has passed it
		unchecked string                   // what it says when there is no bank to check against
	}
	var reads []read
	var bank *sample.Bank
	bankPath, bankBroken := "", false
	failed := false
	fail := func(path string, err error) {
		failed = true
		_, _ = fmt.Fprintf(stderr, "%s: %v\n", path, err)
	}
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			fail(path, err)
			continue
		}
		// A sample of spec's eval protocol keeps the rules of its text by spec's check alone, and tutor
		// writes none of its own; the directory of sheets tells one so too.
		if sheets.OfProtocol(data) {
			fail(path, errors.New("a file of spec's eval protocol: just -f spec/justfile sample-check holds a sample to its rules, and tutor-eval sheets reads it against its plan"))
			continue
		}
		var head struct {
			Format string `json:"format"`
		}
		if err := json.Unmarshal(data, &head); err != nil {
			fail(path, fmt.Errorf("not a JSON object: %w", err))
			continue
		}
		switch head.Format {
		case sample.SampleFormat:
			fail(path, errors.New("a sample of tutor-sample v0, which no reader but tutor-eval convert takes: convert writes it as a sample of the protocol"))
			continue
		case sample.PlanFormat:
			pl, err := sample.ReadPlan(bytes.NewReader(data))
			if err != nil {
				fail(path, err)
				continue
			}
			reads = append(reads, read{
				path:      path,
				what:      "plan of " + count(len(pl.Sheets), "sheet"),
				withBank:  pl.CheckWithBank,
				inBank:    "its tasks and traps are in the bank",
				unchecked: "its tasks are not checked",
			})
		case sample.BankFormat:
			b, err := sample.ReadBank(bytes.NewReader(data))
			switch {
			case err != nil:
				fail(path, err)
				bankBroken = true
			case bank != nil:
				fail(path, fmt.Errorf("a second bank: %s is the bank of this check", bankPath))
			default:
				bank, bankPath = b, path
				if _, err := fmt.Fprintf(stdout, "%s: ok, bank of %s\n", path, count(len(b.Tasks), "task")); err != nil {
					return exitFail
				}
			}
		case sample.WorkbookFormat:
			wb, err := sample.ReadWorkbook(bytes.NewReader(data))
			if err == nil {
				err = synth.CheckLayout(wb)
			}
			if err != nil {
				fail(path, err)
				continue
			}
			if _, err := fmt.Fprintf(stdout, "%s: ok, workbook of %s\n", path, workbookSize(wb)); err != nil {
				return exitFail
			}
		default:
			fail(path, fmt.Errorf("format %q is not %q, %q or %q", head.Format, sample.BankFormat, sample.PlanFormat, sample.WorkbookFormat))
		}
	}
	for _, r := range reads {
		note := r.unchecked + ": no bank was given"
		if bankBroken {
			note = r.unchecked + ": the bank is invalid"
		}
		if bank != nil {
			if err := r.withBank(bank); err != nil {
				fail(r.path, err)
				continue
			}
			note = r.inBank
		}
		if _, err := fmt.Fprintf(stdout, "%s: ok, %s, %s\n", r.path, r.what, note); err != nil {
			return exitFail
		}
	}
	if failed {
		return exitFail
	}
	return exitOK
}

// count writes a number with a noun, in the singular for one: "1 sheet", "40 sheets".
func count(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

// version is the version the go command stamped into the binary: the tag of a release it was
// installed from, or a pseudo-version of the commit a working copy was built at, with +dirty when
// that copy had changes. "(devel)" stands for no version at all, as for a test binary.
func version() string {
	info, ok := debug.ReadBuildInfo()
	if !ok || info.Main.Version == "" {
		return "(devel)"
	}
	return info.Main.Version
}
