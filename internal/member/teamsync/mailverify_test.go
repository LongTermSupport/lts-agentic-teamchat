package teamsync

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/records"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// The sender is in no room but mail-out, so its verify cannot read the roster from main: it reads
// the admin's roster mirror in its own room (Plan 00024 Task 1.2 and 1.12, ROOMS-DESIGN.md "The
// roster mirror"). These tests are that verify, through a bundle that names the room and its kind.

// inMailOut joins local to the mail-out room, which the admin has invited it to.
func (w *world) inMailOut(local string) {
	w.t.Helper()
	if _, err := w.client(local).Join(w.t.Context(), w.ids.MailOut); err != nil {
		w.t.Fatalf("%s joins mail-out: %v", local, err)
	}
}

// agentTextIn posts local's teamchat.text in room, as agentText does in main.
func (w *world) agentTextIn(room, local, text string, to ...string) string {
	w.t.Helper()
	out, err := proto.Composer{Server: server, Self: user(local), Token: w.tokens[local], Roster: w.roster}.Text(proto.Text{To: to, Text: text}, "", text)
	check(w.t, err)
	id, err := w.client(local).Send(w.t.Context(), room, proto.MessageType, "", out.Content.Compact())
	check(w.t, err)
	return id
}

// Plan 00024 Task 1.2: the sender account is in mail-out and no other room it reads here, and its
// approval check is `teamchat verify --room mail-out`: a human's message there is a human's,
// a seat's is a peer's and never counts as a human's word.
func TestVerifyInTheMailOutRoom(t *testing.T) {
	w := newCommsWorld(t)
	for _, local := range []string{alice, coord, me} {
		w.inMailOut(local)
	}
	w.writeMirror()
	approval := w.sayIn(w.ids.MailOut, alice, human("approve draft 7"))
	request := w.agentTextIn(w.ids.MailOut, coord, "send draft 7", user(me))
	tm := w.newTeam()
	room := new(string)
	*room = proto.PurposeMailOut
	got, err := tm.Verify(t.Context(), approval, room)
	check(t, err)
	if got.Room != proto.PurposeMailOut || got.Item != records.KindHuman || !got.Human || got.Text != "approve draft 7" || got.From != user(alice) {
		t.Errorf("a human's approval verified %+v", got)
	}
	got, err = tm.Verify(t.Context(), request, room)
	check(t, err)
	if got.Room != proto.PurposeMailOut || got.Item != records.KindPeer || got.Human || got.From != user(coord) {
		t.Errorf("the coordinator's request verified %+v, want a peer's and no human", got)
	}
	// The sender never joins main, so main is not a room it reads: naming it is a usage error, the
	// same as any room the member does not read, and not a search that finds nothing.
	if _, err := tm.Verify(t.Context(), approval, new(proto.PurposeMain)); !isCode(err, exits.CodeUsage) {
		t.Errorf("an approval named in main by the sender: %v, want a usage error", err)
	}
}

// A message from the reader account, which is no member of mail-out, is not there to verify, and an
// account that is not in the room is told the room is the cause, never only that the event is absent:
// the homeserver answers both alike, so the verb names both.
func TestVerifyInMailOutByAnAccountThatIsNotInIt(t *testing.T) {
	w := newCommsWorld(t)
	for _, local := range []string{alice, coord} {
		w.inMailOut(local)
	}
	w.writeMirror()
	approval := w.sayIn(w.ids.MailOut, alice, human("approve draft 7"))
	tm := w.newTeam() // me, the sender, has not joined
	_, err := tm.Verify(t.Context(), approval, new(proto.PurposeMailOut))
	if !isCode(err, exits.CodeNotFound) || !strings.Contains(err.Error(), "not in that room") {
		t.Fatalf("verify by an account outside the room: %v, want not-found naming that the account may not be in the room", err)
	}
}

// A team that declares no channel has no such room: naming it is a usage error, as any room the
// team does not have.
func TestVerifyMailOutOfATeamWithNoChannel(t *testing.T) {
	w := newWorld(t)
	tm := w.newTeam()
	_, err := tm.Verify(t.Context(), "$"+"nosucheventanywhere_aaaaaaaaaaaaaaaaaaaaaa", new(proto.PurposeMailOut))
	if !isCode(err, exits.CodeUsage) {
		t.Fatalf("mail-out of a team with none: %v, want a usage error", err)
	}
}

// go-qa-ci's case (a): in mail-out the humans, the sender and the coordinator all post at one
// level, so what makes an approval a human's is the sender check in verify. A message from the
// coordinator or the sender account that reads exactly like an approval is not one.
func TestALookAlikeApprovalFromASeatIsNotAHumansWord(t *testing.T) {
	w := newCommsWorld(t)
	for _, local := range []string{alice, coord, me} {
		w.inMailOut(local)
	}
	w.writeMirror()
	tm := w.newTeam()
	for _, from := range []string{coord, me} {
		id := w.sayIn(w.ids.MailOut, from, human("approve draft 7"))
		got, err := tm.Verify(t.Context(), id, new(proto.PurposeMailOut))
		if err == nil && got.Human {
			t.Errorf("a message from %s that reads like an approval verified as a human's: %+v", from, got)
		}
	}
}

// go-qa-ci's case (b): only the event id's own sender counts. An edit (m.replace) of a human's
// approval by a seat, or a seat's reply that quotes it, changes nothing: verify of the approval is
// still the human's original, and verify of the edit or the reply is not a human's.
func TestAnEditOrAQuotingReplyChangesNoApproval(t *testing.T) {
	w := newCommsWorld(t)
	for _, local := range []string{alice, coord, me} {
		w.inMailOut(local)
	}
	w.writeMirror()
	tm := w.newTeam()
	approval := w.sayIn(w.ids.MailOut, alice, human("approve draft 7"))
	edit := human("* approve draft 9")
	edit["m.new_content"] = map[string]any{"msgtype": "m.text", "body": "approve draft 9"}
	edit["m.relates_to"] = map[string]any{"rel_type": "m.replace", "event_id": approval}
	editID := w.sayIn(w.ids.MailOut, coord, edit)
	quoteID := w.sayIn(w.ids.MailOut, coord, reply("approve draft 9", approval))
	got, err := tm.Verify(t.Context(), approval, new(proto.PurposeMailOut))
	check(t, err)
	if !got.Human || got.From != user(alice) || got.Text != "approve draft 7" {
		t.Errorf("the approval verified as %+v after an edit and a quoting reply, want the original human's", got)
	}
	for name, id := range map[string]string{"the edit": editID, "the quoting reply": quoteID} {
		if got, err := tm.Verify(t.Context(), id, new(proto.PurposeMailOut)); err == nil && got.Human {
			t.Errorf("%s verified as a human's word: %+v", name, got)
		}
	}
}

// A mirror older than the bound by the homeserver's stamp refuses every verify, and a room that holds
// none refuses too: with no fallback the account acts on nothing it cannot confirm is current.
func TestVerifyInMailOutRefusesAStaleOrAbsentMirror(t *testing.T) {
	w := newCommsWorld(t)
	for _, local := range []string{alice, coord, me} {
		w.inMailOut(local)
	}
	approval := w.sayIn(w.ids.MailOut, alice, human("approve draft 7"))
	tm := w.newTeam()
	// The refusal must be the mirror's own, not an approval that merely failed to read as a human's
	// because the mirror said no one was: an empty mirror makes everyone unauthentic too.
	refusedAsMirror := func(when string) {
		t.Helper()
		_, err := tm.Verify(t.Context(), approval, new(proto.PurposeMailOut))
		if !isCode(err, exits.CodeUntrusted) || !strings.Contains(err.Error(), "roster mirror") {
			t.Errorf("%s: %v, want untrusted naming the roster mirror", when, err)
		}
	}
	refusedAsMirror("a room with no mirror")
	w.writeMirror()
	if _, err := tm.Verify(t.Context(), approval, new(proto.PurposeMailOut)); err != nil {
		t.Fatalf("a fresh mirror: %v", err)
	}
	w.clk.StepWall(proto.MirrorBoundMS + 1)
	refusedAsMirror("a mirror older than the bound")
	w.writeMirror()
	if _, err := tm.Verify(t.Context(), approval, new(proto.PurposeMailOut)); err != nil {
		t.Errorf("a mirror rewritten by the next beat: %v, want it believed again", err)
	}
}

// A room whose power levels give the sender another level than the design does is not believed, and
// the verb says the room is not the team's.
func TestVerifyInMailOutRefusesARoomThatIsNotTheTeams(t *testing.T) {
	w := newCommsWorld(t)
	for _, local := range []string{alice, coord, me} {
		w.inMailOut(local)
	}
	w.writeMirror()
	approval := w.sayIn(w.ids.MailOut, alice, human("approve draft 7"))
	raw, err := w.admin().GetState(t.Context(), w.ids.MailOut, proto.PowerLevelsType, "")
	check(t, err)
	var levels map[string]any
	check(t, json.Unmarshal(raw, &levels))
	users, ok := levels["users"].(map[string]any)
	if !ok {
		t.Fatalf("the power levels list no users: %s", raw)
	}
	users[user(me)] = 10
	changed, err := json.Marshal(levels)
	check(t, err)
	_, err = w.admin().PutState(t.Context(), w.ids.MailOut, proto.PowerLevelsType, "", changed)
	check(t, err)
	_, err = w.newTeam().Verify(t.Context(), approval, new(proto.PurposeMailOut))
	if !isCode(err, exits.CodeUntrusted) || !strings.Contains(err.Error(), "not the team's") {
		t.Fatalf("a room with the sender at another level: %v, want untrusted naming that it is not the team's", err)
	}
}

// What a mirror that names no one makes of senders: an empty coordinator is no one's, so no message
// reads as the coordinator's request, and an empty list of humans makes no one a human. The
// account itself has no standing in its own roster: its own post, a look-alike of an approval
// included, is no one's request and no human's.
func TestAMirrorThatNamesNoOneMakesNoOneTheCoordinatorOrAHuman(t *testing.T) {
	a := proto.Anchors{Server: server, Team: teamName, Self: user(me)}
	r := mirrorRoster(proto.Mirror{}, a)
	for _, from := range []string{user(coord), user(alice), ""} {
		if got := r.Sender(from, server); got != proto.SenderNone {
			t.Errorf("with no coordinator and no humans, %q reads as class %v, want none", from, got)
		}
	}
	named := mirrorRoster(proto.Mirror{Coordinator: user(coord), Humans: []string{user(alice)}}, a)
	if got := named.Sender(user(me), server); got != proto.SenderNone {
		t.Errorf("the account itself reads as class %v, want none, even beside a named coordinator and humans", got)
	}
	if named.Sender(user(coord), server) != proto.SenderCoordinator || named.Sender(user(alice), server) != proto.SenderHuman {
		t.Error("a mirror's named coordinator and human do not read as such")
	}
}
