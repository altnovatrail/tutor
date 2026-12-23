package gen_test

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/altnovatrail/tutor/internal/gen"
	"github.com/altnovatrail/tutor/internal/letter"
	"github.com/altnovatrail/tutor/internal/sample"
)

// The file of the set of the letter is what the generator makes of the seed 537, byte for byte:
// tutor-eval gen letter makes it again.
func TestLetterFile(t *testing.T) {
	cs, err := gen.Letter(537)
	if err != nil {
		t.Fatal(err)
	}
	want, err := sample.Marshal(cs)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join("..", "..", "eval", "letter-cases.json")); err != nil || !bytes.Equal(got, want) {
		t.Errorf("eval/letter-cases.json is not what the generator makes of its seed: %v", err)
	}
}

// The numbers of the cases agree with one another on every seed, not of the set's alone: a prompt is
// edited on the cases of others.
func TestLetterOfManySeeds(t *testing.T) {
	for seed := range uint64(400) {
		if _, err := gen.Letter(seed); err != nil {
			t.Errorf("seed %d: %v", seed, err)
		}
	}
}

// The set covers every axis on every seed: the three styles alike, two in three cases of a child's
// style; both languages alike; a rich log and a poor one alike; with a goal and without; with
// candidates of books — twelve on a rich log, some unfit — and without, and all unfit, picture books
// for a child among them (TestLetterPictureBooks); the hardest
// skill with a trap and advice, a trap alone, no trap and none; "average" in a text of a module; and
// numbers that fall. A poor log stays near the threshold, a rich one holds several skills and the 28
// days before. Each case passes its check, the same seed gives the same set and another seed
// another.
func TestLetter(t *testing.T) {
	for _, seed := range []uint64{537, 1, 2, 99} {
		cs, err := gen.Letter(seed)
		if err != nil {
			t.Fatalf("seed %d: %v", seed, err)
		}
		if len(cs.Cases) != gen.LetterCases || cs.Check() != nil {
			t.Fatalf("seed %d: %d cases, %v", seed, len(cs.Cases), cs.Check())
		}
		count := map[string]int{}
		for _, k := range cs.Cases {
			p := k.Prompt
			count["style "+string(k.Style)]++
			count["lang "+p.Language]++
			count["hard "+string(k.Hard)]++
			if k.Rich {
				count["rich"]++
				if len(p.Skills) < 4 || p.Previous == nil || p.Window.Answered < 20 {
					t.Errorf("seed %d, %s: a rich log of %d skills, %d tasks, the 28 days before %v", seed, k.ID, len(p.Skills), p.Window.Answered, p.Previous)
				}
			} else if len(p.Skills) > 2 || p.Window.Answered < 10 || p.Window.Answered > 15 {
				t.Errorf("seed %d, %s: a poor log of %d skills and %d tasks", seed, k.ID, len(p.Skills), p.Window.Answered)
			}
			if len(p.Goal) > 0 {
				count["goal"]++
			}
			switch {
			case len(p.Books) == 0:
				count["no books"]++
			case len(k.Fit) == 0:
				count["all unfit"]++
			case len(k.Fit) < len(p.Books):
				count["some unfit"]++
			}
			if len(p.Books) == letter.MaxCandidates {
				count["twelve"]++
			}
			if k.Average {
				count["average"]++
			}
			if k.Falling {
				count["falling"]++
			}
		}
		for name, want := range map[string]int{"style primary": 12, "style teenager": 12, "style adult": 12, "lang en": 18, "lang ru": 18, "rich": 18, "goal": 24,
			"no books": 12, "all unfit": 6, "some unfit": 18, "hard trap": 18, "hard bare-trap": 6, "hard plain": 6, "hard none": 6, "average": 12, "falling": 12} {
			if count[name] != want {
				t.Errorf("seed %d: %d cases of %s, want %d", seed, count[name], name, want)
			}
		}
		if count["twelve"] == 0 {
			t.Errorf("seed %d: no case offers twelve candidates", seed)
		}
	}
	a, _ := gen.Letter(7)
	b, _ := gen.Letter(7)
	c, _ := gen.Letter(8)
	if !reflect.DeepEqual(a, b) || reflect.DeepEqual(a.Cases, c.Cases) {
		t.Error("the same seed gives another set, or another seed the same")
	}
	// Each case names only skills, areas and books of the request, as its check holds.
	for _, k := range a.Cases {
		if _, err := letter.RequestOf(k.Prompt); err != nil || slices.ContainsFunc(k.Fit, func(n int) bool { return n > len(k.Prompt.Books) }) {
			t.Errorf("%s: %v", k.ID, err)
		}
	}
}
