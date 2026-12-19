package teamsync

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/records"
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
	return records.Verified{
		Team: t.cfg.Team, ID: m.id, Item: m.kind, From: m.sender, Room: kind, Text: m.text,
		BodySHA256: hex.EncodeToString(sum[:]), SentMS: m.ts, Human: m.kind == records.KindHuman,
	}, nil
}

// mirrorRoster is the roster a mail account judges a sender by: the declared humans, the acting
// coordinator the mirror names and the account itself, and no one else. An empty coordinator adds
// none, so no one's message reads as the coordinator's; an empty list of humans makes no one a human.
// It is never written anywhere, and it is not the team's roster.
func mirrorRoster(m proto.Mirror, a proto.Anchors) proto.Roster {
	members := map[string]proto.RosterMember{a.Self: {Role: proto.RoleWorker}}
	if m.Coordinator != "" {
		members[m.Coordinator] = proto.RosterMember{Role: proto.RoleCoordinator}
	}
	return proto.Roster{Team: a.Team, Humans: m.Humans, Members: members}
}
