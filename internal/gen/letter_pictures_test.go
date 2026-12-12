package gen

import (
	"slices"
	"testing"

	"github.com/altnovatrail/tutor/internal/letter"
)

// Picture books are a child's candidates alone: on the first variant every book that fits a child in
// primary school is a picture book, and some fit; a case is of pictures exactly when its fitting
// books are all picture books; a teenager's and an adult's cases hold none.
func TestLetterPictureBooks(t *testing.T) {
	picture := map[string]bool{}
	for _, b := range picturePool {
		picture[b.title.en], picture[b.title.ru] = true, true
	}
	for _, seed := range []uint64{537, 1, 2, 99} {
		cs, err := Letter(seed)
		if err != nil {
			t.Fatalf("seed %d: %v", seed, err)
		}
		pictures := 0
		for i, k := range cs.Cases {
			var fit, all []bool
			for n, b := range k.Prompt.Books {
				all = append(all, picture[b.Title])
				if slices.Contains(k.Fit, n+1) {
					fit = append(fit, picture[b.Title])
				}
			}
			allPictures := len(fit) > 0 && !slices.Contains(fit, false)
			if k.Pictures {
				pictures++
			}
			switch {
			case k.Pictures != allPictures:
				t.Errorf("seed %d, %s: of pictures %t, fitting %v", seed, k.ID, k.Pictures, fit)
			case k.Style != letter.StylePrimary && slices.Contains(all, true):
				t.Errorf("seed %d, %s: a picture book among a %s's candidates", seed, k.ID, k.Style)
			case k.Style == letter.StylePrimary && i/12 == 0 && !k.Pictures:
				t.Errorf("seed %d, %s: a child's first variant not of pictures", seed, k.ID)
			}
		}
		if pictures < 4 {
			t.Errorf("seed %d: %d cases of picture books, want 4 at least", seed, pictures)
		}
	}
}

// A pictures.json that does not read, or names a field the books do not have, stops the build of
// the set at once.
func TestPicturesOfRefusesABrokenFile(t *testing.T) {
	for _, data := range []string{`[{`, `[{"module": "m", "pages": 3}]`} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s: read without a panic", data)
				}
			}()
			picturesOf([]byte(data))
		}()
	}
	if got := picturesOf([]byte(`[{"module": "m", "title": {"en": "A", "ru": "Б"}, "area": "logic"}]`)); len(got) != 1 || got[0].title.ru != "Б" || got[0].area != "logic" {
		t.Errorf("one book read as %+v", got)
	}
}
