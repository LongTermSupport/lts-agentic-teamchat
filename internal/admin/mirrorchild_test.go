package admin

import (
	"errors"
	"net/http"
	"strings"
	"testing"
)

// Plan 00024: the health tick's heartbeat of the roster mirror runs in the child, which holds the
// team's admin token, as the failover switch does. The seam skips a team that declares no channel
// before it asks the child anything, so a host with no channel pays nothing for it.

// commsWorld is alpha applied with the third, fourth and fifth seats enrolled and the mail channel
// declared, approved and applied, so the two mail rooms and their mirror exist.
func commsWorld(t *testing.T) *world {
	t.Helper()
	w := newWorld(t)
	w.applied(t)
	for _, seat := range []string{"3", "4", "5"} {
		w.ok(t, "", addArgs(seat, "password")...)
	}
	d := alphaDoc()
	docTeam(d)["comms"] = map[string]any{
		"reader": "myrepo.3+desk.podman", "sender": "myrepo.4+desk.podman", "room_seat": "myrepo.5+desk.podman",
	}
	in := encodeDoc(t, d)
	w.ok(t, in, "team", "approve", "--team", "alpha")
	w.ok(t, in, "team", "apply")
	return w
}

// mirrorWrites are the writes of the roster mirror since mark.
func (w *world) mirrorWrites(mark int) int {
	n := 0
	for _, r := range w.srv.Requests()[mark:] {
		if r.Method == http.MethodPut && strings.Contains(r.Path, "teamchat.roster_mirror") {
			n++
		}
	}
	return n
}

func TestTheMirrorBeatRewritesTheMirrorInBothMailRooms(t *testing.T) {
	w := commsWorld(t)
	mark := len(w.srv.Requests())
	beat := ChildMirror{Child: inProcessChild{w: w}, Root: w.root}
	if err := beat.Beat(t.Context(), alpha(t)); err != nil {
		t.Fatalf("Beat: %v", err)
	}
	if got := w.mirrorWrites(mark); got != 2 {
		t.Fatalf("the beat wrote the mirror %d times, want once in each mail room", got)
	}
}

func TestTheMirrorBeatOfATeamWithNoChannelAsksNoChild(t *testing.T) {
	w := newWorld(t)
	w.applied(t)
	child := &stubChild{}
	if err := (ChildMirror{Child: child, Root: w.root}).Beat(t.Context(), alpha(t)); err != nil {
		t.Fatalf("Beat: %v", err)
	}
	if len(child.reqs) != 0 {
		t.Fatalf("the child was asked %d times for a team with no channel", len(child.reqs))
	}
}

// A child that refuses or fails is the beat's error, never passed over: the tick turns it into a
// status problem.
func TestAFailedMirrorBeatIsAnErrorNamingTheChildsClass(t *testing.T) {
	w := commsWorld(t)
	child := &stubChild{a: failedWith(ClassUnreachable)}
	err := (ChildMirror{Child: child, Root: w.root}).Beat(t.Context(), alpha(t))
	ce, ok := errors.AsType[*ChildError](err)
	if !ok || ce.Class != ClassUnreachable {
		t.Fatalf("Beat = %v, want the child's class", err)
	}
	if len(child.reqs) != 1 || child.reqs[0].Op != OpMirrorBeat {
		t.Fatalf("requests %+v, want one %s", child.reqs, OpMirrorBeat)
	}
}
