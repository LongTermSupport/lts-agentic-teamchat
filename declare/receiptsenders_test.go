package declare

import (
	"maps"
	"strings"
	"testing"
)

// Plan 00013 Task 4.3 (D5): a team declares, per seat, the one sender whose restart receipt
// counts, as the localpart of an account of the team's server. It travels in team.json, read
// strictly, and a team that declares none writes no key.

func TestReceiptSendersDecode(t *testing.T) {
	tm, err := decodeTeam0(t, func(m map[string]any) {
		m["receipt_senders"] = map[string]any{podman2: "desk-receipts", host3: "other.host_2"}
	})
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	want := map[string]string{podman2: "desk-receipts", host3: "other.host_2"}
	if !maps.Equal(tm.ReceiptSenders, want) {
		t.Fatalf("receipt senders %v, want %v", tm.ReceiptSenders, want)
	}
}

func TestReceiptSendersRoundTripThroughTheTeamFile(t *testing.T) {
	tm, err := decodeTeam0(t, func(m map[string]any) {
		m["receipt_senders"] = map[string]any{podman2: "desk-receipts"}
	})
	if err != nil {
		t.Fatal(err)
	}
	back, err := DecodeTeamFile(tm.Canonical())
	if err != nil {
		t.Fatalf("DecodeTeamFile: %v", err)
	}
	if !maps.Equal(back.ReceiptSenders, tm.ReceiptSenders) {
		t.Errorf("receipt senders %v, want %v", back.ReceiptSenders, tm.ReceiptSenders)
	}
	none, err := decodeTeam0(t, func(map[string]any) {})
	if err != nil {
		t.Fatal(err)
	}
	if none.ReceiptSenders != nil || strings.Contains(string(none.Canonical()), "receipt_senders") {
		t.Error("a team with no receipt senders wrote the key")
	}
}

// A receipt sender is never a declared human: the roster refuses it too, but only once the human
// is enrolled, so the declaration refuses it at once and a human's own account is never, even for
// a window, the authority for a seat.
func TestAReceiptSenderThatIsADeclaredHumanIsRefusedAtOnce(t *testing.T) {
	_, err := decodeTeam0(t, func(m map[string]any) {
		m["humans"] = []any{"alice"}
		m["receipt_senders"] = map[string]any{podman2: "alice"}
	})
	if err == nil {
		t.Fatal("a declared human was accepted as a receipt sender")
	}
	if !strings.Contains(err.Error(), "receipt_senders") {
		t.Errorf("the refusal %q does not name receipt_senders", err)
	}
	if _, err := decodeTeam0(t, func(m map[string]any) {
		m["humans"] = []any{"alice"}
		m["receipt_senders"] = map[string]any{podman2: "desk-receipts"}
	}); err != nil {
		t.Errorf("a sender that is no human was refused: %v", err)
	}
}

func TestReceiptSendersRefuseWhatIsNoLocalpartOrNoHandle(t *testing.T) {
	for name, sender := range map[string]string{
		"empty":         "",
		"a user id":     "@desk-receipts:myteam.teamchat.internal",
		"a colon":       "a:b",
		"an upper case": "Desk",
		"a space":       "a b",
		"a handle":      "myrepo.9+desk.podman",
		"too long":      strings.Repeat("x", 65),
	} {
		if _, err := decodeTeam0(t, func(m map[string]any) {
			m["receipt_senders"] = map[string]any{podman2: sender}
		}); err == nil {
			t.Errorf("%s: %q was accepted", name, sender)
		}
	}
	for _, key := range []string{"not a handle", ""} {
		if _, err := decodeTeam0(t, func(m map[string]any) {
			m["receipt_senders"] = map[string]any{key: "desk-receipts"}
		}); err == nil {
			t.Errorf("a receipt sender for %q was accepted", key)
		}
	}
	if _, err := decodeTeam0(t, func(m map[string]any) { m["receipt_senders"] = []any{} }); err == nil {
		t.Error("an array was accepted")
	}
}
