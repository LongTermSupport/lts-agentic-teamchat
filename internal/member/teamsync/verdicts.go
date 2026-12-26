package teamsync

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/team"
	"github.com/LongTermSupport/lts-agentic-teamchat/matrix"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// verdictLook is how often the link looks at the keeper's verdict; the keeper judges every five
// seconds, so a look between its judgements finds nothing new.
const verdictLook = 5 * time.Second

// verdicts posts this seat's model verdict in the meta room (Plan 00003 Task 3.3), by the rule of
// verdictPoster: it looks at the keeper's verdict every verdictLook and posts what the rule says.
// A verdict that cannot be read is said in the log and posts nothing, so a defect there decides
// nothing on the host, and is said once for as long as it stays the same. The look rests on the
// keeper and this link living and dying together: the link reposts the word in the keeper's file
// each period, and the keeper rewrites that file only when its verdict changes, so a keeper that died
// under a live link would leave its last word posted as fresh. A post that fails is offered again at
// the next look; a refused token waits for the next session. It runs only for a link that was given
// a verdict source.
func (s *sess) verdicts(ctx context.Context) {
	t := s.t
	p := newVerdictPoster()
	start := strconv.FormatInt(t.cfg.Clock.WallMS(), 10)
	unreadable := ""
	for n := 0; ; {
		joined := t.sideWake()
		v, err := t.cfg.Verdict()
		switch {
		case err == nil:
			unreadable = ""
		case errors.Is(err, state.ErrNoVerdict):
			unreadable, v = "", nil
		case err.Error() != unreadable:
			unreadable = err.Error()
			t.log.Printf("the keeper's verdict could not be read, so none is posted: %v", err)
			v = nil
		default:
			v = nil
		}
		now := t.cfg.Clock.Mono().Milliseconds()
		if word, post := p.step(now, v); post {
			err := s.sendVerdict(ctx, word, "modelverdict"+start+"n"+strconv.Itoa(n))
			switch {
			case ctx.Err() != nil:
				return
			case errors.Is(err, matrix.ErrAuthRefused):
				t.log.Printf("the model verdict waits for the next session: %s", matrix.Cause(err))
				return
			case err != nil:
				t.log.Printf("the model verdict is posted again at the next look: %v", err)
			default:
				p.posted(now, word)
				n++
				joined = nil
			}
		}
		wake, stop := t.cfg.Clock.Hold(verdictLook)
		select {
		case <-joined:
			stop()
		case <-wake:
			stop()
		case <-ctx.Done():
			stop()
			return
		}
	}
}

// sendVerdict posts the verdict event once in the meta room on the session's client.
func (s *sess) sendVerdict(ctx context.Context, word, txn string) error {
	t := s.t
	roster, verified := t.Roster()
	switch {
	case !verified || roster.Rooms.Meta == "":
		return errNoMetaRoom
	case t.MetaRoom().State != team.ReportsJoined:
		return errMetaNotJoined
	}
	content, err := proto.ModelVerdictContent(word)
	if err != nil {
		return err
	}
	_, err = s.c.Send(ctx, roster.Rooms.Meta, proto.MessageType, txn, content.Compact())
	return err
}
