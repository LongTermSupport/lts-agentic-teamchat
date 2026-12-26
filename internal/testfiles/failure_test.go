package testfiles

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/testkit/fifotest"
)

// fatalSeen is a test that records the failure it was ended with instead of ending, so the helpers'
// failure path can be seen to report; the helpers return at once after it.
type fatalSeen struct {
	testing.TB
	msg string
}

func (f *fatalSeen) Fatal(args ...any) { f.msg = fmt.Sprint(args...) }

// A helper that cannot read or open what it is asked for ends the test with the reason.
func TestTheHelpersEndTheTestWithTheReasonTheyCannotRead(t *testing.T) {
	w := newWorld(t)
	for name, call := range map[string]func(tb testing.TB){
		"Read": func(tb testing.TB) {
			tb.Helper()
			Read(tb, w.dir, "outlink")
		},
		"Find": func(tb testing.TB) {
			tb.Helper()
			Find(tb, w.dir, "outlink")
		},
		"OpenFile": func(tb testing.TB) {
			tb.Helper()
			OpenFile(tb, w.dir, "outlink", os.O_RDONLY, 0)
		},
		"Open": func(tb testing.TB) {
			tb.Helper()
			Open(tb, w.dir, "../outside")
		},
	} {
		seen := &fatalSeen{TB: t}
		call(seen)
		if seen.msg == "" {
			t.Errorf("%s: a name that leads out did not end the test", name)
		}
	}
}

// The reason a helper ends the test with names what it could not read and why: a name that leads
// out says the path leaves the directory, and a name that is no regular file says so with its full
// path under the directory.
func TestTheReasonNamesTheFileAndWhy(t *testing.T) {
	w := newWorld(t)
	seen := &fatalSeen{TB: t}
	Read(seen, w.dir, "outlink")
	if !strings.Contains(seen.msg, "outlink") || !strings.Contains(seen.msg, "escapes") {
		t.Errorf("Read of a link that leads out ended the test with %q, want the name and that it escapes", seen.msg)
	}
	opened := fifotest.Plant(t, filepath.Join(w.dir, "pipe"))
	seen = &fatalSeen{TB: t}
	Read(seen, w.dir, "pipe")
	if want := filepath.Join(w.dir, "pipe") + ": not a regular file"; seen.msg != want {
		t.Errorf("Read of a named pipe ended the test with %q, want %q", seen.msg, want)
	}
	if opened() {
		t.Fatal("a named pipe was opened")
	}
}

// A directory that is not there is refused with its own reason by the open as well as by the read.
func TestOpenInARootThatIsNotThereIsRefused(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "none")
	if f, err := openIn(missing, "file", os.O_RDONLY, 0); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("opened %v, error %v, want it refused as not existing", f, err)
	}
}

// A full path with a directory that is not absolute stays a full path, and the root refuses it.
func TestBeneathKeepsAFullPathItCannotRelate(t *testing.T) {
	if got := beneath("relative", "/etc/os-release"); got != "/etc/os-release" {
		t.Errorf("got %q", got)
	}
}

// A regular file that the caller may not read is refused when it is opened: by the permission
// bits, unless the test runs with the right to read what the bits refuse, which then reads it.
func TestAFileThatCannotBeOpenedIsRefusedOrReadByThePrivilegedOnly(t *testing.T) {
	w := newWorld(t)
	name := filepath.Join(w.dir, "closed")
	if err := os.WriteFile(name, []byte("secret"), 0o000); err != nil {
		t.Fatal(err)
	}
	data, err := Try(w.dir, "closed")
	if os.Geteuid() == 0 {
		if err != nil || string(data) != "secret" {
			t.Errorf("privileged: %q %v", data, err)
		}
		return
	}
	if !errors.Is(err, os.ErrPermission) || !strings.Contains(err.Error(), "closed") {
		t.Errorf("unprivileged: %q %v, want a refusal by permission naming the file", data, err)
	}
}
