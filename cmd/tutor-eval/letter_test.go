package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/altnovatrail/tutor/internal/letter"
)

// The files of the set of the letter.
const (
	letterCases = "../../eval/letter-cases.json"
	letterJudge = "../../eval/letter-judge.json"
)

func runLetterJudge(typed string, getenv func(string) string, args ...string) (int, string, string) {
	var stdout, stderr bytes.Buffer
	at := func() time.Time { return time.Date(2026, 12, 4, 12, 30, 0, 0, time.UTC) }
	code := runJudgeLetter(context.Background(), args, strings.NewReader(typed), &stdout, &stderr, getenv, at)
	return code, stdout.String(), stderr.String()
}

// gen letter makes the set's cases again, byte for byte the file of eval, and only as a new file.
func TestGenLetter(t *testing.T) {
	dir := t.TempDir()
	cases := filepath.Join(dir, "letter-cases.json")
	if code, out, errs := runIt("gen", "letter", "-seed", "537", "-cases", cases); code != exitOK || out != "36 cases of the seed 537: "+cases+".\n" {
		t.Fatalf("gen letter = %d: %s%s", code, out, errs)
	}
	a, _ := os.ReadFile(cases)
	b, _ := os.ReadFile(letterCases)
	if !bytes.Equal(a, b) {
		t.Errorf("%s is not %s", cases, letterCases)
	}
	if code, _, errs := runIt("gen", "letter", "-seed", "537", "-cases", cases); code != exitFail || !strings.Contains(errs, "exists") {
		t.Errorf("gen letter over a file = %d: %s", code, errs)
	}
	if code, _, _ := runIt("gen", "letter"); code != exitUsage {
		t.Errorf("gen letter without -cases = %d", code)
	}
	if code, _, _ := runIt("gen", "letter", "-x"); code != exitUsage {
		t.Errorf("gen letter with a flag unknown = %d", code)
	}
}

// The set of the letter goes the whole way on the stub: asked case by case, its letters judged, the
// control letters judged, and admitted by the rule, with the SHA-256 of every file.
func TestLetterOnTheStub(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	log := filepath.Join(dir, "letter.jsonl")
	code, out, errs := runMeasure("yes\n", "-kind", "letter", "-part", "all", "-stub", "-repeats", "1", "-cases", letterCases, "-log", log)
	if code != exitOK || !strings.HasPrefix(out, fmt.Sprintf("36 cases of the set of the letter ../../eval/letter-cases.json, drawn with the seed 537, by opus-high, 1 repeat, in version %d of its prompt.\n36 calls", letter.Version)) {
		t.Fatalf("the run ends %d: %s%s", code, out, errs)
	}
	asModel(t, log)
	if code, out, errs := runLetterJudge("yes\n", noKey, "-stub", "-log", log); code != exitOK || !strings.Contains(out, "The letters shown of "+log) || !strings.Contains(out, "108 calls made") {
		t.Fatalf("the judge ends %d: %s%s", code, out, errs)
	}
	controls := filepath.Join(dir, "controls.jsonl")
	if code, out, errs := runLetterJudge("yes\n", noKey, "-stub", "-controls", letterJudge, "-out", controls); code != exitOK || !strings.Contains(out, "The 56 control letters of") {
		t.Fatalf("the controls end %d: %s%s", code, out, errs)
	}
	// The rule takes no log of the stub, and says so.
	if code, out, _ := runIt("admit-letter", "-controls", controls, log); code != exitOK || !strings.Contains(out, "- stage: none\n") || !strings.Contains(out, "the stub judged the control letters") {
		t.Errorf("admit-letter on the stub's logs = %d: %s", code, out)
	}
	asModel(t, controls, strings.TrimSuffix(log, ".jsonl")+".judge.jsonl")
	if code, _, errs := runIt("report", log); code != exitFail || !strings.Contains(errs, "read by admit-letter") {
		t.Errorf("report of a log of the letter = %d: %s", code, errs)
	}
	code, out, errs = runIt("admit-letter", "-controls", controls, log)
	if code != exitOK || !strings.HasPrefix(out, "# The admission of the portrait's letter\n\n- stage: author\n") || !strings.Contains(out, "- calls: 36, letters that came 36, failed 0, form broken 0, shown 36, with a book that does not fit 0, with no book where a picture book serves 0") ||
		!strings.Contains(out, "styles adult 12, primary 12, teenager 12; languages en 18, ru 18") ||
		!strings.Contains(out, "right by the majority of its readings on 56 of 56 control letters of letter-judge.json, sha256 ") ||
		!strings.Contains(out, "- the judge by style: primary judged 12, flagged 0; teenager judged 12, flagged 0; adult judged 12, flagged 0\n") || strings.Count(out, ": sha256 ") != 3 || !strings.Contains(out, "| opus-high | all | all | 36 |") {
		t.Errorf("admit-letter = %d: %s%s", code, out, errs)
	}
	for _, c := range []struct {
		args []string
		says string
	}{
		{[]string{"-controls", controls}, "usage"},
		{[]string{log}, "usage"},
		{[]string{"-controls", log, log}, "judge of the letter"},
		{[]string{"-controls", controls, controls}, "letter"},
		{[]string{"-controls", controls, filepath.Join(dir, "none.jsonl")}, "no such file"},
	} {
		if code, _, errs := runIt(append([]string{"admit-letter"}, c.args...)...); code == exitOK || !strings.Contains(errs, c.says) {
			t.Errorf("admit-letter %v = %d: %s", c.args, code, errs)
		}
	}

	for _, c := range []struct {
		args []string
		code int
		says string
	}{
		{[]string{"-kind", "letter"}, exitUsage, "give -cases, such as eval/letter-cases.json"},
		{[]string{"-kind", "letter", "-cases", letterCases, "-case-kinds", "rung"}, exitUsage, "the letter asks every case of its set"},
		{[]string{"-kind", "letter", "-cases", letterCases, "-dir", dir}, exitUsage, "the letter asks its cases, with no picture"},
		{[]string{"-kind", "letter", "-cases", letterCases, "-bank", letterCases}, exitUsage, "-bank names sheets, and the letter reads its own file: give -cases\n"},
		{[]string{"-kind", "letter", "-cases", letterCases, "-workbook", letterCases}, exitUsage, "-workbook is not for -kind letter: give -cases\n"},
		{[]string{"-kind", "letter", "-cases", letterCases, "-part", "test"}, exitUsage, `-part is "test": give all for -kind letter`},
		{[]string{"-kind", "letter", "-cases", "../../eval/correct-cases.json", "-log", filepath.Join(dir, "c.jsonl")}, exitFail, "the cases"},
		{[]string{"-kind", "letter", "-cases", letterCases, "-readers", "opus-high,nobody"}, exitUsage, "-readers"},
	} {
		code, _, errs := runMeasure("yes\n", append([]string{"-part", "all", "-stub", "-repeats", "1"}, c.args...)...)
		if code != c.code || !strings.Contains(errs, c.says) {
			t.Errorf("run %v = %d, %q; want %d, %q", c.args, code, errs, c.code, c.says)
		}
	}
	for _, c := range []struct {
		args []string
		key  func(string) string
		says string
	}{
		{[]string{"-stub"}, noKey, "give -log or -controls"},
		{[]string{"-stub", "-log", log, "-controls", letterJudge}, noKey, "give -log or -controls"},
		{[]string{"-stub", "-log", log, "-max-usd", "0"}, noKey, "-max-usd must be above 0"},
		{[]string{"-stub", "-log", log, "-judge", "nobody"}, noKey, "-judge is \"nobody\""},
		{[]string{"-log", log}, noKey, "is not set"},
		{[]string{"-stub", "-log", log}, noKey, "exists"},
		{[]string{"-stub", "-log", filepath.Join(dir, "none.jsonl")}, noKey, "no such file"},
		{[]string{"-stub", "-log", letterJudge}, noKey, "letter"},
	} {
		if code, _, errs := runLetterJudge("yes\n", c.key, c.args...); code == exitOK || !strings.Contains(errs, c.says) {
			t.Errorf("judge-letter %v = %d: %s", c.args, code, errs)
		}
	}
}
