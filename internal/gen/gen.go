// Package gen builds the synthetic sets of the extended measurement: pages of the workbook in the
// format tutor-workbook, as many as a run needs, each with its truth by construction. A page's
// numbers are drawn at random, and every box is written as its scenario says. No model writes a
// word of them. The same seed builds the same set again, on any machine.
package gen

import (
	"math/rand/v2"

	"github.com/altnovatrail/tutor/internal/sample"
)

// workbookStream is the stream of the random numbers of the pages.
const workbookStream = 94

// newRand is the source of the random numbers of a set, from the seed, as synth draws its own.
func newRand(seed, stream uint64) *rand.Rand { return rand.New(rand.NewPCG(seed, stream)) }

// devCount is how many of n pages go to the development: one in fifteen, rounded up, and the rest
// to the test. eval/workbook.json gives a quarter to the development,
// but a run of hundreds needs few to try a prompt on, and every one more in the test narrows the
// bound of its measures.
func devCount(n int) int { return (n + 14) / 15 }

// partOf is the part of the measurement of the i-th of n pages, from 0.
func partOf(i, n int) string {
	if i < devCount(n) {
		return sample.PartDev
	}
	return sample.PartTest
}
