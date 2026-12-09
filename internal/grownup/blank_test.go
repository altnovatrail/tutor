package grownup

import (
	"image"
	"image/color"
	"image/draw"
	"slices"
	"testing"
)

// paper is a white work of the size with the rows given painted in the colour across a part of
// its width.
func paper(w, h int, c color.Color, rows ...[2]int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	for _, r := range rows {
		draw.Draw(img, image.Rect(w/3, r[0], w/3+5, r[1]), image.NewUniform(c), image.Point{}, draw.Src)
	}
	return img
}

// Below the task's picture, grey, and between two strokes the work is blank, and so is its bottom;
// a gap lower than MinBlank is no band; a pale tint is something there, and a pixel lighter than
// it in every channel is not.
func TestBlankBands(t *testing.T) {
	grey := color.RGBA{R: 200, G: 200, B: 200, A: 255}
	got := BlankBands(paper(400, 600, grey, [2]int{0, 140}, [2]int{300, 310}, [2]int{330, 340}))
	want := []Band{{From: 140, To: 300}, {From: 340, To: 600}}
	if !slices.Equal(got, want) {
		t.Errorf("the bands are %v, want %v", got, want)
	}
	if got := BlankBands(paper(400, 200, color.RGBA{R: 255, G: 250, B: 200, A: 255}, [2]int{50, 60})); !slices.Equal(got, []Band{{From: 0, To: 50}, {From: 60, To: 200}}) {
		t.Errorf("a marker's tint: %v", got)
	}
	if got := BlankBands(paper(400, 200, color.RGBA{R: 240, G: 240, B: 240, A: 255}, [2]int{50, 60})); !slices.Equal(got, []Band{{From: 0, To: 200}}) {
		t.Errorf("a pixel lighter than the level: %v", got)
	}
	if got := BlankBands(image.NewGray(image.Rect(0, 0, 400, 200))); len(got) != 0 {
		t.Errorf("a black work has the bands %v", got)
	}
	// A picture of another kind is read pixel by pixel, to the same bands.
	other := image.NewNRGBA(image.Rect(0, 0, 400, 600))
	draw.Draw(other, other.Bounds(), paper(400, 600, grey, [2]int{0, 140}, [2]int{300, 310}, [2]int{330, 340}), image.Point{}, draw.Src)
	if got := BlankBands(other); !slices.Equal(got, want) {
		t.Errorf("an NRGBA work: %v", got)
	}
	// The bounds of a picture need not start at the origin: the bands are in its own pixels.
	sub := paper(400, 600, grey, [2]int{0, 140}).SubImage(image.Rect(0, 100, 400, 600))
	if got := BlankBands(sub); !slices.Equal(got, []Band{{From: 40, To: 500}}) {
		t.Errorf("a picture off the origin: %v", got)
	}
}

// Of more bands than MaxBlankBands, the tallest are named, top down.
func TestBlankBandsTallest(t *testing.T) {
	var rows [][2]int
	y := 0
	for i := 0; i <= MaxBlankBands; i++ {
		y += MinBlank + i
		rows = append(rows, [2]int{y, y + 1})
		y++
	}
	got := BlankBands(paper(100, y, color.Black, rows...))
	if len(got) != MaxBlankBands || got[0].To-got[0].From != MinBlank+1 || got[len(got)-1].From != float64(rows[MaxBlankBands-1][1]) {
		t.Errorf("the bands are %v", got)
	}
	for i := 1; i < len(got); i++ {
		if got[i].From <= got[i-1].From {
			t.Errorf("the bands are not top down: %v", got)
		}
	}
}
