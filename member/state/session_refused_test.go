package state

import (
	"strings"
	"testing"
)

// sampleRefused is a second Claude Code process the link refused (issue 183): not the run's own
// (pid 4242, start 99), refused three times, the last at a time.
const sampleRefused = `"refused_claude":{"pid":5151,"start_ticks":120,"at_ms":1700000000000,"count":3}`

// withRefused is doc with refused_claude set: unusable is the last key written, so the new one
// follows it.
func withRefused(t *testing.T, doc, refused string) string {
	t.Helper()
	return edit(t, doc, `"hook_last":null}`, `"hook_last":null},`+refused)
}

// A session that refused a second Claude Code says which process, when, and how many times; one
// that never did does not carry the key at all, so a file written before it reads as it was.
func TestSessionRefusedClaude(t *testing.T) {
	refused := withRefused(t, sessionStarted, sampleRefused)
	accepts(t, DecodeSession, refused, sessionStarted)
	s, err := DecodeSession([]byte(refused))
	check(t, err)
	want := RefusedClaude{PID: 5151, StartTicks: 120, AtMS: 1700000000000, Count: 3}
	if s.Refused == nil || *s.Refused != want {
		t.Fatalf("refused_claude = %+v, want %+v", s.Refused, want)
	}
	plain, err := DecodeSession([]byte(sessionStarted))
	check(t, err)
	if plain.Refused != nil {
		t.Fatalf("a session that refused nothing has refused_claude %+v", plain.Refused)
	}
	data, err := plain.Encode()
	check(t, err)
	if strings.Contains(string(data), "refused_claude") {
		t.Errorf("a session that refused nothing writes refused_claude: %s", data)
	}
}

// What a refusal's record must be: a process that is not the run's own, a time, and a count of
// one or more that fits the file's number range.
func TestSessionRefusedClaudeIsHeldToWhatARefusalIs(t *testing.T) {
	refused := withRefused(t, sessionStarted, sampleRefused)
	// The same pid with another start time is another process (a reused pid), and is allowed.
	accepts(t, DecodeSession, edit(t, refused, `"pid":5151,"start_ticks":120`, `"pid":4242,"start_ticks":100`))
	accepts(t, DecodeSession, edit(t, refused, `"count":3`, `"count":9007199254740991`))
	refusesAll(t, sessionFile, refused, DecodeSession, []refusal{
		{`"pid":5151`, `"pid":0`, CodeSchema},
		{`"pid":5151`, `"pid":4194305`, CodeSchema},
		{`"start_ticks":120`, `"start_ticks":-1`, CodeSchema},
		{`"at_ms":1700000000000`, `"at_ms":-1`, CodeSchema},
		{`"count":3`, `"count":0`, CodeSchema},
		{`"count":3`, `"count":-3`, CodeSchema},
		{`"count":3`, `"count":9007199254740992`, CodeJSON},
		// The run's own Claude Code is never a second one.
		{`"pid":5151,"start_ticks":120`, `"pid":4242,"start_ticks":99`, CodeSchema},
		{`,"count":3`, ``, CodeSchema},
		{`"at_ms":1700000000000,`, ``, CodeSchema},
	})
	// Nothing is refused before a Claude Code was accepted: a session not started has none.
	refusesAll(t, sessionFile, withRefused(t, sessionFresh, sampleRefused), DecodeSession, []refusal{
		{`"count":3`, `"count":3`, CodeSchema},
	})
}

func TestSessionRefusedClaudeRoundTrips(t *testing.T) {
	s, err := DecodeSession([]byte(withRefused(t, sessionStarted, sampleRefused)))
	check(t, err)
	roundTrips(t, s, MaxSession, DecodeSession)
}

// The largest refusal record still leaves session.json within its cap, beside the largest of
// everything else (TestSessionCap).
func TestSessionCapHoldsTheLargestRefusal(t *testing.T) {
	transcript := "/" + strings.Repeat("a", maxTranscriptPath-len(sampleSessionID)-8) + "/" + sampleSessionID + ".jsonl"
	socket := "/" + strings.Repeat("a", maxSocketPath-len("/cc-socks/4194304.sock")-1) + "/cc-socks/4194304.sock"
	doc := edit(t, sessionStarted, sampleTranscript, transcript)
	doc = edit(t, doc, sampleSocket, socket)
	doc = edit(t, doc, `"pid":4242,"start_ticks":99`, `"pid":4194304,"start_ticks":9007199254740991`)
	doc = edit(t, doc, `"roles":{"alpha":"worker"}`, `"roles":{`+teamsJSON(maxTeams, `"%s":"worker"`)+`}`)
	doc = edit(t, doc, `"coordinators":{"alpha":"`+sampleCoordinator+`"}`, longestCoordinators())
	doc = edit(t, doc, `"hook_stdin":0,"render":0,"hook_last":null`,
		`"hook_stdin":9007199254740991,"render":9007199254740991,"hook_last":{"event":"UserPromptSubmit","reason":"utf8","bytes":1048577}`)
	doc = edit(t, doc, `"bytes":1048577}}}`,
		`"bytes":1048577}},"refused_claude":{"pid":4194303,"start_ticks":9007199254740991,"at_ms":253402300799999,"count":9007199254740991}}`)
	if len(doc) > MaxSession {
		t.Fatalf("the largest session.json with a refusal is %d bytes, over %d", len(doc), MaxSession)
	}
	accepts(t, DecodeSession, doc)
}
