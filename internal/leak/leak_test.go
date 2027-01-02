package leak

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"gopkg.in/yaml.v3"
)

// The test vectors of the leak check are copies of spec's format/vectors/leaks, under Apache-2.0 as
// spec is. CI checks the repository out without the spec submodule, so the copies are what it tests;
// TestCopies holds them to the submodule's, byte for byte, wherever it is there.
const vectors = "testdata/leaks"

// vector is a vector file: a task, as much of it as the leak check reads, and the texts searched,
// each with what the check finds in it, in the language of both, none when the file names none.
type vector struct {
	Language string `yaml:"language"`
	Task     struct {
		Statement []struct {
			Text string `yaml:"text"`
			Alt  string `yaml:"alt"`
		} `yaml:"statement"`
		Items []struct {
			Text        string `yaml:"text"`
			AnswerSlots []slot `yaml:"answer_slots"`
		} `yaml:"items"`
		Widget struct {
			Scene any `yaml:"scene"`
		} `yaml:"widget"`
		LeakPhrases []string `yaml:"leak_phrases"`
	} `yaml:"task"`
	Texts []struct {
		Text  string   `yaml:"text"`
		Leaks []string `yaml:"leaks"`
	} `yaml:"texts"`
}

type slot struct {
	Binding string   `yaml:"binding"`
	Options []string `yaml:"options"`
	Check   check    `yaml:"check"`
}

type check struct {
	Kind string `yaml:"kind"`
	Key  string `yaml:"key"`
}

// task is the vector's task as the leak check reads it: the statement's paragraphs and alts, and
// for each item its text, the options of its answer slots bound choice, every string of the scene of the task's widget, which the widget may draw, and the keys of
// its checks.
func (v *vector) task() Task {
	t := Task{Language: v.Language}
	for _, p := range v.Task.Statement {
		for _, text := range []string{p.Text, p.Alt} {
			if text != "" {
				t.Statement = append(t.Statement, text)
			}
		}
	}
	for _, it := range v.Task.Items {
		var item Item
		if it.Text != "" {
			item.Texts = append(item.Texts, it.Text)
		}
		for _, s := range it.AnswerSlots {
			if s.Binding == "choice" {
				item.Texts = append(item.Texts, s.Options...)
			}
			item.Keys = append(item.Keys, Key{Kind: s.Check.Kind, Value: s.Check.Key})
		}
		item.Texts = append(item.Texts, stringsOf(v.Task.Widget.Scene)...)
		t.Items = append(t.Items, item)
	}
	t.Phrases = v.Task.LeakPhrases
	return t
}

// stringsOf is every string among the values of a scene, at any depth; a key of a map is no string
// the widget draws.
func stringsOf(value any) []string {
	switch v := value.(type) {
	case string:
		return []string{v}
	case []any:
		var out []string
		for _, e := range v {
			out = append(out, stringsOf(e)...)
		}
		return out
	case map[string]any:
		var out []string
		for _, e := range v {
			out = append(out, stringsOf(e)...)
		}
		return out
	}
	return nil
}

// Every text of every vector gives what the vector says the check finds in it, in any order.
func TestVectors(t *testing.T) {
	paths, err := filepath.Glob(filepath.Join(vectors, "*.yaml"))
	if err != nil || len(paths) != 24 {
		t.Fatalf("the vectors are %v, %v", paths, err)
	}
	texts := 0
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var v vector
		if err := yaml.Unmarshal(data, &v); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		c := New(v.task())
		for _, want := range v.Texts {
			texts++
			got := c.Find(want.Text, v.Language)
			if !sameSet(got, want.Leaks) {
				t.Errorf("%s, %q: found %q, want %q", filepath.Base(path), want.Text, got, want.Leaks)
			}
		}
	}
	if texts != 133 {
		t.Errorf("the vectors hold %d texts, want 133", texts)
	}
}

func sameSet(a, b []string) bool {
	a, b = slices.Clone(a), slices.Clone(b)
	slices.Sort(a)
	slices.Sort(b)
	return slices.Equal(a, b)
}

// The copies are spec's vectors, file for file and byte for byte, where the spec submodule is checked
// out; in CI, which has no submodule, the test is skipped.
func TestCopies(t *testing.T) {
	spec := filepath.Join("..", "..", "spec", "format", "vectors", "leaks")
	theirs, err := os.ReadDir(spec)
	if err != nil {
		t.Skipf("no spec submodule: %v", err)
	}
	ours, err := os.ReadDir(vectors)
	if err != nil {
		t.Fatal(err)
	}
	names := func(entries []os.DirEntry) []string {
		var out []string
		for _, e := range entries {
			out = append(out, e.Name())
		}
		return out
	}
	if !slices.Equal(names(ours), names(theirs)) {
		t.Fatalf("the copies are %v, and spec has %v", names(ours), names(theirs))
	}
	for _, name := range names(ours) {
		a, _ := os.ReadFile(filepath.Join(vectors, name))
		b, _ := os.ReadFile(filepath.Join(spec, name))
		if !bytes.Equal(a, b) {
			t.Errorf("%s is not spec's: copy it again", name)
		}
	}
}

// numbers are the numbers of a text, as numerator/denominator in lowest terms.
func numbers(text string) []string {
	var out []string
	for _, r := range numbersIn(form(text)) {
		out = append(out, r.RatString())
	}
	return out
}

// The edges of the numbers of a text, as spec's implementation tests them
// (tools/format-check/test/leaks.test.mjs): a number begins at a digit with no character of a word
// before it and none after the longest run, and the search goes on after the whole run.
func TestNumbers(t *testing.T) {
	for _, c := range []struct {
		text string
		want []string
	}{
		{"7 rungs, (7), 07:30", []string{"7", "7", "7", "30"}},
		{"17 x7 7x 7th 7rungs", []string{"17"}},
		{"-7 and 5-7", []string{"7", "5", "7"}},
		{"x77", nil},
		{"x7.5 v1/2 A4.7", nil},
		{"a5-3", []string{"3"}},
		{"1/2, 2 / 4 and 0.50", []string{"1/2", "1/2", "1/2"}},
		{"12/4.5", []string{"3", "5"}},
		{"1/0 and 1/00", []string{"1", "0", "1", "0"}},
		{"1 1/2", []string{"1", "1/2"}},
		{"7. And .5", []string{"7", "5"}},
		{"1/2x", nil},
		{"1/x", []string{"1"}},
		{"0009007199254740992", []string{"9007199254740992"}},
		{"010/2", []string{"5"}},
		{"½ and 1½", []string{"1/2", "1"}},
		{"\U0001D7D5", []string{"7"}},
	} {
		if got := numbers(c.text); !slices.Equal(got, c.want) {
			t.Errorf("%q: %q, want %q", c.text, got, c.want)
		}
	}
}

// The edges of the times of a text, as spec's implementation reads them (timesIn and timeOf of
// tools/format-check): hours of one or two digits, minutes of two digits or of three that begin with
// no zero, no character of a word right outside the run, and the search goes on after it.
func TestTimes(t *testing.T) {
	for _, c := range []struct {
		text string
		want []string
	}{
		{"07:30, 7:30. (17:30)", []string{"7:30", "7:30", "17:30"}},
		{"5:60 and 10:100", []string{"5:60", "10:100"}},
		{"7:3 7:030 123:30 7:3000", nil},
		{"x7:30 7:30am 7:", nil},
		{"7:30:15", []string{"7:30"}},
		{"7 o'clock", nil},
	} {
		if got := timesIn(form(c.text)); !slices.Equal(got, c.want) {
			t.Errorf("%q: %q, want %q", c.text, got, c.want)
		}
	}
}

// A phrase is found whole where its ends are characters of a word, and anywhere where they are
// signs; a phrase whose normal form is empty is found nowhere; every place a phrase stands is tried,
// not only the first.
func TestPhrases(t *testing.T) {
	for _, c := range []struct {
		text, phrase string
		want         bool
	}{
		{"It is odd.", "odd", true},
		{"even/odd", "odd", true},
		{"the odds", "odd", false},
		{"oddly", "odd", false},
		{"oddly odd", "odd", true},
		{"56<65", "<", true},
		{"56 ≤ 65", "<", false},
		{"＜", "<", true},
		{"किताब", "कित", false},
		{"Café", "cafe", false},
		{"7 RUNGS", "7 rungs", true},
		{"anything", " ", false},
		{"anything", "", false},
		{"на 2  ноги больше", "на 2 ноги больше", true},
	} {
		if got := search(c.text, false).holds(needle{form: formsOf(c.phrase)}); got != c.want {
			t.Errorf("%q in %q: %v", c.phrase, c.text, got)
		}
	}
}

// A key is searched for unless the statement or the texts of its own item show it, and a leak
// phrase always; a key out of its kind's notation, and a kind with no key, are searched for nowhere.
func TestSearched(t *testing.T) {
	item := func(texts []string, keys ...Key) Item { return Item{Texts: texts, Keys: keys} }
	for _, c := range []struct {
		name string
		task Task
		want []string
	}{
		{"in the statement", Task{Statement: []string{"A chicken has 2 legs."}, Items: []Item{item(nil, Key{Number, "2"})}, Phrases: []string{"2 rabbits"}}, []string{"2 rabbits"}},
		{"in an alt", Task{Statement: []string{"Rows of 7 dots"}, Items: []Item{item(nil, Key{Number, "7"})}}, nil},
		{"own item only", Task{Items: []Item{item([]string{"3 +", "= 6"}, Key{Number, "3"}), item([]string{"- 3 = 3"}, Key{Number, "6"})}}, []string{"6"}},
		{"tapped", Task{Items: []Item{item([]string{"A cat", "A dog"}, Key{Choice, "A dog"})}}, nil},
		{"by hand", Task{Items: []Item{item(nil, Key{Choice, "odd"})}}, []string{"odd"}},
		{"predicate", Task{Items: []Item{item(nil, Key{"predicate", ""})}}, nil},
		{"placeholder", Task{Items: []Item{item([]string{"and"}, Key{Number, "{x}"}, Key{Number, "42"})}}, []string{"42"}},
		{"a fraction that is no fraction", Task{Items: []Item{item(nil, Key{Fraction, "0.5"}, Key{Fraction, "1/2"})}}, []string{"1/2"}},
		{"a time in the statement", Task{Statement: []string{"The train leaves at 09:15."}, Items: []Item{item(nil, Key{Time, "9:15"})}}, nil},
		{"a time that is no time", Task{Items: []Item{item(nil, Key{Time, "7:3"}, Key{Time, "7:030"}, Key{Time, "{h}:30"}, Key{Time, "7:30"})}}, []string{"7:30"}},
	} {
		ch := New(c.task)
		if got := append(ch.Keys(), ch.Phrases()...); !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

// What a text gives away: each key by value and magnitude, each phrase as written, each once.
func TestFind(t *testing.T) {
	anywhere := func(keys ...Key) Task {
		var items []Item
		for _, k := range keys {
			items = append(items, Item{Keys: []Key{k}})
		}
		return Task{Statement: []string{"A task."}, Items: items}
	}
	half := anywhere(Key{Number, "0.5"}, Key{Fraction, "1/2"})
	half.Phrases = []string{"a half"}
	for _, c := range []struct {
		task Task
		text string
		want []string
	}{
		{half, "2/4, and 1/2: A HALF.", []string{"0.5", "1/2", "a half"}},
		{half, "0,5 and .5", nil},
		{anywhere(Key{Number, "-3"}), "5-3", []string{"-3"}},
		{anywhere(Key{Number, "8"}, Key{Number, "8"}), "Two keys of 8: 8.", []string{"8"}},
		{anywhere(Key{Choice, "odd"}), "It is odd.", []string{"odd"}},
	} {
		if got := New(c.task).Find(c.text, ""); !slices.Equal(got, c.want) {
			t.Errorf("%q: %q, want %q", c.text, got, c.want)
		}
	}
	// A leak phrase written as a key is a phrase, and Find gives it once.
	five := Task{Statement: []string{"Every 5 m."}, Items: []Item{{Keys: []Key{{Number, "5"}}}}, Phrases: []string{"5"}}
	c := New(five)
	keys, phrases := c.Split("It is 5.", "en")
	if c.Keys() != nil || !slices.Equal(c.Phrases(), []string{"5"}) || keys != nil || !slices.Equal(phrases, []string{"5"}) || !slices.Equal(c.Find("5", "en"), []string{"5"}) {
		t.Errorf("the key 5 that the statement shows and the phrase 5: %v %v, %v %v", c.Keys(), c.Phrases(), keys, phrases)
	}
	both := New(Task{Items: []Item{{Keys: []Key{{Number, "8"}}}}, Phrases: []string{"8"}})
	if got := both.Find("8", ""); !slices.Equal(got, []string{"8"}) {
		t.Errorf("the key 8 and the phrase 8 give %v", got)
	}
}

// The language of the task reads its own texts, and that of a text the text: a statement in Russian
// shows 1.5 with the comma, and a hint on it in English gives 1 and 5 away in "1,5" and not 1.5.
func TestLanguages(t *testing.T) {
	task := func(language, statement string) Task {
		var items []Item
		for _, k := range []string{"1.5", "5"} {
			items = append(items, Item{Keys: []Key{{Number, k}}})
		}
		return Task{Language: language, Statement: []string{statement}, Items: items, Phrases: []string{"v 3,4"}}
	}
	for _, c := range []struct {
		task           Task
		text, language string
		want           []string
	}{
		{task("ru", "Лента."), "Длина 1,5 м", "ru", []string{"1.5"}},
		{task("ru", "Лента."), "Длина 1,5 м", "ru-RU", []string{"1.5"}},
		{task("ru", "Лента."), "It is 1,5 m", "en", []string{"5"}},
		{task("ru", "Лента."), "It is 1.5 m", "en", []string{"1.5"}},
		{task("ru", "Лента 1,5 м."), "Длина 1,5 м, их 5", "ru", []string{"5"}},
		{task("", "A ribbon of 1,5 m."), "1,5, and 1.5", "en", []string{"1.5"}},
		{task("ru", "Лента."), "V 3.4", "ru", []string{"v 3,4"}},
		{task("ru", "Лента."), "v 3.4", "en", nil},
	} {
		if got := New(c.task).Find(c.text, c.language); !slices.Equal(got, c.want) {
			t.Errorf("%q in %q, of a task in %q: %q, want %q", c.text, c.language, c.task.Language, got, c.want)
		}
	}
}

// A minus is the sign of the number after it, and subtracts where a number, a word or a closing
// bracket stands before it.
func TestSigned(t *testing.T) {
	for _, c := range []struct {
		text, language string
		want           []string
	}{
		{"5; -5", "en", []string{"5", "-5"}},
		{"−1,5", "ru", []string{"-3/2"}},
		{"−1,5", "en", []string{"-1", "5"}},
		{"x = - 4 / 8", "", []string{"-1/2"}},
		{"-", "", nil},
		{"7-5, 7 - 5, x-5 and (2)-5", "", []string{"7", "5", "7", "5", "5", "2", "5"}},
	} {
		var got []string
		for _, r := range Signed(c.text, c.language) {
			got = append(got, r.RatString())
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("Signed(%q, %q) = %q, want %q", c.text, c.language, got, c.want)
		}
	}
}

// The edges of the form in which the numbers of a text with a decimal comma are read.
func TestPointed(t *testing.T) {
	for text, want := range map[string]string{
		"1,5": "1.5", "１，５": "1.5", "1, 5": "1, 5", "1,": "1,", ",5": ",5", "1,2,3": "1,2,3", "1,5.7": "1,5.7", "1.5,7": "1.5,7",
		"2,3/4": "2,3/4", "2,3 / 4": "2,3 / 4", "2,3 ⁄ 4": "2,3 / 4", "2,3/": "2.3/", "2,3 /x": "2.3 /x", "2,3 ": "2.3", "2,3 м": "2.3 м",
		"Их 5,и 10,25": "их 5,и 10.25", "": "",
	} {
		if got := Pointed(text); got != want {
			t.Errorf("Pointed(%q) = %q, want %q", text, got, want)
		}
	}
}

func Example() {
	c := New(Task{
		Language:  "ru",
		Statement: []string{"Во дворе гуляют куры и кролики. У них вместе 5 голов и 14 ног. Сколько во дворе кроликов?"},
		Items:     []Item{{Keys: []Key{{Number, "2"}}}},
		Phrases:   []string{"на 2 ноги больше", "two more legs"},
	})
	fmt.Println(c.Find("Кроликов 2.", "ru"))
	fmt.Println(c.Find("У кролика на 2 ноги больше, чем у курицы?", "ru"))
	fmt.Println(c.Find("Сколько ног у курицы?", "ru"))
	// Output:
	// [2]
	// [2 на 2 ноги больше]
	// []
}
