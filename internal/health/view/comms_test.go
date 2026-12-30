package view

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/apply"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// Plan 00024 Task 1.10: a declared channel that apply would refuse, because an account it names is
// not an enrolled worker, is shown as approved and not applied, with the reason, so nobody reads a
// refused declaration as live. The view is read-only, so the reason comes from the roster
// derivation alone.
func TestACommsApplyWouldRefuseIsShownAsNotApplied(t *testing.T) {
	w := newWorld(t)
	in := w.input(t)
	in.Team.Comms = proto.Comms{Reader: "mailin.5+desk.podman", Sender: "mailout.6+desk.podman", RoomSeat: "mailseat.7+desk.podman"}
	v, err := Read(t.Context(), w.admin, in)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if len(v.Problems) != 1 {
		t.Fatalf("problems %v, want the one", whats(v.Problems))
	}
	p := v.Problems[0]
	const lead = "comms is approved, not applied: refused at apply, "
	if !strings.HasPrefix(p.What, lead) || len(p.What) == len(lead) {
		t.Errorf("the problem %q does not say approved, not applied, with the reason", p.What)
	}
	if strings.Contains(p.What, "applied |") || strings.Contains(strings.ToLower(p.What), "is applied") {
		t.Errorf("the problem reads as applied: %q", p.What)
	}
	if p.Fix == "" {
		t.Error("the problem names no fix")
	}
}

// A channel whose accounts are enrolled and which no run has made, while a member that reads main
// has not announced a kit that drops the room seat's text, is shown as apply would refuse it,
// naming the member.
func TestAChannelWaitingForAKitIsShownAsNotApplied(t *testing.T) {
	const reader, sender = "mailin.5+desk.podman", "mailout.6+desk.podman"
	const seat = "mailseat.7+desk.podman"
	w := newWorldOf(t, []string{reader, sender, seat}, nil)
	in := w.input(t)
	in.Team.Comms = proto.Comms{Reader: reader, Sender: sender, RoomSeat: seat}
	v, err := Read(t.Context(), w.admin, in)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	const lead = "comms is approved, not applied: refused at apply, "
	var found []string
	for _, p := range v.Problems {
		if strings.HasPrefix(p.What, lead) {
			found = append(found, p.What)
			if p.Fix == "" {
				t.Error("the problem names no fix")
			}
		}
	}
	if len(found) != 1 || !strings.Contains(found[0], coord) ||
		!strings.Contains(found[0], worker) || strings.Contains(found[0], seat) {
		t.Errorf("the refusals shown are %q, want one naming %s and %s", found, coord, worker)
	}
}

// A team that declares none keeps the generic wording for a roster that makes no valid roster: the
// comms line is only for a team that declared the channel.
func TestAnInvalidRosterOfATeamWithNoCommsIsNotSaidToBeComms(t *testing.T) {
	w := newWorld(t)
	in := w.input(t)
	in.Roster.Humans = map[string]apply.Human{}
	v, err := Read(t.Context(), w.admin, in)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	for _, p := range v.Problems {
		if strings.Contains(p.What, "comms") {
			t.Errorf("a team with no comms has the problem %q", p.What)
		}
	}
}
