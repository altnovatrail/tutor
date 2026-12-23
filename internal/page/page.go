// Package page prints the pages and the tasks of the eval sets of paper as a book prints them, in a
// font, and photographs them by code: turned, unevenly lit, with the grain of a camera, as a JPEG. The
// learner's ink goes on them in colour, by synth's hand. The same page comes from the same call on
// any machine but for the last bit of a sum, so a set is one file of words and no folder of pictures.
package page

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"math"
	"math/rand/v2"
	"strings"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"

	"github.com/altnovatrail/tutor/internal/render"
	"github.com/altnovatrail/tutor/internal/sample"
	"github.com/altnovatrail/tutor/internal/synth"
	"github.com/altnovatrail/tutor/provider"
)

// Leading is the height of a line over the size of its letters.
const Leading = 1.6

// fractionLine is the height of a line with a stacked fraction, over the size of its letters.
const fractionLine = 2.6

// Sheet is a white sheet things are printed and written on.
type Sheet struct{ img *image.RGBA }

// New is a blank sheet of w × h px.
func New(w, h int) *Sheet {
	s := &Sheet{img: image.NewRGBA(image.Rect(0, 0, w, h))}
	draw.Draw(s.img, s.img.Bounds(), image.White, image.Point{}, draw.Src)
	return s
}

// Size is the sheet's width and height in pixels.
func (s *Sheet) Size() (w, h int) { return s.img.Rect.Dx(), s.img.Rect.Dy() }

// faces are the faces of the fonts by their size and weight, made once each.
var faces = struct {
	sync.Mutex
	of map[[2]int]font.Face
}{of: map[[2]int]font.Face{}}

// face is the face of size px, bold or not. A face keeps a buffer of its own, so it is used under the
// lock of faces alone.
func face(size int, bold bool) font.Face {
	key, ttf := [2]int{size, 0}, goregular.TTF
	if bold {
		key, ttf = [2]int{size, 1}, gobold.TTF
	}
	if f, ok := faces.of[key]; ok {
		return f
	}
	parsed, err := opentype.Parse(ttf)
	if err != nil {
		panic("page: the font of the Go project does not parse: " + err.Error())
	}
	f, err := opentype.NewFace(parsed, &opentype.FaceOptions{Size: float64(size), DPI: 72})
	if err != nil {
		panic("page: no face of the font: " + err.Error())
	}
	faces.of[key] = f
	return f
}

// piece is a part of a line: a text, or a fraction of a numerator over a denominator.
type piece struct{ text, num, den string }

// pieces are the parts of a line whose fractions are written LaTeX's way, \frac{3}{8}.
func pieces(line string) []piece {
	var out []piece
	for {
		before, rest, ok := strings.Cut(line, `\frac{`)
		if before != "" {
			out = append(out, piece{text: before})
		}
		if !ok {
			return out
		}
		num, rest, _ := strings.Cut(rest, "}{")
		den, rest, _ := strings.Cut(rest, "}")
		out = append(out, piece{num: num, den: den})
		line = rest
	}
}

// Prints tells whether the font holds every character of a line.
func Prints(line string) bool {
	faces.Lock()
	defer faces.Unlock()
	f := face(20, false)
	for _, p := range pieces(line) {
		for _, r := range p.text + p.num + p.den {
			if _, ok := f.GlyphAdvance(r); !ok {
				return false
			}
		}
	}
	return true
}

// LineHeight is the height a line takes, printed at size.
func LineHeight(line string, size int) int {
	if strings.Contains(line, `\frac{`) {
		return int(fractionLine * float64(size))
	}
	return int(Leading * float64(size))
}

// Width is the width of a line printed at size.
func Width(line string, size int, bold bool) int {
	return (*Sheet)(nil).line(line, 0, 0, size, bold)
}

// Print prints a line with its top-left corner at x and y, at size px, and gives the box it took.
func (s *Sheet) Print(line string, x, y, size int, bold bool) image.Rectangle {
	w := s.line(line, x, y, size, bold)
	return image.Rect(x, y, x+w, y+LineHeight(line, size))
}

// line prints a line, or on no sheet measures it alone, and gives its width.
func (s *Sheet) line(line string, x, y, size int, bold bool) int {
	faces.Lock()
	defer faces.Unlock()
	f := face(size, bold)
	height := LineHeight(line, size)
	middle := y + height/2
	put := func(text string, x, baseline int) {
		if s != nil {
			(&font.Drawer{Dst: s.img, Src: image.Black, Face: f, Dot: fixed.P(x, baseline)}).DrawString(text)
		}
	}
	at := x
	for _, p := range pieces(line) {
		if p.den == "" {
			put(p.text, at, middle+size*35/100)
			at += font.MeasureString(f, p.text).Ceil()
			continue
		}
		num, den := font.MeasureString(f, p.num).Ceil(), font.MeasureString(f, p.den).Ceil()
		w := max(num, den) + size/3
		put(p.num, at+(w-num)/2, middle-size*25/100)
		put(p.den, at+(w-den)/2, middle+size)
		if s != nil {
			bar := image.Rect(at, middle-max(size/24, 1), at+w, middle+max(size/24, 1))
			draw.Draw(s.img, bar, image.Black, image.Point{}, draw.Src)
		}
		at += w + size/8
	}
	return at - x
}

// pen is the colour of the learner's ink.
var pen = color.RGBA{R: 0x1d, G: 0x4e, B: 0xd8, A: 0xff}

// Written is a piece of the learner's writing drawn apart from its sheet: how dark each pixel is.
type Written struct{ ink image.Image }

// Size is the width and the height of the writing.
func (w *Written) Size() (width, height int) { return w.ink.Bounds().Dx(), w.ink.Bounds().Dy() }

// Write writes lines in a learner's hand from the seed, their digits digit px high.
func Write(lines []string, seed uint64, digit int) (*Written, error) {
	strokes := synth.Text(lines, sample.Sheet{Width: 1000, Height: 600}, seed)
	crop, err := render.CropOf(strokes, nil, digit)
	if err != nil {
		return nil, fmt.Errorf("page: the writing: %w", err)
	}
	img, err := crop.Draw(strokes)
	if err != nil {
		return nil, fmt.Errorf("page: the writing: %w", err)
	}
	return &Written{ink: img}, nil
}

// Put puts a writing on the sheet with its top-left corner at x and y, over what is there, and gives
// the box it took.
func (s *Sheet) Put(w *Written, x, y int) image.Rectangle {
	b := w.ink.Bounds()
	for dy := range b.Dy() {
		for dx := range b.Dx() {
			dark := 0xff - uint32(color.GrayModel.Convert(w.ink.At(b.Min.X+dx, b.Min.Y+dy)).(color.Gray).Y)
			p := image.Pt(x+dx, y+dy)
			if dark == 0 || !p.In(s.img.Rect) {
				continue
			}
			px := s.img.Pix[s.img.PixOffset(p.X, p.Y):]
			for c, of := range [3]uint8{pen.R, pen.G, pen.B} {
				px[c] = uint8((uint32(px[c])*(0xff-dark) + uint32(of)*dark) / 0xff)
			}
		}
	}
	return image.Rect(x, y, x+b.Dx(), y+b.Dy())
}

// PNG is the sheet as it is, as app sends the work.
func (s *Sheet) PNG() ([]byte, error) {
	var b bytes.Buffer
	err := png.Encode(&b, s.img)
	return b.Bytes(), err
}

// Photo is the sheet as a phone takes it: turned by degrees clockwise, with light that falls off
// across it, the paper off white and the grain of a camera, from the seed, a JPEG.
func (s *Sheet) Photo(degrees int, seed uint64) ([]byte, error) {
	var img *image.RGBA
	if degrees%360 != 0 {
		img = provider.Turn(s.img, degrees)
	} else {
		img = image.NewRGBA(s.img.Rect)
		copy(img.Pix, s.img.Pix)
	}
	rng := rand.New(rand.NewPCG(seed, 934))
	w, h := img.Rect.Dx(), img.Rect.Dy()
	angle, fall := rng.Float64()*2*math.Pi, 0.10+0.15*rng.Float64()
	warm := [3]float64{0.98, 0.96, 0.91}
	for y := range h {
		for x := range w {
			across := (float64(x)/float64(w)-0.5)*math.Cos(angle) + (float64(y)/float64(h)-0.5)*math.Sin(angle)
			light := 0.88 - fall*across
			up, down := rng.Float64(), rng.Float64()
			grain := 5 * (up - down)
			px := img.Pix[img.PixOffset(x, y):]
			for c := range warm {
				px[c] = uint8(min(max((22+float64(px[c])*0.914)*light*warm[c]+grain, 0), 255))
			}
		}
	}
	var b bytes.Buffer
	err := jpeg.Encode(&b, img, &jpeg.Options{Quality: 85})
	return b.Bytes(), err
}

// Of is a sheet of a photo or a picture, a JPEG or a PNG, on which a learner writes.
func Of(data []byte) (*Sheet, error) {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("page: no picture: %w", err)
	}
	s := New(img.Bounds().Dx(), img.Bounds().Dy())
	draw.Draw(s.img, s.img.Bounds(), img, img.Bounds().Min, draw.Src)
	return s, nil
}

// Stroke draws a stroke of the learner's pen, its points across and down in pixels in pairs, joined by
// a line width px wide with a soft edge, over what is there.
func (s *Sheet) Stroke(points []float32, width float64) {
	r := width/2 + 1
	for i := 0; i+3 < len(points); i += 2 {
		x0, y0, x1, y1 := float64(points[i]), float64(points[i+1]), float64(points[i+2]), float64(points[i+3])
		dx, dy := x1-x0, y1-y0
		long := float64(dx*dx) + float64(dy*dy)
		on := image.Rect(int(min(x0, x1)-r), int(min(y0, y1)-r), int(max(x0, x1)+r)+2, int(max(y0, y1)+r)+2).Intersect(s.img.Rect)
		for y := on.Min.Y; y < on.Max.Y; y++ {
			for x := on.Min.X; x < on.Max.X; x++ {
				px, py := float64(x)-x0, float64(y)-y0
				t := 0.0
				if long > 0 {
					t = min(max((float64(px*dx)+float64(py*dy))/long, 0), 1)
				}
				cover := min(max(width/2+0.5-math.Hypot(px-float64(t*dx), py-float64(t*dy)), 0), 1)
				if cover == 0 {
					continue
				}
				at := s.img.Pix[s.img.PixOffset(x, y):]
				for c, of := range [3]uint8{pen.R, pen.G, pen.B} {
					// The sides of a stroke overlap at their joints: the darker of the two stays.
					at[c] = min(at[c], uint8(0xff-float64((0xff-float64(of))*cover)))
				}
			}
		}
	}
}
