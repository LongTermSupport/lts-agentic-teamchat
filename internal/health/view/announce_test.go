package view

import (
	"slices"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// Plan 00002 Task 1.6a: with a standby declared, the view gives the declared seats that have a fresh
// kit announce in the meta room: one posted by the seat itself within proto.KitAnnounceFresh of the
// view's clock. A seat with none, or only an older one, is left out, which the tick reads as a kit
// that cannot stand in; and an announce from any other sender counts for no seat.

func (w *world) announce(t *testing.T, handle string) {
	t.Helper()
	c := w.seat(t, handle)
	if _, err := c.Join(t.Context(), w.rooms.Meta); err != nil {
		t.Fatalf("%s joins meta: %v", handle, err)
	}
	content, err := proto.KitAnnounceContent()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Send(t.Context(), w.rooms.Meta, proto.MessageType, "", content.Compact()); err != nil {
		t.Fatalf("%s announces: %v", handle, err)
	}
}

func (w *world) announcedAt(t *testing.T, now time.Time) []string {
	t.Helper()
	in := w.input(t)
	in.Now = func() time.Time { return now }
	v, err := Read(t.Context(), w.admin, in)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	return v.Announced
}

func TestAFreshAnnounceOfADeclaredSeatIsRead(t *testing.T) {
	w := newWorldOf(t, nil, withStandby)
	if got := w.read(t).Announced; len(got) != 0 {
		t.Fatalf("no seat announced, yet %v", got)
	}
	w.announce(t, worker)
	got := w.read(t).Announced
	if !slices.Equal(got, []string{worker}) {
		t.Fatalf("announced = %v, want the standby alone", got)
	}
	w.announce(t, coord)
	if got := w.read(t).Announced; !slices.Equal(got, []string{coord, worker}) && !slices.Equal(got, []string{worker, coord}) {
		t.Fatalf("announced = %v, want both", got)
	}
}

// An announce older than the bound is no sign of this run: the seat may have restarted onto an older
// kit that posts none, so its level is unknown and the tick makes no switch.
func TestAnAnnounceOlderThanTheBoundIsNotRead(t *testing.T) {
	w := newWorldOf(t, nil, withStandby)
	w.announce(t, worker)
	posted := fixedNow()
	if got := w.announcedAt(t, posted.Add(proto.KitAnnounceFresh)); !slices.Equal(got, []string{worker}) {
		t.Fatalf("at the bound: %v, want the announce still fresh", got)
	}
	if got := w.announcedAt(t, posted.Add(proto.KitAnnounceFresh+time.Millisecond)); len(got) != 0 {
		t.Fatalf("past the bound: %v, want none", got)
	}
}

func TestNoAnnounceIsReadWithoutAStandby(t *testing.T) {
	w := newWorld(t)
	w.announce(t, worker)
	if got := w.read(t).Announced; got != nil {
		t.Fatalf("a team with no standby has announces %v, want none", got)
	}
}

// Plan 00003 Task 3.3: a model verdict event of a declared seat is no kit announce, and a kit announce
// is no verdict; each read gives the answer it gave with the other's events in the room, and a seat
// that posted only a verdict has no announce.
func TestAVerdictEventBetweenOtherMetaEventsChangesNoAnswer(t *testing.T) {
	w := newWorldOf(t, nil, withStandby)
	w.verdict(t, worker, "below")
	if got := w.read(t).Announced; len(got) != 0 {
		t.Fatalf("a verdict event was read as a kit announce: %v", got)
	}
	w.announce(t, worker)
	v := w.read(t)
	if !slices.Equal(v.Announced, []string{worker}) {
		t.Fatalf("announced = %v, want the worker alone", v.Announced)
	}
	if len(v.Verdicts) != 1 || v.Verdicts[worker] != "below" {
		t.Fatalf("verdicts = %v, want the worker's below, whatever announce follows it", v.Verdicts)
	}
}

// A reader that predates the kind sees a verdict event as an event of a kind it does not know. Its
// answers about the other meta events do not change when the room holds one between two announces:
// the same announces, the same problems, and no verdict.
func TestAReaderThatPredatesTheKindAnswersTheSameWithAVerdictEventInTheRoom(t *testing.T) {
	w := newWorldOf(t, nil, withStandby)
	w.announce(t, coord)
	before := w.read(t)
	w.verdict(t, worker, "below")
	w.announce(t, coord)
	old := proto.MetaKeys
	proto.MetaKeys = slices.DeleteFunc(slices.Clone(old), func(k string) bool { return k == proto.KeyModelVerdict })
	t.Cleanup(func() { proto.MetaKeys = old })
	after := w.read(t)
	if !slices.Equal(before.Announced, after.Announced) || !slices.Equal(after.Announced, []string{coord}) {
		t.Fatalf("announced %v before the verdict event and %v after it, want the coordinator alone both times", before.Announced, after.Announced)
	}
	if len(before.Problems) != len(after.Problems) {
		t.Fatalf("problems %v before the verdict event and %v after it, want the same", before.Problems, after.Problems)
	}
	if len(after.Verdicts) != 0 {
		t.Fatalf("a reader that predates the kind carried verdicts %v", after.Verdicts)
	}
}

// A seat that is not declared, though it announced, counts for nothing.
func TestAnAnnounceOfAnUndeclaredSeatIsNotRead(t *testing.T) {
	const third = "myrepo.3+desk.podman"
	w := newWorldOf(t, []string{third}, withStandby)
	w.announce(t, third)
	if got := w.read(t).Announced; len(got) != 0 {
		t.Fatalf("an undeclared seat's announce is read: %v", got)
	}
}
