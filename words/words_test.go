package words

import (
	"slices"
	"strings"
	"testing"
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
