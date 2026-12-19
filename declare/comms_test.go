package declare

import (
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// Plan 00024 Task 1.8: a team entry's `comms` names the three accounts of the mail channel by
// handle, and is an approved field: any change of it, adding, changing one handle or removing, is
// a difference the owner approves, and it is checked before approval is asked for.

const (
	readerH = "mailin.5+desk.podman"
	senderH = "mailout.6+desk.podman"
	seatH   = "mailseat.7+desk.podman"
)

func commsOf(reader, sender, seat string) map[string]any {
	return map[string]any{"reader": reader, "sender": sender, "room_seat": seat}
}

func withComms(doc map[string]any) map[string]any {
	docTeam(doc)["comms"] = commsOf(readerH, senderH, seatH)
	return doc
}

func commsValue(reader, sender, seat string) string { return reader + "," + sender + "," + seat }

func TestACommsDeclarationIsReadAndAbsentIsNone(t *testing.T) {
	in := readInput(t, withComms(inputDoc()))
	want := proto.Comms{Reader: readerH, Sender: senderH, RoomSeat: seatH}
	if in.Team.Comms != want {
		t.Errorf("Team.Comms = %+v, want %+v", in.Team.Comms, want)
	}
	if g := in.Gated(); g.Comms != want {
		t.Errorf("Gated().Comms = %+v, want %+v", g.Comms, want)
	}
	if none := readInput(t, inputDoc()); none.Team.Comms != (proto.Comms{}) {
		t.Errorf("a team that declares none has Comms %+v", none.Team.Comms)
	}
}

// Every change of the field is a difference to approve, by the exact value: adding it, changing
// any one handle, and removing it, which changes which rooms exist and returns the accounts to the
// ordinary rooms, so it is no unapproved way to put the reader back into main.
func TestEveryChangeOfCommsIsAGatedDifference(t *testing.T) {
	plain := approvedOf(t, inputDoc())
	with := approvedOf(t, withComms(inputDoc()))
	whole := commsValue(readerH, senderH, seatH)

	if got := Compare(plain, readInput(t, withComms(inputDoc()))); !slices.Equal(got, []Difference{{"comms", "-", whole}}) {
		t.Errorf("adding comms: %v", got)
	}
	if got := Compare(with, readInput(t, inputDoc())); !slices.Equal(got, []Difference{{"comms", whole, "-"}}) {
		t.Errorf("removing comms: %v", got)
	}
	for name, swapped := range map[string][3]string{
		"the reader": {"mailin.8+desk.podman", senderH, seatH},
		"the sender": {readerH, "mailout.8+desk.podman", seatH},
		"the seat":   {readerH, senderH, "mailseat.8+desk.podman"},
	} {
		doc := inputDoc()
		docTeam(doc)["comms"] = commsOf(swapped[0], swapped[1], swapped[2])
		want := []Difference{{"comms", whole, commsValue(swapped[0], swapped[1], swapped[2])}}
		if got := Compare(with, readInput(t, doc)); !slices.Equal(got, want) {
			t.Errorf("changing %s: %v, want %v", name, got, want)
		}
	}
	if got := Compare(with, readInput(t, withComms(inputDoc()))); len(got) != 0 {
		t.Errorf("an unchanged comms differs: %v", got)
	}
}

// What cannot work never reaches the owner: the declaration is refused when it is read, naming the
// field.
func TestACommsDeclarationThatCannotWorkIsRefusedBeforeApproval(t *testing.T) {
	const coordinator = "myrepo.1+desk.podman"
	for name, comms := range map[string]any{
		"the reader is the sender":    commsOf(readerH, readerH, seatH),
		"the reader is the seat":      commsOf(readerH, senderH, readerH),
		"the sender is the seat":      commsOf(readerH, senderH, senderH),
		"a missing reader":            map[string]any{"sender": senderH, "room_seat": seatH},
		"a missing seat":              map[string]any{"reader": readerH, "sender": senderH},
		"an unknown key":              map[string]any{"reader": readerH, "sender": senderH, "room_seat": seatH, "extra": seatH},
		"a handle that is none":       commsOf("not a handle", senderH, seatH),
		"a human's name":              commsOf("alice", senderH, seatH),
		"the coordinator as reader":   commsOf(coordinator, senderH, seatH),
		"the coordinator as sender":   commsOf(readerH, coordinator, seatH),
		"the coordinator as the seat": commsOf(readerH, senderH, coordinator),
		"a list":                      []any{readerH, senderH, seatH},
		"an empty object":             map[string]any{},
	} {
		doc := inputDoc()
		docTeam(doc)["comms"] = comms
		if _, err := DecodeInput(encode(t, doc)); err == nil || !strings.Contains(err.Error(), "comms") {
			t.Errorf("%s: DecodeInput = %v, want a refusal naming comms", name, err)
		}
	}
	// A standby cannot be a comms account either: it may take the coordinator's place.
	doc := inputDoc()
	docTeam(doc)["standbys"] = []any{readerH}
	docTeam(doc)["comms"] = commsOf(readerH, senderH, seatH)
	if _, err := DecodeInput(encode(t, doc)); err == nil || !strings.Contains(err.Error(), "comms") {
		t.Errorf("a standby as the reader: DecodeInput = %v, want a refusal naming comms", err)
	}
}

// The approved file carries the field, and an approved file written before it existed approves
// none, so adding the field to such a team is a difference to approve.
func TestCommsRoundTripsThroughTheApprovedFile(t *testing.T) {
	alpha := mustTeam("alpha")
	g := readInput(t, withComms(inputDoc())).Gated()
	raw := EncodeApproved(alpha, g)
	if !strings.Contains(string(raw), `"comms":{`) {
		t.Fatalf("the approved file does not carry comms: %s", raw)
	}
	back, err := DecodeApproved(raw, alpha)
	if err != nil {
		t.Fatalf("DecodeApproved: %v", err)
	}
	if d := diff(g, back); len(d) != 0 || back.Comms != g.Comms {
		t.Errorf("round trip differs: %v, comms %+v", d, back.Comms)
	}

	plain := EncodeApproved(alpha, readInput(t, inputDoc()).Gated())
	if strings.Contains(string(plain), "comms") {
		t.Errorf("a team that declares none has comms in its approved file: %s", plain)
	}
	old, err := DecodeApproved(plain, alpha)
	if err != nil {
		t.Fatalf("DecodeApproved of a file written before comms: %v", err)
	}
	if got := Compare(&old, readInput(t, withComms(inputDoc()))); len(got) != 1 || got[0].Field != "comms" {
		t.Errorf("adding comms to a team approved before it: %v", got)
	}
}

// `team approve --only comms` approves the channel by its exact value: --set adds it or changes it
// to the value, --remove takes the exact current value away. A declaration that is not the approved
// fields with that change alone is refused, so nothing planted beside the change is approved.
func TestApprovingCommsAlone(t *testing.T) {
	plain := approvedOf(t, inputDoc())
	with := approvedOf(t, withComms(inputDoc()))
	whole := commsValue(readerH, senderH, seatH)
	want := proto.Comms{Reader: readerH, Sender: senderH, RoomSeat: seatH}

	g, err := Approve(plain, readInput(t, withComms(inputDoc())), &Change{Field: "comms", Op: OpSet, Value: whole})
	if err != nil || g.Comms != want {
		t.Fatalf("--set on a team with none: %+v, %v", g.Comms, err)
	}

	doc := inputDoc()
	docTeam(doc)["comms"] = commsOf(readerH, senderH, "mailseat.8+desk.podman")
	moved := commsValue(readerH, senderH, "mailseat.8+desk.podman")
	g, err = Approve(with, readInput(t, doc), &Change{Field: "comms", Op: OpSet, Value: moved})
	if err != nil || g.Comms.RoomSeat != "mailseat.8+desk.podman" {
		t.Fatalf("--set changing one handle: %+v, %v", g.Comms, err)
	}

	g, err = Approve(with, readInput(t, inputDoc()), &Change{Field: "comms", Op: OpRemove, Value: whole})
	if err != nil || g.Comms != (proto.Comms{}) {
		t.Fatalf("--remove of the exact value: %+v, %v", g.Comms, err)
	}
}

func TestApprovingCommsAloneRefusesWhatIsNotTheDeclaration(t *testing.T) {
	plain := approvedOf(t, inputDoc())
	with := approvedOf(t, withComms(inputDoc()))
	whole := commsValue(readerH, senderH, seatH)
	other := commsValue(readerH, senderH, "mailseat.9+desk.podman")
	extra := withComms(inputDoc())
	docTeam(extra)["humans"] = []any{"alice", "bob", "mallory"}
	cases := map[string]struct {
		approved *Gated
		doc      map[string]any
		ch       Change
	}{
		"a value other than the declaration's":   {plain, withComms(inputDoc()), Change{"comms", OpSet, other}},
		"a set that changes nothing":             {with, withComms(inputDoc()), Change{"comms", OpSet, whole}},
		"a removal of a value that is not it":    {with, inputDoc(), Change{"comms", OpRemove, other}},
		"a removal when none is approved":        {plain, inputDoc(), Change{"comms", OpRemove, whole}},
		"a value of two handles":                 {plain, withComms(inputDoc()), Change{"comms", OpSet, readerH + "," + senderH}},
		"a value that repeats a handle":          {plain, withComms(inputDoc()), Change{"comms", OpSet, commsValue(readerH, readerH, seatH)}},
		"an add, which comms does not take":      {plain, withComms(inputDoc()), Change{"comms", OpAdd, whole}},
		"a set that leaves another field behind": {plain, extra, Change{"comms", OpSet, whole}},
	}
	for name, c := range cases {
		if _, err := Approve(c.approved, readInput(t, c.doc), &c.ch); err == nil {
			t.Errorf("%s was approved", name)
		}
	}
}
