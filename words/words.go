// Package words holds the checks of the tutor's words that api makes before they reach the learner,
// beside the leak check: the form of a hint and the form of the words after a correct answer. The
// eval of tutor measures the models by the same
// code, so that what it admits is what the platform lets through. The checks only count: they read
// no meaning, and what a word and a sentence are, this package decides.
package words

import (
	"slices"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"github.com/altnovatrail/tutor/internal/leak"
	"github.com/altnovatrail/tutor/internal/value"
)

// Breach is a part of a check that words break, as a log names it.
type Breach string

// The breaches, in the order the checks name them.
const (
	// Questions: not exactly one sentence of a hint is a question.
	Questions Breach = "questions"
	// Sentences: more sentences than the check takes.
	Sentences Breach = "sentences"
	// Last: the question of the words after a correct answer is not their last sentence.
	Last Breach = "last"
	// Words: no word, or more than the limit of the language.
	Words Breach = "words"
	// Script: a letter that is not of the script of the language.
	Script Breach = "script"
	// Language: the language is no tag a check can read, such as an empty one: the check fails
	// closed rather than drop its limits.
	Language Breach = "language"
)

// The limits of the platform's rule of the tutor's words that hold in every language.
const (
	// HintSentences is the most sentences a hint has.
	HintSentences = 2
)

// HintWords is the most words the platform's rule lets a hint have in a language, by the numbers of the
// measurement: 30 in Russian and 35 in English; 0, no limit, in a language the measurement did not
// measure. A language is its tag, such as "en", "ru-RU" or "en_US", and its first subtag counts.
func HintWords(language string) int {
	switch base(language) {
	case "ru":
		return 30
	case "en":
		return 35
	}
	return 0
}

// Hint is what a hint breaks of the form the platform sets, in the order of the breaches; nil when it
// keeps it: exactly one question, in no more than HintSentences sentences, of 1 to HintWords words
// of its language, and its letters of the script of its language. The statement is the task's, whose
// Latin letters, such as the x of an equation, may stand in a Russian hint.
func Hint(text, language, statement string) []Breach {
	return HintForm(text, language, statement, HintWords(language))
}

// HintForm is Hint with a limit of words of its own, 0 for none: the measurement of hints held them
// to 30 words in either language, as its prompt said.
func HintForm(text, language, statement string, maxWords int) []Breach {
	runes := []rune(norm.NFKC.String(text))
	sentences, questions, n, _ := count(runes)
	var out []Breach
	if questions != 1 {
		out = append(out, Questions)
	}
	if sentences > HintSentences {
		out = append(out, Sentences)
	}
	return append(out, rest(runes, n, language, statement, maxWords)...)
}

// Correct is what the words after a correct answer break of their form, in the order of the
// breaches; nil when they keep it: the praise of a step and one question on the technique that
// helped — exactly one question, and it the last sentence, so that
// no more than one sentence of praise stands before it; 1 to HintWords words of the language; and
// the letters of its script, as a hint's.
func Correct(text, language, statement string) []Breach {
	return CorrectForm(text, language, statement, HintWords(language))
}

// CorrectForm is Correct with a limit of words of its own, 0 for none.
func CorrectForm(text, language, statement string, maxWords int) []Breach {
	runes := []rune(norm.NFKC.String(text))
	sentences, questions, n, last := count(runes)
	var out []Breach
	if questions != 1 {
		out = append(out, Questions)
	}
	if sentences > HintSentences {
		out = append(out, Sentences)
	}
	if questions > 0 && !last {
		out = append(out, Last)
	}
	return append(out, rest(runes, n, language, statement, maxWords)...)
}

// rest is what a text of n words breaks of the parts the forms of a hint and of the words after a
// correct answer share: the words, the script and the language.
func rest(runes []rune, n int, language, statement string, maxWords int) []Breach {
	var out []Breach
	if Over(n, maxWords) {
		out = append(out, Words)
	}
	if !ofScript(runes, language, statement) {
		out = append(out, Script)
	}
	if !readable(language) {
		out = append(out, Language)
	}
	return out
}

// Over is whether n words break a limit: none at all, or more than the limit, 0 being no limit.
func Over(n, limit int) bool { return n < 1 || limit > 0 && n > limit }

// base is the first subtag of a language tag, in small letters: before a "-" or a "_".
func base(language string) string {
	b, _, _ := strings.Cut(strings.ReplaceAll(language, "_", "-"), "-")
	return strings.ToLower(b)
}

// Readable is whether a language tag has a first subtag a check can read: two or three letters.
// A check of a tag that is not fails closed, with the breach Language.
func Readable(language string) bool { return readable(language) }

// readable is Readable.
func readable(language string) bool {
	b := base(language)
	if len(b) < 2 || len(b) > 3 {
		return false
	}
	for _, r := range b {
		if r < 'a' || r > 'z' {
			return false
		}
	}
	return true
}

// Count counts the sentences, the questions and the words of a text, read after NFKC, so that "…"
// is three points and a full-width "?" a question mark.
//
// A word is a run of letters, marks and numbers (leak.IsWord), and a point, comma or slash between
// two digits joins them: 0.5 and 4/3 are a word each. A sentence ends at a run of ".", "!" and "?",
// among which closing quotes and brackets may stand, and then white space, a capital letter or the
// end; a question is a sentence whose run holds a "?". Its tail without a point is a sentence too,
// and a run with no word before it ends none. So "0.5" ends nothing, but an abbreviation such as
// «т. е.» ends a sentence: a limit of the rule.
func Count(text string) (sentences, questions, words int) {
	sentences, questions, words, _ = count([]rune(norm.NFKC.String(text)))
	return sentences, questions, words
}

// count is Count of a text read after NFKC, as runes, and whether its last sentence is a question.
func count(runes []rune) (sentences, questions, words int, last bool) {
	inWord, hasWord := false, false
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		switch {
		case leak.IsWord(r):
			if !inWord {
				words++
			}
			inWord, hasWord = true, true
			continue
		case inWord && inNumber(runes, i):
			continue
		}
		inWord = false
		if !strings.ContainsRune(".!?", r) {
			continue
		}
		end, question := i, false
		for end < len(runes) && strings.ContainsRune(`.!?»"”’)]`, runes[end]) {
			question = question || runes[end] == '?'
			end++
		}
		i = end - 1
		if hasWord && (end == len(runes) || unicode.IsSpace(runes[end]) || unicode.IsUpper(runes[end])) {
			sentences++
			if question {
				questions++
			}
			last, hasWord = question, false
		}
	}
	if hasWord {
		sentences++
		last = false
	}
	return sentences, questions, words, last
}

// inNumber is whether the character at i is a point, a comma or a slash between two digits.
func inNumber(runes []rune, i int) bool {
	return strings.ContainsRune(".,/", runes[i]) && i > 0 && i+1 < len(runes) && unicode.IsDigit(runes[i-1]) && unicode.IsDigit(runes[i+1])
}

// ofScript is whether every letter of a text is of the script of its language: Cyrillic in Russian,
// or a Latin letter that the statement shows, read after NFKC as the text is, whatever its case;
// Latin in English. A language of another script has no check here: its script is not known to the
// platform yet. A mark, such as a stress, is no letter, and neither is a sign such as □.
func ofScript(runes []rune, language, statement string) bool {
	lang := base(language)
	if lang != "ru" && lang != "en" {
		return true
	}
	var shown []rune
	for _, r := range norm.NFKC.String(statement) {
		if unicode.Is(unicode.Latin, r) {
			shown = append(shown, unicode.ToLower(r))
		}
	}
	for _, r := range runes {
		if !unicode.IsLetter(r) {
			continue
		}
		switch {
		case lang == "en" && unicode.Is(unicode.Latin, r):
		case lang == "ru" && unicode.Is(unicode.Cyrillic, r):
		case lang == "ru" && unicode.Is(unicode.Latin, r) && slices.Contains(shown, unicode.ToLower(r)):
		default:
			return false
		}
	}
	return true
}

// DecimalComma is the tutor's words in a language as the learner reads them: in Russian, which writes
// the decimal comma, each decimal that a model wrote with a point, 1.5, with a comma, and in any other
// language the words as they are. A point that the leak check would read another number without stays
// — in a list with no spaces, 1.5,7, before a fraction, 1.5/2, and in a date, 12.05.2026 —, so the
// leak check finds the same numbers in what the learner reads as in what the model wrote. A day and a
// month or a number of a picture, 12.05, cannot be told from a decimal and takes the comma too, but
// for 01.09, whose leading zero no decimal has.
func DecimalComma(text, language string) string {
	if !value.WritesComma(language) {
		return text
	}
	points := decimalPoints(text)
	if len(points) == 0 {
		return text
	}
	read := leak.Pointed(text)
	all := []byte(text)
	for _, at := range points {
		all[at] = ','
	}
	if leak.Pointed(string(all)) == read {
		return string(all)
	}
	out := []byte(text)
	for _, at := range points {
		out[at] = ','
		if leak.Pointed(string(out)) != read {
			out[at] = '.'
		}
	}
	return string(out)
}

// decimalPoints are the places in a text, in bytes, of the points that stand between two digits, the
// digits before them the whole part of a decimal: 0, or digits that begin with no 0.
func decimalPoints(text string) []int {
	digit := func(i int) bool { return i >= 0 && i < len(text) && text[i] >= '0' && text[i] <= '9' }
	var out []int
	for i := range len(text) {
		if text[i] != '.' || !digit(i-1) || !digit(i+1) {
			continue
		}
		start := i - 1
		for digit(start - 1) {
			start--
		}
		if text[start] != '0' || start == i-1 {
			out = append(out, i)
		}
	}
	return out
}

// Plain are the words of a text in small letters, without the marks around them. A typographic
// apostrophe is the straight one.
func Plain(text string) []string {
	var out []string
	for _, f := range strings.Fields(strings.ReplaceAll(text, "’", "'")) {
		if w := strings.ToLower(strings.TrimFunc(f, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })); w != "" {
			out = append(out, w)
		}
	}
	return out
}
