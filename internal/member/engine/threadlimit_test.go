package engine

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/wire"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// Issue 214: an open thread of 20 posts, or 2 days old, takes no new post that waits on the
// humans; a quiet note still goes in.
func TestAThreadPastItsLimitTakesNoNewWaitingPost(t *testing.T) {
	const day = int64(24 * 60 * 60 * 1000)
	for name, c := range map[string]struct {
		ageMs   int64
		posts   int
		note    bool
		refused bool
	}{
		"young and short":      {ageMs: day, posts: 19},
		"2 days old":           {ageMs: 2 * day, posts: 1, refused: true},
		"20 posts":             {ageMs: day, posts: 20, refused: true},
		"a note in an old one": {ageMs: 3 * day, posts: 25, note: true},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t, state.DeliverySocket)
			ops := tid(t, "ops")
			f := w.coordinating(ops)
			asked := w.clk.WallMS() - c.ageMs
			countQuestion(t, f, ops, evID(qOwnEv), agent(ops, 1), asked)
			for i := range c.posts {
				threadFold(t, f, ops, proto.ThreadPost{N: 1, Text: openerText(1), Note: true}, evID(qOwnEv+1+i), asked)
			}
			text := "Still need this decision."
			d := w.q(wire.OpThread, wire.ThreadArgs{Q: "Q1", Note: c.note}, &text).d
			if !c.refused {
				if d.Error != nil {
					t.Errorf("%s: refused: %v", name, d.Error)
				}
				return
			}
			refusedCode(t, name, d, exits.CodeUsage)
			refusedCode(t, name+", bumped", w.q(wire.OpBump, wire.BumpArgs{Qs: []string{"Q1"}}, nil).d, exits.CodeUsage)
			if !strings.Contains(d.Error.Message, "close it with teamchat close") || len(f.notices.sent()) != 0 {
				t.Errorf("%s: %q, %d sends", name, d.Error.Message, len(f.notices.sent()))
			}
		})
	}
}
