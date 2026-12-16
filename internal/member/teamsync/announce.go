package teamsync

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/team"
	"github.com/LongTermSupport/lts-agentic-teamchat/matrix"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// announce posts this run's kit announce in the meta room (Plan 00002 Task 1.6a), then again each
// proto.KitAnnouncePeriod, so the host reads one only while it is fresh and a seat restarted onto a
// kit that posts none goes quiet. The first of a run is under a transaction ID taken when the run
// starts, so a retry within the run is one event and a later run is another; each later post has
// its own. A failure keeps the post for the team's backoff; a refused token waits for the next
// session. It is the host's only sign that this seat runs a kit that stands in.
func (s *sess) announce(ctx context.Context) {
	t := s.t
	start := strconv.FormatInt(t.cfg.Clock.WallMS(), 10)
	delay := time.Duration(0)
	for n := 0; ; {
		joined := t.sideWake()
		err := s.sendAnnounce(ctx, "kitannounce"+start+"n"+strconv.Itoa(n))
		wait := proto.KitAnnouncePeriod
		switch {
		case ctx.Err() != nil:
			return
		case errors.Is(err, matrix.ErrAuthRefused):
			t.log.Printf("the kit announce waits for the next session: %s", matrix.Cause(err))
			return
		case err != nil:
			t.log.Printf("the kit announce is kept, posted again after a backoff: %v", err)
			delay = min(max(2*delay, firstBackoff), maxBackoff)
			wait = delay - t.cfg.Jitter(delay)
		default:
			n++
			delay = 0
			joined = nil
		}
		wake, stop := t.cfg.Clock.Hold(wait)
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

// sendAnnounce posts the announce once in the meta room on the session's client.
func (s *sess) sendAnnounce(ctx context.Context, txn string) error {
	t := s.t
	roster, verified := t.Roster()
	switch {
	case !verified || roster.Rooms.Meta == "":
		return errNoMetaRoom
	case t.MetaRoom().State != team.ReportsJoined:
		return errMetaNotJoined
	}
	content, err := proto.KitAnnounceContent()
	if err != nil {
		return err
	}
	_, err = s.c.Send(ctx, roster.Rooms.Meta, proto.MessageType, txn, content.Compact())
	return err
}
