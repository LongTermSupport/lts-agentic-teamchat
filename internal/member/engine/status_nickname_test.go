package engine

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/records"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/wire"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// Plan 00023 Task 3.1: a member record carries the nickname the roster gives the seat, beside its
// handle, which stays the identity; a seat with none writes no key, so a team that declares none
// prints what it printed.
func TestStatusCarriesTheNicknameTheRosterGivesASeat(t *testing.T) {
	w := newWorld(t, state.DeliveryWait)
	ops := tid(t, "ops")
	f := w.held(ops)
	f.notices.set(proto.Roster{
		Name: "Operations",
		Members: map[string]proto.RosterMember{
			agent(ops, 1): {Role: "worker"}, agent(ops, 2): {Role: "coordinator", Nickname: "Scribe"}, alice(ops): {},
		},
		Rooms: proto.SideRooms{Questions: qRoom},
	})
	f.notices.setPresence(map[string]string{agent(ops, 1): "online", agent(ops, 2): "online"}, nil)
	_, out := w.serve(t.Context(), wire.OpStatus, wire.TeamsArgs{})
	plain, named := records.Member{}, records.Member{}
	for _, r := range out.recs {
		if m, ok := r.(records.Member); ok {
			if m.Nickname == "" {
				plain = m
			} else {
				named = m
			}
		}
	}
	if named.Nickname != "Scribe" || named.Role != "coordinator" || plain.Nickname != "" || plain.Role != "worker" {
		t.Fatalf("named %+v, plain %+v", named, plain)
	}
	raw, err := json.Marshal(plain)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "nickname") {
		t.Errorf("a seat with no nickname wrote the key: %s", raw)
	}
}
