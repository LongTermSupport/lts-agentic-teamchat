package lxccmd

import (
	"strings"
	"syscall"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// A command a signal ended has no exit status to print: the error says which signal ended it and not
// an "exit -1" that reads as a status the command never gave.
func TestAnLxcCommandEndedByASignalIsReportedAsThatSignal(t *testing.T) {
	f := &execx.Fake{}
	f.OnFunc([]string{"lxc-ls", "-1"}, func(execx.Cmd) (execx.Result, error) {
		return execx.Result{}, &execx.ExitError{Name: "lxc-ls", Code: -1, Signal: syscall.SIGKILL}
	})
	_, err := info(f).Containers(t.Context())
	if err == nil {
		t.Fatal("a killed lxc-ls was not an error")
	}
	if !strings.Contains(err.Error(), "killed by signal 9") {
		t.Errorf("the error does not say which signal ended the command: %v", err)
	}
	if strings.Contains(err.Error(), "exit -1") {
		t.Errorf("the error reports a status the command never gave: %v", err)
	}
}
