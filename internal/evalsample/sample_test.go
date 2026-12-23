package evalsample_test

import (
	"bytes"
	"testing"

	evalv1 "github.com/altnovatrail/spec/contracts/novatrail/eval/v1"

	"github.com/altnovatrail/tutor/internal/protocol"
)

func sampleOf(t *testing.T, data []byte) *evalv1.Sample {
	t.Helper()
	es, err := protocol.ReadSample(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	return es
}
