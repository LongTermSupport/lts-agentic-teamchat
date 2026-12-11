package rooms

import (
	"slices"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// Issue 127: a questions room locked by the old closed form (humans at 50, messages at 100) is
// repaired by the normal apply, once, and a second apply finds nothing to change.
func TestConvergeRepairsALockedQuestionsRoom(t *testing.T) {
	w := newWorld(t)
	delete(w.team.Roster.Members, coord)
	ids := w.built(t)

	locked := `{"users":{"` + alice + `":50,"` + bob + `":50},"users_default":0,"events_default":100,"state_default":100,` +
		`"invite":100,"kick":100,"ban":100,"redact":100,"notifications":{"room":50},"events":{"m.room.message":100}}`
	if _, err := w.admin.PutState(t.Context(), ids.Questions, proto.PowerLevelsType, "", []byte(locked)); err != nil {
		t.Fatal(err)
	}

	res := w.converge(t, ids)
	if !slices.Equal(res.Changed, []string{"room questions state m.room.power_levels"}) {
		t.Fatalf("repair changed %v", res.Changed)
	}
	got, err := w.admin.GetState(t.Context(), ids.Questions, proto.PowerLevelsType, "")
	if err != nil {
		t.Fatal(err)
	}
	want := `{"users":{"` + alice + `":50,"` + bob + `":50},"users_default":0,"events_default":100,"state_default":100,` +
		`"invite":100,"kick":100,"ban":100,"redact":100,"notifications":{"room":50},"events":{"m.room.message":50}}`
	gotValue, err := proto.Parse(got)
	if err != nil {
		t.Fatal(err)
	}
	wantValue, err := proto.Parse([]byte(want))
	if err != nil {
		t.Fatal(err)
	}
	if !gotValue.Equal(wantValue) {
		t.Fatalf("repaired power levels %s\nwant %s", got, want)
	}
	if again := w.converge(t, ids); len(again.Changed) != 0 {
		t.Fatalf("a second apply changed %v", again.Changed)
	}
}
