package state

import (
	"strings"
	"testing"
)

// statusSecond is status.json's note of a refused second Claude Code (issue 183): the process,
// when it was last refused, how many times, and whether the run's own Claude Code is gone.
const statusSecond = `,"second_claude":{"pid":5151,"at_ms":1700000000000,"count":3,"first_gone":false}`

// withSecond is statusDoc with second_claude set, the last key written.
func withSecond(t *testing.T, second string) string {
	t.Helper()
	return edit(t, statusDoc, `"teams":[`+statusTeam+`]}`, `"teams":[`+statusTeam+`]`+second+`}`)
}

// A status that says a second Claude Code was refused names it, and says whether the first is
// gone; one that has none does not carry the key, so a status written before it reads as it was.
func TestStatusSecondClaude(t *testing.T) {
	doc := withSecond(t, statusSecond)
	accepts(t, DecodeStatus, doc, statusDoc, edit(t, doc, `"first_gone":false`, `"first_gone":true`))
	s, err := DecodeStatus([]byte(doc))
	check(t, err)
	want := StatusSecondClaude{PID: 5151, AtMS: 1700000000000, Count: 3}
	if s.SecondClaude == nil || *s.SecondClaude != want {
		t.Fatalf("second_claude = %+v, want %+v", s.SecondClaude, want)
	}
	gone, err := DecodeStatus([]byte(edit(t, doc, `"first_gone":false`, `"first_gone":true`)))
	check(t, err)
	if gone.SecondClaude == nil || !gone.SecondClaude.FirstGone {
		t.Fatalf("first_gone = %+v", gone.SecondClaude)
	}
	plain, err := DecodeStatus([]byte(statusDoc))
	check(t, err)
	if plain.SecondClaude != nil {
		t.Fatalf("a status with none has second_claude %+v", plain.SecondClaude)
	}
	data, err := plain.Encode()
	check(t, err)
	if strings.Contains(string(data), "second_claude") {
		t.Errorf("a status with none writes second_claude: %s", data)
	}
	refusesAll(t, statusFile, doc, DecodeStatus, []refusal{
		{`"pid":5151`, `"pid":0`, CodeSchema},
		{`"pid":5151`, `"pid":4194305`, CodeSchema},
		{`"at_ms":1700000000000`, `"at_ms":-1`, CodeSchema},
		{`"count":3`, `"count":0`, CodeSchema},
		{`"count":3`, `"count":-1`, CodeSchema},
		{`,"first_gone":false`, ``, CodeSchema},
		{`"first_gone":false`, `"first_gone":null`, CodeSchema},
		{`,"count":3`, ``, CodeSchema},
	})
}

func TestStatusSecondClaudeRoundTrips(t *testing.T) {
	s, err := DecodeStatus([]byte(withSecond(t, statusSecond)))
	check(t, err)
	roundTrips(t, s, MaxStatus, DecodeStatus)
}
