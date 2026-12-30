package teamsync

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/team"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/testwait"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// ordinarySessionCalls are the requests since mark that are a sync, or name the team's real main room in either
// spelling: what an ordinary member's session does and a mail account's never does. (A mail
// account's bundle names its mail room as its only room, so an ordinary session would read that
// room as if it were main; the sync is what tells the two apart.)
func (w *world) ordinarySessionCalls(mark int) []string {
	var hits []string
	for _, r := range w.srv.Requests()[mark:] {
		if strings.Contains(r.Path, "/sync") || strings.Contains(r.Path, w.main) || strings.Contains(r.Path, url.PathEscape(w.main)) {
			hits = append(hits, r.Method+" "+r.Path)
		}
	}
	return hits
}

// Plan 00024 Task 1.12: a mail account's team does not sync. It never reads or joins main, whose
// room its bundle does not name; it serves verify from its one room and does nothing else.
func TestAMailAccountsTeamRunsWithoutReadingMain(t *testing.T) {
	w := newCommsWorld(t)
	for _, local := range []string{alice, coord, me} {
		w.inMailOut(local)
	}
	w.writeMirror()
	approval := w.sayIn(w.ids.MailOut, alice, human("approve draft 7"))
	mark := len(w.srv.Requests())
	r := w.start()
	got, err := r.tm.Verify(t.Context(), approval, new(proto.PurposeMailOut))
	check(t, err)
	if !got.Human || got.From != user(alice) {
		t.Errorf("a running mail account verified %+v, want the human's approval", got)
	}
	if hits := w.ordinarySessionCalls(mark); len(hits) != 0 {
		t.Errorf("a mail account's team synced or touched main: %v", hits)
	}
	if h := w.eng.lastHealth(); h.Stopped != "" {
		t.Errorf("a mail account's team is stopped %q", h.Stopped)
	}
	if k := r.tm.CommsKind(); k != proto.PurposeMailOut {
		t.Errorf("the team's comms kind is %q, want mail-out", k)
	}
}

// A room whose power levels are not the design's stops the team at start, untrusted, and a verify
// from it is refused: the account does not act in a room it cannot believe.
func TestAMailAccountWhoseRoomIsNotTheTeamsStopsAtStart(t *testing.T) {
	w := newCommsWorld(t)
	for _, local := range []string{alice, coord, me} {
		w.inMailOut(local)
	}
	w.writeMirror()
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
	w.start()
	w.waitHealth(stoppedWith(exits.CodeUntrusted))
	// An ordinary session reading this room as main would stop untrusted too, for its own reason
	// (no roster); the cause that proves the mail check ran is the one the log names.
	if log := w.log.String(); !strings.Contains(log, "not the team's") {
		t.Errorf("the team stopped, but not on the mail room check: %q", log)
	}
}

// A woken mail account does what it did at start: it checks its one room again, and never opens a
// session, which would read main. This is what the one-team rule's taken-down learner relies on to
// stay out of the way: a team that is woken is still a mail account.
func TestAWokenMailAccountChecksItsRoomAgainAndNeverRunsASession(t *testing.T) {
	w := newCommsWorld(t)
	for _, local := range []string{alice, coord, me} {
		w.inMailOut(local)
	}
	w.writeMirror()
	mark := len(w.srv.Requests())
	r := w.start()
	w.waitHealth(func(h team.Health) bool { return h.Stopped == "" && !h.Down })
	before := len(w.srv.Requests())
	for range 3 {
		r.tm.Wake()
	}
	for len(w.srv.Requests()) <= before {
		select {
		case <-testwait.Done(t):
			t.Fatal("a woken mail account did not check its room again")
		case <-time.After(5 * time.Millisecond):
		}
	}
	if hits := w.ordinarySessionCalls(mark); len(hits) != 0 {
		t.Errorf("a woken mail account opened a session: %v", hits)
	}
}
