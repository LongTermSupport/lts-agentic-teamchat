package fakehs

import (
	"net/url"
	"testing"
	"time"
)

// Plan 00002 Task 1.3: the fake homeserver ages presence the way the pinned homeserver's two timers
// do (internal/host's presence_idle_timeout_s and presence_offline_timeout_s), on the fake clock, so
// the failover tick's tests can watch a primary go quiet. An account online and then silent turns
// unavailable once the idle timer has passed since its last activity, and offline once the offline
// timer has passed after that; an account set unavailable turns offline after the offline timer.
// With neither timer set a presence stays as it was last set, as before.

const (
	testIdle    = 120 * time.Second
	testOffline = 60 * time.Second
)

func presenceRead(t *testing.T, tm *team, who string) string {
	t.Helper()
	path := "/_matrix/client/v3/presence/" + q(who) + "/status"
	got := tm.ok(tm.call(tm.other, "GET", path, nil, nil))
	value, isString := got["presence"].(string)
	if !isString {
		t.Fatalf("presence read answered %v", got)
	}
	if direct := tm.s.Presence(who); direct != value {
		t.Fatalf("Presence(%s) = %q but a read answered %q", who, direct, value)
	}
	return value
}

func TestPresenceAgesWithTheFakeClock(t *testing.T) {
	now := fixedNow()
	tm := newTeamWith(t, Options{Now: func() time.Time { return now }, PresenceIdle: testIdle, PresenceOffline: testOffline})
	tm.ok(tm.call(tm.agent, "GET", "/_matrix/client/v3/sync", url.Values{"timeout": {"0"}}, nil))
	for _, step := range []struct {
		after time.Duration
		want  string
	}{
		{0, "online"},
		{testIdle - time.Second, "online"},
		{time.Second, "unavailable"},
		{testOffline - time.Second, "unavailable"},
		{time.Second, "offline"},
		{time.Hour, "offline"},
	} {
		now = now.Add(step.after)
		if got := presenceRead(t, tm, tm.agent); got != step.want {
			t.Fatalf("%v later presence is %q, want %q", step.after, got, step.want)
		}
	}
	tm.ok(tm.call(tm.agent, "GET", "/_matrix/client/v3/sync", url.Values{"timeout": {"0"}}, nil))
	if got := presenceRead(t, tm, tm.agent); got != "online" {
		t.Fatalf("after a sync presence is %q, want online", got)
	}
}

func TestAnUnavailablePresenceAgesToOffline(t *testing.T) {
	now := fixedNow()
	tm := newTeamWith(t, Options{Now: func() time.Time { return now }, PresenceIdle: testIdle, PresenceOffline: testOffline})
	path := "/_matrix/client/v3/presence/" + q(tm.agent) + "/status"
	tm.ok(tm.call(tm.agent, "PUT", path, nil, map[string]any{"presence": "unavailable"}))
	now = now.Add(testOffline - time.Second)
	if got := presenceRead(t, tm, tm.agent); got != "unavailable" {
		t.Fatalf("just before the offline timer presence is %q", got)
	}
	now = now.Add(time.Second)
	if got := presenceRead(t, tm, tm.agent); got != "offline" {
		t.Fatalf("at the offline timer presence is %q", got)
	}
}

func TestAnOfflinePresenceStaysOffline(t *testing.T) {
	now := fixedNow()
	tm := newTeamWith(t, Options{Now: func() time.Time { return now }, PresenceIdle: testIdle, PresenceOffline: testOffline})
	path := "/_matrix/client/v3/presence/" + q(tm.agent) + "/status"
	tm.ok(tm.call(tm.agent, "PUT", path, nil, map[string]any{"presence": "offline"}))
	now = now.Add(time.Second)
	if got := presenceRead(t, tm, tm.agent); got != "offline" {
		t.Fatalf("presence is %q", got)
	}
}

func TestPresenceDoesNotAgeWithoutTimers(t *testing.T) {
	now := fixedNow()
	tm := newTeamWith(t, Options{Now: func() time.Time { return now }})
	tm.ok(tm.call(tm.agent, "GET", "/_matrix/client/v3/sync", url.Values{"timeout": {"0"}}, nil))
	now = now.Add(24 * time.Hour)
	if got := presenceRead(t, tm, tm.agent); got != "online" {
		t.Fatalf("a day later presence is %q, want online", got)
	}
}

// One account going quiet does not age another's: each presence has its own last activity.
func TestPresenceAgesPerAccount(t *testing.T) {
	now := fixedNow()
	tm := newTeamWith(t, Options{Now: func() time.Time { return now }, PresenceIdle: testIdle, PresenceOffline: testOffline})
	sync := func(who string) {
		tm.ok(tm.call(who, "GET", "/_matrix/client/v3/sync", url.Values{"timeout": {"0"}}, nil))
	}
	sync(tm.agent)
	now = now.Add(testIdle + testOffline)
	sync(tm.other)
	if got := presenceRead(t, tm, tm.agent); got != "offline" {
		t.Fatalf("the silent account is %q, want offline", got)
	}
	if got := presenceRead(t, tm, tm.other); got != "online" {
		t.Fatalf("the active account is %q, want online", got)
	}
}
