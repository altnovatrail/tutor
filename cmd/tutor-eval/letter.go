package main

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/altnovatrail/tutor/internal/gen"
	"github.com/altnovatrail/tutor/internal/letter"
	"github.com/altnovatrail/tutor/internal/letterjudge"
	"github.com/altnovatrail/tutor/internal/newfile"
	"github.com/altnovatrail/tutor/internal/report"
	"github.com/altnovatrail/tutor/internal/runner"
	"github.com/altnovatrail/tutor/internal/sample"
)

// letterConfigs are the configurations a run of the letter asks unless -readers names others: the
// model the list admits for the letter, which a new version of its prompt is measured on again.
var letterConfigs = []string{"opus-high"}

// letterJudgeCap is the cap of a run of the judge of the letter by default, in US dollars: the
// letters of a run of the set, at about a cent and a half each by Sonnet at low, the dearest judge
// the set tries; Haiku at medium, which judges by default, takes a tenth of it.
const letterJudgeCap = 1.0

// runGenLetter makes the set of the portrait's letter from the seed (gen.Letter) and writes its
// cases as a new file, which run -kind letter -cases asks.
func runGenLetter(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("tutor-eval gen letter", flag.ContinueOnError)
	seed := flags.Uint64("seed", 1, "the number the skills, their numbers and the books come from")
	path := flags.String("cases", "", "the new file of the cases")
	if code, ok := parse(flags, args, stderr); !ok {
		return code
	}
	if *path == "" {
		_, _ = fmt.Fprintln(stderr, "tutor-eval gen letter: give -cases, the new file to write")
		return exitUsage
	}
	cs, err := gen.Letter(*seed)
	var data []byte
	if err == nil {
		data, err = sample.Marshal(cs)
	}
	if err == nil {
		err = newfile.Write(*path, data, 0o644)
	}
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "tutor-eval gen letter: %v\n", err)
		return exitFail
	}
	_, _ = fmt.Fprintf(stdout, "%s of the seed %d: %s.\n", count(len(cs.Cases), "case"), *seed, *path)
	return exitOK
}

// planLetter plans a run of the letter over every case of its set, by the configurations, repeated
// (letter.New).
func planLetter(_ []sheetFlags, _ string, o options) (*runner.Run, string, error) {
	data, err := os.ReadFile(o.cases)
	if err != nil {
		return nil, "", err
	}
	cs, err := letter.ReadCases(bytes.NewReader(data))
	if err != nil {
		return nil, "", fmt.Errorf("%s: %w", o.cases, err)
	}
	names := letterConfigs
	if o.readersGiven {
		names = o.readers
	}
	configs, err := runner.Chosen(runner.Configs(), func(c runner.Config) runner.Config { return c }, names)
	if err != nil {
		return nil, "", err
	}
	r, err := letter.New(&letter.Set{File: filepath.Base(o.cases), SHA256: sha256Of(data), Cases: cs}, configs, o.repeats)
	if err != nil {
		return nil, "", err
	}
	return r, fmt.Sprintf("%s of the set of the letter %s, drawn with the seed %d, by %s, %s, in version %d of its prompt.\n",
		count(len(cs.Cases), "case"), o.cases, cs.Seed, strings.Join(names, " and "), count(o.repeats, "repeat"), letter.Version), nil
}

// runJudgeLetter runs the judge of the letter: on the letters shown in a log of the letter, -log,
// into a log beside it under its name and .judge.jsonl, or on the control letters of -controls, into
// a log in synthetic/runs, each by the judge -judge. As run does, it first says what it asks and what
// it is expected to cost, and starts once the author types yes; with -stub it asks no one.
func runJudgeLetter(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer, getenv func(string) string, now func() time.Time) int {
	const name = "tutor-eval judge-letter"
	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	logOf := flags.String("log", "", "the log of a run of the letter on its set, whose letters shown the judge reads")
	controls := flags.String("controls", "", "the file of the judge's control letters, such as eval/letter-judge.json, in place of -log")
	judgeName := flags.String("judge", "haiku-medium", "the configuration that judges: "+strings.Join(runner.ConfigNames(), ", "))
	maxUSD := flags.Float64("max-usd", letterJudgeCap, "start no call that could take the run past this many US dollars")
	out := flags.String("out", "", "the log of the judge, a new file: beside the log of the letter by default, or in synthetic/runs for the controls")
	stub := flags.Bool("stub", false, "ask no model: the judge that is always right answers, flagging no letter of a log and giving a control's answers")
	if code, ok := parse(flags, args, stderr); !ok {
		return code
	}
	if (*logOf == "") == (*controls == "") {
		_, _ = fmt.Fprintf(stderr, "%s: give -log or -controls, one of them\n", name)
		return exitUsage
	}
	if !(*maxUSD > 0) {
		_, _ = fmt.Fprintf(stderr, "%s: -max-usd must be above 0\n", name)
		return exitUsage
	}
	i := slices.IndexFunc(runner.Configs(), func(c runner.Config) bool { return c.Name == *judgeName })
	if i < 0 {
		_, _ = fmt.Fprintf(stderr, "%s: -judge is %q: give one of %s\n", name, *judgeName, strings.Join(runner.ConfigNames(), ", "))
		return exitUsage
	}
	judge := runner.Configs()[i]
	ask := runner.Stub
	if !*stub {
		key := getenv(anthropicKeyVar)
		if key == "" {
			_, _ = fmt.Fprintf(stderr, "%s: %s is not set: the judge asks Claude; with -stub it asks no one\n", name, anthropicKeyVar)
			return exitUsage
		}
		ask = claudeModels(key)
	}
	file := *logOf + *controls
	data, err := os.ReadFile(file)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "%s: %v\n", name, err)
		return exitFail
	}
	sum := sha256Of(data)
	var r *runner.Run
	var what string
	path := *out
	if *logOf != "" {
		var l *letter.Log
		if l, err = letter.ReadLog(bytes.NewReader(data)); err == nil {
			r, err = letterjudge.Of(l, filepath.Base(file), sum, judge)
		}
		what = fmt.Sprintf("The letters shown of %s, each read %d times by %s, in version %d of the judge's prompt.\n", file, letterjudge.Readings, judge.Name, letterjudge.Version)
		if path == "" {
			path = judgeLogOf(file)
		}
	} else {
		var c *letterjudge.Controls
		if c, err = letterjudge.ReadControls(bytes.NewReader(data)); err == nil {
			r, err = letterjudge.Check(c, filepath.Base(file), sum, judge)
			what = fmt.Sprintf("The %s of %s, each read %d times by %s, in version %d of the judge's prompt.\n", count(len(c.Controls), "control letter"), file, letterjudge.Readings, judge.Name, letterjudge.Version)
		}
		if path == "" {
			at := now().UTC()
			path = filepath.Join(syntheticFolder, "runs", fmt.Sprintf("%s-%03d-letter-judge-controls.jsonl", at.Format("20060102-150405"), at.Nanosecond()/int(time.Millisecond)))
		}
	}
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "%s: %s: %v\n", name, file, err)
		return exitFail
	}
	if err := checkIgnored(filepath.Dir(path), syntheticFolder); err != nil {
		_, _ = fmt.Fprintf(stderr, "%s: %v\n", name, err)
		return exitFail
	}
	if _, err := os.Lstat(path); err == nil {
		_, _ = fmt.Fprintf(stderr, "%s: the log %s exists: a run writes a new one\n", name, path)
		return exitFail
	}
	return startRun(ctx, name, r, what, "", path, *maxUSD, *stub, ask, stdin, stdout, stderr, now)
}

// runAdmitLetter applies the rule of admission of the letter (report.AdmitLetter) to the judge's log
// of its control letters, -controls, and to logs of the letter on its set, each with the judge's log
// beside it, .judge.jsonl, and prints in Markdown the stage it admits the tutor to, or every reason
// why none, with the counts the targets read, the judge's by presentation style, the cases by what
// they try, the calls by style and language with their tokens and cost, and the SHA-256 of every
// file. It prints no letter.
func runAdmitLetter(args []string, stdout, stderr io.Writer) int {
	const name = "tutor-eval admit-letter"
	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	controls := flags.String("controls", "", "the judge's log of its control letters")
	flags.SetOutput(stderr)
	if err := flags.Parse(args); err != nil {
		return exitUsage
	}
	logs := flags.Args()
	if *controls == "" || len(logs) == 0 {
		_, _ = fmt.Fprintf(stderr, "usage: %s -controls LOG LETTER-LOG...\n", name)
		return exitUsage
	}
	var files []string
	read := func(path string) ([]byte, string, error) {
		data, err := os.ReadFile(path)
		sum := sha256Of(data)
		if err == nil {
			files = append(files, fmt.Sprintf("- %s: sha256 %s", filepath.Base(path), sum))
		}
		return data, sum, err
	}
	judgeOf := func(path string) (*report.LetterJudge, error) {
		data, _, err := read(path)
		if err != nil {
			return nil, err
		}
		l, err := letterjudge.ReadLog(bytes.NewReader(data))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		return report.NewLetterJudge(l)
	}
	c, err := judgeOf(*controls)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "%s: %v\n", name, err)
		return exitFail
	}
	var sets []report.LetterSet
	for _, path := range logs {
		data, sum, err := read(path)
		var l *letter.Log
		if err == nil {
			l, err = letter.ReadLog(bytes.NewReader(data))
		}
		var lr *report.Letter
		if err == nil {
			lr, err = report.NewLetter(l)
		}
		var j *report.LetterJudge
		if err == nil && lr.Shown() > 0 {
			// With no letter shown the judge had none to judge and wrote no log: the rule says why.
			j, err = judgeOf(judgeLogOf(path))
		}
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "%s: %s: %v\n", name, path, err)
			return exitFail
		}
		sets = append(sets, report.LetterSet{Name: filepath.Base(path), SHA256: sum, Letter: lr, Judge: j})
	}
	text := "# The admission of the portrait's letter\n\n" + letterText(report.AdmitLetter(c, sets), sets) + "\n## Files\n\n" + strings.Join(files, "\n") + "\n"
	if _, err := io.WriteString(stdout, text); err != nil {
		return exitFail
	}
	return exitOK
}

// letterText is what the rule of admission of the letter says of the sets, in Markdown: the stage it
// admits the tutor to, or every reason why none, the counts the targets read and the calls of each set.
func letterText(d report.LetterDecision, sets []report.LetterSet) string {
	stage := string(d.Stage)
	if stage == "" {
		stage = "none"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "- stage: %s\n- tutor: %s, the prompt of the letter %s, version %d\n- judge: %s, the prompt %s, version %d, right by the majority of its readings on %d of %d control letters of %s, sha256 %s\n",
		stage, d.Tutor, letter.Fingerprint(), letter.Version, d.Judge, letterjudge.Fingerprint(), letterjudge.Version, d.ControlsRight, d.Controls, d.ControlsFile, d.ControlsSHA256)
	fmt.Fprintf(&b, "- calls: %d, letters that came %d, failed %d, form broken %d, shown %d, with a book that does not fit %d, with no book where a picture book serves %d\n", d.Calls, d.Came, d.Failed, d.Broken, d.Shown, d.Unfit, d.Bookless)
	var flagged []string
	for _, q := range letterjudge.Questions() {
		flagged = append(flagged, fmt.Sprintf("%s %d", q, d.Flags[q]))
	}
	fmt.Fprintf(&b, "- the judge: judged %d, its verdict did not come %d; flagged: %s\n", d.Judged, d.JudgeFailed, strings.Join(flagged, ", "))
	var styles []string
	for _, st := range letter.Styles() {
		styles = append(styles, fmt.Sprintf("%s judged %d, flagged %d", st, d.JudgedStyles[st].Judged, d.JudgedStyles[st].Flagged))
	}
	fmt.Fprintf(&b, "- the judge by style: %s\n", strings.Join(styles, "; "))
	fmt.Fprintf(&b, "- the cases: styles %s; languages %s; the hardest skill %s; books %s; with a goal %d, without %d; a rich log %d, a poor one %d\n",
		counts(d.Styles), counts(d.Languages), counts(d.Hard), counts(d.Books), d.Goal["true"], d.Goal["false"], d.Rich["true"], d.Rich["false"])
	for _, w := range d.Why {
		fmt.Fprintf(&b, "- not admitted: %s\n", w)
	}
	b.WriteString("\n## Calls\n\n")
	for _, s := range sets {
		b.WriteString(s.Letter.Table())
	}
	return b.String()
}

// counts writes counts by their names, in the order of the names.
func counts(m map[string]int) string {
	var out []string
	for _, k := range slices.Sorted(maps.Keys(m)) {
		out = append(out, fmt.Sprintf("%s %d", k, m[k]))
	}
	return strings.Join(out, ", ")
}
