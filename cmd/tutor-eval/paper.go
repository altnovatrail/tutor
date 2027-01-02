package main

import (
	"fmt"
	"slices"
	"strings"

	"github.com/altnovatrail/tutor/internal/drawset"
	"github.com/altnovatrail/tutor/internal/pageset"
	"github.com/altnovatrail/tutor/internal/paperset"
	"github.com/altnovatrail/tutor/internal/runner"
	"github.com/altnovatrail/tutor/internal/served"
	"github.com/altnovatrail/tutor/provider/claude"
)

// The sets of a task from paper that gen made, which the runs of its calls read by default: the crops
// of tasks whose statement is read, those with the learner's work to check, the pages whose tasks are
// to be found, the requests of the tutor's words, and the sheets with a grown-up's request to draw. A
// set named -2, -3 or -4 is another seed of one whose failures a prompt or a rule was mended on: the mended
// call is measured on the cases it was not mended on, and the sets before it are given by -paper.
const (
	paperFile      = "eval/paper-gen.json"
	checkFile      = "eval/paper-gen-4.json"
	pagesFile      = "eval/paper-pages.json"
	paperWordsFile = "eval/paper-words-3.json"
	drawingsFile   = "eval/paper-drawings-2.json"
)

// servedKind is a kind of call that a run asks through the library: the kind, the file of its set, and
// how the file is read into the cases of a part.
type servedKind struct {
	served.Kind
	file  string
	cases func(path, part string) (cases []served.Case, seed uint64, err error)
}

// paperCases reads the cases of the set of a task from paper for a kind of call.
func paperCases(kind string) func(path, part string) ([]served.Case, uint64, error) {
	return func(path, part string) ([]served.Case, uint64, error) {
		s, err := paperset.Read(path)
		if err != nil {
			return nil, 0, err
		}
		cases, err := paperset.CasesOf(kind, s, part)
		return cases, s.Seed, err
	}
}

// servedKinds are the kinds of call asked through the library, in the order of a task from paper.
func servedKinds() []servedKind {
	kinds := []servedKind{{pageset.Kind(), pagesFile, func(path, part string) ([]served.Case, uint64, error) {
		s, err := pageset.Read(path)
		if err != nil {
			return nil, 0, err
		}
		cases, err := pageset.Cases(s, part)
		return cases, s.Seed, err
	}}}
	for _, k := range paperset.CallKinds() {
		file := paperFile
		if k.Name == paperset.CallCheck {
			file = checkFile
		}
		kinds = append(kinds, servedKind{k, file, paperCases(k.Name)})
	}
	return append(kinds, servedKind{paperset.WordsKind(), paperWordsFile, func(path, part string) ([]served.Case, uint64, error) {
		s, err := paperset.ReadWords(path)
		if err != nil {
			return nil, 0, err
		}
		return paperset.WordsCases(s, part), s.Seed, nil
	}}, servedKind{drawset.Kind(), drawingsFile, func(path, part string) ([]served.Case, uint64, error) {
		s, err := drawset.Read(path)
		if err != nil {
			return nil, 0, err
		}
		cases, err := drawset.Cases(s, part)
		return cases, s.Seed, err
	}})
}

// servedOf is the kind of call asked through the library by its name.
func servedOf(name string) (servedKind, bool) {
	kinds := servedKinds()
	i := slices.IndexFunc(kinds, func(k servedKind) bool { return k.Name == name })
	if i < 0 {
		return servedKind{}, false
	}
	return kinds[i], true
}

// aloneAs are the configurations of the runner that ask the models of the list, by the model's name in
// it, each alone.
func aloneAs(models []string) ([]string, error) {
	var out []string
	for _, m := range models {
		i := slices.IndexFunc(runner.Configs(), func(c runner.Config) bool { return !c.NoThinking && c.Model.ID+" "+c.Effort == m })
		if i < 0 {
			return nil, fmt.Errorf("the runner has no configuration of %s", m)
		}
		out = append(out, runner.Configs()[i].Name)
	}
	return out, nil
}

// planServed plans a run of a kind of call through the library over the cases of a part of its set, by
// the configurations -readers names, or else by the cascade of the list and each model of it alone,
// repeated.
func planServed(name string) func([]sheetFlags, string, options) (*runner.Run, string, error) {
	return func(_ []sheetFlags, part string, o options) (*runner.Run, string, error) {
		k, _ := servedOf(name)
		digest, err := paperset.Digest(o.paper)
		if err != nil {
			return nil, "", err
		}
		cases, seed, err := k.cases(o.paper, part)
		if err != nil {
			return nil, "", err
		}
		lib, err := served.New(claude.Dial)
		if err != nil {
			return nil, "", err
		}
		names := o.readers
		if !o.readersGiven {
			cascade, err := lib.Record(k.Call, served.Config{Name: served.Cascade})
			if err != nil {
				return nil, "", err
			}
			alone, err := aloneAs(cascade.Models)
			if err != nil {
				return nil, "", err
			}
			names = append([]string{served.Cascade}, alone...)
		}
		configs, err := served.Configs(names)
		if err != nil {
			return nil, "", err
		}
		r, err := served.Plan(lib, k.Kind, served.File{Name: o.paper, SHA256: digest, Part: part, Seed: seed}, cases, configs, o.repeats)
		if err != nil {
			return nil, "", err
		}
		return r, fmt.Sprintf("%s: %s of the set %s, of the seed %d, the call %s of the library by %s, %s.\n",
			partName(part), count(len(cases), "case"), o.paper, seed, name, strings.Join(names, " and "), count(o.repeats, "repeat")), nil
	}
}
