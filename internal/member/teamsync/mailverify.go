package teamsync

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/bundle"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/records"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/team"
	"github.com/LongTermSupport/lts-agentic-teamchat/matrix"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

const (
	notInMail    exits.Template = "event {} is not in the mail room this account reads; if the event exists, this account is not in that room"
	mailUntrust  exits.Template = "the mail room this account is named is not the team's: {}"
	mirrorUntrue exits.Template = "the roster mirror in the mail room cannot be believed: {}"
)

// verifyMail is verify for a mail account (Plan 00024 Task 1.12): the reader or the sender, which is
// in one room and cannot read main. Its bundle names that room and its kind; the room is believed
// only after proto.CheckMailRoom, and the people in it are told by the admin's roster mirror in that
// room, never by a roster from main. The coordinator's message is a peer's request and a declared
// human's is a human's; anyone else, the account's own look-alike of an approval included, is
// not verified. A mirror that is absent or older than the bound refuses, with no fallback.
func (t *Team) verifyMail(ctx context.Context, c *matrix.Client, id string, room *string, a proto.Anchors, kind string) (records.Verified, error) {
	purpose := kind
	if room != nil {
		purpose = *room
	}
	if purpose != kind {
		return records.Verified{}, exits.New(exits.CodeUsage, &t.cfg.Team, notARoom, exits.Name(purpose))
	}
	raw, err := c.RoomState(ctx, a.MainRoom)
	if errors.Is(err, matrix.ErrForbidden) || errors.Is(err, matrix.ErrNotFound) {
		return records.Verified{}, exits.New(exits.CodeNotFound, &t.cfg.Team, notInMail, exits.Name(id))
	}
	if err != nil {
		return records.Verified{}, err
	}
	state := proto.StateEvents(raw)
	if err := proto.CheckMailRoom(state, a.Server, a.Team, a.Self, kind); err != nil {
		return records.Verified{}, exits.New(exits.CodeUntrusted, &t.cfg.Team, mailUntrust, exits.Said(err.Error()))
	}
	mirror, err := proto.MirrorOf(state, a.Server, t.cfg.Clock.WallMS(), proto.MirrorBoundMS)
	if err != nil {
		return records.Verified{}, exits.New(exits.CodeUntrusted, &t.cfg.Team, mirrorUntrue, exits.Said(err.Error()))
	}
	event, err := c.GetEvent(ctx, a.MainRoom, id)
	if errors.Is(err, matrix.ErrForbidden) || errors.Is(err, matrix.ErrNotFound) {
		return records.Verified{}, exits.New(exits.CodeNotFound, &t.cfg.Team, notInMail, exits.Name(id))
	}
	if err != nil {
		return records.Verified{}, err
	}
	m, ok := readMessage(event, mirrorRoster(mirror, a), a.Server)
	if !ok || m.id != id {
		return records.Verified{}, exits.New(exits.CodeUntrusted, &t.cfg.Team, notAuthentic, exits.Name(id))
	}
	sum := sha256.Sum256([]byte(m.text))
	// A mail account holds no questions index, so this resolves to no question, as it does for any
	// member that holds none; it is asked the same way as everywhere else.
	in := t.QuestionIn(m.id, m.human)
	return records.Verified{
		Team: t.cfg.Team, ID: m.id, Item: m.kind, From: m.sender, Room: kind, Text: m.text,
		BodySHA256: hex.EncodeToString(sum[:]), SentMS: m.ts, Human: m.kind == records.KindHuman,
		Question: in.Name(), Headline: in.HeadlineName(),
	}, nil
}

// mirrorRoster is the roster a mail account judges a sender by: the declared humans, the acting
// coordinator the mirror names and the account itself, and no one else. An empty coordinator adds
// none, so no one's message reads as the coordinator's; an empty list of humans makes no one a human.
// It is never written anywhere, and it is not the team's roster.
func mirrorRoster(m proto.Mirror, a proto.Anchors) proto.Roster {
	members := map[string]proto.RosterMember{}
	if m.Coordinator != "" {
		members[m.Coordinator] = proto.RosterMember{Role: proto.RoleCoordinator}
	}
	return proto.Roster{Team: a.Team, Humans: m.Humans, Members: members}
}

// runMail is Run for a mail account (Plan 00024 Task 1.12): the team does not sync, reads no main
// room and no roster, and holds nothing but the check of its one room. It stops, untrusted, when the
// room its bundle names is not the team's mail room of its kind, as an ordinary member stops for a
// main it cannot verify, and tries again at a Wake. Everything else it does is verify, which makes
// the room's checks again on every call.
func (t *Team) runMail(ctx context.Context) error {
	for ctx.Err() == nil {
		err := t.checkMailStart(ctx)
		switch code, stop := stopCode(err); {
		case err == nil:
			t.setHealth(func(h *team.Health) { h.Stopped = "" })
			if !t.await(ctx) {
				return nil
			}
		case errors.Is(err, bundle.ErrTorn) || errors.Is(err, fs.ErrNotExist):
			if !t.await(ctx) {
				return nil
			}
		case errors.Is(err, matrix.ErrAuthRefused) && t.retryAuth():
		case stop:
			t.stop(code, err)
			if !t.await(ctx) {
				return nil
			}
			t.authRetried = false
			t.setHealth(func(h *team.Health) { h.Stopped = "" })
		default:
			if !t.backoff(ctx, err) {
				return nil
			}
		}
	}
	return nil
}

// checkMailStart reads the bundle's one room and judges it as CheckMailRoom does.
func (t *Team) checkMailStart(ctx context.Context) error {
	c, pair, err := t.current()
	if err != nil {
		return err
	}
	a := anchorsOf(t.cfg.Team, pair)
	raw, err := c.RoomState(ctx, a.MainRoom)
	if err != nil {
		return err
	}
	if err := proto.CheckMailRoom(proto.StateEvents(raw), a.Server, a.Team, a.Self, pair.Bundle.Bundle.CommsKind); err != nil {
		return exits.New(exits.CodeUntrusted, &t.cfg.Team, mailUntrust, exits.Said(err.Error()))
	}
	return nil
}
