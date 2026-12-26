package seatsoak

import (
	"context"
	"io"
	"syscall"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

const notRunningText = "Daemon: NOT RUNNING\nSocket: /x.sock\n"

func statusRunner(w *world) runner {
	return runner{ctx: context.Background(), d: deps(w), log: io.Discard}
}

// The daemon's status answers "not running" by the status it documents (1) with that text. The same
// text under any other exit status, or from a command a signal ended, is not that answer: the
// command carrying the probe failed, and the failure is returned.
func TestStatusReadsNotRunningOnlyFromTheStatusTheDaemonDocuments(t *testing.T) {
	w := newWorld()
	w.install()
	key, _, err := seatKey()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	check(err)
	attach := []string{"sudo", "-n", "lxc-attach"}
	cases := []struct {
		name    string
		answer  func() (execx.Result, error)
		wantErr bool
	}{
		{"the documented status", func() (execx.Result, error) {
			return execx.Result{Stdout: []byte(notRunningText), ExitCode: 1}, nil
		}, false},
		{"another status", func() (execx.Result, error) {
			return execx.Result{Stdout: []byte(notRunningText), ExitCode: 2}, nil
		}, true},
		{"a signal", func() (execx.Result, error) {
			return execx.Result{Stdout: []byte(notRunningText)}, &execx.ExitError{Name: "lxc-attach", Code: -1, Signal: syscall.SIGKILL}
		}, true},
	}
	for _, c := range cases {
		w.fake.OnFunc(attach, func(execx.Cmd) (execx.Result, error) { return c.answer() })
		s, err := statusRunner(w).status(maintenance(key, "status"))
		if (err != nil) != c.wantErr {
			t.Errorf("%s: got status %+v, error %v; want an error: %v", c.name, s, err, c.wantErr)
		}
		if err == nil && s.Running {
			t.Errorf("%s: read as running: %+v", c.name, s)
		}
	}
}
