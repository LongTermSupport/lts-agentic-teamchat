package teamsync

import (
	"context"
	"slices"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/team"
	"github.com/LongTermSupport/lts-agentic-teamchat/matrix"
)

// typingByRoom is, for each room of a sync answer that holds an m.typing event, the team's humans
// typing in it now (an empty list for nobody); a room whose answer says nothing of typing is left
// out, so it changes nothing. An agent is not a human, whatever the list says.
func typingByRoom(humans []string, join map[string]matrix.RoomUpdate) map[string][]string {
	out := map[string][]string{}
	for room, up := range join {
		if !up.TypingKnown {
			continue
		}
		typists := []string{}
		for _, u := range up.Typing {
			if slices.Contains(humans, u) {
				typists = append(typists, u)
			}
		}
		out[room] = typists
	}
	return out
}

// tellTyping hands the engine, when it holds a human's delivery while they type (team.TypingSink),
// the humans typing in each room an answer spoke of.
func (s *sess) tellTyping(ctx context.Context, join map[string]matrix.RoomUpdate) error {
	sink, ok := s.t.cfg.Engine.(team.TypingSink)
	if !ok {
		return nil
	}
	for room, typists := range typingByRoom(s.roster.Humans, join) {
		if err := sink.SetTyping(ctx, s.t.cfg.Team, room, typists); err != nil {
			return err
		}
	}
	return nil
}
