package check

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/skills"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/skills/fetch"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/skills/store"
)

type fakeSource struct {
	result   fetch.Result
	err      error
	calls    int
	accepted map[string]string
}

func (f *fakeSource) Latest(_ context.Context, accepted map[string]string) (fetch.Result, error) {
	f.calls++
	f.accepted = accepted
	return f.result, f.err
}

func setOf(version string) skills.Skills {
	return skills.Skills{Version: version, Files: map[string][]byte{
		skills.Member:      []byte("m-" + version),
		skills.Coordinator: []byte("c-" + version),
		skills.Liaison:     []byte("l-" + version),
	}}
}

func resultOf(version string) fetch.Result {
	return fetch.Result{Skills: setOf(version), Tag: "refs/tags/" + version, Object: "obj-" + version}
}

type env struct {
	t     *testing.T
	src   *fakeSource
	store store.Store
	now   time.Time
	cfg   Config
}

func newEnv(t *testing.T) *env {
	t.Helper()
	e := &env{t: t, src: &fakeSource{}, store: store.Store{Dir: t.TempDir()}, now: time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)}
	e.cfg = Config{
		Source: e.src, Store: e.store, Dir: e.store.Dir, Interval: 6 * time.Hour,
		Signer: "signer-A", Now: func() time.Time { return e.now },
	}
	return e
}

func (e *env) run() (Result, error) {
	e.t.Helper()
	return Run(e.t.Context(), e.cfg)
}

// first runs a check that must update the store to version.
func (e *env) first(version string) {
	e.t.Helper()
	e.src.result = resultOf(version)
	if _, err := e.run(); err != nil {
		e.t.Fatal(err)
	}
}

func TestFirstCheckUpdatesFromNothing(t *testing.T) {
	e := newEnv(t)
	e.src.result = resultOf("v1.0.0")
	res, err := e.run()
	if err != nil || res.Outcome != Updated || res.Old != "" || res.New != "v1.0.0" {
		t.Fatalf("result %+v, err %v", res, err)
	}
	cur, err := e.store.Current()
	if err != nil || cur.Version != "v1.0.0" {
		t.Fatalf("store current %q (%v)", cur.Version, err)
	}
}

func TestNewerTagUpdatesAndKeepsThePrevious(t *testing.T) {
	e := newEnv(t)
	e.first("v1.0.0")
	e.now = e.now.Add(7 * time.Hour)
	e.src.result = resultOf("v1.1.0")
	res, err := e.run()
	if err != nil || res.Outcome != Updated || res.Old != "v1.0.0" || res.New != "v1.1.0" {
		t.Fatalf("result %+v, err %v", res, err)
	}
	prev, err := e.store.Previous()
	if err != nil || prev.Version != "v1.0.0" {
		t.Fatalf("previous %q (%v)", prev.Version, err)
	}
}

func TestSameTagIsUnchanged(t *testing.T) {
	e := newEnv(t)
	e.first("v1.0.0")
	e.now = e.now.Add(7 * time.Hour)
	res, err := e.run()
	if err != nil || res.Outcome != Unchanged || res.New != "v1.0.0" {
		t.Fatalf("result %+v, err %v", res, err)
	}
	if got := e.src.accepted["refs/tags/v1.0.0"]; got != "obj-v1.0.0" {
		t.Fatalf("the accepted tags handed to the fetch are %v, want the stored object", e.src.accepted)
	}
}

func TestNothingIsFetchedBeforeTheIntervalHasElapsed(t *testing.T) {
	e := newEnv(t)
	e.first("v1.0.0")
	e.now = e.now.Add(6*time.Hour - time.Second)
	res, err := e.run()
	if err != nil || res.Outcome != NotDue || e.src.calls != 1 {
		t.Fatalf("result %+v, err %v, calls %d: want not due and no fetch", res, err, e.src.calls)
	}
	e.now = e.now.Add(time.Second)
	if res, err = e.run(); err != nil || res.Outcome != Unchanged || e.src.calls != 2 {
		t.Fatalf("at the interval: %+v, %v, calls %d", res, err, e.src.calls)
	}
}

func TestAChangedSignerMakesTheCheckDueAtOnce(t *testing.T) {
	e := newEnv(t)
	e.first("v1.0.0")
	e.cfg.Signer = "signer-B"
	res, err := e.run()
	if err != nil || res.Outcome != Unchanged || e.src.calls != 2 {
		t.Fatalf("result %+v, err %v, calls %d: a new signer is checked now", res, err, e.src.calls)
	}
	if len(e.src.accepted) != 0 {
		t.Fatalf("tags accepted under another signer were handed on: %v", e.src.accepted)
	}
}

func TestAFailureKeepsTheLastGoodAndIsNamed(t *testing.T) {
	for name, cause := range map[string]error{
		"ErrUnsigned":    fetch.ErrUnsigned,
		"ErrWrongSigner": fetch.ErrWrongSigner,
		"ErrTagMoved":    fetch.ErrTagMoved,
		"ErrNoStableTag": fetch.ErrNoStableTag,
		"ErrUnverified":  fetch.ErrUnverified,
	} {
		e := newEnv(t)
		e.first("v1.0.0")
		e.now = e.now.Add(7 * time.Hour)
		e.src.result, e.src.err = fetch.Result{}, errors.Join(errors.New("context"), cause)
		res, err := e.run()
		if !errors.Is(err, cause) || res.Outcome != Failed || res.ErrName != name || res.New != "v1.0.0" {
			t.Fatalf("%s: result %+v, err %v", name, res, err)
		}
		cur, err := e.store.Current()
		if err != nil || cur.Version != "v1.0.0" {
			t.Fatalf("%s: the last good is %q (%v)", name, cur.Version, err)
		}
		st, err := ReadState(e.store.Dir)
		if err != nil || st.Outcome != Failed || st.Error != name || st.Version != "v1.0.0" || !st.Time.Equal(e.now) {
			t.Fatalf("%s: state %+v (%v)", name, st, err)
		}
	}
}

func TestAnUnclassifiedFailureIsNamedOther(t *testing.T) {
	e := newEnv(t)
	e.src.err = errors.New("network down")
	res, err := e.run()
	if err == nil || res.Outcome != Failed || res.ErrName != NameOther {
		t.Fatalf("result %+v, err %v", res, err)
	}
	st, err := ReadState(e.store.Dir)
	if err != nil || st.Message != "network down" {
		t.Fatalf("state %+v (%v)", st, err)
	}
}

func TestAFailedCheckIsRetriedAtTheNextInterval(t *testing.T) {
	e := newEnv(t)
	e.src.err = fetch.ErrUnsigned
	if _, err := e.run(); err == nil {
		t.Fatal("no error")
	}
	e.now = e.now.Add(time.Hour)
	res, err := e.run()
	if err != nil || res.Outcome != NotDue {
		t.Fatalf("a failed check was repeated inside the interval: %+v, %v", res, err)
	}
}

func TestAStoreThatRefusesTheTagIsAFailure(t *testing.T) {
	e := newEnv(t)
	e.first("v1.0.0")
	e.now = e.now.Add(7 * time.Hour)
	moved := resultOf("v1.0.0")
	moved.Skills.Files[skills.Member] = []byte("other")
	e.src.result = moved
	res, err := e.run()
	if !errors.Is(err, store.ErrChanged) || res.Outcome != Failed || res.ErrName != "ErrChanged" {
		t.Fatalf("result %+v, err %v", res, err)
	}
}

func TestAnUnreadableStoreIsAFailure(t *testing.T) {
	e := newEnv(t)
	if err := os.Symlink("versions/not-a-version", filepath.Join(e.store.Dir, "current")); err != nil {
		t.Fatal(err)
	}
	e.src.result = resultOf("v1.0.0")
	res, err := e.run()
	if !errors.Is(err, store.ErrVersion) || res.Outcome != Failed || e.src.calls != 0 {
		t.Fatalf("result %+v, err %v, calls %d", res, err, e.src.calls)
	}
}

func TestIntervalOutsideTheRangeIsRefusedByName(t *testing.T) {
	for _, d := range []time.Duration{0, time.Hour - time.Second, 12*time.Hour + time.Second, -time.Hour} {
		e := newEnv(t)
		e.cfg.Interval = d
		_, err := e.run()
		if !errors.Is(err, ErrInterval) || e.src.calls != 0 {
			t.Errorf("%v: err %v, calls %d", d, err, e.src.calls)
		}
	}
	for _, d := range []time.Duration{time.Hour, 12 * time.Hour} {
		e := newEnv(t)
		e.cfg.Interval = d
		e.first("v1.0.0")
	}
}

func TestNoSignerIsRefused(t *testing.T) {
	e := newEnv(t)
	e.cfg.Signer = ""
	if _, err := e.run(); !errors.Is(err, ErrNoSigner) || e.src.calls != 0 {
		t.Fatalf("err %v, calls %d", err, e.src.calls)
	}
}

func TestACorruptStateFileIsRefusedByName(t *testing.T) {
	e := newEnv(t)
	if err := os.WriteFile(StatePath(e.store.Dir), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := e.run(); !errors.Is(err, ErrState) || e.src.calls != 0 {
		t.Fatalf("err %v, calls %d", err, e.src.calls)
	}
	if _, err := ReadState(e.store.Dir); !errors.Is(err, ErrState) {
		t.Fatalf("ReadState err %v", err)
	}
}

func TestReadStateOfAStoreNeverCheckedIsNone(t *testing.T) {
	if _, err := ReadState(t.TempDir()); !errors.Is(err, ErrNoState) {
		t.Fatalf("err %v, want ErrNoState", err)
	}
}

func TestAStateThatCannotBeWrittenIsAnError(t *testing.T) {
	e := newEnv(t)
	e.src.result = resultOf("v1.0.0")
	if err := os.Mkdir(StatePath(e.store.Dir), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := e.run(); !errors.Is(err, ErrState) {
		t.Fatalf("err %v, want ErrState", err)
	}
}

func TestAStateFileThatCannotBeReadIsRefusedByName(t *testing.T) {
	e := newEnv(t)
	if err := os.Mkdir(StatePath(e.store.Dir), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadState(e.store.Dir); !errors.Is(err, ErrState) {
		t.Fatalf("err %v, want ErrState", err)
	}
}

func TestAStateDirectoryThatIsGoneIsAnError(t *testing.T) {
	e := newEnv(t)
	e.cfg.Dir = filepath.Join(e.store.Dir, "gone")
	e.src.result = resultOf("v1.0.0")
	if _, err := e.run(); !errors.Is(err, ErrState) {
		t.Fatalf("err %v, want ErrState", err)
	}
}

func TestAFailureWhoseStateCannotBeWrittenReportsBoth(t *testing.T) {
	e := newEnv(t)
	e.cfg.Dir = filepath.Join(e.store.Dir, "gone")
	e.src.err = fetch.ErrUnsigned
	_, err := e.run()
	if !errors.Is(err, ErrState) || !errors.Is(err, fetch.ErrUnsigned) {
		t.Fatalf("err %v, want both the failure and ErrState", err)
	}
}

func TestAStateThatCannotBeRenamedIntoPlaceLeavesNoTemporaryFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(StatePath(dir), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := writeState(dir, State{Outcome: Updated}); !errors.Is(err, ErrState) {
		t.Fatalf("err %v, want ErrState", err)
	}
	left, err := filepath.Glob(filepath.Join(dir, ".state-*"))
	if err != nil || len(left) != 0 {
		t.Fatalf("temporary files left: %v (%v)", left, err)
	}
}

func TestParseInterval(t *testing.T) {
	if d, err := ParseInterval("90m"); err != nil || d != 90*time.Minute {
		t.Fatalf("%v %v", d, err)
	}
	if _, err := ParseInterval("30m"); !errors.Is(err, ErrInterval) {
		t.Fatalf("err %v", err)
	}
	if _, err := ParseInterval("soon"); !errors.Is(err, ErrInterval) {
		t.Fatalf("err %v", err)
	}
}
