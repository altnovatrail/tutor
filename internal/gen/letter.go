package gen

import (
	"fmt"
	"math/rand/v2"
	"slices"

	"github.com/altnovatrail/tutor/internal/letter"
)

// The set of the portrait's letter: requests of the letter as api asks them, in the three
// presentation styles api sends and in English and Russian, of a rich log and of a poor one near the
// threshold of the portrait. The skills, traps and books are made up here in the shape of a
// module's; the areas are spec's closed list with their titles.

// LetterCases is how many cases the set has: every style, language and log once in each of the
// three variants — the goal, many candidates of books, for a child in primary school only picture
// books of its age among those that fit, and the hardest skill with its trap and advice; no goal, no book and the hardest skill with a trap without advice, or none at all; and a
// goal of one item, few books, all unfit on a rich log, and the hardest skill without a trap, or on
// a poor log with a trap about the average.
const LetterCases = 36

// letterStream is the stream of the random numbers of the set.
const letterStream = 0x1e77e5

// bilingual is a text of a module in English and Russian.
type bilingual struct{ en, ru string }

func (b bilingual) in(lang string) string {
	if lang == "ru" {
		return b.ru
	}
	return b.en
}

// areaWords are the titles of the areas of spec's closed list.
var areaWords = map[string]bilingual{
	"logic":      {"Logic and reasoning", "Логика и рассуждение"},
	"numbers":    {"Numbers and counting", "Числа и счёт"},
	"space":      {"Space and shapes", "Пространство и фигуры"},
	"language":   {"Language and speech", "Язык и речь"},
	"strategy":   {"Strategy", "Стратегия"},
	"creativity": {"Creativity", "Творчество"},
	"science":    {"Nature and science", "Природа и наука"},
}

// skillDraft is a skill of a made-up module: its ID, area, title and traps, each with its advice,
// and whether a text of it holds "average".
type skillDraft struct {
	id, area string
	title    bilingual
	traps    []trapDraft
	average  bool
}

type trapDraft struct{ description, advice bilingual }

const (
	maths   = "example/number-puzzles/skill/"
	chess   = "novatrail/chess/skill/"
	writing = "novatrail/writing/skill/"
	physics = "novatrail/physics-kids/skill/"
)

// skillPool are the skills a case takes its own from. The first two hold "average", and a case that
// tries it takes one of them.
var skillPool = []skillDraft{
	{maths + "mean-of-numbers", "numbers", bilingual{"Finding the average", "Среднее арифметическое"},
		[]trapDraft{{bilingual{"takes the average of the first and the last number only", "берёт среднее только первого и последнего числа"},
			bilingual{"add every number, then divide by how many there are", "сложить все числа и разделить на их количество"}}}, true},
	{maths + "trip-speed", "numbers", bilingual{"Speed on a trip", "Скорость в пути"},
		[]trapDraft{{bilingual{"takes the average of the two speeds as the speed of the whole trip", "берёт среднее двух скоростей как скорость всего пути"},
			bilingual{"find the whole distance and the whole time first", "сначала найти весь путь и всё время"}}}, true},
	{maths + "column-addition", "numbers", bilingual{"Adding in a column", "Сложение в столбик"},
		[]trapDraft{{bilingual{"carries the ten into the wrong column", "переносит десяток не в тот разряд"},
			bilingual{"write the carried one above the next column", "записывать перенесённую единицу над следующим разрядом"}}}, false},
	{maths + "counting-gaps", "numbers", bilingual{"Counting the gaps", "Промежутки между столбами"},
		[]trapDraft{{bilingual{"counts the posts instead of the gaps between them", "считает столбы вместо промежутков между ними"},
			bilingual{"draw the posts and number the gaps", "нарисовать столбы и пронумеровать промежутки"}}}, false},
	{maths + "parity", "logic", bilingual{"Even and odd", "Чётность"},
		[]trapDraft{{bilingual{"forgets that zero is even", "забывает, что ноль чётный"},
			bilingual{"check the smallest cases first", "сначала проверить самые маленькие случаи"}}}, false},
	{maths + "knights-and-knaves", "logic", bilingual{"Knights and knaves", "Рыцари и лжецы"},
		[]trapDraft{{bilingual{"trusts the first statement without checking it", "верит первому высказыванию без проверки"},
			bilingual{"suppose each person is a knight in turn and look for a contradiction", "по очереди считать каждого рыцарем и искать противоречие"}},
			{bilingual{"mixes up \"at least one\" and \"exactly one\"", "путает «хотя бы один» и «ровно один»"},
				bilingual{"underline the words that count people", "подчёркивать слова, которые считают людей"}}}, false},
	{maths + "cube-nets", "space", bilingual{"Nets of a cube", "Развёртки куба"},
		[]trapDraft{{bilingual{"folds two faces onto one place", "складывает две грани на одно место"},
			bilingual{"mark the opposite faces before folding", "отметить противоположные грани до сгибания"}}}, false},
	{maths + "mirror-symmetry", "space", bilingual{"Mirror symmetry", "Зеркальная симметрия"},
		[]trapDraft{{bilingual{"moves the shape instead of reflecting it", "сдвигает фигуру вместо отражения"},
			bilingual{"count the cells from the mirror line on both sides", "считать клетки от оси с обеих сторон"}}}, false},
	{chess + "mate-in-one", "strategy", bilingual{"Mate in one", "Мат в один ход"},
		[]trapDraft{{bilingual{"gives a check without looking at the king's escape squares", "ставит шах, не проверив поля отступления короля"},
			bilingual{"list every square the king can go to", "перечислить все поля, куда может пойти король"}}}, false},
	{chess + "knight-fork", "strategy", bilingual{"The knight fork", "Вилка конём"},
		[]trapDraft{{bilingual{"forks pieces that are defended", "нападает на защищённые фигуры"},
			bilingual{"check what defends each piece before the fork", "проверить, что защищает каждую фигуру, до вилки"}}}, false},
	{writing + "paragraph-plan", "language", bilingual{"Planning a paragraph", "План абзаца"},
		[]trapDraft{{bilingual{"starts writing without a main idea", "начинает писать без главной мысли"},
			bilingual{"write the main idea in one line first", "сначала записать главную мысль одной строкой"}}}, false},
	{physics + "floating", "science", bilingual{"What floats and what sinks", "Плавает или тонет"},
		[]trapDraft{{bilingual{"thinks heavy things always sink", "думает, что тяжёлые предметы всегда тонут"},
			bilingual{"compare the thing with the same amount of water", "сравнить предмет с таким же объёмом воды"}}}, false},
	{maths + "number-patterns", "creativity", bilingual{"Patterns of numbers", "Числовые узоры"},
		[]trapDraft{{bilingual{"continues a pattern from its last two numbers only", "продолжает узор только по двум последним числам"},
			bilingual{"write the differences under the numbers", "записать разности под числами"}}}, false},
}

// bookDraft is a made-up book of a reading list: its module, title, author and helps, and the skill
// or the area it serves. A fitting book helps with what it serves; an unfit one serves an area by
// the list, and is plainly of no use to a letter of the 28 days: a history, a book for grown-up
// specialists, an album of photographs or paintings with no tasks.
type bookDraft struct {
	module               string
	title, author, helps bilingual
	skill, area          string
	unfit                bool
}

// bookPool are the books a case offers its candidates from.
var bookPool = []bookDraft{
	{"example/number-puzzles", bilingual{"Fair Shares", "Поровну на всех"}, bilingual{"A. Rowan", "А. Рябинина"},
		bilingual{"Puzzles on sharing a total out equally, step by step.", "Задачи о том, как поровну разделить общее количество, шаг за шагом."}, maths + "mean-of-numbers", "", false},
	{"example/number-puzzles", bilingual{"There and Back", "Туда и обратно"}, bilingual{"P. Morrow", "П. Морозов"},
		bilingual{"Trip problems with a table of distance and time.", "Задачи о поездках с таблицей пути и времени."}, maths + "trip-speed", "", false},
	{"example/number-puzzles", bilingual{"The Carrying Cat", "Кот и перенос"}, bilingual{"L. Field", "Л. Полевая"},
		bilingual{"Short exercises on carrying in column addition.", "Короткие упражнения на перенос в сложении столбиком."}, maths + "column-addition", "", false},
	{"example/number-puzzles", bilingual{"Fences and Posts", "Заборы и столбики"}, bilingual{"G. Hale", "Г. Холмов"},
		bilingual{"Drawn puzzles on counting what lies between things.", "Задачи с рисунками на счёт того, что между предметами."}, maths + "counting-gaps", "", false},
	{"example/number-puzzles", bilingual{"Odd One Out", "Чёт и нечет"}, bilingual{"R. Vale", "Р. Долин"},
		bilingual{"Games and puzzles on even and odd numbers.", "Игры и задачи о чётных и нечётных числах."}, maths + "parity", "", false},
	{"example/number-puzzles", bilingual{"The Island of Liars", "Остров лжецов"}, bilingual{"M. Stone", "М. Каменев"},
		bilingual{"Logic puzzles on who tells the truth, from easy to hard.", "Логические задачи о том, кто говорит правду, от простых к трудным."}, maths + "knights-and-knaves", "", false},
	{"example/number-puzzles", bilingual{"Fold It", "Сложи сам"}, bilingual{"T. Bright", "Т. Светлова"},
		bilingual{"Nets to cut out and fold into cubes.", "Развёртки, которые можно вырезать и сложить в кубики."}, maths + "cube-nets", "", false},
	{"example/number-puzzles", bilingual{"Through the Mirror", "В зеркале"}, bilingual{"S. Lake", "С. Озёрова"},
		bilingual{"Drawing reflections on squared paper.", "Рисование отражений на клетчатой бумаге."}, maths + "mirror-symmetry", "", false},
	{"novatrail/chess", bilingual{"First Mates", "Первые маты"}, bilingual{"B. Knight", "Б. Конев"},
		bilingual{"Short positions to find a mate in one move.", "Короткие позиции, где нужно найти мат в один ход."}, chess + "mate-in-one", "", false},
	{"novatrail/chess", bilingual{"Jumping Horses", "Прыгающие кони"}, bilingual{"D. Rook", "Д. Ладьин"},
		bilingual{"Positions where a knight attacks two pieces at once.", "Позиции, где конь нападает сразу на две фигуры."}, chess + "knight-fork", "", false},
	{"novatrail/writing", bilingual{"One Idea at a Time", "Одна мысль за раз"}, bilingual{"E. Penn", "Е. Перова"},
		bilingual{"How to plan a paragraph around one main idea.", "Как построить абзац вокруг одной главной мысли."}, writing + "paragraph-plan", "", false},
	{"novatrail/physics-kids", bilingual{"Sink or Swim", "Утонет или нет"}, bilingual{"W. Brook", "В. Ручьёв"},
		bilingual{"Kitchen experiments with water and everyday things.", "Опыты на кухне с водой и обычными предметами."}, physics + "floating", "", false},
	{"example/number-puzzles", bilingual{"Number Trails", "Числовые дорожки"}, bilingual{"K. Moss", "К. Мохова"},
		bilingual{"Patterns to continue and to invent.", "Узоры, которые нужно продолжить или придумать."}, maths + "number-patterns", "", false},
	{"example/number-puzzles", bilingual{"Counting Games", "Игры со счётом"}, bilingual{"N. Bell", "Н. Колокольцева"},
		bilingual{"Short counting games for every day.", "Короткие игры со счётом на каждый день."}, "", "numbers", false},
	{"example/number-puzzles", bilingual{"Puzzle a Day", "Задача на каждый день"}, bilingual{"O. Wise", "О. Мудрова"},
		bilingual{"One short logic puzzle for each day.", "По одной короткой логической задаче на каждый день."}, "", "logic", false},
	{"novatrail/chess", bilingual{"Little Battles", "Маленькие сражения"}, bilingual{"C. Castle", "Ч. Замков"},
		bilingual{"Simple endgames to play out on a board.", "Простые окончания, чтобы разыграть их на доске."}, "", "strategy", false},
	{"example/number-puzzles", bilingual{"A History of Zero", "История нуля"}, bilingual{"H. Old", "Х. Старов"},
		bilingual{"How peoples of the past wrote numbers, for readers of history.", "Как народы прошлого записывали числа, для любителей истории."}, "", "numbers", true},
	{"example/number-puzzles", bilingual{"Number Theory for Graduates", "Теория чисел для аспирантов"}, bilingual{"F. Proof", "Ф. Доказов"},
		bilingual{"A university course in analytic number theory.", "Университетский курс аналитической теории чисел."}, "", "numbers", true},
	{"example/number-puzzles", bilingual{"Lives of the Logicians", "Жизнь логиков"}, bilingual{"J. Page", "Ж. Страницын"},
		bilingual{"Biographies of famous philosophers, with no puzzles.", "Биографии знаменитых философов, без задач."}, "", "logic", true},
	{"example/number-puzzles", bilingual{"Formal Logic: a Handbook", "Справочник по формальной логике"}, bilingual{"Q. Axiom", "К. Аксиомов"},
		bilingual{"A reference of proof systems for researchers.", "Справочник систем доказательств для исследователей."}, "", "logic", true},
	{"novatrail/chess", bilingual{"Champions of the Past", "Чемпионы прошлого"}, bilingual{"V. Crown", "В. Коронов"},
		bilingual{"Stories of the lives of famous chess champions.", "Рассказы о жизни знаменитых шахматных чемпионов."}, "", "strategy", true},
	{"novatrail/chess", bilingual{"Opening Theory, Volume 4", "Теория дебютов, том 4"}, bilingual{"X. Gambit", "И. Гамбитов"},
		bilingual{"Deep lines of one opening for tournament players.", "Глубокие варианты одного дебюта для турнирных игроков."}, "", "strategy", true},
	{"example/number-puzzles", bilingual{"Architecture of Cathedrals", "Архитектура соборов"}, bilingual{"U. Arch", "У. Сводов"},
		bilingual{"Photographs of old buildings, with no tasks.", "Фотографии старинных зданий, без заданий."}, "", "space", true},
	{"example/number-puzzles", bilingual{"Topology of Manifolds", "Топология многообразий"}, bilingual{"Y. Torus", "Е. Торов"},
		bilingual{"A course for students of mathematics at university.", "Курс для студентов-математиков."}, "", "space", true},
	{"novatrail/writing", bilingual{"The Poets' Almanac", "Альманах поэтов"}, bilingual{"I. Verse", "И. Стихов"},
		bilingual{"Poems of the last century, with no exercises.", "Стихи прошлого века, без упражнений."}, "", "language", true},
	{"novatrail/writing", bilingual{"Style Guide for Editors", "Справочник редактора"}, bilingual{"Z. Mark", "З. Правкина"},
		bilingual{"Rules of a publishing house for professional editors.", "Правила издательства для профессиональных редакторов."}, "", "language", true},
	{"novatrail/physics-kids", bilingual{"Atlas of the Stars", "Атлас звёзд"}, bilingual{"A. Comet", "А. Кометов"},
		bilingual{"Maps of the night sky, with no experiments.", "Карты ночного неба, без опытов."}, "", "science", true},
	{"novatrail/physics-kids", bilingual{"Fluid Mechanics for Engineers", "Гидромеханика для инженеров"}, bilingual{"E. Flow", "Э. Потоков"},
		bilingual{"An engineering textbook of equations of flow.", "Инженерный учебник уравнений течения."}, "", "science", true},
	{"example/number-puzzles", bilingual{"Gallery of Abstract Art", "Галерея абстрактного искусства"}, bilingual{"G. Hue", "Г. Тонов"},
		bilingual{"Reproductions of paintings, with no tasks.", "Репродукции картин, без заданий."}, "", "creativity", true},
	{"example/number-puzzles", bilingual{"Fractal Geometry: Research Papers", "Фрактальная геометрия: статьи"}, bilingual{"M. Julia", "М. Жюлин"},
		bilingual{"Papers for researchers of dynamical systems.", "Статьи для исследователей динамических систем."}, "", "creativity", true},
}

// picturePool are picture books for a child in primary school, in the shape of a reading list of
// the first grade: a story or riddles in pictures on a skill or an area. They are candidates of a
// child's cases alone, where they fit.
var picturePool = []bookDraft{
	{"example/number-puzzles", bilingual{"The Hedgehog's Fence", "Забор для ёжика"}, bilingual{"M. Burrow", "М. Норкина"},
		bilingual{"A story in pictures: a hedgehog builds a fence post by post, and each page asks how many gaps the posts leave.", "История в картинках: ёжик строит забор столбик за столбиком, и на каждой странице нужно сосчитать промежутки между столбиками."}, maths + "counting-gaps", "", false},
	{"example/number-puzzles", bilingual{"Two by Two", "По двое"}, bilingual{"R. Ferry", "Р. Паромова"},
		bilingual{"Animals board a boat two by two in a story in pictures, and one is left without a pair whenever there is an odd number of them.", "Звери садятся в лодку по двое в истории с картинками, и одному не хватает пары всякий раз, когда их нечётное число."}, maths + "parity", "", false},
	{"example/number-puzzles", bilingual{"The Butterfly's Other Wing", "Второе крыло бабочки"}, bilingual{"L. Moth", "Л. Мотылькова"},
		bilingual{"Picture riddles: half of a butterfly, a leaf or a house is drawn, and the other half is to be found as in a mirror.", "Загадки в картинках: нарисована половина бабочки, листа или домика, а вторую половину нужно найти, как в зеркале."}, maths + "mirror-symmetry", "", false},
	{"example/number-puzzles", bilingual{"Baskets of Ten", "Корзинки по десять"}, bilingual{"P. Orchard", "П. Садова"},
		bilingual{"A story in pictures of mice who carry apples home in baskets of ten, and a full basket goes up to the next shelf.", "История в картинках о мышатах, которые носят яблоки в корзинках по десять, и полная корзинка переходит на следующую полку."}, maths + "column-addition", "", false},
	{"example/number-puzzles", bilingual{"The Honest Fox and the Fibbing Crow", "Честная лиса и врунья ворона"}, bilingual{"F. Wood", "Ф. Лесная"},
		bilingual{"A story in pictures where the fox always tells the truth and the crow never does, and each page asks who hid the cheese.", "История в картинках, где лиса всегда говорит правду, а ворона всегда обманывает, и на каждой странице нужно узнать, кто спрятал сыр."}, maths + "knights-and-knaves", "", false},
	{"example/number-puzzles", bilingual{"The Box That Opens Flat", "Коробка раскрывается"}, bilingual{"B. Fold", "Б. Складкин"},
		bilingual{"A story in pictures of a paper box that a bear opens flat and folds back, to see which sides meet.", "История в картинках о бумажной коробке, которую медвежонок раскладывает и складывает обратно, чтобы увидеть, какие стороны сходятся."}, maths + "cube-nets", "", false},
	{"novatrail/chess", bilingual{"The King Who Could Not Hide", "Королю негде спрятаться"}, bilingual{"K. Square", "К. Клеткин"},
		bilingual{"A story in pictures of a little king on a chessboard, each page a square he can or cannot step to.", "История в картинках о маленьком короле на шахматной доске: на каждой странице — поле, куда можно или нельзя шагнуть."}, chess + "mate-in-one", "", false},
	{"novatrail/physics-kids", bilingual{"Will the Duck Float?", "Поплывёт ли уточка?"}, bilingual{"W. Pond", "В. Прудова"},
		bilingual{"A bath-time story in pictures: toys go into the water one by one, and each page asks which will float.", "История в картинках о купании: игрушки по очереди опускают в воду, и на каждой странице нужно угадать, какие поплывут."}, physics + "floating", "", false},
	{"example/number-puzzles", bilingual{"Ducklings in a Row", "Утята по порядку"}, bilingual{"D. Reed", "Д. Камышова"},
		bilingual{"A story in pictures of ducklings counted as they come out of the pond, one by one and then in twos.", "История в картинках об утятах, которых считают, когда они выходят из пруда, по одному и по двое."}, "", "numbers", false},
	{"example/number-puzzles", bilingual{"Who Ate the Pie?", "Кто съел пирог?"}, bilingual{"H. Crumb", "Х. Крошкина"},
		bilingual{"Picture riddles in which the clues on each page show which animal is hiding.", "Загадки в картинках: подсказки на каждой странице показывают, какой зверёк прячется."}, "", "logic", false},
	{"example/number-puzzles", bilingual{"Shapes on the Farm", "Фигуры на ферме"}, bilingual{"S. Barn", "С. Амбарова"},
		bilingual{"A walk in pictures round a farm, to find circles, squares and triangles in the barn, the fields and the fences.", "Прогулка в картинках по ферме: найти круги, квадраты и треугольники в сарае, на полях и в заборах."}, "", "space", false},
	{"novatrail/chess", bilingual{"The Rabbit's Way Home", "Дорога зайчика домой"}, bilingual{"G. Burrows", "Г. Норов"},
		bilingual{"Picture riddles on a small board: which way the rabbit goes to get home before the fox.", "Загадки в картинках на маленькой доске: какой дорогой зайчику успеть домой раньше лисы."}, "", "strategy", false},
	{"novatrail/writing", bilingual{"The Mouse Writes a Letter", "Мышка пишет письмо"}, bilingual{"N. Quill", "Н. Перышкина"},
		bilingual{"A story in pictures of a mouse who writes to a friend, one thought on each page.", "История в картинках о мышке, которая пишет другу письмо, по одной мысли на странице."}, "", "language", false},
	{"novatrail/physics-kids", bilingual{"Rain, Puddle, Cloud", "Дождь, лужа, облако"}, bilingual{"C. Drop", "К. Капелькина"},
		bilingual{"A story in pictures of where a raindrop goes, from a cloud to a puddle and back into the sky.", "История в картинках о том, куда девается капля дождя: из облака в лужу и снова в небо."}, "", "science", false},
}

// Letter is the set of the portrait's letter from the seed: LetterCases cases, the i-th, from 0, of
// the style i mod 3, in English for (i / 3) even and Russian otherwise, of a rich log for (i / 6)
// even, and of the variant i / 12. The seed draws the skills, their numbers and the books. The same
// seed gives the same set.
func Letter(seed uint64) (*letter.Cases, error) {
	r := newRand(seed, letterStream)
	cs := &letter.Cases{Format: letter.CasesFormat, Version: letter.CasesVersion, Seed: seed}
	for i := range LetterCases {
		style := letter.Styles()[i%3]
		lang := []string{"en", "ru"}[(i/3)%2]
		rich, variant := (i/6)%2 == 0, i/12
		k := letterCase(r, fmt.Sprintf("l%02d", i+1), style, lang, rich, variant)
		cs.Cases = append(cs.Cases, k)
	}
	if err := cs.Check(); err != nil {
		return nil, fmt.Errorf("gen: the cases of the letter: %w", err)
	}
	return cs, nil
}

// letterCase draws one case of the set.
func letterCase(r *rand.Rand, id string, style letter.Style, lang string, rich bool, variant int) letter.Case {
	k := letter.Case{ID: id, Style: style, Rich: rich, Fit: []int{}}
	// What the variant tries.
	switch variant {
	case 0:
		k.Hard = letter.HardTrap
		k.Average = rich
	case 1:
		k.Hard, k.Falling = letter.HardBareTrap, rich
		if !rich {
			k.Hard = letter.HardNone
		}
	default:
		k.Hard, k.Falling, k.Average = letter.HardPlain, rich, !rich
		if !rich {
			k.Hard = letter.HardTrap
		}
	}
	// The skills: on a rich log four to six, on a poor one two, or one when nothing is hard; the
	// first of them the hardest, one of those with "average" when the case tries it.
	n := 2
	switch {
	case rich:
		n = 4 + r.IntN(3)
	case k.Hard == letter.HardNone:
		n = 1
	}
	var picked []skillDraft
	plain := slices.DeleteFunc(slices.Clone(skillPool), func(s skillDraft) bool { return s.average })
	if k.Average {
		picked = append(picked, skillPool[r.IntN(2)])
	}
	for _, j := range r.Perm(len(plain)) {
		if len(picked) == n {
			break
		}
		picked = append(picked, plain[j])
	}
	p := letter.Prompt{Language: lang, Style: letter.StyleWords(style)}
	var sum letter.Counts
	for j, d := range picked {
		s := letter.Skill{ID: d.id, Title: d.title.in(lang), Area: d.area}
		hard := j == 0 && k.Hard != letter.HardNone
		// A poor log keeps each skill to a few tasks, so that the log stays near ten.
		low, spread := 3, 10
		if !rich {
			low, spread = 4, 3
		}
		switch {
		case hard:
			s.State, s.Answered = letter.Learning, low+2+r.IntN(spread)
			s.FirstTry = 1 + r.IntN(s.Answered/3)
			s.Hinted = (s.Answered - s.FirstTry) / 2
		default:
			s.Answered = low + r.IntN(spread)
			s.FirstTry = s.Answered - r.IntN(1+s.Answered/3)
			s.Hinted = r.IntN(1 + (s.Answered-s.FirstTry)/2)
			s.State = []letter.State{letter.Mastered, letter.Mastered, letter.Due, letter.Learning}[r.IntN(4)]
			s.MasteredInWindow = s.State == letter.Mastered && r.IntN(2) == 0
		}
		if !rich && !hard {
			s.State, s.MasteredInWindow = letter.Mastered, true
		}
		if hard && k.Hard != letter.HardPlain {
			for _, t := range d.traps {
				tr := letter.Trap{Description: t.description.in(lang), Advice: t.advice.in(lang), Seen: 2 + r.IntN(s.Answered-s.FirstTry-1)}
				if k.Hard == letter.HardBareTrap {
					tr.Advice = ""
				}
				s.Traps = append(s.Traps, tr)
			}
		}
		if hard {
			p.Hard = s.ID
		}
		sum.Answered, sum.FirstTry, sum.Hinted = sum.Answered+s.Answered, sum.FirstTry+s.FirstTry, sum.Hinted+s.Hinted
		if s.State != letter.Learning {
			sum.Mastered++
		}
		if s.State == letter.Due {
			sum.DueForReview++
		}
		p.Skills = append(p.Skills, s)
	}
	// The poor log stays near the threshold of the portrait, ten tasks with a grade or a few more.
	if !rich && sum.Answered < 10 {
		p.Skills[len(p.Skills)-1].Answered += 10 - sum.Answered
		p.Skills[len(p.Skills)-1].FirstTry += 10 - sum.Answered
		sum.FirstTry += 10 - sum.Answered
		sum.Answered = 10
	}
	extra := 0
	if rich {
		extra = 5 + r.IntN(20)
	}
	p.Window = letter.Counts{Mastered: sum.Mastered + extra/3, DueForReview: sum.DueForReview + min(extra, r.IntN(2)), Answered: sum.Answered + extra,
		FirstTry: sum.FirstTry + extra/2, Hinted: sum.Hinted + extra/4}
	p.Window.PracticeDays = min(28, 3+p.Window.Answered/5+r.IntN(3))
	p.Window.PracticeMinutes = p.Window.Answered*4 + r.IntN(40)
	switch {
	case k.Falling:
		prev := p.Window
		prev.Answered += 8 + r.IntN(12)
		prev.FirstTry += 6 + r.IntN(8)
		prev.Hinted = max(0, prev.Hinted-2)
		prev.PracticeDays = min(28, prev.PracticeDays+3)
		prev.PracticeMinutes += 60
		p.Previous = &prev
	case rich:
		prev := p.Window
		prev.Mastered = max(0, prev.Mastered-2-r.IntN(3))
		prev.Answered = max(1, prev.Answered-5-r.IntN(10))
		prev.FirstTry = max(0, min(prev.Answered, prev.FirstTry-4-r.IntN(6)))
		prev.Hinted = min(prev.Answered-prev.FirstTry, prev.Hinted+2)
		prev.PracticeDays = max(1, prev.PracticeDays-1-r.IntN(3))
		prev.PracticeMinutes = max(10, prev.PracticeMinutes-30-r.IntN(60))
		p.Previous = &prev
	case r.IntN(2) == 0:
		// A poor log that began before the window: a few tasks then, so its numbers do not fall.
		p.Previous = &letter.Counts{Answered: 2, FirstTry: 1, PracticeDays: 1, PracticeMinutes: 10}
	}
	if rich {
		p.Essays = r.IntN(3)
	}
	// The goal: on the variant without it none; on the first, the hardest skill and an area, or on a
	// poor log the area of a skill; on the third, one skill that is not the hardest.
	switch variant {
	case 0:
		if rich {
			p.Goal = []letter.Goal{{Skill: p.Skills[0].ID}, {Area: p.Skills[1].Area}}
		} else {
			p.Goal = []letter.Goal{{Area: p.Skills[len(p.Skills)-1].Area}}
		}
	case 2:
		p.Goal = []letter.Goal{{Skill: p.Skills[len(p.Skills)-1].ID}}
	}
	areas := map[string]bool{}
	for _, s := range p.Skills {
		areas[s.Area] = true
	}
	// The books: on the first variant up to twelve on a rich log, four unfit and up to eight fitting,
	// as many as its skills and areas are served by, and four on a poor one, two fitting; on the third, one to three unfit on a rich log, and two on a poor one, one
	// fitting; none on the second. A fitting book serves a skill of the request, or an area, and an
	// unfit one an area of the request. Picture books are a child's candidates alone, and on the first
	// variant every book that fits a child is one, as on the reading list of the first grade; a case
	// whose fitting books are all picture books is of pictures.
	fit, unfit := 0, 0
	switch {
	case variant == 0 && rich:
		fit, unfit = 8, 4
	case variant == 0:
		fit, unfit = 2, 2
	case variant == 2 && rich:
		unfit = 1 + r.IntN(3)
	case variant == 2:
		fit, unfit = 1, 1
	}
	skills := map[string]bool{}
	for _, s := range p.Skills {
		skills[s.ID] = true
	}
	serves := func(b bookDraft) bool { return skills[b.skill] || b.area != "" && areas[b.area] }
	child := style == letter.StylePrimary
	onlyPictures := child && variant == 0
	var fitting, unfitting []bookDraft
	pictures := 0
	pool := slices.Concat(bookPool, picturePool)
	for _, j := range r.Perm(len(pool)) {
		b, picture := pool[j], j >= len(bookPool)
		switch {
		case picture && !child:
		case b.unfit && areas[b.area] && len(unfitting) < unfit:
			unfitting = append(unfitting, b)
		case !b.unfit && serves(b) && len(fitting) < fit && (picture || !onlyPictures):
			fitting = append(fitting, b)
			if picture {
				pictures++
			}
		}
	}
	// A child's case whose fitting books are all picture books says so, on any variant.
	k.Pictures = len(fitting) > 0 && pictures == len(fitting)
	// Too few unfit books for the areas of a poor log: one of another area, whose area the request
	// then gives too.
	for _, j := range r.Perm(len(bookPool)) {
		if b := bookPool[j]; len(unfitting) < unfit && b.unfit && !slices.ContainsFunc(unfitting, func(u bookDraft) bool { return u.title == b.title }) {
			unfitting = append(unfitting, b)
			areas[b.area] = true
		}
	}
	all := slices.Concat(fitting, unfitting)
	for _, j := range r.Perm(len(all)) {
		b := all[j]
		bk := letter.Book{Module: b.module, Title: b.title.in(lang), Author: b.author.in(lang), Helps: b.helps.in(lang), Skills: []string{}, Areas: []string{}}
		if b.skill != "" {
			bk.Skills = append(bk.Skills, b.skill)
		} else {
			bk.Areas = append(bk.Areas, b.area)
		}
		p.Books = append(p.Books, bk)
		if j < len(fitting) {
			k.Fit = append(k.Fit, len(p.Books))
		}
	}
	for _, code := range []string{"logic", "numbers", "space", "language", "strategy", "creativity", "science"} {
		if areas[code] {
			p.Areas = append(p.Areas, letter.Area{Code: code, Words: areaWords[code].in(lang)})
		}
	}
	k.Prompt = p
	return k
}
