package state

import (
	"strings"
	"testing"
)

const verdictDoc = `{"v":1,"state":"below","model":"claude-sonnet-5-5","effort":"high","at_ms":1700000000000}`

// Plan 00003 Task 3.2: verdict.json is the keeper's judgement of the session against its floor,
// with the model and effort it was made on.
func TestDecodeVerdict(t *testing.T) {
	unverified := edit(t, edit(t, edit(t, verdictDoc, `"below"`, `"unverified"`), `"model":"claude-sonnet-5-5"`, `"model":null`), `"effort":"high"`, `"effort":null`)
	noEffort := edit(t, verdictDoc, `"effort":"high"`, `"effort":null`)
	accepts(t, DecodeVerdict, verdictDoc, unverified, noEffort, edit(t, verdictDoc, `"below"`, `"ok"`))
	v, err := DecodeVerdict([]byte(noEffort))
	if err != nil || v.State != "below" || v.Model == nil || *v.Model != "claude-sonnet-5-5" || v.Effort != nil || v.AtMS != 1700000000000 {
		t.Fatalf("DecodeVerdict = %+v, %v", v, err)
	}
	strictRefusals(t, verdictFile, verdictDoc, "at_ms", MaxVerdict, DecodeVerdict)
	refusesAll(t, verdictFile, verdictDoc, DecodeVerdict, []refusal{
		{`"below"`, `"SECRET"`, CodeSchema},
		{`"model":"claude-sonnet-5-5"`, `"model":"SECRET model"`, CodeSchema},
		{`"model":"claude-sonnet-5-5"`, `"model":""`, CodeSchema},
		{`"high"`, `"SECRET"`, CodeSchema},
		{`"at_ms":1700000000000`, `"at_ms":-1`, CodeSchema},
	})
	refusesAll(t, verdictFile, unverified, DecodeVerdict, []refusal{
		{`"model":null`, `"model":"claude-opus-5-5"`, CodeSchema},
	})
	refusesAll(t, verdictFile, verdictDoc, DecodeVerdict, []refusal{
		{`"model":"claude-sonnet-5-5"`, `"model":null`, CodeSchema},
	})
}

func TestVerdictCap(t *testing.T) {
	doc := edit(t, verdictDoc, `claude-sonnet-5-5`, strings.Repeat("m", maxObservedModel))
	doc = edit(t, doc, `"at_ms":1700000000000`, `"at_ms":9007199254740991`)
	if len(doc) > MaxVerdict/2 {
		t.Fatalf("the largest verdict.json is %d bytes", len(doc))
	}
	accepts(t, DecodeVerdict, doc)
}

func TestVerdictRoundTrip(t *testing.T) {
	model, high := "claude-opus-5-5", "high"
	roundTrips(t, Verdict{State: VerdictOK, Model: &model, Effort: &high, AtMS: 5}, MaxVerdict, DecodeVerdict)
	roundTrips(t, Verdict{State: VerdictUnverified, AtMS: 5}, MaxVerdict, DecodeVerdict)
}
