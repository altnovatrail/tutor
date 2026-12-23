// Package gen builds the synthetic sets of the measurements, as many cases as a run needs, each
// with its truth by construction, from numbers drawn at random. No model writes a word of them. The
// same seed builds the same set again, on any machine.
package gen

import (
	"math/rand/v2"

	"github.com/altnovatrail/tutor/internal/sample"
)

// newRand is the source of the random numbers of a set, from the seed, as synth draws its own.
func newRand(seed, stream uint64) *rand.Rand { return rand.New(rand.NewPCG(seed, stream)) }

// devCount is how many of n cases go to the development: one in fifteen, rounded up, and the rest
// to the test. A run of hundreds needs few to try a prompt on, and every one more in the test
// narrows the bound of its measures.
func devCount(n int) int { return (n + 14) / 15 }

// partOf is the part of the measurement of the i-th of n cases, from 0.
func partOf(i, n int) string {
	if i < devCount(n) {
		return sample.PartDev
	}
	return sample.PartTest
}

// between is a whole number from lo to hi, both included.
func between(rng *rand.Rand, lo, hi int) int { return lo + rng.IntN(hi-lo+1) }

// gcd is the greatest common divisor of two whole numbers above zero.
func gcd(a, b int) int {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}
