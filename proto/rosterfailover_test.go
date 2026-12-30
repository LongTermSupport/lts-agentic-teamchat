package proto

import (
	"os"
	"slices"
	"strings"
	"testing"
)

// Plan 00002 Task 1.6: one optional top-level roster key, `failover`, names the declared primary
// coordinator, the standbys in order and the returning marker. A decoder that does not know the key
// ignores it, so it reads an ordinary team whose coordinator changed; the key is written only when
// set, so the roster of a team with no standby is byte for byte what it was.
const failoverFixture = "testdata/roster-failover.json"

func failoverText(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(failoverFixture)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func rosterWithFailover(t *testing.T) Roster {
	t.Helper()
	r, err := DecodeRoster(mustParse(t, failoverText(t)), testServer, testTeam, mainRoom)
	if err != nil {
		t.Fatalf("DecodeRoster(failover fixture): %v", err)
	}
	return r
}

func TestRosterNamesItsFailover(t *testing.T) {
	r := rosterWithFailover(t)
	primary, standby := UserID("myrepo.1+desk.lxc", testServer), UserID("myrepo.2+desk.lxc", testServer)
	if r.Failover.Primary != primary || !slices.Equal(r.Failover.Standbys, []string{standby}) || r.Failover.Returning {
		t.Fatalf("failover = %+v", r.Failover)
	}
	back, err := DecodeRoster(r.Encode(), testServer, testTeam, mainRoom)
	if err != nil || back.Failover.Primary != primary || !slices.Equal(back.Failover.Standbys, []string{standby}) {
		t.Fatalf("Encode round trip lost the failover: %+v, %v", back.Failover, err)
	}
	want := `"failover":{"primary":"` + primary + `","standbys":["` + standby + `"]}`
	if got := string(r.Encode().Compact()); !strings.Contains(got, want) {
		t.Fatalf("the wire form of the key is not frozen: %s", got)
	}
	r.Failover.Returning = true
	back, err = DecodeRoster(r.Encode(), testServer, testTeam, mainRoom)
	if err != nil || !back.Failover.Returning || !strings.Contains(string(r.Encode().Compact()), `"returning":true`) {
		t.Fatalf("the returning marker is lost: %+v, %v", back.Failover, err)
	}
}

func TestRosterWithNoFailoverWritesNoKey(t *testing.T) {
	r := rosterWithFailover(t)
	r.Failover = Failover{}
	if strings.Contains(string(r.Encode().Compact()), "failover") {
		t.Fatalf("a roster with no failover writes the key: %s", r.Encode().Compact())
	}
	if _, err := DecodeRoster(r.Encode(), testServer, testTeam, mainRoom); err != nil {
		t.Fatal(err)
	}
}

// An older decoder ignores the key and so reads an ordinary team: this one reads the fixture the
// same, key aside, as the fixture with the key removed.
func TestARosterWithAFailoverReadsAsAnOrdinaryTeamKeyAside(t *testing.T) {
	with := rosterWithFailover(t)
	text := failoverText(t)
	i := strings.Index(text, `,
  "failover"`)
	if i < 0 {
		t.Fatal("the fixture has no failover key to remove")
	}
	without, err := DecodeRoster(mustParse(t, text[:i]+"\n}\n"), testServer, testTeam, mainRoom)
	if err != nil {
		t.Fatalf("the fixture without the key: %v", err)
	}
	if without.Failover.Primary != "" || len(without.Failover.Standbys) != 0 {
		t.Fatalf("a roster with no key has a failover: %+v", without.Failover)
	}
	with.Failover = Failover{}
	if !with.SameExceptRev(without) {
		t.Fatal("the key changes anything but itself")
	}
}

func TestRosterRefusesABadFailover(t *testing.T) {
	primary := `"@myrepo.1+desk.lxc:` + testServer + `"`
	standby := `"@myrepo.2+desk.lxc:` + testServer + `"`
	other := `"@myrepo.3+desk.podman:` + testServer + `"`
	stranger := `"@nobody.9+desk.lxc:` + testServer + `"`
	text := failoverText(t)
	i := strings.Index(text, `,
  "failover"`)
	if i < 0 {
		t.Fatal("the fixture has no failover key")
	}
	with := func(body string) string { return text[:i] + `,"failover":` + body + "\n}\n" }
	cases := map[string]string{
		"a primary that is no member":        `{"primary":` + stranger + `,"standbys":[` + standby + `]}`,
		"a standby that is no member":        `{"primary":` + primary + `,"standbys":[` + stranger + `]}`,
		"the primary as its own standby":     `{"primary":` + primary + `,"standbys":[` + primary + `]}`,
		"a standby twice":                    `{"primary":` + primary + `,"standbys":[` + standby + `,` + standby + `]}`,
		"too many standbys":                  `{"primary":` + primary + `,"standbys":[` + standby + `,` + other + `,` + other + `,` + other + `,` + other + `]}`,
		"standbys and no primary":            `{"standbys":[` + standby + `]}`,
		"returning and no primary":           `{"returning":true}`,
		"a primary that is a human":          `{"primary":"@alice:` + testServer + `","standbys":[` + standby + `]}`,
		"a primary that is not a string":     `{"primary":7,"standbys":[` + standby + `]}`,
		"standbys that are not a list":       `{"primary":` + primary + `,"standbys":` + standby + `}`,
		"a standby that is not a string":     `{"primary":` + primary + `,"standbys":[7]}`,
		"a returning that is not a boolean":  `{"primary":` + primary + `,"standbys":[` + standby + `],"returning":"yes"}`,
		"a failover that is not an object":   `[]`,
		"a primary that is no user id":       `{"primary":"coordinator","standbys":[` + standby + `]}`,
		"a standby that is no user id":       `{"primary":` + primary + `,"standbys":["standby"]}`,
		"a primary and standbys both absent": `{}`,
	}
	for name, body := range cases {
		if _, err := DecodeRoster(mustParse(t, with(body)), testServer, testTeam, mainRoom); err == nil {
			t.Errorf("%s: the roster was accepted", name)
		}
	}
}

// A roster that declares standbys says so; one that does not, does not.
func TestARosterSaysWhetherItDeclaresAStandby(t *testing.T) {
	r := rosterWithFailover(t)
	if !r.DeclaresStandby() {
		t.Error("a roster with a failover key does not say it declares a standby")
	}
	r.Failover = Failover{}
	if r.DeclaresStandby() {
		t.Error("a roster with no failover key says it declares a standby")
	}
}
