package evalsample

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"

	evalv1 "github.com/altnovatrail/spec/contracts/novatrail/eval/v1"

	"github.com/altnovatrail/tutor/internal/protocol"
)

// ReadChecked reads the bytes of a sample's file once spec's sample-check has held them to the rules
// of the protocol: a file it finds breaking a rule, at the lines broken, and one that cannot
// be read strictly as a sample of the protocol are refused as invalid, by the ID the file names, if
// it names one that can be read.
func ReadChecked(data []byte, broken []int) (*evalv1.Sample, *Refusal) {
	if len(broken) > 0 {
		return nil, &Refusal{Reason: evalv1.Refusal_REFUSAL_INVALID, Detail: fmt.Sprintf("sample-check finds it breaks a rule of sections 11 and 12, at %s", LineList(broken)), Sample: SampleID(data)}
	}
	es, err := protocol.ReadSample(bytes.NewReader(data))
	if err != nil {
		return nil, &Refusal{Reason: evalv1.Refusal_REFUSAL_INVALID, Detail: "it cannot be read strictly as a sample of the protocol", Sample: SampleID(data)}
	}
	return es, nil
}

// LineList names lines of a file, as a refusal by sample-check names them.
func LineList(at []int) string {
	parts := make([]string, len(at))
	for i, n := range at {
		parts[i] = strconv.Itoa(n)
	}
	if len(at) == 1 {
		return "line " + parts[0]
	}
	return "lines " + strings.Join(parts, ", ")
}
