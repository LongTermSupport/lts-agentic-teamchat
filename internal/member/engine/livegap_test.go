package engine

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
)

// Issue 134: a seat that is present but not live says which fact is missing. LiveGap is the first
// missing one in the order delivery needs them, and empty once delivery is live.
func TestTheFirstMissingLiveFactIsNamed(t *testing.T) {
	dw := newDeliveryWorld(t, state.DeliverySocket)
	ctx := t.Context()
	steps := []struct {
		facts SessionFacts
		want  string
	}{
		{SessionFacts{}, GapSocket},
		{SessionFacts{Socket: testSocket}, GapToken},
		{SessionFacts{Token: testToken}, GapTranscript},
		{SessionFacts{Transcript: dw.transcript}, ""},
	}
	for i, s := range steps {
		if i > 0 {
			check(t, dw.e.SetSession(ctx, s.facts))
		}
		if got := dw.e.LiveGap(); got != s.want {
			t.Errorf("step %d: the gap is %q, want %q", i, got, s.want)
		}
		if live := dw.e.Live(); live != (s.want == "") {
			t.Errorf("step %d: live %v with the gap %q", i, live, s.want)
		}
	}
	wait := dw.another(state.DeliveryWait)
	wait.facts(false)
	if got := wait.e.LiveGap(); got != GapDelivery {
		t.Errorf("a wait session's gap is %q, want %q", got, GapDelivery)
	}
}

// A socket found gone is its own gap, and a socket told again clears it.
func TestASocketFoundGoneIsAGap(t *testing.T) {
	dw := newDeliveryWorld(t, state.DeliverySocket)
	dw.facts(false)
	if got := dw.e.LiveGap(); got != "" {
		t.Fatalf("the gap is %q with every fact told", got)
	}
	dw.local(func() { dw.e.sess.gone = true })
	if got := dw.e.LiveGap(); got != GapGone {
		t.Errorf("the gap is %q, want %q", got, GapGone)
	}
}

// Issue 134: status.json shows the first missing fact beside the live flag, so a seat that is
// present but not live reads as that; the field is empty once it is live.
func TestStatusShowsWhyASeatIsNotLive(t *testing.T) {
	dw := newDeliveryWorld(t, state.DeliverySocket)
	a := tid(t, "alpha")
	dw.live(a)
	st := dw.status()
	if len(st.Teams) != 1 || st.Teams[0].Live || st.Teams[0].LiveGap != GapSocket {
		t.Fatalf("a seat with no facts: %+v", st.Teams)
	}
	check(t, dw.e.SetSession(t.Context(), SessionFacts{Socket: testSocket, Token: testToken}))
	if st := dw.status(); st.Teams[0].LiveGap != GapTranscript {
		t.Errorf("a seat with no transcript: %+v", st.Teams[0])
	}
	check(t, dw.e.SetSession(t.Context(), SessionFacts{Transcript: dw.transcript}))
	if st := dw.status(); !st.Teams[0].Live || st.Teams[0].LiveGap != "" {
		t.Errorf("a live seat: %+v", st.Teams[0])
	}
}

// Issue 134: the log says why the engine is not live, once for each change of the reason, and
// says when it is; it names a fact by whether it is told and never holds the token or the socket.
func TestTheLogNamesWhyTheEngineIsNotLiveOncePerChange(t *testing.T) {
	dw := newDeliveryWorld(t, state.DeliverySocket)
	ctx := t.Context()
	check(t, dw.e.SetSession(ctx, SessionFacts{Socket: testSocket}))
	check(t, dw.e.SetSession(ctx, SessionFacts{Socket: testSocket}))
	check(t, dw.e.SetSession(ctx, SessionFacts{Token: testToken}))
	check(t, dw.e.SetSession(ctx, SessionFacts{Transcript: dw.transcript}))
	log := dw.log.String()
	for _, want := range []string{"not live: " + GapToken, "not live: " + GapTranscript, "live\n"} {
		if got := strings.Count(log, want); got != 1 {
			t.Errorf("the log has %q %d times, want once:\n%s", want, got, log)
		}
	}
	if strings.Contains(log, testToken) || strings.Contains(log, testSocket) {
		t.Errorf("the log holds the token or the socket:\n%s", log)
	}
}

// Issue 134: facts numbered below the last taken are dropped, and the log says so, so a hook whose
// facts were dropped as stale is not invisible.
func TestStaleSessionFactsAreDroppedAndLogged(t *testing.T) {
	dw := newDeliveryWorld(t, state.DeliverySocket)
	ctx := t.Context()
	check(t, dw.e.SetSession(ctx, SessionFacts{Seq: 5, Socket: testSocket}))
	check(t, dw.e.SetSession(ctx, SessionFacts{Seq: 3, Token: testToken}))
	if got := dw.e.LiveGap(); got != GapToken {
		t.Errorf("the stale token was taken: the gap is %q, want %q", got, GapToken)
	}
	want := "session facts 3 dropped as older than 5"
	if log := dw.log.String(); strings.Count(log, want) != 1 {
		t.Errorf("the log does not say once %q:\n%s", want, log)
	}
}
