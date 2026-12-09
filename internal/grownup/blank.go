package grownup

import (
	"image"
	"sort"
)

// The bands of the work blank across its whole width: a row is blank when no pixel of it is darker
// than blankLevel in any channel, so that the grey of the task's picture, a marker's tint and a
// stroke's anti-aliased edge all count as something there. A band lower than MinBlank rows holds no
// line of writing with its margins and is not named; of more than MaxBlankBands, the tallest are.
const (
	blankLevel    = 0xeb
	MinBlank      = 32
	MaxBlankBands = 12
)

// BlankBands are the bands of rows of the work blank across its whole width, top down, in its
// pixels: From the first blank row, To the row past the last. The model reads the work by eye and
// takes a band below the task's picture for one it cannot see the end of; these numbers are exact.
func BlankBands(work image.Image) []Band {
	b := work.Bounds()
	var bands []Band
	start := -1
	for y := b.Min.Y; y <= b.Max.Y; y++ {
		if y < b.Max.Y && blankRow(work, y) {
			if start < 0 {
				start = y
			}
			continue
		}
		if start >= 0 && y-start >= MinBlank {
			bands = append(bands, Band{From: float64(start - b.Min.Y), To: float64(y - b.Min.Y)})
		}
		start = -1
	}
	if len(bands) > MaxBlankBands {
		sort.SliceStable(bands, func(i, j int) bool { return bands[i].To-bands[i].From > bands[j].To-bands[j].From })
		bands = bands[:MaxBlankBands]
		sort.Slice(bands, func(i, j int) bool { return bands[i].From < bands[j].From })
	}
	return bands
}

// blankRow tells a row of the work with no pixel darker than blankLevel in any channel. The PNG
// of a work decodes to RGBA or Gray, whose bytes are read directly: At boxes every pixel, which on the
// largest work takes a tenth of a second.
func blankRow(work image.Image, y int) bool {
	b := work.Bounds()
	switch img := work.(type) {
	case *image.RGBA:
		at := img.PixOffset(b.Min.X, y)
		for _, v := range img.Pix[at : at+4*b.Dx()] {
			if v < blankLevel {
				return false
			}
		}
		return true
	case *image.Gray:
		at := img.PixOffset(b.Min.X, y)
		for _, v := range img.Pix[at : at+b.Dx()] {
			if v < blankLevel {
				return false
			}
		}
		return true
	}
	for x := b.Min.X; x < b.Max.X; x++ {
		r, g, bl, _ := work.At(x, y).RGBA()
		if r>>8 < blankLevel || g>>8 < blankLevel || bl>>8 < blankLevel {
			return false
		}
	}
	return true
}
