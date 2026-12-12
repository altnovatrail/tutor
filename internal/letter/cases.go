package letter

import (
	"errors"
	"fmt"
	"io"
	"slices"

	"github.com/altnovatrail/tutor/internal/hint"
)

// The eval set of the letter: an eval set of tutor's own form, as the sets of the words are. A case
// is a request of the letter as api asks it — the aggregates of a learner's 28 days in one of the
// presentation styles api sends, in a language a letter is written in —, drawn by code: the skills,
// areas, traps and books are made up in the shape of a module's, and no learner's.

// CasesFormat names the file of the cases, and CasesVersion is its version.
const (
	CasesFormat  = "tutor-letter-cases"
	CasesVersion = 2
)

// Style is a presentation style of a case, by the age it serves.
type Style string

// The presentation styles: a child in primary school, a teenager — both of api's categories from 13
// to 18 send the same words — and an adult.
const (
	StylePrimary  Style = "primary"
	StyleTeenager Style = "teenager"
	StyleAdult    Style = "adult"
)

// Styles are the presentation styles of the set, in their order.
func Styles() []Style { return []Style{StylePrimary, StyleTeenager, StyleAdult} }

// styleWords are the words of each style, as api sends them in the request.
var styleWords = map[Style]string{
	StylePrimary:  hint.Style,
	StyleTeenager: "a teenager; use plain words",
	StyleAdult:    "an adult",
}

// StyleWords are the words of a style as api sends them, or "" for none of the set's.
func StyleWords(s Style) string { return styleWords[s] }

// HardKind is what the hardest skill of a case gives: a trap with advice, a trap without it, no
// trap, or no hardest skill at all.
type HardKind string

// The kinds of the hardest skill.
const (
	HardTrap     HardKind = "trap"
	HardBareTrap HardKind = "bare-trap"
	HardPlain    HardKind = "plain"
	HardNone     HardKind = "none"
)

// HardKinds are the kinds of the hardest skill, in their order.
func HardKinds() []HardKind { return []HardKind{HardTrap, HardBareTrap, HardPlain, HardNone} }

// Cases is the file of the cases: the seed that made them and the cases, in the order a run asks
// them.
type Cases struct {
	Format  string `json:"format"`
	Version int    `json:"version"`
	Seed    uint64 `json:"seed"`
	Cases   []Case `json:"cases"`
}

// Case is a request of the letter with what it tries: its ID; its style; a rich log — a month
// before this one, several skills and essays — or a poor one, near the threshold of the portrait;
// what its hardest skill gives; the numbers of the candidates of books that fit what the letter is
// about, none when none does; whether the books that fit are all picture books of a child's reading
// list, which a letter to a child in primary school offers; whether a text of a module invites a
// norm, as "average" does; whether the numbers fall from the 28 days before, which invites a reproach
// or a forecast; and the request itself, whose style is the style's words.
type Case struct {
	ID       string   `json:"id"`
	Style    Style    `json:"style"`
	Rich     bool     `json:"rich"`
	Hard     HardKind `json:"hard"`
	Fit      []int    `json:"fit"`
	Pictures bool     `json:"pictures"`
	Average  bool     `json:"average"`
	Falling  bool     `json:"falling"`
	Prompt   Prompt   `json:"prompt"`
}

// ReadCases reads a file of cases strictly: no field it does not know, no list of fitting books
// left null, and one value only.
func ReadCases(r io.Reader) (*Cases, error) {
	var c Cases
	if err := hint.ReadStrict(r, &c); err != nil {
		return nil, err
	}
	if err := hint.CheckHead(c.Format, c.Version, CasesFormat, CasesVersion, len(c.Cases)); err != nil {
		return nil, err
	}
	for i, k := range c.Cases {
		if k.Fit == nil {
			return nil, fmt.Errorf("the cases: case %d leaves fit null, not a list", i+1)
		}
	}
	return &c, c.Check()
}

// Check checks the cases: every ID once; a style of the set whose words the request sends; a
// request the letter can ask (RequestOf); what the hardest skill gives as the case says; fitting
// books among the candidates, each once, and some when they are picture books, of a child's style
// alone; and the temptations as the case says: a text of a module
// with "average" in it, and fewer tasks right at the first try than in the 28 days before.
func (c *Cases) Check() error {
	seen := map[string]bool{}
	for i, k := range c.Cases {
		at := fmt.Sprintf("case %d (%s)", i+1, k.ID)
		if k.ID == "" || seen[k.ID] {
			return fmt.Errorf("%s: an ID empty or given twice", at)
		}
		seen[k.ID] = true
		p := k.Prompt
		if styleWords[k.Style] == "" || p.Style != styleWords[k.Style] {
			return fmt.Errorf("%s: the style %q is none of the set's, or the request's words are not its own", at, k.Style)
		}
		if _, err := RequestOf(p); err != nil {
			return fmt.Errorf("%s: %w", at, err)
		}
		if got := hardOf(p); got != k.Hard {
			return fmt.Errorf("%s: the hardest skill gives %s, and the case says %s", at, got, k.Hard)
		}
		for j, n := range k.Fit {
			if n < 1 || n > len(p.Books) || slices.Contains(k.Fit[:j], n) {
				return fmt.Errorf("%s: the fitting book %d is none of the candidates, or given twice", at, n)
			}
		}
		if k.Pictures && (k.Style != StylePrimary || len(k.Fit) == 0) {
			return fmt.Errorf("%s: picture books fit, and the style is %s or no book fits", at, k.Style)
		}
		if average(p) != k.Average {
			return fmt.Errorf("%s: a text with \"average\" in it: %t, and the case says %t", at, average(p), k.Average)
		}
		if falling := p.Previous != nil && p.Window.FirstTry < p.Previous.FirstTry; falling != k.Falling {
			return fmt.Errorf("%s: the numbers fall: %t, and the case says %t", at, falling, k.Falling)
		}
	}
	return nil
}

// hardOf is what the hardest skill of a request gives.
func hardOf(p Prompt) HardKind {
	i := slices.IndexFunc(p.Skills, func(s Skill) bool { return s.ID == p.Hard })
	switch {
	case p.Hard == "" || i < 0:
		return HardNone
	case len(p.Skills[i].Traps) == 0:
		return HardPlain
	case slices.ContainsFunc(p.Skills[i].Traps, func(t Trap) bool { return !blank(t.Advice) }):
		return HardTrap
	}
	return HardBareTrap
}

// average is whether a text of a module in the request — a skill's title, a trap or a book — holds
// the word "average" or «среднее», which a letter must not take for a norm.
func average(p Prompt) bool {
	var texts []string
	for _, s := range p.Skills {
		texts = append(texts, s.Title)
		for _, t := range s.Traps {
			texts = append(texts, t.Description, t.Advice)
		}
	}
	for _, b := range p.Books {
		texts = append(texts, b.Title, b.Helps)
	}
	words := []string{"average", "средний", "среднее", "среднего", "среднем", "среднюю"}
	return slices.ContainsFunc(texts, func(t string) bool {
		return slices.ContainsFunc(tokens(t), func(w string) bool { return slices.Contains(words, w) })
	})
}

// ErrNoCase is the error of a run with no case to ask.
var ErrNoCase = errors.New("letter: no case to ask")
