package gen

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/altnovatrail/tutor/internal/drawset"
	"github.com/altnovatrail/tutor/internal/sample"
)

// The files of the sets of the drawing are what the generator makes of their seeds, byte for byte, and
// tutor-eval gen paper-drawings makes them again; it takes the kinds in turn, each in both languages
// alike, and every case of any seed is one the set's reader takes, so that its sheet can be drawn.
func TestDrawings(t *testing.T) {
	files := map[uint64]string{934: "paper-drawings.json", 935: "paper-drawings-2.json"}
	for _, seed := range []uint64{934, 935, 1, 2, 3} {
		s, err := Drawings(42, seed)
		if err != nil {
			t.Fatal(err)
		}
		data, err := sample.Marshal(s)
		if err != nil {
			t.Fatal(err)
		}
		if name, ok := files[seed]; ok {
			if got, err := os.ReadFile(filepath.Join("..", "..", "eval", name)); err != nil || !bytes.Equal(data, got) {
				t.Errorf("eval/%s is not what the generator makes of its seed, %d: %v", name, seed, err)
			}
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
