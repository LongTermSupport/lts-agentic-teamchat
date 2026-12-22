package view

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/LongTermSupport/lts-agentic-teamchat/matrix"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// announcePages bounds the meta room's pages read for announces, of announcePage events each. The
// read goes back only as far as an announce can still be fresh, so a room busier than the bound is a
// problem the view says, never a quiet partial answer: a seat not found stays unannounced.
const (
	announcePages = 5
	announcePage  = 100
)

// announces is, for a team that declares a standby, the declared seats that posted a kit announce
// in the meta room within proto.KitAnnounceFresh of the view's clock, by the homeserver's own
// timestamp on the event (Plan 00002 Task 1.6a). The cutoff itself is the view's clock minus the
// window, so a host clock that is skewed moves the window by the skew; a clock ahead of the
// homeserver's hides announces it should believe, and one behind it believes older ones. A seat
// with none, or only an older one, is left out: its kit may predate the announce, or it may have
// restarted onto one that does not post it, and the tick reads either as a kit that cannot stand
// in. A read the homeserver fails is the view's error.
func (r *reader) announces(ctx context.Context) error {
	team := r.in.Team
	if len(team.Standbys) == 0 || team.Coordinator == "" || r.in.Rooms.Meta == "" {
		return nil
	}
	declared := map[string]string{}
	for _, handle := range append([]string{team.Coordinator}, team.Standbys...) {
		declared[proto.UserID(handle, r.server)] = handle
	}
	oldest := r.in.Now().Add(-proto.KitAnnounceFresh).UnixMilli()
	found := map[string]bool{}
	req := matrix.MessagesRequest{Dir: matrix.Backward, Limit: announcePage, Types: []string{proto.MessageType}}
	_, err := matrix.ReadPages(ctx, r.a, r.in.Rooms.Meta, req, announcePages, func(page matrix.MessagesPage) (bool, error) {
		for _, raw := range page.Chunk {
			v, err := proto.Parse(raw)
			if err != nil {
				continue
			}
			ts, handle, ok := announceOf(v, declared)
			if ts < oldest {
				return true, nil
			}
			if ok {
				found[handle] = true
			}
		}
		return false, nil
	})
	if capped, ok := errors.AsType[*matrix.PageCapError](err); ok {
		r.problem(fmt.Sprintf("the meta room holds more than %d events newer than a fresh kit announce, so a standby's may not be read", capped.Events),
			"teamchat-admin health "+r.in.Team.ID.String())
	} else if err != nil {
		return fmt.Errorf("view: the kit announces in the meta room: %w", err)
	}
	if len(found) > 0 {
		r.view.Announced = slices.Sorted(maps.Keys(found))
	}
	return nil
}

// announceOf is a meta room event's origin timestamp and, when it is a kit announce its sender posted
// as a declared seat, that seat's handle.
func announceOf(v proto.Value, declared map[string]string) (int64, string, bool) {
	ts := int64(0)
	if m, ok := v.Get("origin_server_ts"); ok {
		ts = m.Int()
	}
	sender, ok := v.Get("sender")
	handle, isDeclared := declared[sender.Str()]
	if !ok || !isDeclared {
		return ts, "", false
	}
	content, ok := v.Get("content")
	if !ok {
		return ts, "", false
	}
	c, reason := proto.DecodeContent(content, proto.MetaKeys)
	return ts, handle, reason == "" && c.Key == proto.KeyKitAnnounce
}
