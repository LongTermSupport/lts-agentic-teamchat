package view

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/rooms"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// mirror checks, for a team that declares the mail channel (Plan 00024), that each mail room holds
// a roster mirror younger than the bound by the homeserver's own stamp. The tick rewrites it every
// minute, so one that is absent or older means the heartbeat has stopped; the mail channel then
// refuses every request, the safe side, and this makes that a named fault and not only mail that
// stops. A mirror that cannot be read at all is an error of the view, never a verdict of fresh.
func (r *reader) mirror(ctx context.Context) error {
	if r.in.Team.Comms == (proto.Comms{}) {
		return nil
	}
	// A declaration apply refuses has been reported already, as approved and not applied with its
	// reason (drift); its rooms are not made, so a second line about them would only repeat it.
	if _, err := r.deriveWhy(); err != nil {
		return nil
	}
	now := r.in.Now().UnixMilli()
	for _, room := range []struct{ purpose, id string }{
		{proto.PurposeMailIn, r.in.Rooms.MailIn}, {proto.PurposeMailOut, r.in.Rooms.MailOut},
	} {
		if room.id == "" {
			r.problem("the "+room.purpose+" room of the declared mail channel does not exist, so it holds no roster mirror", r.applyFix())
			continue
		}
		_, err := rooms.ReadMirror(ctx, r.a, r.server, room.id, now, proto.MirrorBoundMS)
		switch {
		case err == nil:
		case errors.Is(err, proto.ErrNoMirror):
			r.problem("the roster mirror in the "+room.purpose+" room is absent", mirrorFix(r.applyFix()))
		case errors.Is(err, proto.ErrStaleMirror):
			r.problem("the roster mirror in the "+room.purpose+" room is older than "+strconv.FormatInt(proto.MirrorBoundMS/1000, 10)+
				" seconds, so its heartbeat has stopped", mirrorFix(r.applyFix()))
		default:
			return fmt.Errorf("view: the roster mirror in %s: %w", room.purpose, err)
		}
	}
	return nil
}

// mirrorFix is the repair for a mirror that is absent or stale: the health timer writes it every
// minute, so look at the timer first.
func mirrorFix(apply string) string {
	return "the health timer rewrites it every minute: check that the timer is running, then " + apply
}
