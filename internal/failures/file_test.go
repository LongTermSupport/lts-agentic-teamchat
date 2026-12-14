package failures

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/homefs"
)

// The host and a member share one clock, so a record is trusted only a little ahead of now: a
// record two hours ahead is dropped and named, one a minute ahead is kept.
func TestLoadDropsARecordAheadOfTheClockByMoreThanTwoMinutes(t *testing.T) {
	state := t.TempDir()
	a := seatDir(t, state, "t1")
	near := rec("t1", item(1), testSeat, nowMS+60_000)
	far := rec("t1", item(2), testSeat, nowMS+2*60*60*1000)
	fileText(t, a, lineOf(t, near)+lineOf(t, far))
	root, err := homefs.Open(a.Dir(), homefs.Private)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := root.Close(); err != nil {
			t.Error(err)
		}
	}()
	recs, dropped, err := Load(root, a, mustTeam(t, "t1"), nowMS)
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) != 1 || recs[0].Item != item(1) {
		t.Fatalf("kept %+v, want the record a minute ahead only", recs)
	}
	if len(dropped) != 1 || !strings.Contains(dropped[0], "line 2 dropped") {
		t.Fatalf("dropped %v, want line 2 named", dropped)
	}
	if MaxFutureMS != 2*60*1000 {
		t.Fatalf("MaxFutureMS = %d, want two minutes", MaxFutureMS)
	}
}
