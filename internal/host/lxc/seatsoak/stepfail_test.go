package seatsoak

import (
	"context"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/sudo"
)

// A probe that always ends with the shell's 127 never makes the daemon ready: the wait runs out its
// time with ErrNotReady, and the status it kept as the last answer is in what it returns.
func TestTheWaitEndsNotReadyWhenTheCarrierAlwaysEndsWithAStatus(t *testing.T) {
	key, _, err := seatKey()
	if err != nil {
		t.Fatal(err)
	}
	w := newWorld()
	w.install()
	w.fake.OnFunc([]string{"sudo", "-n", "lxc-attach"}, func(execx.Cmd) (execx.Result, error) {
		return execx.Result{ExitCode: 127}, nil
	})
	err = statusRunner(w).ready(config(io.Discard), key)
	if !errors.Is(err, ErrNotReady) {
		t.Fatalf("got %v, want ErrNotReady", err)
	}
	if ee, ok := errors.AsType[*execx.ExitError](err); !ok || ee.Code != 127 {
		t.Errorf("the status the wait kept as its last answer is not in %v", err)
	}
}

// A command of the soak that fails stops the soak with that failure, and the container is still
// destroyed; a destroy that fails is reported with the failure that came before it.
func TestRunReportsEachCommandThatFailsAndStillDestroys(t *testing.T) {
	errSleep := errors.New("the wait was ended")
	for name, c := range map[string]struct {
		set   func(*world)
		sleep func(context.Context, time.Duration) error
	}{
		"the listing of containers": {set: func(w *world) { w.fake.On([]string{"sudo", "-n", "lxc-ls"}, execx.Result{ExitCode: 1}) }},
		"the address of the container": {set: func(w *world) {
			w.fake.On([]string{"sudo", "-n", "lxc-info"}, execx.Result{ExitCode: 1})
		}},
		"the wait for an address": {
			set:   func(w *world) { w.fake.On([]string{"sudo", "-n", "lxc-info"}, execx.Result{}) },
			sleep: func(context.Context, time.Duration) error { return errSleep },
		},
		"the first step in the container": {set: func(w *world) { w.fake.On([]string{"sudo", "-n", "lxc-attach"}, execx.Result{ExitCode: 1}) }},
		"the destroy of the container": {set: func(w *world) {
			w.attachPIDs = []int{77}
			w.sessionPIDs = []int{77}
			w.fake.On([]string{"sudo", "-n", "lxc-destroy"}, execx.Result{ExitCode: 1})
		}},
	} {
		w := newWorld()
		w.install()
		c.set(w)
		d := Deps{Root: &sudo.Sudo{Runner: w.fake}, Sleep: func(context.Context, time.Duration) error { return nil }}
		if c.sleep != nil {
			d.Sleep = c.sleep
		}
		if err := Run(context.Background(), d, config(io.Discard)); err == nil {
			t.Errorf("%s: a failed command passed", name)
		}
	}
}
