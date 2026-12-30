package apply

import (
	"strings"
	"testing"
)

// Plan 00013 Task 4.3 (D5): the sender a team declares for a seat is written on that seat's
// roster member, from the declaration alone; a seat with none carries none, and a sender that is
// itself a member of the team is refused by the roster's own check.
func TestDeriveRosterWritesTheReceiptSendersTheTeamDeclares(t *testing.T) {
	team := input(t, teamDoc()).Team
	team.ReceiptSenders = map[string]string{other: "desk-receipts", "nobody.9+desk.podman": "ghost-receipts"}
	f := NewRosterFile(alphaID())
	f.Rev, f.Coordinator = 4, coord
	f.Humans["alice"] = Human{State: HumanEnrolled}
	f.Members[coord] = enrolled()
	f.Members[other] = enrolled()
	r, err := DeriveRoster(f, team, true)
	if err != nil {
		t.Fatal(err)
	}
	want := "@desk-receipts:" + team.ServerName
	if got := r.Members[user(other)].ReceiptSender; got != want {
		t.Errorf("the named seat's receipt sender = %q, want %q", got, want)
	}
	if got := r.Members[user(coord)].ReceiptSender; got != "" {
		t.Errorf("a seat with none carries %q", got)
	}
	if strings.Contains(string(r.Encode().Compact()), "ghost-receipts") {
		t.Error("a sender for an absent seat was written")
	}
}

func TestDeriveRosterRefusesAReceiptSenderThatIsAMember(t *testing.T) {
	team := input(t, teamDoc()).Team
	team.ReceiptSenders = map[string]string{other: coord}
	f := NewRosterFile(alphaID())
	f.Rev, f.Coordinator = 4, coord
	f.Humans["alice"] = Human{State: HumanEnrolled}
	f.Members[coord] = enrolled()
	f.Members[other] = enrolled()
	if _, err := DeriveRoster(f, team, true); err == nil {
		t.Fatal("a member of the team was accepted as the receipt sender")
	}
}
