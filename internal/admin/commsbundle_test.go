package admin

import "testing"

// Plan 00024 Task 1.12: the reader and the sender are each in one mail room and cannot read main, so
// the bundle issued to one names that room and not main. The child supplies the room, from the
// rooms it holds; the account's kind comes from the declaration at the root, never from the child.
// Every other seat, the room seat included, is given main as before.
func TestAMailAccountsBundleIsGivenItsOwnRoomAndEveryOtherSeatMain(t *testing.T) {
	w := commsWorld(t)
	ids := w.rooms(t)
	if ids.MailIn == "" || ids.MailOut == "" || ids.MailIn == ids.MailOut {
		t.Fatalf("the world's mail rooms are %q and %q", ids.MailIn, ids.MailOut)
	}
	w.ok(t, "", addArgs("6", "password")...)
	for _, c := range []struct{ seat, handle, room, name string }{
		{"3", "myrepo.3+desk.podman", ids.MailIn, "the reader"},
		{"4", "myrepo.4+desk.podman", ids.MailOut, "the sender"},
		{"5", "myrepo.5+desk.podman", ids.Main, "the room seat"},
		{"6", "myrepo.6+desk.podman", ids.Main, "an ordinary seat"},
	} {
		w.ok(t, "", "member", "reissue", "--team", "alpha", "--handle", c.handle, "--credential", "password")
		if got := w.bundleRoom[c.handle]; got != c.room {
			t.Errorf("%s was bundled for room %q, want %q", c.name, got, c.room)
		}
	}
}
