package tutor

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/altnovatrail/tutor/internal/letter"
	"github.com/altnovatrail/tutor/provider"
	"github.com/altnovatrail/tutor/words"
)

// LetterRequest is a call of the portrait's letter: three paragraphs on a learner's last 28 days,
// which the learner reads at any age and the adult of a child's account too, from aggregates alone,
// as WritePortraitLetter of spec's contract asks them. It holds no work of the learner, no
// pseudonym, no identifier of the learner, the profile or the account and nothing of the adult.
//   - Window are the indicators of the 28 days, and Previous those of the 28 days before them, nil
//     when the profile was created within the window;
//   - Skills are the skills the letter may name, each with its state, its counts of the 28 days and
//     the traps seen in them: those with answers in the window, those due for review, those of the
//     goal and those the books serve. Hard is the hardest of them by api's count, with its traps,
//     or empty when none stands out;
//   - Areas are the areas the letter may name, each with its words in the letter's language, else
//     English; a skill's area and the goal's and the books' areas are among them;
//   - Goal is the goal for the tutor, in its order, at most three items;
//   - Books are the books the letter may offer, at most twelve, of the reading lists of the
//     profile's modules, which serve skills or areas of the request;
//   - Language is the letter's language, by its tag: English or Russian; Style only what of the
//     presentation style changes the words.
type LetterRequest struct {
	Route    Route
	Window   LetterCounts
	Previous *LetterCounts
	Skills   []LetterSkill
	Hard     string
	Areas    []LetterArea
	Goal     []LetterGoal
	Books    []BookCandidate
	Language string
	Style    string
}

// LetterCounts are the indicators of a period, as IndicatorCounts of the contract counts them: the
// skills mastered at its end and of them those due for review, the tasks answered — the attempts
// answered_attempts counts —, of them those right at the first try and those that needed a hint,
// and the days and the minutes of practice.
type LetterCounts struct {
	Mastered, DueForReview        int
	Answered, FirstTry, Hinted    int
	PracticeDays, PracticeMinutes int
}

// SkillState is the state of a skill at the end of the window, as the cognitive map shows it.
type SkillState = letter.State

// The states of a skill of a letter: mastered, mastered with its review due, and with answers but
// not mastered.
const (
	SkillMastered = letter.Mastered
	SkillDue      = letter.Due
	SkillLearning = letter.Learning
)

// LetterSkill is a skill a letter may name: its full ID; its title from the skill graph of its
// module's current version, which the letter writes for its name; its area's code, or empty; its
// state; whether it was mastered within the window; the attempts of its tasks the window's
// Answered counts, with those right at the first try and those that needed a hint; and the traps
// seen in them.
type LetterSkill struct {
	ID, Title, Area            string
	State                      SkillState
	MasteredInWindow           bool
	Answered, FirstTry, Hinted int
	Traps                      []LetterTrap
}

// LetterTrap is a trap of a skill, with its description and advice from its module's trap catalog,
// and how many attempts of the window it was found in.
type LetterTrap struct {
	Description, Advice string
	Seen                int
}

// LetterArea is an area a letter may name: its code of the closed list of areas, and its words in
// the letter's language, else English, which the letter writes for its name.
type LetterArea struct{ Code, Words string }

// LetterGoal is an item of the goal for the tutor: the full ID of a skill or the code of an area,
// the other empty.
type LetterGoal struct{ Skill, Area string }

// BookCandidate is a book a letter may offer: the ID of the module whose reading list holds it, its
// title and author as the list writes them, what it helps with, its helps, and the full IDs of the
// skills and the codes of the areas of the request it serves, at least one.
type BookCandidate struct {
	Module, Title, Author, Helps string
	Skills, Areas                []string
}

// LetterAnswer is what the call of the letter gives, when Outcome is Answered: the three paragraphs
// in order — what goes best, where it is hard, one piece of advice —, each of pieces, as the
// contract's LetterParagraph; the books it offers, none to three; and the hardest skill, which the
// second paragraph names, the request's Hard. A letter that breaks its form is Failed, with no
// paragraphs.
type LetterAnswer struct {
	Paragraphs [][]LetterPiece
	Books      []LetterBook
	HardSkill  string
	Outcome    Outcome
}

// LetterPiece is a piece of a paragraph, as the contract's LetterPiece: words, or the name of a skill,
// by its full ID, or of an area, by its code, with Text its title or words of the request.
type LetterPiece struct{ Text, Skill, Area string }

// LetterBook is a book the letter offers, as the contract's LetterBook: of the request's candidates,
// with why, one line in the letter's language.
type LetterBook struct{ Module, Title, Author, Why string }

// prompt is the request as its prompt takes it.
func (r LetterRequest) prompt() letter.Prompt {
	p := letter.Prompt{Window: letter.Counts(r.Window), Hard: r.Hard, Language: r.Language, Style: r.Style}
	if r.Previous != nil {
		c := letter.Counts(*r.Previous)
		p.Previous = &c
	}
	for _, s := range r.Skills {
		ls := letter.Skill{ID: s.ID, Title: s.Title, Area: s.Area, State: s.State, MasteredInWindow: s.MasteredInWindow, Answered: s.Answered, FirstTry: s.FirstTry, Hinted: s.Hinted}
		for _, t := range s.Traps {
			ls.Traps = append(ls.Traps, letter.Trap(t))
		}
		p.Skills = append(p.Skills, ls)
	}
	for _, a := range r.Areas {
		p.Areas = append(p.Areas, letter.Area(a))
	}
	for _, g := range r.Goal {
		p.Goal = append(p.Goal, letter.Goal(g))
	}
	for _, b := range r.Books {
		p.Books = append(p.Books, letter.Book(b))
	}
	return p
}

// LetterLanguages are the languages a letter is written in, by their tags: those whose words its
// form knows. A request in another fails before any call.
func LetterLanguages() []string { return letter.Languages() }

// Check is why the call of the letter would refuse the request before any call, nil when it would
// not: no style, a language not of LetterLanguages, no skill, more than twelve candidates, a name or
// a book empty or given twice, a hardest skill, an item of the goal or what a book serves that is
// not of the request, a count below zero, or a text over the bound of the library, which Fitted
// brings under it. api asks it before it reserves the quota of a call.
func (r LetterRequest) Check() error {
	_, err := r.request()
	return err
}

// Fitted is r within the bound of the library's text, with as much of it as fits: r itself when it
// fits, or when Check refuses it for another reason. It drops, each from the end, as api orders them
// by weight, and only while the text is over the bound: the books beyond the MaxBooks a letter
// offers; the traps of a skill beyond its first; the skills but the first, the hardest and those of
// the goal, those of an area of the goal last, with what the books serve of them; the other books;
// the other traps. The counts, the areas, the goal and the instructions stay whole; r is not
// changed.
func (r LetterRequest) Fitted() LetterRequest {
	if !r.over() {
		return r
	}
	f := r
	f.Skills = make([]LetterSkill, len(r.Skills))
	for i, s := range r.Skills {
		s.Traps = slices.Clone(s.Traps)
		f.Skills[i] = s
	}
	f.Books = make([]BookCandidate, len(r.Books))
	for i, b := range r.Books {
		b.Skills = slices.Clone(b.Skills)
		f.Books[i] = b
	}
	for _, drop := range []func() bool{
		func() bool { return f.dropBook(letter.MaxBooks) },
		func() bool { return f.dropTrap(1) },
		f.dropSkill,
		func() bool { return f.dropBook(0) },
		func() bool { return f.dropTrap(0) },
	} {
		for f.over() && drop() {
		}
	}
	return f
}

// over is whether the text of r is over the bound of the library while Check refuses it for nothing
// else.
func (r LetterRequest) over() bool {
	req, err := letter.RequestOf(r.prompt())
	return err == nil && checkText(req) != nil
}

// dropBook drops the last book while more than keep stand, and says whether it did.
func (r *LetterRequest) dropBook(keep int) bool {
	if len(r.Books) <= keep {
		return false
	}
	r.Books = r.Books[:len(r.Books)-1]
	return true
}

// dropTrap drops the last trap of the last skill with more than keep, and says whether it did.
func (r *LetterRequest) dropTrap(keep int) bool {
	for i := len(r.Skills) - 1; i >= 0; i-- {
		if traps := r.Skills[i].Traps; len(traps) > keep {
			r.Skills[i].Traps = traps[:len(traps)-1]
			return true
		}
	}
	return false
}

// dropSkill drops a skill, and it from what the books serve, a book left serving nothing with it,
// and says whether it did: the last of those that are neither the first, the hardest nor of the
// goal, of an area the goal does not name before one of an area it names.
func (r *LetterRequest) dropSkill() bool {
	ofGoal := func(match func(LetterGoal) bool) bool { return slices.ContainsFunc(r.Goal, match) }
	at := -1
	for i := len(r.Skills) - 1; i > 0; i-- {
		s := r.Skills[i]
		if s.ID == r.Hard || ofGoal(func(g LetterGoal) bool { return g.Skill == s.ID }) {
			continue
		}
		if s.Area == "" || !ofGoal(func(g LetterGoal) bool { return g.Area == s.Area }) {
			at = i
			break
		}
		if at < 0 {
			at = i
		}
	}
	if at < 0 {
		return false
	}
	id := r.Skills[at].ID
	r.Skills = slices.Delete(r.Skills, at, at+1)
	for j := range r.Books {
		r.Books[j].Skills = slices.DeleteFunc(r.Books[j].Skills, func(s string) bool { return s == id })
	}
	r.Books = slices.DeleteFunc(r.Books, func(b BookCandidate) bool { return len(b.Skills)+len(b.Areas) == 0 })
	return true
}

// request is the request of the model the letter asks, or why it would refuse it before any call.
func (r LetterRequest) request() (provider.Request, error) {
	req, err := letter.RequestOf(r.prompt())
	if err != nil {
		return provider.Request{}, fmt.Errorf("tutor: %w", err)
	}
	req.MaxOutputTokens = wordsMaxOutput
	return req, checkText(req)
}

// WriteLetter asks the admitted model of the portrait's letter (CallLetter) for it, and checks its
// form (letter.Check). A request Check refuses fails before any call; an answer off the schema and a
// letter that breaks its form fail the call, with what it took, and give no letter: api keeps the
// last one.
func (t *Tutor) WriteLetter(ctx context.Context, r LetterRequest) LetterAnswer {
	req, err := r.request()
	if err != nil {
		return LetterAnswer{Outcome: Outcome{Kind: Failed, Err: err}}
	}
	p := r.prompt()
	calls, a, refused := t.prepare(CallLetter, r.Route)
	if refused != nil {
		return LetterAnswer{Outcome: *refused}
	}
	resps, out := ask(ctx, a, calls, []provider.Request{req}, kinds[CallLetter].maxIn)
	if out.Kind != Answered {
		return LetterAnswer{Outcome: out}
	}
	ans, err := letter.Read(resps[0].JSON)
	if err == nil {
		var l letter.Letter
		var breaches []string
		if l, breaches = letter.Check(ans, p); len(breaches) == 0 {
			return LetterAnswer{Paragraphs: piecesOf(l, r.Language), Books: booksOf(l, r.Language), HardSkill: l.Hard, Outcome: out}
		}
		err = errors.New("letter: the letter breaks its form: " + strings.Join(breaches, "; "))
	}
	out.Kind, out.Err = Failed, fmt.Errorf("tutor: %s: %w", calls[0].model.Name(), err)
	return LetterAnswer{Outcome: out}
}

// piecesOf are the paragraphs of a letter in a language as the answer gives them: the model's words
// with their decimals as the language writes them (words.DecimalComma), and a name as it is.
func piecesOf(l letter.Letter, language string) [][]LetterPiece {
	out := make([][]LetterPiece, 0, len(l.Paragraphs))
	for _, para := range l.Paragraphs {
		ps := make([]LetterPiece, 0, len(para))
		for _, n := range para {
			if n.Skill == "" && n.Area == "" {
				n.Text = words.DecimalComma(n.Text, language)
			}
			ps = append(ps, LetterPiece(n))
		}
		out = append(out, ps)
	}
	return out
}

// booksOf are the books a letter in a language offers as the answer gives them.
func booksOf(l letter.Letter, language string) []LetterBook {
	var out []LetterBook
	for _, o := range l.Books {
		out = append(out, LetterBook{Module: o.Book.Module, Title: o.Book.Title, Author: o.Book.Author, Why: words.DecimalComma(o.Why, language)})
	}
	return out
}
