package proto

import (
	"os"
	"strings"
	"testing"
)

// Plan 00013 D5: the team record names, per seat (so per host), the one sender whose restart
// receipt counts. The frozen fixture is a roster that names one.
func rosterWithReceiptSender(t *testing.T) Roster {
	t.Helper()
	raw, err := os.ReadFile("testdata/roster-receipt-sender.json")
	if err != nil {
		t.Fatal(err)
	}
	r, err := DecodeRoster(mustParse(t, string(raw)), testServer, testTeam, mainRoom)
	if err != nil {
		t.Fatalf("DecodeRoster(receipt sender fixture): %v", err)
	}
	return r
}

func TestRosterNamesAReceiptSenderPerSeat(t *testing.T) {
	r := rosterWithReceiptSender(t)
	named := UserID("myrepo.2+desk.lxc", testServer)
	other := UserID("myrepo.3+desk.podman", testServer)
	host := "@desk-receipts:" + testServer
	if got := r.Members[named].ReceiptSender; got != host {
		t.Fatalf("the named seat's receipt sender = %q", got)
	}
	cases := []struct {
		name           string
		target, sender string
		want           bool
	}{
		{"the declared sender for its seat", named, host, true},
		{"a roster member is not the host", named, UserID("myrepo.1+desk.lxc", testServer), false},
		{"another identity", named, "@other-host:" + testServer, false},
		{"a seat that declares none", other, host, false},
		{"a seat that is no member", UserID("nobody.9+desk.lxc", testServer), host, false},
		{"no sender", named, "", false},
	}
	for _, c := range cases {
		if got := r.RestartReceiptFrom(c.target, c.sender); got != c.want {
			t.Errorf("%s: RestartReceiptFrom = %v, want %v", c.name, got, c.want)
		}
	}
	back, err := DecodeRoster(r.Encode(), testServer, testTeam, mainRoom)
	if err != nil || back.Members[named].ReceiptSender != host {
		t.Fatalf("Encode round trip lost the receipt sender: %+v, %v", back.Members[named], err)
	}
	if strings.Count(string(r.Encode().Compact()), "receipt_sender") != 1 {
		t.Fatalf("receipt_sender is written for a seat that names none: %s", r.Encode().Compact())
	}
}

func TestRosterRefusesABadReceiptSender(t *testing.T) {
	raw, err := os.ReadFile("testdata/roster-receipt-sender.json")
	if err != nil {
		t.Fatal(err)
	}
	host := `"@desk-receipts:` + testServer + `"`
	for name, bad := range map[string]string{
		"not a user id":        `"desk-receipts"`,
		"a member of the team": `"@myrepo.1+desk.lxc:` + testServer + `"`,
		"a human":              `"@alice:` + testServer + `"`,
		"not a string":         `7`,
	} {
		text := strings.Replace(string(raw), host, bad, 1)
		if text == string(raw) {
			t.Fatalf("%s: the edit does not apply", name)
		}
		if _, err := DecodeRoster(mustParse(t, text), testServer, testTeam, mainRoom); err == nil {
			t.Errorf("%s: the roster was accepted", name)
		}
	}
}
