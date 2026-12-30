package state

import "testing"

// Plan 00002 Task 1.8a: the told state remembers, for a team where the session leads as a
// declared standby, whom it was told it stands in for and whether it was told the primary is
// returning, so a later notice says only what changed. The key is optional and omitted when
// empty, so a session file written before it is read as it was.
func TestSessionToldStanding(t *testing.T) {
	standing := edit(t, sessionStarted,
		`"told":{"generation":3,"roles":{"alpha":"worker"},"coordinators":{"alpha":"`+sampleCoordinator+`"},"not_known":[]}`,
		`"told":{"generation":3,"roles":{"alpha":"coordinator"},"coordinators":{},"not_known":[],"standing":{"alpha":{"for":"`+sampleCoordinator+`","returning":true}}}`)
	accepts(t, DecodeSession, standing, sessionStarted, sessionFresh)
	s, err := DecodeSession([]byte(standing))
	if want := (ToldStanding{For: sampleCoordinator, Returning: true}); err != nil || s.Told.Standing[teamID(t)] != want {
		t.Fatalf("standing = %+v, %v", s.Told.Standing, err)
	}
	refusesAll(t, sessionFile, standing, DecodeSession, []refusal{
		{`"roles":{"alpha":"coordinator"}`, `"roles":{"alpha":"worker"}`, CodeSchema},
		{`"for":"` + sampleCoordinator + `"`, `"for":"SECRET"`, CodeSchema},
		{`"for":"` + sampleCoordinator + `"`, `"for":""`, CodeSchema},
		{`"returning":true`, `"returning":"yes"`, CodeSchema},
	})
}

// Plan 00002 Task 1.8c: the told state remembers a team it told the fence of, so a later notice
// says only the change. The key is optional and omitted when empty.
func TestSessionToldFence(t *testing.T) {
	fenced := edit(t, sessionStarted,
		`"told":{"generation":3,"roles":{"alpha":"worker"},"coordinators":{"alpha":"`+sampleCoordinator+`"},"not_known":[]}`,
		`"told":{"generation":3,"roles":{"alpha":"coordinator"},"coordinators":{},"not_known":[],"fenced":{"alpha":true}}`)
	accepts(t, DecodeSession, fenced, sessionStarted, sessionFresh)
	s, err := DecodeSession([]byte(fenced))
	if err != nil || !s.Told.Fenced[teamID(t)] {
		t.Fatalf("fenced = %+v, %v", s.Told.Fenced, err)
	}
	refusesAll(t, sessionFile, fenced, DecodeSession, []refusal{
		{`"roles":{"alpha":"coordinator"}`, `"roles":{"alpha":"worker"}`, CodeSchema},
		{`"fenced":{"alpha":true}`, `"fenced":{"alpha":false}`, CodeSchema},
	})
}
