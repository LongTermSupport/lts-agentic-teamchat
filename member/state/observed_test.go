package state

import (
	"strings"
	"testing"
)

const observedDoc = `{"v":1,"model":"claude-opus-5-5","effort":"high","at_ms":1700000000000}`

// Plan 00003 Task 3.1: observed.json is the model and effort the session's status line input
// reported last, the effort null when the input carried none.
func TestDecodeObserved(t *testing.T) {
	noEffort := edit(t, observedDoc, `"effort":"high"`, `"effort":null`)
	accepts(t, DecodeObserved, observedDoc, noEffort,
		edit(t, observedDoc, `"high"`, `"low"`), edit(t, observedDoc, `"high"`, `"medium"`),
		edit(t, observedDoc, `"high"`, `"xhigh"`), edit(t, observedDoc, `"high"`, `"max"`),
		edit(t, observedDoc, `claude-opus-5-5`, `claude-opus-5-5[1m]`))
	o, err := DecodeObserved([]byte(noEffort))
	if err != nil || o.Model != "claude-opus-5-5" || o.Effort != nil || o.AtMS != 1700000000000 {
		t.Fatalf("DecodeObserved = %+v, %v", o, err)
	}
	strictRefusals(t, observedFile, observedDoc, "at_ms", MaxObserved, DecodeObserved)
	refusesAll(t, observedFile, observedDoc, DecodeObserved, []refusal{
		{`"model":"claude-opus-5-5"`, `"model":""`, CodeSchema},
		{`"model":"claude-opus-5-5"`, `"model":"SECRET model"`, CodeSchema},
		{`"model":"claude-opus-5-5"`, `"model":"` + strings.Repeat("m", maxObservedModel+1) + `"`, CodeSchema},
		{`"model":"claude-opus-5-5"`, `"model":null`, CodeSchema},
		{`"high"`, `"SECRET"`, CodeSchema},
		{`"high"`, `"ultra"`, CodeSchema},
		{`"at_ms":1700000000000`, `"at_ms":-1`, CodeSchema},
	})
}

func TestObservedCap(t *testing.T) {
	doc := edit(t, observedDoc, `claude-opus-5-5`, strings.Repeat("m", maxObservedModel))
	doc = edit(t, doc, `"at_ms":1700000000000`, `"at_ms":9007199254740991`)
	if len(doc) > MaxObserved/2 {
		t.Fatalf("the largest observed.json is %d bytes", len(doc))
	}
	accepts(t, DecodeObserved, doc)
}

func TestObservedRoundTrip(t *testing.T) {
	high := "high"
	roundTrips(t, Observed{Model: "claude-opus-5-5", Effort: &high, AtMS: 5}, MaxObserved, DecodeObserved)
	roundTrips(t, Observed{Model: "claude-opus-5-5", AtMS: 5}, MaxObserved, DecodeObserved)
}
