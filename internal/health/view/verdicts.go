package view

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/LongTermSupport/lts-agentic-teamchat/matrix"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// verdicts is each seat's model verdict word from the meta room (Plan 00003 Task 3.3): the word of
// the seat's newest `teamchat.model_verdict` event, newest by the homeserver's own timestamp, counted
// only while that event is no older than proto.ModelVerdictFresh of the view's clock and only for a
// seat the roster accepts as a coordinator or a worker. A seat with none, or only an older one, is
// left out, and the decision made on the view then decides nothing for it. A read the homeserver
// fails is the view's error; a read that stops at its bound is a problem the view says and carries no
// word at all, whatever it read before the bound, since a read that could not reach every seat has no
// verdict it can tell from one it left behind; and a room that holds a verdict event of a sender the
// roster does not know is a problem the view says.
func (r *reader) verdicts(ctx context.Context) error {
	if r.in.Rooms.Meta == "" {
		return nil
	}
	roster := r.derived()
	if roster == nil {
		return nil
	}
	accepted, quiet, err := classify(*roster, r.server)
	if err != nil {
		return err
	}
	if r.view.Roles, err = rolesOf(*roster, r.server); err != nil {
		return err
	}
	oldest := r.in.Now().Add(-proto.ModelVerdictFresh).UnixMilli()
	var events []json.RawMessage
	req := matrix.MessagesRequest{Dir: matrix.Backward, Limit: announcePage, Types: []string{proto.MessageType}}
	_, err = matrix.ReadPages(ctx, r.a, r.in.Rooms.Meta, req, announcePages, func(page matrix.MessagesPage) (bool, error) {
		for _, raw := range page.Chunk {
			events = append(events, raw)
			v, err := proto.Parse(raw)
			if err != nil {
				continue
			}
			if m, ok := v.Get("origin_server_ts"); ok && m.Int() < oldest {
				return true, nil
			}
		}
		return false, nil
	})
	if capped, ok := errors.AsType[*matrix.PageCapError](err); ok {
		r.problem(fmt.Sprintf("the meta room holds more than %d events newer than a fresh model verdict, so a seat's may not be read", capped.Events),
			"teamchat-admin health "+r.in.Team.ID.String())
		return nil
	} else if err != nil {
		return fmt.Errorf("view: the model verdicts in the meta room: %w", err)
	}
	words, refused := verdictsIn(events, accepted, quiet, oldest)
	if len(words) > 0 {
		r.view.Verdicts = words
	}
	if refused > 0 {
		r.problem(fmt.Sprintf("the meta room holds %d model verdict events of a sender the roster does not accept, which decide nothing", refused),
			"teamchat-admin health "+r.in.Team.ID.String())
	}
	return nil
}

// rolesOf is the roster's own role of each agent member by handle. The record's role of a member is a
// projection of its duty (a suspended seat reads as a worker there), so whoever must tell the two
// apart reads this. It reads the same domain as classify and fails the same way: a coordinator or a
// worker that is no agent handle makes the roster unreadable, and so an error, while a member of any
// other class that is none (a probe, a parked or a suspended seat) is passed over, has no entry and
// so no role.
func rolesOf(roster proto.Roster, server string) (map[string]string, error) {
	out := make(map[string]string, len(roster.Members))
	for id, m := range roster.Members {
		h, ok := proto.AgentHandle(id, server)
		if !ok {
			if c := roster.Sender(id, server); c == proto.SenderCoordinator || c == proto.SenderWorker {
				return nil, fmt.Errorf("view: the roster member %q is not an agent handle", id)
			}
			continue
		}
		out[h.String()] = m.Role
	}
	return out, nil
}

// classify is the roster members whose verdicts count (user id to handle: a coordinator or a worker)
// and those that are quiet: a roster member the roster gives no class, which is a suspended or a
// parked seat, the roster telling the two apart no better. A human, admin, probe or liaison has no
// business posting a verdict and is in neither set, so its events are counted and said.
func classify(roster proto.Roster, server string) (map[string]string, map[string]bool, error) {
	accepted, quiet := map[string]string{}, map[string]bool{}
	for id := range roster.Members {
		switch roster.Sender(id, server) {
		case proto.SenderCoordinator, proto.SenderWorker:
			h, ok := proto.AgentHandle(id, server)
			if !ok {
				return nil, nil, fmt.Errorf("view: the roster member %q is not an agent handle", id)
			}
			accepted[id] = h.String()
		case proto.SenderNone:
			quiet[id] = true
		case proto.SenderAdmin, proto.SenderHuman, proto.SenderProbe, proto.SenderLiaison:
		}
	}
	return accepted, quiet, nil
}

// verdictsIn is the verdict word by handle of each accepted sender (user id to handle) in events, the
// meta room's events in any order, for events at or after oldest (a millisecond timestamp), and the
// number of verdict events a sender that is not accepted posted. A sender in quiet is a roster member
// the roster does not accept (a suspended or a parked seat, whose link goes on posting): its events
// decide nothing and are not counted. A sender whose newest event shares its timestamp with another
// verdict event of its own has no word: the order of the two is not known.
func verdictsIn(events []json.RawMessage, accepted map[string]string, quiet map[string]bool, oldest int64) (map[string]string, int) {
	type newest struct {
		ts   int64
		word string
		tie  bool
	}
	best := map[string]newest{}
	refused := 0
	for _, raw := range events {
		v, err := proto.Parse(raw)
		if err != nil {
			continue
		}
		ts, sender, word, ok := verdictOf(v)
		if !ok || ts < oldest {
			continue
		}
		if _, isAccepted := accepted[sender]; !isAccepted {
			if !quiet[sender] {
				refused++
			}
			continue
		}
		cur, seen := best[sender]
		switch {
		case !seen || ts > cur.ts:
			best[sender] = newest{ts: ts, word: word}
		case ts == cur.ts:
			cur.tie = true
			best[sender] = cur
		}
	}
	out := map[string]string{}
	for sender, b := range best {
		if !b.tie {
			out[accepted[sender]] = b.word
		}
	}
	return out, refused
}

// verdictOf is a meta room event's origin timestamp and sender and, when it is a model verdict event,
// its word.
func verdictOf(v proto.Value) (int64, string, string, bool) {
	ts := int64(0)
	if m, ok := v.Get("origin_server_ts"); ok {
		ts = m.Int()
	}
	sender, ok := v.Get("sender")
	if !ok {
		return ts, "", "", false
	}
	content, ok := v.Get("content")
	if !ok {
		return ts, "", "", false
	}
	c, reason := proto.DecodeContent(content, proto.MetaKeys)
	if reason != "" || c.Key != proto.KeyModelVerdict {
		return ts, "", "", false
	}
	return ts, sender.Str(), c.ModelVerdict.State, true
}
