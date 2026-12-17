package teamsync

import (
	"slices"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/team"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// roomFacts are what a verification reads of main besides the roster, each nil for none: the
// admin's colour override (B27, n3e-D4), the team's description from main's topic (n3e-D5)
// and the roster's non-parked coordinator's handle (15a). standingFor is the declared primary's
// handle when the team's coordinator leads as a declared standby, whichever seat this is, and
// returning is the roster's returning marker, true only beside it (Plan 00002 Tasks 1.8a, 1.9b).
type roomFacts struct {
	colour, description, coordinator, standingFor *string
	returning, standby                            bool
}

// readFacts is main's facts from its state and roster, and the one line a colour event that is
// not taken says, "" for none. A colour that is not taken is the automatic colour, never a loss
// of trust (C9).
func readFacts(st []proto.StateEvent, r proto.Roster, a proto.Anchors) (roomFacts, string) {
	f := roomFacts{standby: r.DeclaresStandby()}
	note := ""
	hex, ok := proto.MainColour(st, a.Server)
	switch {
	case !ok:
		note = "the admin's colour override does not decode; the team's own colour is shown"
	case hex != "":
		f.colour = &hex
	case foreignColour(st, a.Server):
		note = "a colour override that is not the admin's, under key \"\", is ignored"
	}
	if d, found := proto.MainDescription(st, a.Server); found {
		f.description = &d
	}
	if id, found := r.Coordinator(); found {
		if h, isAgent := proto.AgentHandle(id, a.Server); isAgent {
			handle := h.String()
			f.coordinator = &handle
		}
		f.standingFor, f.returning = standingFacts(r, id, a)
	}
	return f, note
}

// standingFacts is whom the team's coordinator stands in for and whether that primary is returning,
// read by every seat, for the coordinator's own frame and its workers': only a leader that is not
// the declared primary and is one of the declared standbys stands in, and the returning marker
// means something only beside it.
func standingFacts(r proto.Roster, leader string, a proto.Anchors) (*string, bool) {
	fo := r.Failover
	if fo.Primary == "" || fo.Primary == leader || !slices.Contains(fo.Standbys, leader) {
		return nil, false
	}
	h, isAgent := proto.AgentHandle(fo.Primary, a.Server)
	if !isAgent {
		return nil, false
	}
	primary := h.String()
	return &primary, fo.Returning
}

// foreignColour is a colour event in main that MainColour does not read.
func foreignColour(st []proto.StateEvent, server string) bool {
	for _, e := range st {
		if e.Type == proto.ColourType && (e.Sender != proto.AdminID(server) || e.StateKey != "") {
			return true
		}
	}
	return false
}

// setFacts puts a verification's role and f into Health, verified, in one write when any of
// them changed, so no reader sees the new role beside the old coordinator (issue 192); and
// says note when it is not the note said last.
func (t *Team) setFacts(role string, f roomFacts, note string) {
	if note != t.factsNote {
		t.factsNote = note
		if note != "" {
			t.log.Print(note)
		}
	}
	h := t.healthNow()
	if h.Verified && h.Role == role && same(h.Colour, f.colour) && same(h.Description, f.description) && same(h.Coordinator, f.coordinator) &&
		same(h.StandingFor, f.standingFor) && h.Returning == f.returning && h.StandbyDeclared == f.standby {
		return
	}
	t.setHealth(func(h *team.Health) {
		h.Role, h.Colour, h.Description, h.Coordinator, h.Verified = role, f.colour, f.description, f.coordinator, true
		h.StandingFor, h.Returning, h.StandbyDeclared = f.standingFor, f.returning, f.standby
	})
}

func same(a, b *string) bool { return a == nil && b == nil || a != nil && b != nil && *a == *b }
