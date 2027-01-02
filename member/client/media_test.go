package client

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/wire"
)

// quoted is s as a JSON string.
func quoted(t *testing.T, s string) string {
	t.Helper()
	out, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

// media's args: the event, --room, --team and --out; a relative --out is made absolute here, as
// the link runs in another directory than the caller.
func TestMediaArgs(t *testing.T) {
	// A working directory of the test's own: the relative cases resolve against it.
	wd := filepath.Join(t.TempDir(), "cwd")
	if err := os.Mkdir(wd, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Chdir(wd)
	id := `"id":"$aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"`
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"media", eventID}, `{` + id + `,"out":null,"room":null,"team":null}`},
		{[]string{"media", eventID, "--team", "alpha"}, `{` + id + `,"out":null,"room":null,"team":"alpha"}`},
		{[]string{"media", eventID, "--room", "questions"}, `{` + id + `,"out":null,"room":"questions","team":null}`},
		{[]string{"media", eventID, "--out", "/tmp/photo.png"}, `{` + id + `,"out":"/tmp/photo.png","room":null,"team":null}`},
		{[]string{"media", eventID, "--out", "photo.png"}, `{` + id + `,"out":` + quoted(t, filepath.Join(wd, "photo.png")) + `,"room":null,"team":null}`},
		{[]string{"media", eventID, "--out", "../up/./photo.png"}, `{` + id + `,"out":` + quoted(t, filepath.Join(filepath.Dir(wd), "up", "photo.png")) + `,"room":null,"team":null}`},
	} {
		w := newWorld(t)
		l := w.listen(doneOK)
		if code := w.do(tc.args...); code != term.ExitOK {
			t.Fatalf("%v: exit %d %q", tc.args, code, w.stderr.String())
		}
		req := l.request(t)
		got, err := json.Marshal(args(t, req))
		if err != nil {
			t.Fatal(err)
		}
		if req.Op != wire.OpMedia || string(got) != tc.want {
			t.Fatalf("%v: %s %s, want %s", tc.args, req.Op, got, tc.want)
		}
	}
}

// media's deadline is the table's two minutes.
func TestMediaDeadline(t *testing.T) {
	w := newWorld(t)
	l := w.listen(doneOK)
	if code := w.do("media", eventID); code != term.ExitOK {
		t.Fatalf("exit %d %q", code, w.stderr.String())
	}
	if req := l.request(t); req.DeadlineMS != (boot0 + 2*time.Minute).Milliseconds() {
		t.Fatalf("deadline %d", req.DeadlineMS)
	}
}
