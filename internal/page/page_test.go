package page

import (
	"bytes"
	"image"
	"image/png"
	"testing"

	"github.com/altnovatrail/tutor/provider"
)

// A line prints within the box it gives, a stacked fraction taller than text, and every sign of the
// sets is in the font; the learner's ink goes over the print, in blue.
func TestPrint(t *testing.T) {
	s := New(600, 200)
	box := s.Print(`2\frac{1}{4} + \frac{3}{8} =`, 20, 10, 24, false)
	if w := Width(`2\frac{1}{4} + \frac{3}{8} =`, 24, false); box.Dx() != w || box.Dy() != LineHeight(`\frac{1}{4}`, 24) || LineHeight("12", 24) >= box.Dy() {
		t.Errorf("the box is %v, the width %d", box, w)
	}
	dark := func(s *Sheet, in image.Rectangle) (n, outside, blue int) {
		w, h := s.Size()
		for y := range h {
			for x := range w {
				px := s.img.Pix[s.img.PixOffset(x, y):]
				switch {
				case px[0] > 200:
				case !image.Pt(x, y).In(in):
					outside++
				default:
					n++
					if px[2] > px[0]+60 {
						blue++
					}
				}
			}
		}
		return n, outside, blue
	}
	if n, outside, _ := dark(s, box); n < 200 || outside > 0 {
		t.Errorf("%d dark pixels in the box and %d outside", n, outside)
	}
	for _, line := range []string{"□ − 3 = 7 × 2 ÷ 1", "Округли до десятков: №3 «12»", "Which is greater, 45 or 54?", `\frac{12}{7}`} {
		if !Prints(line) {
			t.Errorf("the font lacks a sign of %q", line)
		}
	}
	if Prints("漢") {
		t.Error("the font holds a character it has none of")
	}
	w, err := Write([]string{"x = 12"}, 7, 32)
	if err != nil {
		t.Fatal(err)
	}
	ww, wh := w.Size()
	on := New(ww+20, wh+20)
	at := on.Put(w, 10, 10)
	if n, outside, blue := dark(on, at); n < 100 || outside > 0 || blue == 0 {
		t.Errorf("the ink: %d dark, %d outside, %d blue", n, outside, blue)
	}
	on.Put(w, ww, wh)
	data, err := on.PNG()
	if err != nil {
		t.Fatal(err)
	}
	if cfg, err := png.DecodeConfig(bytes.NewReader(data)); err != nil || cfg.Width != ww+20 {
		t.Errorf("the PNG: %+v, %v", cfg, err)
	}
}

// A photo is a JPEG the adapters take, the same from the same seed, a quarter turn the other way
// round, and the sheet stays as it was.
func TestPhoto(t *testing.T) {
	s := New(300, 200)
	s.Print("12 + 7 =", 10, 10, 20, true)
	before := bytes.Clone(s.img.Pix)
	a, err := s.Photo(0, 3)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := s.Photo(0, 3)
	c, _ := s.Photo(0, 4)
	if !bytes.Equal(a, b) || bytes.Equal(a, c) || !bytes.Equal(before, s.img.Pix) {
		t.Error("the photo does not follow its seed, or changed the sheet")
	}
	turned, err := s.Photo(-90, 3)
	if err != nil {
		t.Fatal(err)
	}
	if _, w, h, err := provider.Photo(turned, nil); err != nil || w != 200 || h != 300 {
		t.Errorf("the photo turned is %d × %d, %v", w, h, err)
	}
}

// A sheet of a picture is the picture, whose own corner need not be at zero, and what is no picture is
// refused.
func TestOf(t *testing.T) {
	s := New(120, 80)
	s.Print("12", 10, 10, 20, false)
	data, err := s.PNG()
	if err != nil {
		t.Fatal(err)
	}
	of, err := Of(data)
	if err != nil {
		t.Fatal(err)
	}
	if w, h := of.Size(); w != 120 || h != 80 || !bytes.Equal(of.img.Pix, s.img.Pix) {
		t.Errorf("the sheet of the PNG is %d × %d, or another picture", w, h)
	}
	photo, err := s.Photo(90, 1)
	if err != nil {
		t.Fatal(err)
	}
	if of, err = Of(photo); err != nil {
		t.Fatal(err)
	}
	if w, h := of.Size(); w != 80 || h != 120 {
		t.Errorf("the sheet of the photo is %d × %d", w, h)
	}
	if _, err := Of([]byte("no picture")); err == nil {
		t.Error("words are taken for a picture")
	}
}

// A stroke is a line of the pen's colour as wide as asked along its points, nowhere else, round at a
// single point; it leaves print darker than itself, and what runs off the sheet is cut off.
func TestStroke(t *testing.T) {
	at := func(s *Sheet, x, y int) [3]uint8 {
		px := s.img.Pix[s.img.PixOffset(x, y):]
		return [3]uint8{px[0], px[1], px[2]}
	}
	ink, white := [3]uint8{pen.R, pen.G, pen.B}, [3]uint8{0xff, 0xff, 0xff}
	s := New(100, 60)
	s.Stroke([]float32{20, 30, 60, 30, 60, 50}, 4)
	for _, c := range []struct {
		x, y int
		want [3]uint8
	}{{20, 30, ink}, {40, 30, ink}, {40, 31, ink}, {60, 30, ink}, {60, 45, ink}, {40, 34, white}, {40, 26, white}, {15, 30, white}, {40, 45, white}, {60, 55, white}} {
		if got := at(s, c.x, c.y); got != c.want {
			t.Errorf("the pixel at %d, %d is %v, want %v", c.x, c.y, got, c.want)
		}
	}
	if edge := at(s, 40, 32); edge == ink || edge == white {
		t.Errorf("the edge of the stroke is hard: %v", edge)
	}

	dot := New(40, 40)
	dot.Stroke([]float32{20, 20, 20, 20}, 6)
	if at(dot, 20, 20) != ink || at(dot, 22, 20) != ink || at(dot, 20, 18) != ink || at(dot, 23, 23) != white {
		t.Error("a stroke of a single place is no round dot")
	}

	printed := New(40, 40)
	black := [3]uint8{}
	copy(printed.img.Pix[printed.img.PixOffset(20, 20):], black[:])
	printed.Stroke([]float32{0, 20, 200, 20}, 4)
	if at(printed, 20, 20) != black || at(printed, 39, 20) != ink {
		t.Error("the stroke lightens the print, or stops short of the sheet's side")
	}
}
