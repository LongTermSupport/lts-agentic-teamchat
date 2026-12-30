package proto

import "testing"

// A message refused to its addressee is a fact of the next delivery (issue 41): the id, the
// sender and the reason, never anything of the message.
func TestADeliveryNamesTheMessagesNotGiven(t *testing.T) {
	d := Delivery{Nonce: envNonce, Team: envTeam, NotGiven: []NotGiven{{ID: qid('f'), From: envCoord, Reason: ReasonStale}}}
	got := mustRender(t, d)
	wantLines(t, "not given", got[len(got)-1:],
		"not given: '"+qid('f')+"' from "+envCoord+" was not delivered to you (stale); see teamchat dropped --team "+envTeam)
	for range MaxTrailingLines + 1 {
		d.NotGiven = append(d.NotGiven, d.NotGiven[0])
	}
	got = mustRender(t, d)
	wantLines(t, "the rest", got[len(got)-1:], "not given: 2 more; see teamchat dropped --team "+envTeam)
	for name, n := range map[string]NotGiven{
		"id":     {ID: "x", From: envCoord, Reason: ReasonStale},
		"sender": {ID: qid('f'), From: "Not A Sender", Reason: ReasonStale},
		"reason": {ID: qid('f'), From: envCoord, Reason: "because"},
	} {
		_, err := Delivery{Nonce: envNonce, Team: envTeam, NotGiven: []NotGiven{n}}.Render()
		if slotOf(err) != "not given" {
			t.Errorf("bad %s: slot %q (%v), want not given", name, slotOf(err), err)
		}
	}
}
