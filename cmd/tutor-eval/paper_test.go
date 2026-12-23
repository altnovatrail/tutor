package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// gen writes the sets of a task from paper, and a run of each of its calls asks its cases of the
// library on the stub, by the cascade and each model of it alone, all of them right, which the report
// counts and says of the stub. The sets draw their own pictures: -dir is refused, and -paper is no
// flag of a kind that reads sheets.
func TestPaperOnTheStub(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	sets := map[string]string{}
	for _, g := range []struct{ kind, n, says string }{{"paper", "8", "8 cases of the seed 3: "}, {"pages", "2", "2 pages of the seed 3: "}, {"paper-words", "6", "6 cases of the seed 3: "}, {"paper-drawings", "7", "7 cases of the seed 3: "}} {
		sets[g.kind] = filepath.Join(dir, g.kind+".json")
		if code, out, errs := runIt("gen", g.kind, "-n", g.n, "-seed", "3", "-file", sets[g.kind]); code != exitOK || out != g.says+sets[g.kind]+".\n" {
			t.Fatalf("gen %s ends %d: %s%s", g.kind, code, out, errs)
		}
	}
	const cascade = "haiku-high and sonnet-medium and opus-medium"
	for _, c := range []struct{ kind, set, cases, by, says string }{
		{"statement", "paper", "8 cases", cascade, "statement, cascade: 8 calls"},
		{"check", "paper", "8 cases", cascade, "check, cascade: 8 calls"},
		{"finding", "pages", "2 cases", cascade, "finding, cascade: 2 calls"},
		{"paper-words", "paper-words", "6 cases", cascade, "paper-words, cascade: 6 calls"},
		{"drawing", "paper-drawings", "7 cases", "haiku-medium and sonnet-medium", "drawing, cascade: 7 calls"},
	} {
		log := filepath.Join(dir, c.kind+".jsonl")
		code, out, errs := runMeasure("yes\n", "-kind", c.kind, "-paper", sets[c.set], "-part", "all", "-stub", "-repeats", "1", "-log", log)
		if code != exitOK || !strings.HasPrefix(out, "All the sheets: "+c.cases+" of the set "+sets[c.set]+", of the seed 3, the call "+c.kind+" of the library by cascade and "+c.by+", 1 repeat.\n") {
			t.Fatalf("the run of %s ends %d:\n%s%s", c.kind, code, out, errs)
		}
		if code, out, errs = runIt("report", log); code != exitOK || !strings.Contains(out, c.says) {
			t.Errorf("the report of %s ends %d: %s%s", c.kind, code, out, errs)
		}
		if data, err := os.ReadFile(strings.TrimSuffix(log, ".jsonl") + ".md"); err != nil || !strings.Contains(string(data), "The stub answered it") {
			t.Errorf("the report of %s does not tell the stub, %v:\n%.300s", c.kind, err, data)
		}
	}
	set := sets["paper"]
	data, err := os.ReadFile(filepath.Join(dir, "check.jsonl"))
	if err != nil || strings.Count(string(data), `"kind":"case"`) != 8 || strings.Count(string(data), `"kind":"call"`) != 32 {
		t.Errorf("the log of the work holds:\n%.300s, %v", data, err)
	}
	for _, c := range []struct {
		args []string
		says string
	}{
		{[]string{"-kind", "check", "-paper", set, "-dir", dir, "-part", "all", "-stub"}, "-dir names samples, and the check draws its pictures from the set"},
		{[]string{"-kind", "reading", "-paper", set, "-part", "all", "-stub"}, "-paper is for the kinds of a task from paper"},
		{[]string{"-kind", "check", "-paper", set, "-bank", set, "-part", "all", "-stub"}, "-bank names sheets"},
		{[]string{"-kind", "check", "-paper", set, "-readers", "haiku", "-part", "all", "-stub"}, `-readers is "haiku"`},
		{[]string{"-kind", "check", "-paper", filepath.Join(dir, "none.json"), "-part", "all", "-stub", "-log", filepath.Join(dir, "x.jsonl")}, "no such file"},
		{[]string{"-kind", "finding", "-paper", set, "-part", "all", "-stub", "-log", filepath.Join(dir, "x.jsonl")}, "not a set"},
	} {
		if code, _, errs := runMeasure("no\n", c.args...); code == exitOK || !strings.Contains(errs, c.says) {
			t.Errorf("%v ends %d: %s", c.args, code, errs)
		}
	}
	// The configurations -readers names are those asked.
	if code, out, errs := runMeasure("no\n", "-kind", "statement", "-paper", set, "-part", "all", "-stub", "-readers", "opus-high", "-log", filepath.Join(dir, "o.jsonl")); code != exitOK || !strings.Contains(out, "by opus-high, 3 repeats") {
		t.Errorf("-readers: %d %s%s", code, out, errs)
	}
}
