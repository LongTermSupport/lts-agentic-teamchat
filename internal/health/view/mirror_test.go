package view

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
	"github.com/LongTermSupport/lts-agentic-teamchat/status"
)

const (
	mailReader = "myrepo.3+desk.podman"
	mailSender = "myrepo.4+desk.podman"
	mailSeat   = "myrepo.5+desk.podman"
)

// channelWorld is the world with the mail channel declared: three more enrolled workers named as
// the reader, the sender and the room seat, applied, so the two mail rooms hold the roster mirror.
func channelWorld(t *testing.T) *world {
	t.Helper()
	return newWorldOf(t, []string{mailReader, mailSender, mailSeat}, func(doc map[string]any) {
		team, ok := doc["team"].(map[string]any)
		if !ok {
			t.Fatalf("the team document has no team section: %v", doc)
		}
		team["comms"] = map[string]any{"reader": mailReader, "sender": mailSender, "room_seat": mailSeat}
	})
}

// mirrorProblems are the problems that name the roster mirror.
func mirrorProblems(v []status.Problem) []string {
	var out []string
	for _, p := range v {
		if strings.Contains(p.What, "roster mirror") {
			out = append(out, p.What+" | "+p.Fix)
		}
	}
	return out
}

// Plan 00024: a declared channel whose mirror the health view reads as absent or older than the bound
// is a named fault, so a heartbeat that has stopped shows as one and not only as mail that stops.
func TestAFreshMirrorIsNoProblem(t *testing.T) {
	w := channelWorld(t)
	if got := mirrorProblems(w.read(t).Problems); len(got) != 0 {
		t.Fatalf("a fresh mirror is a problem: %v", got)
	}
}

func TestAMirrorOlderThanTheBoundIsAProblemForEachMailRoom(t *testing.T) {
	w := channelWorld(t)
	in := w.input(t)
	in.Now = func() time.Time { return fixedNow().Add(time.Duration(proto.MirrorBoundMS+1) * time.Millisecond) }
	v, err := Read(t.Context(), w.admin, in)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	got := mirrorProblems(v.Problems)
	if len(got) != 2 {
		t.Fatalf("problems %v, want one for each mail room", got)
	}
	for _, purpose := range []string{proto.PurposeMailIn, proto.PurposeMailOut} {
		if !slices.ContainsFunc(got, func(p string) bool { return strings.Contains(p, purpose) && strings.Contains(p, "older than") }) {
			t.Errorf("no stale-mirror problem names %s: %v", purpose, got)
		}
	}
	for _, p := range v.Problems {
		if _, err := status.NewProblem(p.What, p.Fix); err != nil {
			t.Errorf("problem %q is not two lines: %v", p.What, err)
		}
	}
}

// A mail room that holds no mirror from the admin is a different fault from a stale one, and said
// differently.
func TestAMailRoomWithNoMirrorIsAProblemSaidAsAbsent(t *testing.T) {
	w := channelWorld(t)
	in := w.input(t)
	in.Rooms.MailOut = in.Rooms.Meta // a room the admin never wrote a mirror in
	v, err := Read(t.Context(), w.admin, in)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if !slices.ContainsFunc(mirrorProblems(v.Problems), func(p string) bool {
		return strings.Contains(p, proto.PurposeMailOut) && strings.Contains(p, "absent")
	}) {
		t.Fatalf("problems %v, want the absent mirror of mail-out named", mirrorProblems(v.Problems))
	}
}

// A team with no channel is read as before: no mirror is looked for.
func TestATeamWithNoChannelHasNoMirrorProblem(t *testing.T) {
	w := newWorld(t)
	if got := mirrorProblems(w.read(t).Problems); len(got) != 0 {
		t.Fatalf("a team with no channel has the mirror problems %v", got)
	}
}
