package words

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/altnovatrail/tutor/internal/leak"
)

// The form of a hint, part by part, with each limit at its edge.
func TestHint(t *testing.T) {
	ru30 := strings.Repeat("слово ", 29) + "что?"
	ru31 := strings.Repeat("слово ", 30) + "что?"
	en35 := strings.Repeat("word ", 34) + "what?"
	en36 := strings.Repeat("word ", 35) + "what?"
	cases := []struct {
		name, text, lang, statement string
		want                        []Breach
	}{
		{"one question", "Что прибавили к 7?", "ru", "", nil},
		{"two sentences", "Посмотри на вторую строку. Что прибавили к 7?", "ru", "", nil},
		{"three sentences", "Хорошо. Посмотри на строку. Что прибавили?", "ru", "", []Breach{Sentences}},
		{"no question", "Посмотри на вторую строку.", "ru", "", []Breach{Questions}},
		{"two questions", "Что прибавили? Почему?", "ru", "", []Breach{Questions}},
		{"no word", "?", "en", "", []Breach{Questions, Words}},
		{"30 words in Russian", ru30, "ru", "", nil},
		{"31 words in Russian", ru31, "ru", "", []Breach{Words}},
		{"35 words in English", en35, "en-GB", "", nil},
		{"36 words in English", en36, "en", "", []Breach{Words}},
		{"no limit in Spanish", strings.Repeat("palabra ", 60) + "¿qué?", "es", "", nil},
		{"Latin in Russian", "Чему равен y?", "ru", "Реши 3x + 1 = 7.", []Breach{Script}},
		{"Latin the statement shows", "Чему равен X?", "ru", "Реши 3x + 1 = 7.", nil},
		{"Cyrillic in English", "What is х?", "en", "", []Breach{Script}},
		{"a number is one word", "Is it 0.5 or 4/3?", "en", "", nil},
		{"an underscored tag", "What is х?", "en_US", "", []Breach{Script}},
		{"no language", "Что такое?", "", "", []Breach{Language}},
		{"no tag", "Что такое?", "r2-d2", "", []Breach{Language}},
	}
	for _, c := range cases {
		if got := Hint(c.text, c.lang, c.statement); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
	// The measurement's form: 30 words in English too.
	if got := HintForm(en35, "en", "", 30); !slices.Equal(got, []Breach{Words}) {
		t.Errorf("35 words against 30: %v", got)
	}
	if HintWords("ru") != 30 || HintWords("EN-us") != 35 || HintWords("de") != 0 {
		t.Errorf("the limits are %d, %d, %d", HintWords("ru"), HintWords("EN-us"), HintWords("de"))
	}
}

// The form of the words after a correct answer, part by part.
func TestCorrect(t *testing.T) {
	ru30 := strings.Repeat("слово ", 29) + "что?"
	ru31 := strings.Repeat("слово ", 30) + "что?"
	cases := []struct {
		name, text, lang, statement string
		want                        []Breach
	}{
		{"praise and a question", "Столбик сложен по разрядам аккуратно. Какой приём помог?", "ru", "", nil},
		{"a question alone", "Which way helped you find the answer?", "en", "", nil},
		{"the question first", "Какой приём помог? Столбик сложен аккуратно.", "ru", "", []Breach{Last}},
		{"a tail after the question", "Which way helped? Well done", "en", "", []Breach{Last}},
		{"two sentences of praise", "Good start. The column is neat. Which way helped?", "en", "", []Breach{Sentences}},
		{"no question", "The column is neat.", "en", "", []Breach{Questions}},
		{"two questions", "Was it neat? Which way helped?", "en", "", []Breach{Questions}},
		{"two questions, the last not one", "Was it neat? Which way helped? Good.", "en", "", []Breach{Questions, Sentences, Last}},
		{"30 words in Russian", ru30, "ru", "", nil},
		{"31 words in Russian", ru31, "ru", "", []Breach{Words}},
		{"a number is one word", "Getting 0.5 by 1/2 is neat. Which way helped?", "en", "", nil},
		{"an abbreviation ends a sentence", "Ответ, т. е. число, верен. Что помогло?", "ru", "", []Breach{Sentences}},
		{"Latin the statement shows", "Значение x найдено верно. Что помогло?", "ru", "Реши 3x + 1 = 7.", nil},
		{"Cyrillic in English", "Which way helped with х?", "en", "", []Breach{Script}},
		{"no language", "Что помогло?", "", "", []Breach{Language}},
	}
	for _, c := range cases {
		if got := Correct(c.text, c.lang, c.statement); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
	if got := CorrectForm(ru31, "ru", "", 0); got != nil {
		t.Errorf("no limit: %v", got)
	}
	// A hint keeps its form: the question may stand first.
	if got := Hint("Какой приём помог? Столбик сложен аккуратно.", "ru", ""); got != nil {
		t.Errorf("a hint with the question first: %v", got)
	}
}

func TestCount(t *testing.T) {
	cases := []struct {
		text                    string
		sentences, questions, n int
	}{
		{"Посмотри на строку. Что прибавили?", 2, 1, 5},
		{"Is it 0.5? Or 4/3?", 2, 2, 5},
		{"Wait… what?", 2, 1, 2},
		{"No end", 1, 0, 2},
		{"«Да.» Нет?", 2, 1, 2},
		{"", 0, 0, 0},
	}
	for _, c := range cases {
		s, q, n := Count(c.text)
		if s != c.sentences || q != c.questions || n != c.n {
			t.Errorf("%q: %d sentences, %d questions, %d words; want %d, %d, %d", c.text, s, q, n, c.sentences, c.questions, c.n)
		}
	}
	if got := Plain("Don’t, SWIM!"); !slices.Equal(got, []string{"don't", "swim"}) {
		t.Errorf("Plain = %q", got)
	}
}

// In Russian a decimal a model wrote with a point stands with a comma, and a point that is no
// decimal's, or that the leak check would read otherwise without, stays.
func TestDecimalComma(t *testing.T) {
	for _, c := range []struct{ text, lang, want string }{
		{"Сколько будет 1.5 + 0.25?", "ru", "Сколько будет 1,5 + 0,25?"},
		{"Их 1.5.", "ru-RU", "Их 1,5."},
		{"−2.5 и 10.75, а потом 3.0", "ru_RU", "−2,5 и 10,75, а потом 3,0"},
		{"1.5x = 3", "ru", "1,5x = 3"},
		{"Is it 1.5?", "en", "Is it 1.5?"},
		{"1.5", "", "1.5"},
		{"Уже 1,5 и 2,5", "ru", "Уже 1,5 и 2,5"},
		{"Их 5. 7 было", "ru", "Их 5. 7 было"},
		{"Их 5.И что?", "ru", "Их 5.И что?"},
		{"Числа 1.5,7 и 2.5", "ru", "Числа 1.5,7 и 2,5"},
		{"Числа 1.5,2.5", "ru", "Числа 1.5,2.5"},
		{"1.5/2 и 1.5 / 2 и 1.5 ⁄ 2, но 2.5 / x", "ru", "1.5/2 и 1.5 / 2 и 1.5 ⁄ 2, но 2,5 / x"},
		{"12.05.2026 и 01.09", "ru", "12.05.2026 и 01.09"},
		{"1.5，7", "ru", "1.5，7"},
		{"Их 7?", "ru", "Их 7?"},
		{"", "ru", ""},
	} {
		if got := DecimalComma(c.text, c.lang); got != c.want {
			t.Errorf("DecimalComma(%q, %q) = %q, want %q", c.text, c.lang, got, c.want)
		}
	}
}

// What the learner reads gives away what the model wrote, no more and no less: the leak check finds
// the same keys and leak phrases in both, and the form of a hint is the same.
func TestDecimalCommaLeaks(t *testing.T) {
	task := leak.Task{Language: "ru", Phrases: []string{"3,4", "1.5 м", "x = 2,5"}}
	for _, k := range []string{"1.5", "5", "1", "2.5", "3/2", "0.5", "7"} {
		task.Items = append(task.Items, leak.Item{Keys: []leak.Key{{Kind: leak.Number, Value: k}}})
	}
	task.Items = append(task.Items, leak.Item{Keys: []leak.Key{{Kind: leak.Time, Value: "5:30"}}})
	check := leak.New(task)
	pieces := []string{"1", "5", "0", "2", "3", "7", "30", ".", ".", ",", ",", "/", " ", " ", "⁄", "：", ":", "x", "м", "=", "½", "²", "，", "１", "-", "?", " = ", "1.5", "3.4", "2.5"}
	r := rand.New(rand.NewPCG(1, 2))
	changed := 0
	for range 50000 {
		var b strings.Builder
		for range 1 + r.IntN(10) {
			b.WriteString(pieces[r.IntN(len(pieces))])
		}
		own := b.String()
		shown := DecimalComma(own, "ru")
		if shown != own {
			changed++
		}
		if a, b := check.Find(own, "ru"), check.Find(shown, "ru"); !slices.Equal(a, b) {
			t.Fatalf("%q gives %q away, and as the learner reads it, %q, %q", own, a, shown, b)
		}
		if a, b := Hint(own, "ru", "x"), Hint(shown, "ru", "x"); !slices.Equal(a, b) {
			t.Fatalf("%q breaks %v, and as the learner reads it, %q, %v", own, a, shown, b)
		}
		if again := DecimalComma(shown, "ru"); again != shown {
			t.Fatalf("%q becomes %q, and then %q", own, shown, again)
		}
	}
	if changed < 5000 {
		t.Errorf("only %d texts hold a decimal to write", changed)
	}
}
