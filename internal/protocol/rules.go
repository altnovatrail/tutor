package protocol

import (
	"slices"

	evalv1 "github.com/altnovatrail/spec/contracts/novatrail/eval/v1"
	observationv1 "github.com/altnovatrail/spec/contracts/novatrail/observation/v1"

	"github.com/altnovatrail/tutor/internal/lines"
)

// The numbers of the rule of snapping, as the vectors repeat them. A box of a model,
// widened by SnapMargin thousandths of the height of the digits drawn, takes a stroke when it holds
// SnapAbove / SnapBelow of its points or more. The margin and the share are parameters of eval,
// which eval may choose anew by its own data, and a new choice comes in a new package.
const (
	SnapMargin = 250
	SnapAbove  = 2
	SnapBelow  = 3
	// snapCeiling is the highest h_med the scale of a crop takes, in tenths: 100 units, by the rule
	// of the crop, which internal/render follows too.
	snapCeiling = 1000
)

// tenthsBox is the box of points in whole tenths of a unit; ok is false when there is no point.
func tenthsBox(points []*evalv1.FinalPoint) (b *evalv1.TenthsBox, ok bool) {
	for _, p := range points {
		x, y := int32(lines.Tenths(p.GetX())), int32(lines.Tenths(p.GetY()))
		if b == nil {
			b = &evalv1.TenthsBox{Ymin: y, Xmin: x, Ymax: y, Xmax: x}
			continue
		}
		b.Ymin, b.Xmin, b.Ymax, b.Xmax = min(b.Ymin, y), min(b.Xmin, x), max(b.Ymax, y), max(b.Xmax, x)
	}
	return b, b != nil
}

// Snap is what a box of a model on a crop of the work takes: the IDs of the strokes it takes,
// ascending, and the box of their points in tenths; or none, nil and nil, when it takes no stroke.
// The crop is one of the set, and the strokes are those its set was drawn of. The box is widened
// first by SnapMargin thousandths of the crop's height drawn and takes a stroke when it holds k of
// its n points, k ≥ 1 and SnapBelow × k ≥ SnapAbove × n. In eval, the strokes are those a history
// of writing shows, never a sample's final geometry, whose points may be other than those that
// came.
func Snap(set *evalv1.CropSet, crop *evalv1.Crop, box *observationv1.CropBox, strokes []*evalv1.FinalStroke) ([]int32, *evalv1.TenthsBox) {
	B := set.GetInkBox()
	H := min(int64(set.GetBundleMedian()), snapCeiling)
	D, w, h := int64(crop.GetDrawnHeight()), int64(crop.GetWidth()), int64(crop.GetHeight())
	my, mx := int64(crop.GetMarginTop()), int64(crop.GetMarginLeft())
	mu := SnapMargin * D
	holds := func(p *evalv1.FinalPoint) bool {
		X := 1000 * ((lines.Tenths(p.GetX())-int64(B.GetXmin()))*D + mx*H)
		Y := 1000 * ((lines.Tenths(p.GetY())-int64(B.GetYmin()))*D + my*H)
		return (int64(box.GetXmin())*w-mu)*H <= X && X <= (int64(box.GetXmax())*w+mu)*H &&
			(int64(box.GetYmin())*h-mu)*H <= Y && Y <= (int64(box.GetYmax())*h+mu)*H
	}
	var ids []int32
	var points []*evalv1.FinalPoint
	for _, st := range strokes {
		k, n := 0, len(st.GetPoints())
		for _, p := range st.GetPoints() {
			if holds(p) {
				k++
			}
		}
		if k >= 1 && SnapBelow*k >= SnapAbove*n {
			ids = append(ids, st.GetId())
			points = append(points, st.GetPoints()...)
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	slices.Sort(ids)
	b, _ := tenthsBox(points)
	return ids, b
}
