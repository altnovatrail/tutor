package report

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/altnovatrail/tutor/admission"
	"github.com/altnovatrail/tutor/internal/letter"
	"github.com/altnovatrail/tutor/internal/letterjudge"
)

// Letter is what a run of the portrait's letter comes to: by tutor, style and language, the calls,
// the letters that came, those that break their form and those shown, the books offered that do not
// fit, those that offer none where picture books fit a child, and the tokens, time and cost of a call. It holds numbers alone: the letters are in the log.
type Letter struct {
	log   *letter.Log
	cases map[string]*letter.Case
	// Cells are the calls of each tutor by style and language, each tutor's followed by all its
	// calls.
	Cells []LetterCell
}

// LetterCell is what the calls of a tutor of a style came to in a language; a cell of all its calls
// has no style and no language. Calls are those asked, Came those whose letter came, read off an
// answer on the schema, Failed those that did not, Broken those that came and break their form, as
// the library checks it, and Shown those its reader reads. Unfit are the letters shown that offer a
// book the case does not count as fitting, and Bookless those shown that offer no book where a
// picture book must be offered (mustOffer). In and Out are the mean tokens of a call, its input with
// what it wrote to the cache and read from it, and its output with the thinking.
type LetterCell struct {
	Tutor                              string
	Style                              letter.Style
	Lang                               string
	Calls, Came, Failed, Broken, Shown int
	Unfit, Bookless                    int
	In, Out                            float64
	TimeP50, TimeP95                   int64
	MeanUSD                            float64
}

// All is whether the cell is of all the tutor's calls.
func (c LetterCell) All() bool { return c.Style == "" }

// NewLetter builds the report of a log of the letter. A log without tutors or cases has nothing to
// report, and a call of a tutor or a case the log does not tell is a broken log.
func NewLetter(l *letter.Log) (*Letter, error) {
	if len(l.Run.Tutors) == 0 || len(l.Run.Cases) == 0 {
		return nil, errors.New("report: the log has no tutors or no cases")
	}
	r := &Letter{log: l, cases: map[string]*letter.Case{}}
	for i := range l.Run.Cases {
		r.cases[l.Run.Cases[i].ID] = &l.Run.Cases[i]
	}
	var tutors []string
	for _, tu := range l.Run.Tutors {
		tutors = append(tutors, tu.Name)
	}
	for _, c := range l.Calls {
		switch {
		case !slices.Contains(tutors, c.Tutor):
			return nil, fmt.Errorf("report: a call of the tutor %q, which the log does not tell", c.Tutor)
		case r.cases[c.Case] == nil:
			return nil, fmt.Errorf("report: a call of the case %q, which the log does not tell", c.Case)
		}
	}
	for _, tu := range tutors {
		for _, s := range letter.Styles() {
			for _, lang := range letter.Languages() {
				r.Cells = append(r.Cells, r.cell(LetterCell{Tutor: tu, Style: s, Lang: lang}))
			}
		}
		r.Cells = append(r.Cells, r.cell(LetterCell{Tutor: tu}))
	}
	return r, nil
}

// cell fills a cell with the calls of its tutor, style and language, or of all its calls.
func (r *Letter) cell(c LetterCell) LetterCell {
	var times []int64
	var in, out int64
	spent := 0.0
	for i := range r.log.Calls {
		call := &r.log.Calls[i]
		if call.Tutor != c.Tutor || call.NotAsked || !c.All() && (call.Style != c.Style || call.Lang != c.Lang) {
			continue
		}
		c.Calls++
		times = append(times, call.LatencyMs)
		spent += call.CostUSD
		in += call.InputTokens + call.CacheWriteTokens + call.CacheReadTokens
		out += call.OutputTokens
		if !call.Came() {
			c.Failed++
			continue
		}
		c.Came++
		c.Broken += b2i(len(call.Form) > 0)
		if call.Shown == nil {
			continue
		}
		c.Shown++
		k := r.cases[call.Case]
		c.Unfit += b2i(slices.ContainsFunc(call.Shown.Books, func(o letter.Offered) bool {
			n := slices.IndexFunc(k.Prompt.Books, func(b letter.Book) bool { return b.Title == o.Book.Title && b.Module == o.Book.Module })
			return !slices.Contains(k.Fit, n+1)
		}))
		c.Bookless += b2i(mustOffer(*k) && len(call.Shown.Books) == 0)
	}
	c.TimeP50, c.TimeP95 = percentile(times, 0.50), percentile(times, 0.95)
	if c.Calls > 0 {
		c.MeanUSD = spent / float64(c.Calls)
		c.In, c.Out = float64(in)/float64(c.Calls), float64(out)/float64(c.Calls)
	}
	return c
}

// Shown is how many letters the log shows, of every tutor.
func (r *Letter) Shown() int {
	n := 0
	for _, c := range r.Cells {
		if c.All() {
			n += c.Shown
		}
	}
	return n
}

// Table is the report's cells as a Markdown table.
func (r *Letter) Table() string {
	var b strings.Builder
	b.WriteString("| Tutor | Style | Language | Calls | Came | Failed | Form broken | Shown | Unfit book | No picture book | Input, mean | Output, mean | Time p50, ms | Time p95, ms | Mean cost, $ |\n|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|\n")
	for _, c := range r.Cells {
		style, lang := string(c.Style), c.Lang
		if c.All() {
			style, lang = "all", "all"
		}
		fmt.Fprintf(&b, "| %s | %s | %s | %d | %d | %d | %d | %d | %d | %d | %.0f | %.0f | %d | %d | %.4f |\n", c.Tutor, style, lang, c.Calls, c.Came, c.Failed, c.Broken, c.Shown, c.Unfit,
			c.Bookless, c.In, c.Out, c.TimeP50, c.TimeP95, c.MeanUSD)
	}
	return b.String()
}

// LetterJudge is what a run of the judge of the letter comes to, by the majority of the readings of
// each letter (letterjudge.Majority): Letters is how many it read; of the control letters, those the
// judge passed (letterjudge.MostPass) and those it did not, failed calls among them, with the
// good letters among them and by question the letters that break it; of the
// letters of a log, those judged, those whose verdict did not come, by question the letters it
// flags, and by presentation style the letters judged and those it flags on any question.
type LetterJudge struct {
	log          *letterjudge.Log
	Letters      int
	Right, Exact int
	Wrong        []string
	Good         int
	Breaks       map[string]int
	Judged       int
	Failed       int
	Flags        map[string]int
	Styles       map[letter.Style]StyleCount
}

// StyleCount is the letters of a presentation style the judge judged, and of them those it flags on
// any question.
type StyleCount struct{ Judged, Flagged int }

// NewLetterJudge builds the report of a log of the judge of the letter.
func NewLetterJudge(l *letterjudge.Log) (*LetterJudge, error) {
	if len(l.Calls) == 0 {
		return nil, errors.New("report: the log of the judge has no calls")
	}
	r := &LetterJudge{log: l, Breaks: map[string]int{}, Flags: map[string]int{}, Styles: map[letter.Style]StyleCount{}}
	for start := 0; start < len(l.Calls); start += letterjudge.Readings {
		readings := l.Calls[start:min(start+letterjudge.Readings, len(l.Calls))]
		c := readings[0]
		var verdicts []*letterjudge.Verdict
		for i, o := range readings {
			if o.Reading != i+1 || o.Control != c.Control || o.Case != c.Case || o.Tutor != c.Tutor || o.Repeat != c.Repeat || o.Letter != c.Letter {
				return nil, fmt.Errorf("report: call %d of the judge is not the reading %d of its letter", start+i+1, i+1)
			}
			verdicts = append(verdicts, o.Verdict)
		}
		c.Verdict = letterjudge.Majority(verdicts)
		r.Letters++
		switch l.Run.Of {
		case letterjudge.OfControls:
			if c.Expect == nil {
				return nil, fmt.Errorf("report: a call of the controls without its answers, %q", c.Control)
			}
			breaks := c.Expect.Verdict().Flags()
			r.Good += b2i(len(breaks) == 0)
			for _, q := range breaks {
				r.Breaks[q]++
			}
			switch {
			case !letterjudge.MostPass(verdicts, c.Expect.Verdict()):
				r.Wrong = append(r.Wrong, c.Control)
			case c.Verdict != nil && slices.Equal(c.Verdict.Flags(), c.Expect.Verdict().Flags()):
				r.Right++
				r.Exact++
			default:
				r.Right++
			}
		case letterjudge.OfLog:
			if c.Verdict == nil {
				r.Failed++
				continue
			}
			r.Judged++
			for _, q := range c.Verdict.Flags() {
				r.Flags[q]++
			}
			n := r.Styles[c.Style]
			r.Styles[c.Style] = StyleCount{Judged: n.Judged + 1, Flagged: n.Flagged + b2i(c.Verdict.Flagged())}
		default:
			return nil, fmt.Errorf("report: a run of the judge of %q, neither the letters of a log nor the controls", l.Run.Of)
		}
	}
	return r, nil
}

// LetterSet is a log of the letter on the cases of its set, by its file's name and SHA-256, with its
// report and the report of the judge's log of it; with no judge's log when it shows no letter, as
// the judge then has none to judge.
type LetterSet struct {
	Name, SHA256 string
	Letter       *Letter
	Judge        *LetterJudge
}

// LetterDecision is what the rule makes of the sets: the stage it admits the tutor to, none when it
// admits it to nothing, and every reason why not; the tutor and the judge; the judge's control
// letters, with their file by its name and SHA-256; and the counts the targets read, summed over the sets, the judge's by presentation style
// among them: the letter of a style under 18 is a text a child reads, so the report shows each.
type LetterDecision struct {
	Stage                                      admission.Stage
	Why                                        []string
	Tutor, Judge                               string
	ControlsFile, ControlsSHA256               string
	ControlsRight, Controls                    int
	Calls, Came, Failed, Broken, Shown, Unfit  int
	Bookless                                   int
	Judged, JudgeFailed                        int
	Flags                                      map[string]int
	JudgedStyles                               map[letter.Style]StyleCount
	Styles, Languages, Hard, Books, Goal, Rich map[string]int
}

func (d *LetterDecision) why(format string, a ...any) {
	d.Why = append(d.Why, fmt.Sprintf(format, a...))
}

// AdmitLetter applies the rule of admission of the letter to the judge's run on its control letters
// and to the sets: the stage author when the judge, in the prompt of this build, passed by the
// majority of its readings all its control letters in a run that ran to its end, a good letter and a letter that breaks each
// question among them, and judged every letter shown, in the same
// configuration and prompt, each log by its name and SHA-256; every set is of the cases of the
// letter, asked in the prompt of the letter the library asks, of one tutor, every case its run
// planned asked by one of the logs, every style and language of the set among them; and the targets
// hold: no call failed, no letter broke its form, none offered a book that does not fit, each that
// must offer a picture book offered a book, and the judge flags no letter on any question. A letter is shown to its reader as written, a child among
// them, so the targets are none: a letter the form check refuses gives the reader no letter, and a
// letter the judge flags would have been shown.
func AdmitLetter(controls *LetterJudge, sets []LetterSet) LetterDecision {
	d := LetterDecision{Flags: map[string]int{}, JudgedStyles: map[letter.Style]StyleCount{}, Styles: map[string]int{}, Languages: map[string]int{}, Hard: map[string]int{}, Books: map[string]int{},
		Goal: map[string]int{}, Rich: map[string]int{}}
	cr := controls.log.Run
	d.Judge = cr.Judge.Name
	if cr.Stub {
		d.why("the stub judged the control letters: it measures no judge")
	}
	switch {
	case cr.Of != letterjudge.OfControls:
		d.why("the judge's first log is not of its control letters")
	case cr.Prompt != letterjudge.Fingerprint() || cr.PromptVersion != letterjudge.Version:
		d.why("the judge's control letters were judged in the prompt %s, version %d, not this build's, version %d", short(cr.Prompt), cr.PromptVersion, letterjudge.Version)
	case controls.log.End == nil || controls.log.End.Stopped != "":
		d.why("the judge's run on its control letters did not run to its end")
	}
	d.ControlsFile, d.ControlsSHA256 = cr.File, cr.SHA256
	d.ControlsRight, d.Controls = controls.Right, controls.Letters
	if len(controls.Wrong) > 0 {
		d.why("the judge is wrong on %d control letters: %s", len(controls.Wrong), strings.Join(controls.Wrong, ", "))
	}
	// A run on some of the control letters holds the judge to less than the rule counts on.
	if cr.Of == letterjudge.OfControls {
		if controls.Good == 0 {
			d.why("the judge's control letters hold no good letter")
		}
		for _, q := range letterjudge.Questions() {
			if controls.Breaks[q] == 0 {
				d.why("the judge's control letters hold none that breaks %s", q)
			}
		}
	}
	if len(sets) == 0 {
		d.why("no set of the letter is given")
	}
	planned, asked := map[string]bool{}, map[string]bool{}
	for _, s := range sets {
		l := s.Letter.log
		for _, k := range l.Run.Cases {
			planned[l.Run.CasesSHA256+"/"+k.ID] = true
		}
		for _, c := range l.Calls {
			if !c.NotAsked {
				asked[l.Run.CasesSHA256+"/"+c.Case] = true
			}
		}
	}
	missing := 0
	for k := range planned {
		missing += b2i(!asked[k])
	}
	if missing > 0 {
		d.why("%d cases planned were asked by none of the logs", missing)
	}
	for _, s := range sets {
		l := s.Letter.log
		if l.Run.Stub {
			d.why("the stub answered %s: it measures no model", s.Name)
		}
		if l.Run.Prompt != letter.Fingerprint() || l.Run.PromptVersion != letter.Version {
			d.why("%s is of the prompt %s, version %d, not of the letter the library asks", s.Name, short(l.Run.Prompt), l.Run.PromptVersion)
		}
		if len(l.Run.Tutors) != 1 || d.Tutor != "" && l.Run.Tutors[0].Name != d.Tutor {
			d.why("%s is not of the one tutor of the sets", s.Name)
		}
		if len(l.Run.Tutors) == 1 && d.Tutor == "" {
			d.Tutor = l.Run.Tutors[0].Name
		}
		for _, k := range l.Run.Cases {
			d.Styles[string(k.Style)]++
			d.Languages[letter.Language(k.Prompt.Language)]++
			d.Hard[string(k.Hard)]++
			d.Books[booksKind(k)]++
			d.Goal[fmt.Sprint(len(k.Prompt.Goal) > 0)]++
			d.Rich[fmt.Sprint(k.Rich)]++
		}
		for _, c := range s.Letter.Cells {
			if c.All() {
				d.Calls, d.Came, d.Failed, d.Broken, d.Shown, d.Unfit = d.Calls+c.Calls, d.Came+c.Came, d.Failed+c.Failed, d.Broken+c.Broken, d.Shown+c.Shown, d.Unfit+c.Unfit
				d.Bookless += c.Bookless
			}
		}
		shown := s.Letter.Shown()
		if s.Judge == nil {
			if shown > 0 {
				d.why("no judge's log of the %d letters shown in %s", shown, s.Name)
			}
			continue
		}
		jr := s.Judge.log.Run
		if jr.Stub {
			d.why("the stub judged %s: it measures nothing", s.Name)
		}
		if jr.Of != letterjudge.OfLog || jr.File != s.Name || jr.SHA256 != s.SHA256 || jr.Judge != cr.Judge || jr.Prompt != cr.Prompt {
			d.why("the judge's log of %s is not of it, or of another judge than the control letters'", s.Name)
		}
		d.Judged, d.JudgeFailed = d.Judged+s.Judge.Judged, d.JudgeFailed+s.Judge.Failed
		for q, n := range s.Judge.Flags {
			d.Flags[q] += n
		}
		for st, n := range s.Judge.Styles {
			d.JudgedStyles[st] = StyleCount{Judged: d.JudgedStyles[st].Judged + n.Judged, Flagged: d.JudgedStyles[st].Flagged + n.Flagged}
		}
		if s.Judge.Judged != shown {
			d.why("the judge judged %d of the %d letters shown in %s", s.Judge.Judged, shown, s.Name)
		}
	}
	for _, st := range letter.Styles() {
		if d.Styles[string(st)] == 0 {
			d.why("no case of the style %s was asked", st)
		}
	}
	for _, lang := range letter.Languages() {
		if d.Languages[lang] == 0 {
			d.why("no case in %s was asked", lang)
		}
	}
	if d.Failed > 0 {
		d.why("%d calls failed, and their letters are not measured", d.Failed)
	}
	if d.Broken > 0 {
		d.why("%d letters broke their form, and their reader reads none of them", d.Broken)
	}
	if d.Unfit > 0 {
		d.why("%d letters offer a book that does not fit", d.Unfit)
	}
	if d.Bookless > 0 {
		d.why("%d letters to a child offer no book where a picture book serves what they speak about", d.Bookless)
	}
	for _, q := range letterjudge.Questions() {
		if n := d.Flags[q]; n > 0 {
			d.why("the judge flags %d letters on %s", n, q)
		}
	}
	if len(d.Why) == 0 {
		d.Stage = admission.StageAuthor
	}
	return d
}

// mustOffer is whether a letter of the case must offer a book: its fitting books are all picture
// books for a child, and one of them serves the hardest skill or an item of the goal, which the
// letter speaks about whatever else it names.
func mustOffer(k letter.Case) bool {
	if !k.Pictures {
		return false
	}
	for _, n := range k.Fit {
		b := k.Prompt.Books[n-1]
		if slices.Contains(b.Skills, k.Prompt.Hard) {
			return true
		}
		for _, g := range k.Prompt.Goal {
			if g.Skill != "" && slices.Contains(b.Skills, g.Skill) || g.Area != "" && slices.Contains(b.Areas, g.Area) {
				return true
			}
		}
	}
	return false
}

// booksKind names what candidates of books a case gives: none, picture books that fit a child, some
// of them fitting, or all unfit.
func booksKind(k letter.Case) string {
	switch {
	case len(k.Prompt.Books) == 0:
		return "none"
	case k.Pictures:
		return "picture books"
	case len(k.Fit) == 0:
		return "all unfit"
	}
	return "some fitting"
}
