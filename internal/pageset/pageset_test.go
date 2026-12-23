package pageset_test

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/altnovatrail/tutor/internal/gen"
	"github.com/altnovatrail/tutor/internal/pageset"
	"github.com/altnovatrail/tutor/internal/runner"
	"github.com/altnovatrail/tutor/internal/served"
	"github.com/altnovatrail/tutor/provider/claude"
)

func set(t *testing.T, n int) *pageset.Set {
	t.Helper()
	s, err := gen.Pages(n, 5)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// The pages gen makes read back as the file, with a request on some and every layout, and the
// committed set reads.
func TestRead(t *testing.T) {
	s := set(t, 35)
	path := filepath.Join(t.TempDir(), "pages.json")
	write := func(s any) {
		data, err := json.Marshal(s)
		if err == nil {
			err = os.WriteFile(path, data, 0o600)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	write(s)
	got, err := pageset.Read(path)
	if err != nil {
		t.Fatal(err)
	}
	requests, layouts := 0, map[string]bool{}
	for _, p := range got.Pages {
		layouts[p.Layout] = true
		if p.Request != "" {
			requests++
		}
	}
	if len(got.Pages) != 35 || requests < 6 || len(layouts) != len(pageset.Layouts) || len(got.Of("dev"))+len(got.Of("test")) != 35 || len(got.Of("all")) != 35 {
		t.Errorf("%d pages, %d with a request, %d layouts", len(got.Pages), requests, len(layouts))
	}
	if _, err := pageset.Read("../../eval/paper-pages.json"); err != nil {
		t.Error(err)
	}
	for name, change := range map[string]func(p *pageset.Page){
		"the number is 9":     func(p *pageset.Page) { p.Number = 9 },
		"neither dev":         func(p *pageset.Page) { p.Part = "all" },
		"the layout":          func(p *pageset.Page) { p.Layout = "poem" },
		"a turn of":           func(p *pageset.Page) { p.Turn = 200 },
		"lies askew":          func(p *pageset.Page) { p.Turn, p.Request = 5, "one" },
		"no block":            func(p *pageset.Page) { p.Blocks = nil },
		"the role":            func(p *pageset.Page) { p.Blocks[0].Role = "title" },
		"the font lacks":      func(p *pageset.Page) { p.Blocks[0].Lines = []string{"漢"} },
		"the column":          func(p *pageset.Page) { p.Blocks[1].Column = 9 },
		"leaves a task out":   func(p *pageset.Page) { p.Blocks[0].LeftOut = true },
		"no instruction befo": func(p *pageset.Page) { p.Blocks[1].Instruction = 2 },
	} {
		bad := set(t, 1)
		change(&bad.Pages[0])
		write(bad)
		if _, err := pageset.Read(path); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("%s: %v", name, err)
		}
	}
	for text, says := range map[string]string{`{"pages": []}`: "no page", `{"page": 1}`: "not a set of pages"} {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := pageset.Read(path); err == nil || !strings.Contains(err.Error(), says) {
			t.Errorf("%s: %v", text, err)
		}
	}
	if _, err := pageset.Read(filepath.Join(t.TempDir(), "none.json")); err == nil {
		t.Error("a file that is not there is read")
	}
	tall := set(t, 1).Pages[0]
	tall.Blocks[0].Lines = strings.Split(strings.Repeat("a line,", 60), ",")[:60]
	if _, _, err := pageset.Print(tall); err == nil {
		t.Error("a page runs off its sheet")
	}
}

// A model that is always right finds every task of every page, turned as it may be, with its
// instruction, by the cascade and by a model alone, and the rule counts it so.
func TestFindingOnTheStub(t *testing.T) {
	s := set(t, 7)
	cases, err := pageset.Cases(s, "all")
	if err != nil {
		t.Fatal(err)
	}
	lib, err := served.New(claude.Dial)
	if err != nil {
		t.Fatal(err)
	}
	configs, err := served.Configs([]string{"cascade", "sonnet-medium"})
	if err != nil {
		t.Fatal(err)
	}
	r, err := served.Plan(lib, pageset.Kind(), served.File{Name: "pages.json", Part: "all", Seed: s.Seed}, cases, configs, 1)
	if err != nil {
		t.Fatal(err)
	}
	var log bytes.Buffer
	if res, err := r.Do(context.Background(), runner.Stub, 100, &log, time.Now); err != nil || res.Calls != 14 || res.Stopped != "" {
		t.Fatalf("%+v, %v", res, err)
	}
	l, err := served.ReadLog(&log, pageset.CallKind)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range l.Calls {
		if c.Error != "" {
			t.Fatalf("page %d by %s: %s", c.Case, c.Config, c.Error)
		}
		for name, n := range c.Counts {
			if n.Events != 0 {
				t.Errorf("page %d by %s: %s %v\n%s", c.Case, c.Config, name, n, c.Answer)
			}
		}
	}
	rep, err := served.NewReport(pageset.Kind(), l)
	if err != nil {
		t.Fatal(err)
	}
	if v := rep.Admit([]string{"claude-haiku-5-5 high", "claude-sonnet-5-5 medium", "claude-opus-5-5 medium"}); len(v.Reasons) != 0 {
		t.Errorf("the verdict: %q", v.Reasons)
	}
}

// The score tells a task found from one missed, cut or merged with another, a frame of no task, an
// instruction wrong and a page left askew.
func TestScore(t *testing.T) {
	p := pageset.Page{Number: 1, Part: "dev", Layout: pageset.LayoutSums, Lang: "en", Blocks: []pageset.Block{
		{Role: pageset.RoleInstruction, Lines: []string{"Compute."}},
		{Role: pageset.RoleTask, Lines: []string{"12 + 7 ="}, Instruction: 1},
		{Role: pageset.RoleTask, Lines: []string{"15 + 8 ="}, Instruction: 1},
		{Role: pageset.RoleTask, Lines: []string{"Draw a line."}},
	}}
	_, places, err := pageset.Print(p)
	if err != nil || len(places) != 3 {
		t.Fatalf("%v, %v", places, err)
	}
	cases, err := pageset.Cases(&pageset.Set{Pages: []pageset.Page{p}}, "all")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := jpeg.Decode(bytes.NewReader(nil)); err == nil {
		t.Fatal("an empty JPEG")
	}
	frame := func(r image.Rectangle) string {
		data, _ := json.Marshal([4]int{r.Min.Y * 1000 / 1400, r.Min.X, r.Max.Y * 1000 / 1400, r.Max.X})
		return string(data)
	}
	one, two, three, over := frame(places[0].Task), frame(places[1].Task), frame(places[2].Task), frame(places[0].Instruction)
	half := places[0].Task
	half.Max.X = half.Min.X + half.Dx()/2
	for name, c := range map[string]struct {
		result string
		want   map[string]int
	}{
		"right":             {`{"turn": 0, "frames": [` + one + `, ` + two + `, ` + three + `], "instructions": [` + over + `, ` + over + `, null]}`, nil},
		"nothing":           {`{"turn": 0, "frames": [], "instructions": []}`, map[string]int{"wrong": 3, "missed": 3}},
		"half":              {`{"turn": 0, "frames": [` + frame(half) + `, ` + two + `, ` + three + `], "instructions": [null, ` + over + `, null]}`, map[string]int{"wrong": 1, "cut": 1}},
		"two in one":        {`{"turn": 0, "frames": [` + frame(places[0].Task.Union(places[1].Task)) + `, ` + three + `], "instructions": [` + over + `, null]}`, map[string]int{"wrong": 2, "merged": 2}},
		"a frame of none":   {`{"turn": 0, "frames": [` + one + `, ` + two + `, ` + three + `, [900, 900, 950, 950]], "instructions": [` + over + `, ` + over + `, null, null]}`, map[string]int{"extra": 1}},
		"no instruction":    {`{"turn": 0, "frames": [` + one + `, ` + two + `, ` + three + `], "instructions": [null, ` + over + `, null]}`, map[string]int{"instruction": 1}},
		"another's":         {`{"turn": 0, "frames": [` + one + `, ` + two + `, ` + three + `], "instructions": [` + over + `, ` + over + `, ` + over + `]}`, map[string]int{"instruction": 1}},
		"on its side, lost": {`{"turn": 90, "frames": [], "instructions": []}`, map[string]int{"wrong": 3, "missed": 3, "askew": 1}},
	} {
		counts, err := cases[0].Score([]byte(c.result))
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		for _, m := range pageset.Kind().Measures {
			if counts[m.Name].Events != c.want[m.Name] {
				t.Errorf("%s: %s is %v, want %d", name, m.Name, counts[m.Name], c.want[m.Name])
			}
		}
	}
	for _, off := range []string{`{"frames": [[1, 2, 3, 4]], "instructions": []}`, `[]`} {
		if _, err := cases[0].Score([]byte(off)); err == nil {
			t.Errorf("%s is scored", off)
		}
	}
}
