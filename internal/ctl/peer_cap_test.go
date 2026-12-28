package ctl

import (
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Plan 00038: the check reads the kernel's connection table up to procCap bytes. A table over the
// cap is refused by the check, whole, and the open fails before anything is sent to the homeserver:
// a host whose table is that large cannot register the admin account, and says why.
func TestADMIN1ATableOverTheCapIsRefusedAndNothingIsSent(t *testing.T) {
	w := newWorld(t)
	p := newProc(t)
	p.write("net/tcp", strings.Repeat("x", procCap+1))
	w.cfg.Peer = ProcPeer{Proc: p.root, Sleep: noSleep{}.Sleep}.Check
	registration := w.hs.Gate(http.MethodGet, "/_synapse/admin/v1/register")
	defer registration.Open()
	_, err := w.open(w.key())
	if err == nil {
		t.Fatal("Open succeeded with a connection table over the cap")
	}
	for _, want := range []string{"net/tcp", "is over " + strconv.Itoa(procCap) + " bytes"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the refusal does not say %q: %v", want, err)
		}
	}
	select {
	case <-registration.Arrived():
		t.Error("the registration request reached the homeserver through a refused check")
	default:
	}
	if _, statErr := os.Stat(filepath.Join(w.dir, tokenName)); statErr == nil {
		t.Error("a token was stored through a refused check")
	}
}
