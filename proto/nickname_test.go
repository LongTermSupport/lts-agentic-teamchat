package proto

import (
	"strings"
	"testing"
)

// Plan 00023 (issue 160): a roster member may carry a `nickname`, a label a person reads in place
// of its handle. It is written only when set, read back, refused when it breaks the limits, and
// unique in the roster without case. It decides no role and no routing.

type nicknamed struct {
	roster   Roster
	one, two string
}

func rosterWithNicknames(t *testing.T, a, b string) nicknamed {
	t.Helper()
	r := rosterWithReceiptSender(t)
	n := nicknamed{roster: r, one: UserID("myrepo.2+desk.lxc", testServer), two: UserID("myrepo.3+desk.podman", testServer)}
	m := r.Members[n.one]
	m.Nickname = a
	r.Members[n.one] = m
	m = r.Members[n.two]
	m.Nickname = b
	r.Members[n.two] = m
	return n
}

func TestANicknameIsWrittenOnlyWhenSetAndReadBack(t *testing.T) {
	n := rosterWithNicknames(t, "Scribe", "")
	got, err := DecodeRoster(n.roster.Encode(), testServer, testTeam, mainRoom)
	if err != nil {
		t.Fatalf("DecodeRoster: %v", err)
	}
	if got.Members[n.one].Nickname != "Scribe" || got.Members[n.two].Nickname != "" {
		t.Errorf("nicknames read back %q and %q", got.Members[n.one].Nickname, got.Members[n.two].Nickname)
	}
	plain := rosterWithNicknames(t, "", "")
	if strings.Contains(string(plain.roster.Encode().Compact()), "nickname") {
		t.Error("a roster with no nickname wrote the key")
	}
}

func TestARosterRefusesANicknameThatBreaksTheLimits(t *testing.T) {
	for name, nick := range map[string]string{
		"too long":       strings.Repeat("x", MaxNicknameRunes+1),
		"leading space":  " Scribe",
		"doubled space":  "Two  Words",
		"a handle's dot": "a.b",
		"an at sign":     "a@b",
	} {
		n := rosterWithNicknames(t, nick, "")
		if err := n.roster.Validate(testServer, testTeam, mainRoom); err == nil {
			t.Errorf("%s: %q was accepted", name, nick)
		}
	}
}

// A label is never a reason to refuse a roster (it decides no refusal): a reader drops one that
// breaks the limits, or that repeats an earlier seat's, and keeps the roster and its other seats.
func TestAReaderDropsABadNicknameAndKeepsTheRoster(t *testing.T) {
	n := rosterWithNicknames(t, "Scribe", "Reviewer")
	enc := n.roster.Encode()
	bad := strings.Replace(string(enc.Compact()), `"nickname":"Reviewer"`, `"nickname":"a.b"`, 1)
	got, err := DecodeRoster(mustParse(t, bad), testServer, testTeam, mainRoom)
	if err != nil {
		t.Fatalf("a roster with a bad label was refused: %v", err)
	}
	if got.Members[n.one].Nickname != "Scribe" || got.Members[n.two].Nickname != "" {
		t.Errorf("read %q and %q, want Scribe and none", got.Members[n.one].Nickname, got.Members[n.two].Nickname)
	}
	twice := strings.Replace(string(enc.Compact()), `"nickname":"Reviewer"`, `"nickname":"scribe"`, 1)
	got, err = DecodeRoster(mustParse(t, twice), testServer, testTeam, mainRoom)
	if err != nil {
		t.Fatalf("a roster with a repeated label was refused: %v", err)
	}
	if one, two := got.Members[n.one].Nickname, got.Members[n.two].Nickname; one != "Scribe" || two != "" {
		t.Errorf("a repeated label: the first seat by id keeps it, the later loses it; read %q and %q", one, two)
	}
}

// The uniqueness key folds case fully: ß and ss are one letter pair to a reader.
func TestNicknameKeyFoldsCaseFully(t *testing.T) {
	if NicknameKey("Straße") != NicknameKey("STRASSE") || NicknameKey("Scribe") == NicknameKey("Scribes") {
		t.Errorf("keys %q %q %q", NicknameKey("Straße"), NicknameKey("STRASSE"), NicknameKey("Scribes"))
	}
}

func TestARosterRefusesTwoSeatsWearingTheSameNicknameApartFromCase(t *testing.T) {
	same := rosterWithNicknames(t, "Scribe", "scribe")
	if err := same.roster.Validate(testServer, testTeam, mainRoom); err == nil {
		t.Fatal("two seats with one label, apart from case, were accepted")
	}
	apart := rosterWithNicknames(t, "Scribe", "Reviewer")
	if err := apart.roster.Validate(testServer, testTeam, mainRoom); err != nil {
		t.Fatalf("two different labels were refused: %v", err)
	}
}
