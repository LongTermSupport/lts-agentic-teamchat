package teamsync

import (
	"context"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/records"
	"github.com/LongTermSupport/lts-agentic-teamchat/matrix"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// linkOf is where message m sits among its room's replies, by what its sender's client sent: a
// human's relation as DecodeHuman read it, an agent's as its content decoded.
func linkOf(m message) proto.Link {
	if m.kind == records.KindHuman {
		return proto.HumanLink(m.human)
	}
	return m.content.Relation.Link()
}

// withLink sets verify's link fields of v from m's link: the sentence, the reply and the thread
// root, and the first line of each that this member can read from the room.
func (t *Team) withLink(ctx context.Context, c *matrix.Client, v records.Verified, m message, purpose, roomID string, r proto.Roster, a proto.Anchors) records.Verified {
	l := linkOf(m)
	v.Link, v.Fallback = l.Sentence(), l.Fallback
	if l.Re != "" {
		v.Re, v.ReQuote = new(l.Re), t.quoteOf(ctx, c, l.Re, purpose, roomID, r, a)
	}
	if l.Root != "" {
		v.Thread, v.ThreadQuote = new(l.Root), t.quoteOf(ctx, c, l.Root, purpose, roomID, r, a)
	}
	return v
}

// quoteOf is the first line of event id in the room, nil when this member cannot read it as a
// message of its sender's (not there, not its sender's, or no text): the link is shown without
// a quote, and the refusal is logged.
func (t *Team) quoteOf(ctx context.Context, c *matrix.Client, id, purpose, roomID string, r proto.Roster, a proto.Anchors) *string {
	raw, err := c.GetEvent(ctx, roomID, id)
	if err != nil {
		t.log.Printf("verify: the event %s links to was not read: %s", id, matrix.Cause(err))
		return nil
	}
	m, ok := readRoomMessage(raw, r, a.Server, purpose)
	if !ok {
		return nil
	}
	if q := proto.Quote(m.text); q != "" {
		return &q
	}
	return nil
}
