//go:build tuwunel

package matrix

// Plan 00002 Task 0.2: the presence facts a takeover rests on, proven against a real Tuwunel with
// `go test -tags tuwunel` and FAKEHS_TUWUNEL_BIN naming the binary. The facts: which requests mark a
// member online, that a member sets only its own presence, and what a kill of the server leaves.

import (
	"context"
	"encoding/json"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/matrix/tuwunelhs"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/testwait"
)

// onlineNow is whether the observer reads uid as online; a presence not recorded, or not visible
// to the observer, reads as not online.
func onlineNow(ctx context.Context, t *testing.T, observer *Client, uid string) bool {
	t.Helper()
	got, found, err := observer.Presence(ctx, uid)
	if err != nil {
		t.Fatalf("read the presence of %s: %v", uid, err)
	}
	return found && got == PresenceOnline
}

// A request other than a sync does not mark a member online: only a sync does. The takeover reads
// "online" as "its link is syncing", so a request that marked it would make a stuck link look
// present.
func TestTuwunelOnlyASyncMarksAMemberOnline(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), testwait.Budget)
	defer cancel()
	hs := startTuwunel(ctx, t)
	admin := hs.operator(ctx, t)
	aliceID, bobID := "@alice:"+serverName, "@bob:"+serverName
	alice := hs.signedIn(ctx, t, admin, aliceID)
	bob := hs.signedIn(ctx, t, admin, bobID)
	room := sharedRoom(ctx, t, alice, bob, bobID)
	txn, err := NewTxnID()
	if err != nil {
		t.Fatal(err)
	}
	requests := []struct {
		name string
		do   func() error
	}{
		{"versions", func() error { _, err := alice.Versions(ctx); return err }},
		{"whoami", func() error { _, err := alice.Whoami(ctx); return err }},
		{"joined rooms", func() error { _, err := alice.JoinedRooms(ctx); return err }},
		{"send a message", func() error {
			_, err := alice.Send(ctx, room, messageType, txn, json.RawMessage(`{"msgtype":"m.text","body":"hello"}`))
			return err
		}},
		{"read its own presence", func() error { _, _, err := alice.Presence(ctx, aliceID); return err }},
	}
	for _, r := range requests {
		if err := r.do(); err != nil {
			t.Fatalf("%s: %v", r.name, err)
		}
		if onlineNow(ctx, t, bob, aliceID) {
			t.Errorf("a %s request marked the member online", r.name)
		}
	}
	if _, err := alice.Sync(ctx, SyncRequest{Filter: &RoomFilter{Rooms: []string{}}}); err != nil {
		t.Fatalf("Sync: %v", err)
	}
	if !onlineNow(ctx, t, bob, aliceID) {
		t.Error("a sync did not mark the member online")
	}
}

// A member sets only its own presence: a PUT naming another account is refused and leaves that
// account's presence as it was.
func TestTuwunelAMemberSetsOnlyItsOwnPresence(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), testwait.Budget)
	defer cancel()
	hs := startTuwunel(ctx, t)
	admin := hs.operator(ctx, t)
	aliceID, bobID := "@alice:"+serverName, "@bob:"+serverName
	alice := hs.signedIn(ctx, t, admin, aliceID)
	bob := hs.signedIn(ctx, t, admin, bobID)
	sharedRoom(ctx, t, alice, bob, bobID)
	if _, err := bob.Sync(ctx, SyncRequest{Filter: &RoomFilter{Rooms: []string{}}}); err != nil {
		t.Fatalf("Sync: %v", err)
	}
	if !onlineNow(ctx, t, alice, bobID) {
		t.Fatal("bob does not read online after a sync, so the test cannot show a change")
	}
	if err := alice.SetPresence(ctx, bobID, "offline"); err == nil {
		t.Error("alice set bob's presence")
	}
	if !onlineNow(ctx, t, alice, bobID) {
		t.Error("alice's refused request changed bob's presence")
	}
	if err := alice.SetPresence(ctx, aliceID, "offline"); err != nil {
		t.Errorf("alice could not set her own presence: %v", err)
	}
}

// A kill of the server leaves no member online once the server is back and the member's link has
// not synced: presence is not carried across as online, so the tick does not read a seat that
// stopped as present.
func TestTuwunelAKillLeavesNoMemberOnline(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), testwait.Budget)
	defer cancel()
	db := filepath.Join(t.TempDir(), "db")
	hs := tuwunel{tuwunelhs.StartWith(ctx, t, serverName, tuwunelhs.Options{DatabasePath: db})}
	admin := hs.operator(ctx, t)
	aliceID, bobID := "@alice:"+serverName, "@bob:"+serverName
	alice := hs.signedIn(ctx, t, admin, aliceID)
	bob := hs.signedIn(ctx, t, admin, bobID)
	sharedRoom(ctx, t, alice, bob, bobID)
	bobToken, err := admin.MintToken(ctx, bobID)
	if err != nil {
		t.Fatalf("MintToken: %v", err)
	}
	if _, err = alice.Sync(ctx, SyncRequest{Filter: &RoomFilter{Rooms: []string{}}}); err != nil {
		t.Fatalf("Sync: %v", err)
	}
	if !onlineNow(ctx, t, bob, aliceID) {
		t.Fatal("alice does not read online before the kill")
	}
	if err = hs.Stop(syscall.SIGKILL); err != nil {
		t.Fatalf("kill the server: %v", err)
	}
	back := tuwunel{tuwunelhs.StartWith(ctx, t, serverName, tuwunelhs.Options{DatabasePath: db})}
	observer, err := NewMember(Config{BaseURL: back.Base, Token: bobToken.Reveal()})
	if err != nil {
		t.Fatalf("NewMember: %v", err)
	}
	t.Cleanup(observer.Close)
	limit := time.Duration(presenceIdleS+presenceOfflineS+10) * time.Second
	bound, over := context.WithTimeout(ctx, limit)
	defer over()
	for onlineNow(ctx, t, observer, aliceID) {
		if bound.Err() != nil {
			t.Fatalf("alice still reads online %v after the server came back, with no sync", limit)
		}
		if err = (tuwunelhs.Clock{}).Sleep(ctx, 250*time.Millisecond); err != nil {
			t.Fatal(err)
		}
	}
}
