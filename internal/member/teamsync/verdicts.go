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
// A verdict that cannot be read is posted as the word unreadable and one that is older than the
// bound as stale, each said once in the log for as long as it stays so, and each held before it
// is posted (verdictpost.go). The keeper rewrites its file each announce period even when the verdict
// is unchanged, so a keeper that died under a live link is told to the team by the word stale, and
// a live one never reads as stale. A post that fails is offered again at the next look; a refused
// token waits for the next session. It runs only for a link that was given a verdict source.
func (s *sess) verdicts(ctx context.Context) {
	t := s.t
	p := newVerdictPoster()
	p.held, p.heldSince = carriedHold(t.verdictHeld, t.verdictHeldSince, t.verdictLookAt, t.cfg.Clock.Mono().Milliseconds())
	start := strconv.FormatInt(t.cfg.Clock.WallMS(), 10)
	said := ""
	for n := 0; ; {
		joined := t.sideWake()
		v, err := t.cfg.Verdict()
		settled, why := verdictWord(v, err, t.cfg.Clock.WallMS())
		if why != "" && why != said {
			t.log.Printf("%s", why)
		}
		said = why
		now := t.cfg.Clock.Mono().Milliseconds()
		word, post := p.stepWord(now, settled)
		t.verdictHeld, t.verdictHeldSince, t.verdictLookAt = p.held, p.heldSince, now
		if post {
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

// verdictAheadSlack is how far ahead of the link's clock a verdict's stamp may be and still be
// believed: one poll of the keeper, which stamps from the clock the link reads. It is the keeper's
// own poll, one constant in proto.
const verdictAheadSlack = proto.ModelVerdictPoll

// verdictWord is the word the link settles on from what the keeper's file gave at wall time wallMS
// (milliseconds), and, when the file is bad, the text for the log. No verdict yet is no reading and
// says nothing; a file that is there and cannot be read is unreadable; a verdict last judged more than
// proto.ModelVerdictFresh ago, or stamped further ahead than verdictAheadSlack, is stale, the word of a
// keeper that stopped refreshing it; any other is the keeper's own word. The text is the same at each
// look while the file stays bad, so the log says it once.
func verdictWord(v *state.Verdict, err error, wallMS int64) (word, said string) {
	switch {
	case errors.Is(err, state.ErrNoVerdict):
		return "", ""
	case err != nil:
		return proto.ModelVerdictUnreadable, "the keeper's verdict could not be read, so it is posted unreadable: " + err.Error()
	case v == nil:
		return "", ""
	case wallMS-v.AtMS > proto.ModelVerdictFresh.Milliseconds() || v.AtMS-wallMS > verdictAheadSlack.Milliseconds():
		return proto.ModelVerdictStale, "the keeper's verdict is older than the bound or ahead of the clock, so it is posted stale"
	}
	return v.State, ""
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
