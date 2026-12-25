package proto

import (
	"errors"
	"maps"
	"slices"
	"testing"
)

const mirrorNow = int64(1_760_000_000_000)

// setKey is v with key k set to val (appended when v has none), dropKey v without k.
func setKey(v Value, k string, val Value) Value {
	members := slices.Clone(v.Members())
	for i := range members {
		if members[i].Key == k {
			members[i].Val = val
			return Obj(members...)
		}
	}
	return Obj(append(members, M(k, val))...)
}

func dropKey(v Value, k string) Value {
	return Obj(slices.DeleteFunc(slices.Clone(v.Members()), func(m Member) bool { return m.Key == k })...)
}

// adminMirror is the admin's mirror event for r, written at mirrorNow by its own content's claim and
// stamped by the homeserver at originMS: the stamp is what a reader trusts.
func adminMirror(t *testing.T, r Roster, originMS int64) StateEvent {
	t.Helper()
	return StateEvent{
		Type: MirrorType, Sender: AdminID(testServer), EventID: "$m", OriginMS: originMS,
		Content: MirrorContent(r, mirrorNow),
	}
}

// Plan 00024: the mirror carries the acting coordinator and the declared humans, the roster's
// revision and the time it was written, and nothing else: the reader and sender cannot read the
// roster, so this is all they know of it.
func TestTheMirrorCarriesTheCoordinatorAndTheHumansAndNothingMore(t *testing.T) {
	r := testRoster(t)
	r.Rev = 7
	got, err := DecodeMirror(MirrorContent(r, mirrorNow))
	if err != nil {
		t.Fatal(err)
	}
	coordinator, open := r.Coordinator()
	if !open {
		t.Fatal("the test roster has no coordinator")
	}
	want := Mirror{Rev: 7, Coordinator: coordinator, Humans: slices.Clone(r.Humans), WrittenMS: mirrorNow}
	if got.Rev != want.Rev || got.Coordinator != want.Coordinator || got.WrittenMS != want.WrittenMS || !slices.Equal(got.Humans, want.Humans) {
		t.Errorf("DecodeMirror = %+v, want %+v", got, want)
	}
	for _, m := range MirrorContent(r, mirrorNow).Members() {
		if !slices.Contains([]string{"v", "rev", "coordinator", "humans", "written_ms"}, m.Key) {
			t.Errorf("the mirror carries %q, which the adapter does not need", m.Key)
		}
	}
}

// A roster with no open coordinator mirrors an empty coordinator, so no request can be taken as
// the coordinator's; it is not an error, and it is not a stale value.
func TestAMirrorOfARosterWithNoOpenCoordinatorNamesNone(t *testing.T) {
	r := testRoster(t)
	members := maps.Clone(r.Members)
	parked := members[coordID]
	parked.Parked = true
	members[coordID] = parked
	r.Members = members
	if _, open := r.Coordinator(); open {
		t.Fatal("the coordinator is parked and the roster still names one")
	}
	got, err := DecodeMirror(MirrorContent(r, mirrorNow))
	if err != nil || got.Coordinator != "" {
		t.Errorf("DecodeMirror = %+v, %v; want an empty coordinator", got, err)
	}
}

func TestTheMirrorDecoderIsStrict(t *testing.T) {
	r := testRoster(t)
	good := MirrorContent(r, mirrorNow)
	for name, bad := range map[string]Value{
		"an unknown key":        setKey(good, "extra", Str("x")),
		"a missing key":         dropKey(good, "humans"),
		"a string for the rev":  setKey(good, "rev", Str("7")),
		"a human that is no id": setKey(good, "humans", Arr(Str("not an id"))),
		"not an object":         Str("x"),
		"a wrong version":       setKey(good, "v", Int(99)),
	} {
		if _, err := DecodeMirror(bad); err == nil {
			t.Errorf("%s: decoded, want a refusal", name)
		}
	}
}

// What the reader and sender do on every decision: the admin's event, fresh by the homeserver's own
// stamp, is taken; anything else refuses, never a fallback.
func TestTheMirrorIsReadFromTheAdminsEventAloneAndFreshByTheHomeserversStamp(t *testing.T) {
	r := testRoster(t)
	bound := MirrorBoundMS
	fresh := adminMirror(t, r, mirrorNow-1_000)

	cases := map[string]struct {
		state []StateEvent
		ok    bool
	}{
		"fresh, from the admin":                    {[]StateEvent{fresh}, true},
		"just inside the bound":                    {[]StateEvent{adminMirror(t, r, mirrorNow-bound)}, true},
		"one millisecond past it":                  {[]StateEvent{adminMirror(t, r, mirrorNow-bound-1)}, false},
		"stale by the stamp, content claims fresh": {[]StateEvent{adminMirror(t, r, mirrorNow-10*bound)}, false},
		"no stamp at all":                          {[]StateEvent{adminMirror(t, r, 0)}, false},
		"stamped far in the future":                {[]StateEvent{adminMirror(t, r, mirrorNow+10*bound)}, false},
		"no mirror":                                {nil, false},
		"another type":                             {[]StateEvent{{Type: "teamchat.colour", Sender: AdminID(testServer), OriginMS: mirrorNow, Content: Obj()}}, false},
	}
	for name, c := range cases {
		_, err := MirrorOf(c.state, testServer, mirrorNow, bound)
		if (err == nil) != c.ok {
			t.Errorf("%s: err = %v, want ok=%v", name, err, c.ok)
		}
	}

	// A state event of the type from anyone but the admin is ignored, even fresh and well formed.
	forged := fresh
	forged.Sender = coordID
	if _, err := MirrorOf([]StateEvent{forged}, testServer, mirrorNow, bound); !errors.Is(err, ErrNoMirror) {
		t.Errorf("a mirror by the coordinator: %v, want ErrNoMirror", err)
	}
	// And it cannot displace the admin's: with both present the admin's is the one read.
	good, err := MirrorOf([]StateEvent{forged, fresh}, testServer, mirrorNow, bound)
	if err != nil || good.Coordinator == "" {
		t.Errorf("the admin's mirror beside a forged one: %+v, %v", good, err)
	}
}

// An out-of-date mirror says what the roster said then: a coordinator change is seen once the
// admin rewrites the event, and not before. The window is the bound, which the design states.
func TestAMirrorFollowsARosterChangeOnceItIsRewritten(t *testing.T) {
	r := testRoster(t)
	before, err := MirrorOf([]StateEvent{adminMirror(t, r, mirrorNow-1_000)}, testServer, mirrorNow, MirrorBoundMS)
	if err != nil {
		t.Fatal(err)
	}
	r.Rev++
	r.Humans = append(slices.Clone(r.Humans), "@later:"+testServer)
	after, err := MirrorOf([]StateEvent{adminMirror(t, r, mirrorNow-500)}, testServer, mirrorNow, MirrorBoundMS)
	if err != nil {
		t.Fatal(err)
	}
	if after.Rev != before.Rev+1 || !slices.Contains(after.Humans, "@later:"+testServer) || slices.Contains(before.Humans, "@later:"+testServer) {
		t.Errorf("before = %+v, after = %+v: the rewrite did not carry the change", before, after)
	}
}

// The two questions the sender asks of a mirror it believes: may this account's message be taken as
// the coordinator's request, and is this account's message a human's approval. An empty coordinator,
// which the roster mirror carries when no coordinator is open, permits no request from anyone, and
// an empty list of humans approves nothing; neither is ever a wildcard or an unset default. Only
// the exact account counts, so a look-alike or a prefix of it does not.
func TestAMirrorPermitsOnlyTheNamedCoordinatorsRequests(t *testing.T) {
	m := Mirror{Coordinator: "@coord:x", Humans: []string{"@alice:x"}}
	if !m.MayRequest("@coord:x") {
		t.Error("the named coordinator's request was refused")
	}
	for name, sender := range map[string]string{
		"a human": "@alice:x", "a prefix": "@coord:", "a longer name": "@coord:xx", "another case": "@COORD:x", "nobody": "",
	} {
		if m.MayRequest(sender) {
			t.Errorf("a request from %s (%q) was permitted", name, sender)
		}
	}
	none := Mirror{Coordinator: "", Humans: []string{"@alice:x"}}
	for _, sender := range []string{"", "@coord:x", "@alice:x"} {
		if none.MayRequest(sender) {
			t.Errorf("a mirror with no open coordinator permitted a request from %q", sender)
		}
	}
}

func TestAMirrorApprovesOnlyTheNamedHumans(t *testing.T) {
	m := Mirror{Coordinator: "@coord:x", Humans: []string{"@alice:x", "@bob:x"}}
	for _, ok := range []string{"@alice:x", "@bob:x"} {
		if !m.Approves(ok) {
			t.Errorf("%s's approval was refused", ok)
		}
	}
	for name, sender := range map[string]string{
		"the coordinator": "@coord:x", "a prefix": "@alice:", "another case": "@ALICE:x", "nobody": "",
	} {
		if m.Approves(sender) {
			t.Errorf("an approval from %s (%q) was accepted", name, sender)
		}
	}
	for _, empty := range []Mirror{{Coordinator: "@coord:x"}, {Coordinator: "@coord:x", Humans: []string{}}} {
		for _, sender := range []string{"", "@alice:x", "@coord:x"} {
			if empty.Approves(sender) {
				t.Errorf("a mirror with no humans approved %q", sender)
			}
		}
	}
}

// mirrorAfter is the mirror the sender reads once r is written: r's content, decoded as the sender
// decodes it.
func mirrorAfter(t *testing.T, r Roster) Mirror {
	t.Helper()
	m, err := DecodeMirror(MirrorContent(r, mirrorNow))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// Plan 00024: the sender acts on a send request from the current coordinator. After a failover,
// when the roster parks the coordinator and a stand-in holds the role, the mirror names the
// stand-in: the stand-in's request is accepted and the old coordinator's is not. Before the
// failover it is the other way round, and a direct message from a seat that is neither and a
// human's message are never a request (the comms accounts' own are held by the next case).
func TestTheSenderActsOnTheCurrentCoordinatorsRequestAfterAFailover(t *testing.T) {
	r := testRoster(t)
	before := mirrorAfter(t, r)
	if !before.MayRequest(coordID) || before.MayRequest(lxcWorkerID) {
		t.Fatalf("before the failover the mirror names %q", before.Coordinator)
	}
	standIn := r.Members[lxcWorkerID]
	standIn.Role = RoleCoordinator
	r.Members[lxcWorkerID] = standIn
	old := r.Members[coordID]
	old.Parked = true
	r.Members[coordID] = old
	r.Rev++
	after := mirrorAfter(t, r)
	if !after.MayRequest(lxcWorkerID) {
		t.Errorf("the stand-in's request was refused after the failover; the mirror names %q", after.Coordinator)
	}
	if after.MayRequest(coordID) {
		t.Error("the old coordinator's request was accepted after the failover")
	}
	for name, sender := range map[string]string{"a worker seat": workerID, "a human": aliceID, "the parked seat": parkedID} {
		if after.MayRequest(sender) {
			t.Errorf("a message from %s (%q) was taken as a request", name, sender)
		}
	}
}

// Plan 00024: the reader, the sender and the room seat are workers of the roster, so none of them is
// ever the coordinator whose request is acted on; the mirror of a roster that declares them names
// the coordinator alone.
func TestTheCommsAccountsAreNeverTheRequestingCoordinator(t *testing.T) {
	r := withComms(testRoster(t))
	m := mirrorAfter(t, r)
	if !m.MayRequest(coordID) {
		t.Fatalf("the mirror names %q, not the coordinator", m.Coordinator)
	}
	for name, account := range map[string]string{"the reader": r.Comms.Reader, "the sender": r.Comms.Sender, "the room seat": r.Comms.RoomSeat} {
		if account == "" || account == coordID {
			t.Fatalf("%s is %q in the test roster", name, account)
		}
		if m.MayRequest(account) {
			t.Errorf("a message from %s (%q) was taken as a request", name, account)
		}
	}
}

// Plan 00024: with every coordinator parked the roster names none open, the mirror carries none, and
// the sender acts on no request, not the last coordinator's and not a wildcard.
func TestTheSenderActsOnNoRequestWhileNoCoordinatorIsOpen(t *testing.T) {
	r := testRoster(t)
	old := r.Members[coordID]
	old.Parked = true
	r.Members[coordID] = old
	m := mirrorAfter(t, r)
	for _, sender := range []string{coordID, workerID, aliceID, ""} {
		if m.MayRequest(sender) {
			t.Errorf("a request from %q was accepted while no coordinator is open", sender)
		}
	}
}
