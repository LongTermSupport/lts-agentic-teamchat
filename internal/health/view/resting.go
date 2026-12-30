package view

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/LongTermSupport/lts-agentic-teamchat/matrix"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// restingPage and restingPages bound the read of the main room's newest posts: a team that has
// been quiet reaches its newest real post in the first page, and one that holds more than the cap
// of receipts and notices with none is a read that cannot tell, which is the view's error.
const (
	restingPage  = 50
	restingPages = 20
)

// resting is whether the team is resting (Plan 00002 Task 0.3, DESIGN.md OQ5), for a team that
// declares a standby: the newest post of its main room that is not a receipt, a notice or the
// admin's own is a coordinator's wind-down or shut-down ping. It is derived from the room, never
// stored. A read that fails, or that reaches its cap with no post to judge by, is the view's error,
// so a tick that cannot tell whether the team rests makes no switch: unknown is never "not resting".
func (r *reader) resting(ctx context.Context) error {
	team := r.in.Team
	if len(team.Standbys) == 0 || team.Coordinator == "" || r.in.Rooms.Main == "" {
		return nil
	}
	if r.roster = r.derived(); r.roster == nil {
		return errors.New("view: the roster file does not make a valid roster, so who posted in the main room is not known")
	}
	req := matrix.MessagesRequest{Dir: matrix.Backward, Limit: restingPage, Types: []string{proto.MessageType}}
	var rests, decided bool
	_, err := matrix.ReadPages(ctx, r.a, r.in.Rooms.Main, req, restingPages, func(page matrix.MessagesPage) (bool, error) {
		var err error
		rests, decided, err = r.restingIn(page.Chunk)
		return decided || err != nil, err
	})
	if capped, ok := errors.AsType[*matrix.PageCapError](err); ok && !decided {
		return fmt.Errorf("view: the main room holds %d events with no post to say whether the team rests: %w", capped.Events, err)
	}
	if err != nil && !decided {
		return fmt.Errorf("view: the main room's newest posts: %w", err)
	}
	r.rests = rests
	return nil
}

// restingIn reads events, newest first, until one decides: a real post, which is a coordinator's
// wind-down or shut-down ping (rests) or anything else (does not). Receipts, notices, the admin's
// own posts, posts of a sender the roster does not name or only the liaison, and a wind-down or
// shut-down that is no coordinator's or does not decode (every receiver drops those) are passed
// over. decided is false when none of events decides; an event that is no event is an error.
func (r *reader) restingIn(events []json.RawMessage) (rests, decided bool, err error) {
	for _, raw := range events {
		v, parseErr := proto.Parse(raw)
		if parseErr != nil {
			return false, false, fmt.Errorf("view: a main room event is not JSON: %w", parseErr)
		}
		ev, ok := proto.DecodeEvent(v)
		if !ok {
			return false, false, errors.New("view: a main room event has no id, sender or content a post has")
		}
		switch r.judgePost(ev) {
		case postRests:
			return true, true, nil
		case postWakes:
			return false, true, nil
		case postPassedOver:
		}
	}
	return false, false, nil
}

// postVerdict is what one main room event says of a rest.
type postVerdict int

const (
	// postPassedOver says nothing of a rest: a receipt, a notice, the admin's own post, one of a
	// sender the roster does not name or of the liaison, or a wind-down no receiver acts on.
	postPassedOver postVerdict = iota
	// postRests is a coordinator's wind-down or shut-down.
	postRests
	// postWakes is any other post, which a human or an agent made, so someone is there.
	postWakes
)

// judgePost is what one event says of a rest.
func (r *reader) judgePost(ev proto.Event) postVerdict {
	if _, notice := ev.Content.Get(proto.KeyNotice); notice {
		return postPassedOver
	}
	if _, receipt := ev.Content.Get(proto.KeyReceipt); receipt {
		return postPassedOver
	}
	switch class := r.roster.Sender(ev.Sender, r.server); class {
	case proto.SenderAdmin, proto.SenderNone, proto.SenderLiaison:
		return postPassedOver
	case proto.SenderHuman:
		return postWakes
	case proto.SenderCoordinator, proto.SenderWorker, proto.SenderProbe:
		if windDownVerb(ev.Content) == "" {
			return postWakes
		}
		if c, reason := proto.DecodeContent(ev.Content, proto.MainKeys); class != proto.SenderCoordinator || reason != "" || c.Key != proto.KeyPing {
			return postPassedOver
		}
		return postRests
	}
	return postPassedOver
}

// windDownVerb is the ping verb of content when it is wind-down or shut-down, "" for any other
// content.
func windDownVerb(content proto.Value) string {
	ping, ok := content.Get(proto.KeyPing)
	if !ok {
		return ""
	}
	verb, ok := ping.Get("verb")
	if !ok || verb.Kind() != proto.KindString {
		return ""
	}
	if s := verb.Str(); s == proto.VerbWindDown || s == proto.VerbShutDown {
		return s
	}
	return ""
}
