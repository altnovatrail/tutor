package gen

import (
	"fmt"
	"math/rand/v2"
	"strings"

	"github.com/altnovatrail/tutor/internal/pageset"
)

// pagesStream is the stream of the random numbers of the set of pages.
const pagesStream = 934

// turns are the turns of the photos of the pages in turn, in degrees clockwise: upright, on each side,
// upside down, and askew.
var turns = []int{0, 90, -7, 180, 0, 5, -90, 12, 0, 97, -4}

// phrases are the words of the pages and the tasks from paper in a language.
type phrases struct {
	compute, find, round, larger, largest, draw string
	names                                       []string
	things                                      []string
	problem, parts, second                      string
	letters                                     [2]string
	rule                                        []string
	example                                     string
	prose                                       []string
	firstColumn, secondTask, lastTask           string
}

var phrasesOf = map[string]phrases{
	"en": {
		compute: "Compute.", find: "Find the missing number.", round: "Round to the nearest ten:", larger: "Which is greater, %d or %d?", largest: "Which number is the largest?", draw: "Draw a line %d cm long.",
		names: []string{"Sam", "Mia", "Leo", "Ann"}, things: []string{"stamps", "shells", "cards", "pencils"},
		letters: [2]string{"a) ", "b) "}, problem: "%s has %d %s and gets %d more.", parts: "How many %s are there now?", second: "How many more are needed for 200?",
		rule:        []string{"Remember: to add two-digit numbers,", "add the ones first, then the tens."},
		example:     "Example: 24 + 13 = 37",
		prose:       []string{"Long ago people counted on their fingers.", "Later they cut notches on sticks and bones,", "and merchants tied knots on ropes.", "The digits we write today came much later."},
		firstColumn: "only the first column, each example a task of its own", secondTask: "only the second task", lastTask: "take only the last task of the page",
	},
	"ru": {
		compute: "Вычисли.", find: "Найди пропущенное число.", round: "Округли до десятков:", larger: "Какое число больше: %d или %d?", largest: "Какое число самое большое?", draw: "Начерти отрезок длиной %d см.",
		names: []string{"У Саши", "У Маши", "У Лёвы", "У Ани"}, things: []string{"марок", "ракушек", "карточек", "карандашей"},
		letters: [2]string{"а) ", "б) "}, problem: "%s %d %s, подарили ещё %d.", parts: "Сколько стало %s?", second: "Сколько не хватает до 200?",
		rule:        []string{"Запомни: складывая двузначные числа,", "сначала сложи единицы, потом десятки."},
		example:     "Образец: 24 + 13 = 37",
		prose:       []string{"Давным-давно люди считали на пальцах.", "Потом они делали зарубки на палках и костях,", "а купцы вязали узлы на верёвках.", "Цифры, которыми мы пишем, появились позже."},
		firstColumn: "только первый столбик, каждый пример отдельно", secondTask: "только второе задание", lastTask: "возьми только последнее задание на странице",
	},
}

// Pages builds the set of the finding from the seed: n pages, the layouts in turn, in English and
// Russian, turned on their photos in turn; two of every five pages of a layout with several tasks come
// with a learner's request for some of them.
func Pages(n int, seed uint64) (*pageset.Set, error) {
	rng := newRand(seed, pagesStream)
	s := &pageset.Set{Description: "Pages of a book made by code: the blocks of each page, its tasks with their instructions, the turn of its photo and the learner's request.", Seed: seed}
	for i := range n {
		p := filling{Page: pageset.Page{Number: i + 1, Part: partOf(i, n), Layout: pageset.Layouts[i%len(pageset.Layouts)], Lang: []string{"en", "ru"}[i%2], Turn: turns[i%len(turns)]}}
		round := i / len(pageset.Layouts) % 5
		p.fill(rng, round == 2 || round == 4)
		if _, _, err := pageset.Print(p.Page); err != nil {
			return nil, fmt.Errorf("gen: %w", err)
		}
		s.Pages = append(s.Pages, p.Page)
	}
	return s, nil
}

// filling is a page being filled with its blocks.
type filling struct{ pageset.Page }

func (p *filling) add(b pageset.Block) int {
	p.Blocks = append(p.Blocks, b)
	return len(p.Blocks)
}

func (p *filling) task(lines ...string) {
	p.add(pageset.Block{Role: pageset.RoleTask, Lines: lines})
}

// fill fills a page by its layout, with a request for some of its tasks when asked and the layout has
// several.
func (p *filling) fill(rng *rand.Rand, request bool) {
	w := phrasesOf[p.Lang]
	two := func() int { return 11 + rng.IntN(88) }
	problem := func(number int) []string {
		who, what := w.names[rng.IntN(len(w.names))], w.things[rng.IntN(len(w.things))]
		first := fmt.Sprintf(w.problem, who, two(), what, two())
		return []string{fmt.Sprintf("%d. ", number) + first, w.letters[0] + fmt.Sprintf(w.parts, what), w.letters[1] + w.second}
	}
	sums := func(instruction string, columns, rows int, line func() string) {
		of := p.add(pageset.Block{Role: pageset.RoleInstruction, Lines: []string{instruction}})
		for range rows {
			for c := range columns {
				p.add(pageset.Block{Role: pageset.RoleTask, Column: c + 1, Columns: columns, Lines: []string{line()}, Instruction: of})
			}
		}
	}
	sum := func() string { return fmt.Sprintf("%d %s %d =", two(), []string{"+", "×"}[rng.IntN(2)], two()) }
	gap := func() string { a := two(); return fmt.Sprintf("□ + %d = %d", a, a+two()) }
	switch p.Layout {
	case pageset.LayoutSums:
		sums(w.compute, 2+rng.IntN(2), 2+rng.IntN(3), sum)
	case pageset.LayoutProblems:
		for i := range 3 {
			p.task(problem(i + 1)...)
		}
	case pageset.LayoutRows:
		p.task("1. "+w.round, strings.Join([]string{fmt.Sprint(two()), fmt.Sprint(two()), fmt.Sprint(two()), fmt.Sprint(two())}, ",   "))
		sums(w.find, 2, 2, gap)
	case pageset.LayoutChoices:
		for i := range 3 {
			line := ""
			for _, o := range []string{"A", "B", "C", "D"} {
				line += fmt.Sprintf("(%s) %d     ", o, two())
			}
			p.task(fmt.Sprintf("%d. %s", i+1, w.largest), strings.TrimSpace(line))
		}
	case pageset.LayoutRule:
		p.add(pageset.Block{Role: pageset.RoleText, Lines: w.rule})
		p.add(pageset.Block{Role: pageset.RoleText, Lines: []string{w.example}})
		sums(w.compute, 2, 2, sum)
	case pageset.LayoutMixed:
		sums(w.find, 2, 2, gap)
		p.task(problem(2)...)
		p.task("3. " + fmt.Sprintf(w.larger, two(), two()))
	case pageset.LayoutNoTask:
		p.add(pageset.Block{Role: pageset.RoleText, Lines: w.prose})
	}
	if !request {
		return
	}
	var tasks []int
	for i, b := range p.Blocks {
		if b.Role == pageset.RoleTask {
			tasks = append(tasks, i)
		}
	}
	keep := func(i int) bool { return p.Blocks[i].Column == 1 }
	switch p.Layout {
	case pageset.LayoutSums, pageset.LayoutRule:
		p.Request = w.firstColumn
	case pageset.LayoutProblems, pageset.LayoutChoices:
		p.Request, keep = w.secondTask, func(i int) bool { return i == tasks[1] }
	case pageset.LayoutMixed:
		p.Request, keep = w.lastTask, func(i int) bool { return i == tasks[len(tasks)-1] }
	default:
		return
	}
	p.Turn = 0
	for _, i := range tasks {
		p.Blocks[i].LeftOut = !keep(i)
	}
}
