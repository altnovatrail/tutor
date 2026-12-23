package paperwords

import (
	"slices"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// ToldSex is the word by which a Russian text tells whether the learner it speaks to is a boy or a
// girl, or "" when it finds none: a verb of the past tense, a short adjective, «сам» or «сама» about
// the learner. The text is in the language by its tag, and in another than Russian it finds none; the
// statement is that of the tasks, whose people the text may speak of.
//
// A verb is the learner's when «ты» is the nearest subject in its clause, or when neither its clause
// nor its sentence has a subject and it is a verb of doing sums, such as «Верно сложил десятки». Of a
// person of the task, by name, by a pronoun or by a common noun, it is not. It reads no grammar but
// the endings: what it takes for the learner's by mistake costs another model's answer or a fallback
// text, and what it misses the eval's judge of the words reads.
func ToldSex(text, language, statement string) string {
	base, _, _ := strings.Cut(strings.ToLower(strings.ReplaceAll(language, "_", "-")), "-")
	if base != "ru" {
		return ""
	}
	people, seen := map[string]bool{}, map[string]bool{}
	for _, s := range sentencesOf(statement) {
		for _, c := range s {
			for _, w := range c {
				seen[w.plain] = true
				if w.capital {
					people[stem(w.plain)] = true
				}
			}
		}
	}
	for _, s := range sentencesOf(text) {
		// others is whether a clause of the sentence so far has a subject that is not the learner, and
		// no «ты» after it.
		others := false
		for _, c := range s {
			yours, theirs := subjects(c, people)
			for i, w := range c {
				// «С начала», «с самого начала» is the noun, and «с чего начала» the verb.
				if w.plain == "начала" && i > 0 && (c[i-1].plain == "самого" || slices.Contains(prepositions, c[i-1].plain)) {
					continue
				}
				switch {
				case len(yours) > 0:
					near := distance(yours, i)
					if len(theirs) > 0 && distance(theirs, i) < near {
						continue
					}
					if past(w) || (w.plain == "сам" || w.plain == "сама") || near <= 3 && slices.Contains(shortForms, w.plain) ||
						near <= 2 && i == len(c)-1 && (w.plain == "один" || w.plain == "одна") {
						return w.text
					}
				case (w.plain == "сам" || w.plain == "сама") && (i > 0 && asks(c[i-1]) || i+1 < len(c) && asks(c[i+1])):
					return w.text
				case !others && len(theirs) == 0 && sums[w.plain] && !slices.ContainsFunc(c, func(o word) bool { return len([]rune(o.plain)) > 3 && seen[o.plain] }):
					return w.text
				}
			}
			if len(yours) > 0 {
				others = false
			} else if len(theirs) > 0 {
				others = true
			}
		}
	}
	return ""
}

// word is a word of a text: as it stands, in lower case with «е» for «ё», whether it is written with
// a capital, and whether it is the first of its sentence.
type word struct {
	text, plain    string
	capital, first bool
}

// inserted are the words that stand between commas inside a clause and part nothing of it.
var inserted = strings.NewReplacer(", кажется,", " ", ", наверное,", " ", ", похоже,", " ", ", видимо,", " ", ", возможно,", " ",
	", конечно,", " ", ", пожалуй,", " ", ", значит,", " ", ", действительно,", " ", ", может быть,", " ")

// sentencesOf are the sentences of a text, each its clauses, the runs of words that no mark parts.
func sentencesOf(text string) [][][]word {
	text = inserted.Replace(norm.NFC.String(strings.ReplaceAll(norm.NFD.String(text), "\u0301", "")))
	var out [][][]word
	var sentence [][]word
	var clause []word
	var letters []rune
	first := true
	endWord := func() {
		if len(letters) > 0 {
			s := string(letters)
			clause = append(clause, word{text: s, plain: strings.ReplaceAll(strings.ToLower(s), "ё", "е"), capital: unicode.IsUpper(letters[0]), first: first})
			letters, first = nil, false
		}
	}
	endClause := func() {
		endWord()
		if len(clause) > 0 {
			sentence, clause = append(sentence, clause), nil
		}
	}
	for _, r := range text {
		switch {
		case unicode.IsLetter(r) || r == '-' && len(letters) > 0:
			letters = append(letters, r)
		case strings.ContainsRune(".!?…\n", r):
			endClause()
			if len(sentence) > 0 {
				out, sentence = append(out, sentence), nil
			}
			first = true
		case strings.ContainsRune(",;:()—–", r):
			endClause()
		default:
			endWord()
		}
	}
	endClause()
	if len(sentence) > 0 {
		out = append(out, sentence)
	}
	return out
}

// subjects are the places in a clause of «ты» and of the words that name another who may do what a
// verb of the clause says: a pronoun, a common noun of a person, and a name in the nominative by its
// ending, not after a preposition; the first word of a sentence is a name when the statement names it.
func subjects(c []word, people map[string]bool) (yours, theirs []int) {
	for i, w := range c {
		switch {
		case w.plain == "ты":
			yours = append(yours, i)
		case slices.Contains(persons, w.plain):
			theirs = append(theirs, i)
		case w.capital && (!w.first || people[stem(w.plain)]) && nominative(w.plain) && (i == 0 || !slices.Contains(prepositions, c[i-1].plain)):
			theirs = append(theirs, i)
		}
	}
	return yours, theirs
}

func distance(places []int, i int) int {
	least := len(places) + i + 1000
	for _, p := range places {
		least = min(least, max(p-i, i-p))
	}
	return least
}

// stem is a name without its last letter, which its cases change.
func stem(w string) string {
	r := []rune(w)
	if len(r) < 4 {
		return w
	}
	return string(r[:len(r)-1])
}

// nominative is whether a name may stand in the nominative of the singular by its ending.
func nominative(w string) bool {
	for _, end := range []string{"и", "ы", "е", "у", "ю", "ой", "ей", "ом", "ем"} {
		if strings.HasSuffix(w, end) && w != "сергей" && w != "андрей" && w != "матвей" && w != "алексей" && w != "тимофей" && w != "артем" {
			return false
		}
	}
	return true
}

// past is whether a word is a verb of the past tense of a boy or a girl by its ending. A name and a
// noun that ends so are none.
func past(w word) bool {
	if w.capital && !w.first || slices.Contains(nouns, w.plain) {
		return false
	}
	if slices.Contains(bare, w.plain) {
		return true
	}
	for _, end := range []string{"лась", "лся", "ла", "л"} {
		if head, ok := strings.CutSuffix(w.plain, end); ok {
			r := []rune(head)
			return len(r) > 1 && (strings.HasPrefix(end, "ла") || strings.ContainsRune("аеиоуыэюя", r[len(r)-1])) || w.plain == "был" || w.plain == "шел" || w.plain == "шла"
		}
	}
	return false
}

// asks is whether a word bids the learner do something or says what they do, by its ending: «найди»,
// «проверь», «подумай», «решишь».
func asks(w word) bool {
	r := []rune(w.plain)
	if len(r) < 4 {
		return false
	}
	for _, end := range []string{"й", "и", "ь", "йся", "ись", "шься"} {
		if strings.HasSuffix(w.plain, end) {
			return true
		}
	}
	return false
}

// The words the search knows, in lower case with «е» for «ё».
var (
	// bare are the verbs of the past tense of a boy that end in no «л».
	bare = []string{"перенес", "принес", "нес", "занес", "внес", "унес", "отнес", "вынес", "разнес", "смог", "помог", "мог", "ошибся", "стер", "запер", "сберег", "привык", "достиг", "исчез", "вырос", "привез", "увлекся", "сбился"}
	// shortForms are the short adjectives a hint may say of a learner.
	shortForms = []string{"прав", "права", "готов", "готова", "должен", "должна", "уверен", "уверена", "согласен", "согласна", "внимателен", "внимательна", "рад", "рада", "близок", "близка", "знаком", "знакома"}
	persons    = []string{"он", "она", "кто", "который", "которая", "никто", "мальчик", "девочка", "ученик", "ученица", "друг", "подруга", "брат", "сестра", "мама", "папа", "дедушка", "бабушка",
		"учитель", "учительница", "продавец", "автор", "герой", "героиня", "человек", "ребенок", "хозяин", "хозяйка", "покупатель", "повар", "садовник", "фермер", "рабочий", "мастер", "дядя", "тетя", "кот", "робот"}
	prepositions = []string{"у", "к", "с", "со", "от", "до", "для", "из", "на", "о", "об", "про", "без", "за", "под", "над", "в", "ко", "около", "после", "при", "между", "через"}
	// nouns are the words of other parts of speech that end as a verb of the past tense.
	nouns = []string{"сначала", "числа", "чисел", "правил", "правила", "начал", "стол", "стола", "угол", "угла", "узел", "узла", "пол", "пола", "мел", "мела", "зал", "зала", "бал", "бала", "вал", "вала",
		"отдел", "отдела", "раздел", "раздела", "предел", "предела", "интервал", "интервала", "материал", "материала", "канал", "канала", "журнал", "журнала", "пенал", "пенала", "овал", "овала", "футбол", "футбола",
		"металл", "металла", "вокзал", "вокзала", "сигнал", "сигнала", "финал", "финала", "бокал", "бокала", "школа", "школ", "сила", "сил", "дела", "дел", "тела", "тел", "стрела", "стрел", "скала", "скал", "шкала", "шкал",
		"формула", "формул", "пчела", "пчел", "игла", "игл", "кресла", "кресел", "масла", "стекла", "стекол", "села", "сел", "кукла", "кукол", "акула", "акул", "свекла", "свекол", "юла", "мал", "мала", "цел", "цела", "бел", "бела",
		"мила", "мил", "котел", "орел", "осел", "козел", "чехол", "дятел", "павел", "михаил", "кирилл", "даниил", "алла", "элла", "камилла"}
	// sums are the verbs of doing sums, of a boy and of a girl.
	sums = func() map[string]bool {
		out := map[string]bool{}
		for _, s := range strings.Fields("сложи складыва прибави прибавля отня отнима вычита умножи умножа раздели дели подели посчита сосчита счита реши реша выбра записа написа забы получи поня прочита провери проверя сдела дела " +
			"ответи замети пропусти перепута нарисова разложи замени округли сравни использова состави постави обозначи выполни перечита") {
			out[s+"л"], out[s+"ла"] = true, true
		}
		for _, s := range strings.Fields("вычел вычла нашел нашла перенес перенесла учел учла ошибся ошиблась смог смогла начал начала справился справилась запутался запуталась прочел прочла разобрался разобралась постарался постаралась") {
			out[s] = true
		}
		return out
	}()
)
