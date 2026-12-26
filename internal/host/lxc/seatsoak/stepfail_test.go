package seatsoak

import (
	"context"
	"errors"
	"io"
	"strings"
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
		names string // what the failure says it was: the command, or the wait's own error
		// kept is a failure before the soak made anything: a container of the name that is
		// already there is not ours, so it is left alone.
		kept bool
	}{
		"the listing of containers": {set: func(w *world) { w.fake.On([]string{"sudo", "-n", "lxc-ls"}, execx.Result{ExitCode: 1}) }, names: "sudo -n lxc-ls", kept: true},
		"the address of the container": {set: func(w *world) {
			w.fake.On([]string{"sudo", "-n", "lxc-info"}, execx.Result{ExitCode: 1})
		}, names: "sudo -n lxc-info"},
		"the wait for an address": {
			set:   func(w *world) { w.fake.On([]string{"sudo", "-n", "lxc-info"}, execx.Result{}) },
			sleep: func(context.Context, time.Duration) error { return errSleep },
			names: errSleep.Error(),
		},
		"the first step in the container": {set: func(w *world) { w.fake.On([]string{"sudo", "-n", "lxc-attach"}, execx.Result{ExitCode: 1}) }, names: "sudo -n lxc-attach"},
		"the destroy of the container": {set: func(w *world) {
			w.attachPIDs = []int{77}
			w.sessionPIDs = []int{77}
			w.fake.On([]string{"sudo", "-n", "lxc-destroy"}, execx.Result{ExitCode: 1})
		}, names: "sudo -n lxc-destroy"},
	} {
		w := newWorld()
		w.install()
		c.set(w)
		d := Deps{Root: &sudo.Sudo{Runner: w.fake}, Sleep: func(context.Context, time.Duration) error { return nil }}
		if c.sleep != nil {
			d.Sleep = c.sleep
		}
		err := Run(context.Background(), d, config(io.Discard))
		if err == nil {
			t.Errorf("%s: a failed command passed", name)
			continue
		}
		if !strings.Contains(err.Error(), c.names) {
			t.Errorf("%s: the failure is %q, want it to name %q", name, err, c.names)
		}
		if destroyed := w.fake.Called("sudo -n lxc-destroy -n " + Container + " -f"); destroyed == c.kept {
			t.Errorf("%s: destroyed %v after the failure, want %v", name, destroyed, !c.kept)
		}
	}
}
