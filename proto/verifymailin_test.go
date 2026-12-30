package proto

import "testing"

// mailInState is the state the team's mail-in room holds when it is made from its spec: each event
// sent by the admin, plus the create event.
func mailInState(t *testing.T, r Roster) []StateEvent {
	t.Helper()
	spec := mailInSpec(r, mailInRoom, mainRoom, true)
	admin := AdminID(testServer)
	state := []StateEvent{{
		Type: CreateType, Sender: admin, EventID: "$" + mailInRoom[1:], Content: Obj(M("room_version", Str(RoomVersion))),
	}}
	for _, e := range spec.State {
		e.Sender = admin
		state = append(state, e)
	}
	return state
}

// The room seat verifies mail-in as a side room of the team's roster before it reads a word of it:
// the room the team made from its spec verifies, and each of the checks fails when its state does
// not hold (a join rule that is not the invite only form, the roster naming another room, a link of
// another purpose, team or main, a link from anyone but the admin, power levels that break the
// design's invariants).
func TestTheRoomSeatVerifiesMailInAsASideRoom(t *testing.T) {
	r := withComms(testRoster(t))
	a := anchors(roomSeatID)
	if err := VerifySide(PurposeMailIn, mailInRoom, mailInState(t, r), r, a); err != nil {
		t.Fatalf("the mail-in room made from its spec does not verify: %v", err)
	}
	cases := map[string]struct {
		typ, check string
		edit       func(e *StateEvent) bool
	}{
		"join rule":    {JoinRulesType, "join rule", func(e *StateEvent) bool { e.Content = joinRestricted(mainRoom); return true }},
		"link missing": {LinkType, "link", func(*StateEvent) bool { return false }},
		"link sender":  {LinkType, "link", func(e *StateEvent) bool { e.Sender = coordID; return true }},
		"link purpose": {LinkType, "link", func(e *StateEvent) bool { e.Content = link(testTeam, PurposeMailOut, mainRoom).Content; return true }},
		"link team":    {LinkType, "link", func(e *StateEvent) bool { e.Content = link("other", PurposeMailIn, mainRoom).Content; return true }},
		"link main":    {LinkType, "link", func(e *StateEvent) bool { e.Content = link(testTeam, PurposeMailIn, reportsRoom).Content; return true }},
		"power levels": {PowerLevelsType, "power levels I4", func(e *StateEvent) bool {
			e.Content = Obj(M("state_default", Int(100)), M("invite", Int(100)), M("kick", Int(100)), M("ban", Int(100)), M("redact", Int(100)))
			return true
		}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			err := VerifySide(PurposeMailIn, mailInRoom, edit(mailInState(t, r), c.typ, c.edit), r, a)
			if got := trustCheck(err); got != c.check {
				t.Fatalf("check = %q (%v), want %q", got, err, c.check)
			}
		})
	}
	if err := VerifySide(PurposeMailIn, mailOutRoom, mailInState(t, r), r, a); trustCheck(err) != "roster" {
		t.Fatalf("the mail-out room judged as mail-in gave %v", err)
	}
	if err := VerifySide(PurposeMailIn, mailInRoom, mailInState(t, testRoster(t)), testRoster(t), a); trustCheck(err) != "roster" {
		t.Fatalf("a roster that names no mail-in room gave %v", err)
	}
}
