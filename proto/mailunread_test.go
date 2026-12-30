package proto

import (
	"strings"
	"testing"
)

func unreadLines(t *testing.T, d Delivery) []string {
	t.Helper()
	text, err := d.Render()
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	var out []string
	for _, l := range strings.Split(text, "\n") {
		if strings.HasPrefix(l, "mail unread:") {
			out = append(out, l)
		}
	}
	return out
}

// The unread line is made of a number alone: no kind, no id, no word of any mail.
func TestTheMailUnreadLineIsANumberAlone(t *testing.T) {
	if got := unreadLines(t, Delivery{Nonce: envNonce, Team: envTeam, MailUnread: 130}); len(got) != 1 || got[0] != "mail unread: 130" {
		t.Errorf("lines %q, want the one line `mail unread: 130`", got)
	}
	if got := unreadLines(t, Delivery{Nonce: envNonce, Team: envTeam}); len(got) != 0 {
		t.Errorf("no unread mail made the line %q", got)
	}
}

// A count outside what a count can be is a slot that fails, never a line with a made-up number.
func TestAMailUnreadCountOutOfRangeFailsItsSlot(t *testing.T) {
	for _, n := range []int{-1, maxCount + 1} {
		if _, err := (Delivery{Nonce: envNonce, Team: envTeam, MailUnread: n}).Render(); err == nil {
			t.Errorf("a count of %d was rendered", n)
		}
	}
}
