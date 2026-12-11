package teamsync

import (
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/team"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// Plan-free issue 128: an unresolved forge check names its cause. A cause no retry changes is
// bounced at once with it; a transient one is held, and the held item carries it for its held
// receipt and the addressee's view.
func TestAFinalCauseIsBouncedAtOnceWithIt(t *testing.T) {
	cases := []struct {
		name string
		a    forgeAnswer
		want string
	}{
		{"a repository the account cannot read", forgeAnswer{outcome: proto.ReasonUnresolved, cause: proto.CauseNotFound, final: true}, proto.CauseNotFound},
		{"no forge login, as the checker's error", forgeAnswer{err: team.ErrForgeLogin}, proto.CauseNoLogin},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t)
			f := newFakeForge(map[string]forgeAnswer{ref(1): c.a})
			r, release := w.held(w.newTeam(withForge(f)))
			id := w.done(peer, ref(1))
			release()
			b := w.batch()
			r.settled(t, b)
			if len(b.Items) != 0 || b.Counts.DroppedBy[proto.ReasonUnresolved] != 1 || len(b.Bounces) != 1 {
				t.Fatalf("batch %+v", b)
			}
			if x := b.Bounces[0]; x.ID != id || x.Reason != proto.ReasonUnresolved || x.Cause != c.want {
				t.Errorf("bounce %+v, want unresolved with cause %s", x, c.want)
			}
		})
	}
}

func TestATransientCauseIsHeldAndCarriedOnTheItem(t *testing.T) {
	cases := []struct {
		name string
		a    forgeAnswer
		want string
	}{
		{"the forge down, as the checker's error", forgeAnswer{err: team.ErrForgeDown}, proto.CauseForgeDown},
		{"a gh login read that failed this time, not final", forgeAnswer{err: team.ErrForgeLogin, outcome: proto.ReasonUnresolved, cause: proto.CauseForgeDown}, proto.CauseForgeDown},
		{"the forge down, as its result", forgeAnswer{outcome: proto.ReasonUnresolved, cause: proto.CauseForgeDown}, proto.CauseForgeDown},
		{"a reference not found yet", forgeAnswer{outcome: proto.ReasonUnresolved, cause: proto.CauseNotFound}, proto.CauseNotFound},
		{"an outcome the forge has no name for", forgeAnswer{outcome: "something new"}, proto.CauseForgeDown},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t)
			f := newFakeForge(map[string]forgeAnswer{ref(1): c.a})
			r, release := w.held(w.newTeam(withForge(f)))
			id := w.done(peer, ref(1))
			release()
			b := w.batch()
			r.settled(t, b)
			if !unprovenIn(b, id) {
				t.Fatalf("batch %+v", b)
			}
			if got := b.Items[0].Pending.ForgeCause; got != c.want || b.Items[0].Held != proto.ReasonUnresolved {
				t.Errorf("held %q cause %q, want unresolved with cause %q", b.Items[0].Held, got, c.want)
			}
		})
	}
}

func TestARateLimitIsHeldWithNoCause(t *testing.T) {
	w := newWorld(t)
	f := newFakeForge(map[string]forgeAnswer{ref(1): {outcome: proto.ReasonForgeRate}})
	r, release := w.held(w.newTeam(withForge(f)))
	id := w.done(peer, ref(1))
	release()
	b := w.batch()
	r.settled(t, b)
	if !unprovenIn(b, id) || b.Items[0].Pending.ForgeCause != "" || b.Items[0].Held != proto.ReasonForgeRate {
		t.Fatalf("batch %+v", b)
	}
}
