package proto

import "testing"

// The class this guards: a builder of a room's power levels checked only against its own expectations,
// never against the check the members run on the room they read. A shape the builder makes and the
// check refuses stops every member of the team untrusted at start, whatever the builder's own tests
// said. So each room the builder makes, for each shape of roster, is run through CheckPowerLevels.
func TestEveryPowerLevelsABuilderMakesPassTheMembersCheck(t *testing.T) {
	ids := allRooms()
	ids.MailIn, ids.MailOut = mailInRoom, mailOutRoom
	for name, r := range map[string]Roster{
		"a team with no channel":          testRoster(t),
		"a team that declares a channel":  withComms(testRoster(t)),
	} {
		for _, purpose := range []string{PurposeMain, PurposeQuestions, PurposeReports} {
			spec := specFor(t, Desired(testServer, r, ids, "", ""), purpose)
			if err := CheckPowerLevels(stateOf(t, spec, PowerLevelsType), testServer); err != nil {
				t.Errorf("%s: the %s room's power levels fail the members' check: %v", name, purpose, err)
			}
		}
	}
}
