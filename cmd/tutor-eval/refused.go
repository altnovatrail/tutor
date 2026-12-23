package main

import (
	"fmt"

	"github.com/altnovatrail/tutor/internal/evalsample"
	"github.com/altnovatrail/tutor/internal/runner"
)

// refusedOf names a sample refused, by what it is, with its reason and in words what of it is
// refused: nothing of the handwriting.
func refusedOf(what string, n int, r *evalsample.Refusal) string {
	return fmt.Sprintf("%s %d (%s: %s)", what, n, evalsample.Reason(r.Reason), r.Detail)
}

// refusal is a sample a run refuses: how the run names it before it asks, and how the record of
// the run names it, for the runner's report.
type refusal struct {
	line   string
	record runner.Refused
}

// refusalOf is a sample the run refuses, by what it is and its number, its set when the run reads
// several, and its file.
func refusalOf(what string, n int, set, file string, r *evalsample.Refusal) refusal {
	return refusal{line: refusedOf(what, n, r), record: runner.Refused{Set: set, Sample: r.Sample, File: file, Reason: r.Reason.String(), Detail: r.Detail}}
}

// recordsOf are the refused samples as the record of the run names them.
func recordsOf(refused []refusal) []runner.Refused {
	var out []runner.Refused
	for _, r := range refused {
		out = append(out, r.record)
	}
	return out
}
