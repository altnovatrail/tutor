package gen

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/altnovatrail/tutor/internal/drawset"
	"github.com/altnovatrail/tutor/internal/sample"
)

// The file of the set of the drawing is what the generator makes of its seed, byte for byte, and
// tutor-eval gen paper-drawings makes it again; it takes the kinds in turn, each in both languages
// alike, and every case of any seed is one the set's reader takes, so that its sheet can be drawn.
func TestDrawings(t *testing.T) {
	file := filepath.Join("..", "..", "eval", "paper-drawings.json")
	got, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	for _, seed := range []uint64{934, 1, 2, 3} {
		s, err := Drawings(42, seed)
		if err != nil {
			t.Fatal(err)
		}
		data, err := sample.Marshal(s)
		if err != nil {
			t.Fatal(err)
		}
		if (seed == 934) != bytes.Equal(data, got) {
			t.Errorf("eval/paper-drawings.json is not what the generator makes of its seed, or is another's, %d", seed)
		}
		path := filepath.Join(t.TempDir(), "set.json")
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := drawset.Read(path); err != nil {
			t.Errorf("seed %d: %v", seed, err)
		}
		of := map[string]int{}
		for i, c := range s.Cases {
			if c.Kind != drawset.Kinds[i%len(drawset.Kinds)] {
				t.Errorf("seed %d: case %d is %s", seed, i+1, c.Kind)
			}
			of[c.Kind+" "+c.Lang]++
		}
		if len(of) != 2*len(drawset.Kinds) || of["grid en"] != 3 || of["off_task ru"] != 3 {
			t.Errorf("seed %d: %v", seed, of)
		}
	}
}
