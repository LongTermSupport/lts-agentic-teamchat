package seatsoak

import (
	"errors"
	"io"
	"strings"
	"syscall"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// While the daemon is not yet provisioned the command that carries the status probe fails with
// statuses of its own (the shell finds no program: 127). The wait for the daemon goes on through
// them until its time is up, as it does for a status it cannot read; a command a signal ended, or one
// that could not run at all, ends it at once.
func TestTheWaitForTheDaemonGoesOnThroughAnExitStatusOfTheCarrier(t *testing.T) {
	key, _, err := seatKey()
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name    string
		first   func() (execx.Result, error)
		wantErr bool
	}{
		{"the shell finds no program", func() (execx.Result, error) { return execx.Result{ExitCode: 127}, nil }, false},
		{"a signal", func() (execx.Result, error) {
			return execx.Result{}, &execx.ExitError{Name: "lxc-attach", Code: -1, Signal: syscall.SIGKILL}
		}, true},
		{"a command that cannot run", func() (execx.Result, error) { return execx.Result{}, errors.New("no such program") }, true},
	}
	for _, c := range cases {
		w := newWorld()
		w.install()
		calls := 0
		w.fake.OnFunc([]string{"sudo", "-n", "lxc-attach"}, func(cmd execx.Cmd) (execx.Result, error) {
			if !strings.HasSuffix(strings.Join(cmd.Args, " "), " status") {
				return execx.Result{}, nil
			}
			calls++
			if calls == 1 {
				return c.first()
			}
			return execx.Result{Stdout: []byte(status(77))}, nil
		})
		err := statusRunner(w).ready(config(io.Discard), key)
		if (err != nil) != c.wantErr {
			t.Errorf("%s: got error %v, want an error: %v (after %d probes)", c.name, err, c.wantErr, calls)
		}
		if c.wantErr && calls != 1 {
			t.Errorf("%s: the wait went on after %d probes", c.name, calls)
		}
	}
}
