package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"

	"github.com/altnovatrail/tutor/internal/letter"
	"github.com/altnovatrail/tutor/internal/letterjudge"
	"github.com/altnovatrail/tutor/internal/report"
	"github.com/altnovatrail/tutor/internal/runner"
)

// planLetterControls plans the judge of the letter on its control letters.
func planLetterControls(*admissionRun) (*runner.Run, error) {
	data, err := os.ReadFile(letterControlsFile)
	if err != nil {
		return nil, err
	}
	c, err := letterjudge.ReadControls(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	judge, err := configOf(letterJudgeName)
	if err != nil {
		return nil, err
	}
	return letterjudge.Check(c, filepath.Base(letterControlsFile), digestOf(data), judge)
}

// planLetters plans the letter over every case of its set, by the model the list admits, each once.
func planLetters(*admissionRun) (*runner.Run, error) {
	r, _, err := planLetter(nil, "all", options{cases: letterCasesFile, repeats: 1})
	return r, err
}

// planLettersJudged plans the judge of the letter over the letters shown: none when the judge is wrong
// on a control letter, since it would measure nothing, or when no letter is shown.
func planLettersJudged(a *admissionRun) (*runner.Run, error) {
	controls, err := a.letterJudgeOf(stageLetterJudge)
	if err != nil {
		return nil, err
	}
	if len(controls.Wrong) > 0 {
		return nil, fmt.Errorf("%w: the judge is wrong on %d of its control letters, and judges no letters", errSkipped, len(controls.Wrong))
	}
	l, r, sum, err := a.lettersOf()
	if err != nil {
		return nil, err
	}
	if r.Shown() == 0 {
		return nil, fmt.Errorf("%w: no letter is shown, and the judge has none to judge", errSkipped)
	}
	judge, err := configOf(letterJudgeName)
	if err != nil {
		return nil, err
	}
	return letterjudge.Of(l, filepath.Base(a.path(stageLetter)), sum, judge)
}

// lettersJudgedEstimate is what the judge of the letters is expected to take, before they came: a call
// for each case of the set, each at what a control letter takes.
func lettersJudgedEstimate() (runner.Estimate, error) {
	letters, err := planLetters(nil)
	if err != nil {
		return runner.Estimate{}, err
	}
	controls, err := planLetterControls(nil)
	if err != nil {
		return runner.Estimate{}, err
	}
	return perCall(controls.Estimate(), letterjudge.Readings*len(letters.Steps)), nil
}

// lettersOf is the log of the letter, with its report and its SHA-256.
func (a *admissionRun) lettersOf() (*letter.Log, *report.Letter, string, error) {
	data, err := os.ReadFile(a.path(stageLetter))
	if err != nil {
		return nil, nil, "", err
	}
	l, err := letter.ReadLog(bytes.NewReader(data))
	if err != nil {
		return nil, nil, "", err
	}
	r, err := report.NewLetter(l)
	return l, r, digestOf(data), err
}

// letterJudgeOf is the report of a log of the judge of the letter, by its stage.
func (a *admissionRun) letterJudgeOf(stage string) (*report.LetterJudge, error) {
	data, err := os.ReadFile(a.path(stage))
	if err != nil {
		return nil, err
	}
	l, err := letterjudge.ReadLog(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	return report.NewLetterJudge(l)
}

// letterControlsVerdict is what the judge of the letter came to on its control letters.
func letterControlsVerdict(a *admissionRun, _ []byte) (string, error) {
	r, err := a.letterJudgeOf(stageLetterJudge)
	if err != nil {
		return "", err
	}
	text := fmt.Sprintf("## %s\n\nThe judge, by the majority of its readings, is right on %d of %d control letters.\n", stageLetterJudge, r.Right, r.Right+len(r.Wrong))
	for _, id := range r.Wrong {
		text += "\n- wrong on " + id
	}
	return text, nil
}

// letterVerdict is what the rule of admission says of the letter, by its log, the judge's log of its
// control letters and the judge's log of the letters: without both of the judge's it is not admitted.
func letterVerdict(a *admissionRun, _ []byte) (string, error) {
	head := fmt.Sprintf("## %s\n\n", stageLetter)
	_, controlled, err := a.spentOf(stageLetterJudge)
	if err != nil {
		return "", err
	}
	if !controlled {
		return head + "Not admitted: the judge has not read its control letters to the end.\n", nil
	}
	controls, err := a.letterJudgeOf(stageLetterJudge)
	if err != nil {
		return "", err
	}
	_, r, sum, err := a.lettersOf()
	if err != nil {
		return "", err
	}
	set := report.LetterSet{Name: filepath.Base(a.path(stageLetter)), SHA256: sum, Letter: r}
	// Letters the judge has not read to the end are unjudged, and the rule says so.
	_, judged, err := a.spentOf(stageLettersJudged)
	if err == nil && judged {
		set.Judge, err = a.letterJudgeOf(stageLettersJudged)
	}
	if err != nil {
		return "", err
	}
	sets := []report.LetterSet{set}
	return head + letterText(report.AdmitLetter(controls, sets), sets), nil
}

// lettersJudgedVerdict points to the letter's verdict, which holds the judge's.
func lettersJudgedVerdict(*admissionRun, []byte) (string, error) {
	return fmt.Sprintf("## %s\n\nWhat the judge says of the letters is in the part %s.\n", stageLettersJudged, stageLetter), nil
}
