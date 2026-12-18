package admin

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/apply"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/failover"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

const (
	switchFrom = "myrepo.3+desk.podman"
	switchTo   = "myrepo.5+desk.podman"
)

// The child serves the coordinator switch with exactly the team file and the two seats.
func TestServeFailoverSwitchDecodesItsArgsStrictly(t *testing.T) {
	w := newWorld(t)
	w.applied(t)
	tf := w.teamFileArg(t)
	keys, mark := len(w.regKeys), len(w.srv.Requests())
	good := append([]proto.Member{tf, proto.M(keyDemote, proto.Str(switchFrom)), proto.M(keyPromote, proto.Str(switchTo)), proto.M(keyArmed, proto.Bool(true))}, guardArgs(w)...)
	for i, m := range good {
		args := append(append([]proto.Member{}, good[:i]...), good[i+1:]...)
		if a := w.serve(t, apply.OpFailoverSwitch, args...); a.OK || a.Error.Class != ClassFailed {
			t.Errorf("without %s: %+v", m.Key, a)
		}
		if a := w.serve(t, apply.OpFailoverSwitch, replaced(good, i, proto.Arr())...); a.OK || a.Error.Class != ClassFailed {
			t.Errorf("with %s a list: %+v", m.Key, a)
		}
	}
	if len(w.regKeys) != keys || len(w.srv.Requests()) != mark {
		t.Fatal("a bad request reached the team")
	}
}

// A switch the roster does not allow is the child's refusal, with nothing written.
func TestServeFailoverSwitchRefusesWhatTheRosterDoesNotAllow(t *testing.T) {
	w := withMember(t)
	mark := len(w.srv.Requests())
	a := w.serve(t, apply.OpFailoverSwitch, append([]proto.Member{w.teamFileArg(t), proto.M(keyDemote, proto.Str(switchFrom)), proto.M(keyPromote, proto.Str(switchTo)), proto.M(keyArmed, proto.Bool(true))}, guardArgs(w)...)...)
	if a.OK || a.Error.Class != ClassRefused {
		t.Fatalf("answer %+v", a)
	}
	if got := len(w.srv.Requests()); got != mark {
		t.Fatalf("%d requests after the refusal", got-mark)
	}
}

// Plan 00002 Task 4.6: while the host's switch is off the child verbs refuse, whatever the roster
// would allow, and touch nothing. The tick's seam exists only while the switch is on, and says so.
func TestTheFailoverVerbsRefuseWhileTheSwitchIsOff(t *testing.T) {
	w := withMember(t)
	mark := len(w.srv.Requests())
	tf := w.teamFileArg(t)
	off := proto.M(keyArmed, proto.Bool(false))
	for op, args := range map[string][]proto.Member{
		apply.OpFailoverSwitch:    {tf, proto.M(keyDemote, proto.Str(switchFrom)), proto.M(keyPromote, proto.Str(switchTo)), off},
		apply.OpFailoverReturning: {tf, proto.M(keyOn, proto.Bool(true)), off},
	} {
		a := w.serve(t, op, append(args, guardArgs(w)...)...)
		if a.OK || a.Error.Class != ClassRefused || !strings.Contains(a.Error.Message, "switch is off") {
			t.Errorf("%s: answer %+v, want a refusal that names the switch", op, a)
		}
	}
	if got := len(w.srv.Requests()); got != mark {
		t.Fatalf("%d requests after the refusals", got-mark)
	}
	stub := &stubChild{a: Answer{OK: true}}
	if err := (ChildFailover{Child: stub, Root: w.root}).Apply(t.Context(), alpha(t), failover.Decision{Kind: failover.KindSetReturning}); err != nil {
		t.Fatal(err)
	}
	if !arg(t, stub.reqs[0], keyArmed).Bool() {
		t.Fatalf("the seam, which exists only while the switch is on, asked unarmed: %+v", stub.reqs[0])
	}
}

// guardArgs are the state root and its owner the tick hands the child so it runs the same guards.
func guardArgs(w *world) []proto.Member {
	return []proto.Member{proto.M(keyRoot, proto.Str(w.root)), proto.M(keyOwner, proto.Str(strconv.FormatUint(uint64(selfUID(w.t)), 10)))}
}

// Plan 00002 Task 4.7: the child verbs run the guard against a restore, a carry and a drill import
// themselves, not only the tick before it asks: a recorded restore makes both refuse with nothing
// touched, and the seam hands the child what it needs to run them.
func TestTheFailoverVerbsRefuseWhileARestoreIsRecorded(t *testing.T) {
	w := withMember(t)
	mark := len(w.srv.Requests())
	tf := w.teamFileArg(t)
	record := w.root + paths.RestoreRecord(alpha(t))
	if err := os.MkdirAll(filepath.Dir(record), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(record, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	armed := proto.M(keyArmed, proto.Bool(true))
	for op, args := range map[string][]proto.Member{
		apply.OpFailoverSwitch:    {tf, proto.M(keyDemote, proto.Str(switchFrom)), proto.M(keyPromote, proto.Str(switchTo)), armed},
		apply.OpFailoverReturning: {tf, proto.M(keyOn, proto.Bool(true)), armed},
	} {
		a := w.serve(t, op, append(args, guardArgs(w)...)...)
		if a.OK || a.Error.Class != ClassRefused || !strings.Contains(a.Error.Message, "restore") {
			t.Errorf("%s: answer %+v, want a refusal that names the restore", op, a)
		}
	}
	if got := len(w.srv.Requests()); got != mark {
		t.Fatalf("%d requests after the refusals", got-mark)
	}
	stub := &stubChild{a: Answer{OK: true}}
	if err := (ChildFailover{Child: stub, Root: w.root, OwnerUID: selfUID(t)}).Apply(t.Context(), alpha(t), failover.Decision{Kind: failover.KindSetReturning}); err != nil {
		t.Fatal(err)
	}
	if arg(t, stub.reqs[0], keyRoot).Str() != w.root || arg(t, stub.reqs[0], keyOwner).Str() != strconv.FormatUint(uint64(selfUID(t)), 10) {
		t.Fatalf("the seam did not hand the child its state root and owner: %+v", stub.reqs[0])
	}
}

// The tick's seam asks the child for the decision's switch and answers the child's failure.
func TestChildFailoverAsksTheChildForTheSwitch(t *testing.T) {
	w := newWorld(t)
	w.applied(t)
	stub := &stubChild{a: Answer{OK: true}}
	f := ChildFailover{Child: stub, Root: w.root}
	for _, kind := range []failover.Kind{failover.KindSwitch, failover.KindFinish} {
		d := failover.Decision{Kind: kind, Switch: failover.Switch{Demote: switchFrom, Promote: switchTo}}
		if err := f.Apply(t.Context(), alpha(t), d); err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
	}
	req := stub.reqs[0]
	if req.Op != apply.OpFailoverSwitch || req.Team != alpha(t) || arg(t, req, keyDemote).Str() != switchFrom || arg(t, req, keyPromote).Str() != switchTo || arg(t, req, keyTeamFile).Kind() != proto.KindObject {
		t.Fatalf("request %+v", req)
	}
}

func TestChildFailoverFailuresAreErrors(t *testing.T) {
	w := newWorld(t)
	w.applied(t)
	d := failover.Decision{Kind: failover.KindSwitch, Switch: failover.Switch{Demote: switchFrom, Promote: switchTo}}
	cases := map[string]struct {
		child *stubChild
		root  string
		d     failover.Decision
	}{
		"child failed":                 {&stubChild{err: ErrChild}, w.root, d},
		"refused":                      {&stubChild{a: failedWith(ClassRefused)}, w.root, d},
		"unreachable":                  {&stubChild{a: failedWith(ClassUnreachable)}, w.root, d},
		"no team.json":                 {&stubChild{a: Answer{OK: true}}, t.TempDir(), d},
		"a decision that is no switch": {&stubChild{a: Answer{OK: true}}, w.root, failover.Decision{Kind: failover.KindNone}},
	}
	for name, c := range cases {
		if err := (ChildFailover{Child: c.child, Root: c.root}).Apply(t.Context(), alpha(t), c.d); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	var ce *ChildError
	err := ChildFailover{Child: &stubChild{a: failedWith(ClassRefused)}, Root: w.root}.Apply(t.Context(), alpha(t), d)
	if !errors.As(err, &ce) || ce.Class != ClassRefused {
		t.Fatalf("err %v", err)
	}
}

// The child serves the returning marker with exactly the team file and a true or false.
func TestServeFailoverReturningDecodesItsArgsStrictly(t *testing.T) {
	w := newWorld(t)
	w.applied(t)
	tf := w.teamFileArg(t)
	keys, mark := len(w.regKeys), len(w.srv.Requests())
	good := append([]proto.Member{tf, proto.M(keyOn, proto.Bool(true)), proto.M(keyArmed, proto.Bool(true))}, guardArgs(w)...)
	for i, m := range good {
		args := append(append([]proto.Member{}, good[:i]...), good[i+1:]...)
		if a := w.serve(t, apply.OpFailoverReturning, args...); a.OK || a.Error.Class != ClassFailed {
			t.Errorf("without %s: %+v", m.Key, a)
		}
	}
	if a := w.serve(t, apply.OpFailoverReturning, tf, proto.M(keyOn, proto.Str("yes")), proto.M(keyArmed, proto.Bool(true))); a.OK || a.Error.Class != ClassFailed {
		t.Errorf("with on a string: %+v", a)
	}
	if len(w.regKeys) != keys || len(w.srv.Requests()) != mark {
		t.Fatal("a bad request reached the team")
	}
}

// A marker the roster does not allow is the child's refusal: no stand-in acts.
func TestServeFailoverReturningRefusesWhileNoStandInActs(t *testing.T) {
	w := withMember(t)
	a := w.serve(t, apply.OpFailoverReturning, append([]proto.Member{w.teamFileArg(t), proto.M(keyOn, proto.Bool(true)), proto.M(keyArmed, proto.Bool(true))}, guardArgs(w)...)...)
	if a.OK || a.Error.Class != ClassRefused {
		t.Fatalf("answer %+v", a)
	}
}

// The tick's seam makes the two returning decisions as the returning op, with the marker they name.
func TestChildFailoverMakesTheReturningDecisions(t *testing.T) {
	w := newWorld(t)
	w.applied(t)
	stub := &stubChild{a: Answer{OK: true}}
	f := ChildFailover{Child: stub, Root: w.root}
	for kind, on := range map[failover.Kind]bool{failover.KindSetReturning: true, failover.KindWithdrawReturning: false} {
		stub.reqs = nil
		if err := f.Apply(t.Context(), alpha(t), failover.Decision{Kind: kind}); err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
		if len(stub.reqs) != 1 || stub.reqs[0].Op != apply.OpFailoverReturning || arg(t, stub.reqs[0], keyOn).Bool() != on {
			t.Fatalf("%s: requests %+v, want one returning op with on=%v", kind, stub.reqs, on)
		}
	}
	bad := ChildFailover{Child: &stubChild{a: failedWith(ClassRefused)}, Root: w.root}
	if err := bad.Apply(t.Context(), alpha(t), failover.Decision{Kind: failover.KindSetReturning}); err == nil {
		t.Fatal("a refusal is no error")
	}
}
