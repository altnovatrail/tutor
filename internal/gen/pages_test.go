package gen

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/altnovatrail/tutor/internal/pageset"
	"github.com/altnovatrail/tutor/internal/sample"
)

// The file of the pages is what the generator makes of its seed, byte for byte, and its reader takes
// it.
func TestPagesFile(t *testing.T) {
	path := filepath.Join("..", "..", "eval", "paper-pages.json")
	s, err := Pages(35, 1)
	if err != nil {
		t.Fatal(err)
	}
	data, err := sample.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, data) {
		t.Errorf("eval/paper-pages.json is not what the generator makes of its seed: %v", err)
	}
	if _, err := pageset.Read(path); err != nil {
		t.Error(err)
	}
}

// The set of pages is the same of the same seed, takes the layouts, the languages and the turns in
// turn, and names every sum's instruction; a page of text has no task.
func TestPages(t *testing.T) {
	s, err := Pages(70, 5)
	if err != nil {
		t.Fatal(err)
	}
	again, _ := Pages(70, 5)
	other, _ := Pages(70, 6)
	if !reflect.DeepEqual(s, again) || reflect.DeepEqual(s.Pages, other.Pages) || len(s.Pages) != 70 || s.Seed != 5 {
		t.Fatal("the set does not follow its seed")
	}
	for i, p := range s.Pages {
		if p.Number != i+1 || p.Layout != pageset.Layouts[i%len(pageset.Layouts)] || p.Lang != []string{"en", "ru"}[i%2] {
			t.Errorf("page %d is %d, %s in %s", i+1, p.Number, p.Layout, p.Lang)
		}
		if p.Request == "" && p.Turn != turns[i%len(turns)] {
			t.Errorf("page %d is turned by %d", p.Number, p.Turn)
		}
		tasks := 0
		for j, b := range p.Blocks {
			if b.Role != pageset.RoleTask {
				continue
			}
			tasks++
			if b.Column > 0 && (b.Instruction == 0 || p.Blocks[b.Instruction-1].Role != pageset.RoleInstruction) {
				t.Errorf("page %d, block %d: a sum of no instruction", p.Number, j+1)
			}
		}
		if none := p.Layout == pageset.LayoutNoTask; none != (tasks == 0) {
			t.Errorf("page %d, %s, has %d tasks", p.Number, p.Layout, tasks)
		}
	}
}

// Two of every five pages of a layout with several separate tasks come with a request, upright, that
// leaves out just the tasks it does not ask for; a page of rows or of text comes with none.
func TestPagesWithARequest(t *testing.T) {
	s, err := Pages(70, 5)
	if err != nil {
		t.Fatal(err)
	}
	requests := map[string]int{}
	for _, p := range s.Pages {
		var tasks []pageset.Block
		var asked []int
		for _, b := range p.Blocks {
			if b.Role == pageset.RoleTask {
				if tasks = append(tasks, b); !b.LeftOut {
					asked = append(asked, len(tasks))
				}
			}
		}
		if p.Request == "" {
			if len(asked) != len(tasks) {
				t.Errorf("page %d leaves tasks out without a request", p.Number)
			}
			continue
		}
		requests[p.Layout]++
		if p.Turn != 0 {
			t.Errorf("page %d has a request and is turned by %d", p.Number, p.Turn)
		}
		switch p.Layout {
		case pageset.LayoutSums, pageset.LayoutRule:
			for i, b := range tasks {
				if b.LeftOut == (b.Column == 1) {
					t.Errorf("page %d, task %d of the column %d: left out %v", p.Number, i+1, b.Column, b.LeftOut)
				}
			}
		case pageset.LayoutProblems, pageset.LayoutChoices:
			if !reflect.DeepEqual(asked, []int{2}) {
				t.Errorf("page %d asks for the tasks %v, not the second", p.Number, asked)
			}
		case pageset.LayoutMixed:
			if !reflect.DeepEqual(asked, []int{len(tasks)}) || !strings.HasPrefix(tasks[len(tasks)-1].Lines[0], "3. ") {
				t.Errorf("page %d asks for the tasks %v of %d, not the last", p.Number, asked, len(tasks))
			}
		}
	}
	want := map[string]int{pageset.LayoutSums: 4, pageset.LayoutProblems: 4, pageset.LayoutChoices: 4, pageset.LayoutRule: 4, pageset.LayoutMixed: 4}
	if !reflect.DeepEqual(requests, want) {
		t.Errorf("the requests by layout are %v, want %v", requests, want)
	}
}
