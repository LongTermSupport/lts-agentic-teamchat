package subagent

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeFS answers what a path resolves to: a symlink map, with every other path its own target.
type fakeFS map[string]string

func (f fakeFS) resolve(word string) (string, bool) {
	if word == "missing" {
		return "", false
	}
	for range len(f) + 1 {
		to, ok := f[word]
		if !ok {
			return word, true
		}
		word = to
	}
	return "", false
}

const own = "/kit/bin/teamchat"

// Plan 00005 Task 2.2: a command word that resolves to the running binary is teamchat, whatever
// it is called.
func TestARenamedOrLinkedBinaryIsFoundAsTeamchat(t *testing.T) {
	fs := fakeFS{"tc": own, "/tmp/x": "/tmp/y", "/tmp/y": own, "./local/tc": own}
	isOwn := OwnBinary(own, fs.resolve)
	for _, text := range []string{
		"tc say hello",
		"/tmp/x say hello",
		"./local/tc say hello",
		"env FOO=1 tc say hello",
		"bash -c 'tc say hello'",
		"echo hi | xargs tc say",
		"true && /kit/bin/teamchat say hello",
	} {
		invs, err := FindOwn(text, isOwn)
		if err != nil || len(invs) != 1 || invs[0].Binary != "teamchat" || len(invs[0].Verb) == 0 || invs[0].Verb[0] != "say" {
			t.Errorf("FindOwn(%q) = %+v, %v; want one teamchat say", text, invs, err)
		}
	}
}

func TestAWordThatIsNotTheBinaryIsLeftAlone(t *testing.T) {
	fs := fakeFS{"other": "/usr/bin/other"}
	isOwn := OwnBinary(own, fs.resolve)
	for _, text := range []string{"other say hello", "missing say hello", "ls -l", "/usr/bin/other say"} {
		invs, err := FindOwn(text, isOwn)
		if err != nil || len(invs) != 0 {
			t.Errorf("FindOwn(%q) = %+v, %v; want none", text, invs, err)
		}
	}
	if invs, err := FindOwn("tc say hello", nil); err != nil || len(invs) != 0 {
		t.Errorf("with no resolver a renamed word is not found, got %+v, %v", invs, err)
	}
}

// A renamed binary is judged like teamchat: a speaking verb is refused, a read passes.
func TestARenamedBinaryIsRefusedForASpeakingVerb(t *testing.T) {
	fs := fakeFS{"tc": own}
	call := Call{AgentID: "a1", Tool: "Bash", Command: "tc say hello", Own: OwnBinary(own, fs.resolve)}
	v := Decide(call)
	if !v.Deny || !strings.Contains(v.Reason, "final reply") {
		t.Fatalf("a renamed say: %+v", v)
	}
	call.Command = "tc status"
	if v := Decide(call); v.Deny {
		t.Fatalf("a renamed read was refused: %+v", v)
	}
	main := Call{Tool: "Bash", Command: "tc say hello", Own: call.Own}
	if v := Decide(main); v.Deny {
		t.Fatalf("the main session was refused: %+v", v)
	}
}

// The real resolver follows a symlink and a path lookup to the running binary: the test binary
// stands in for teamchat.
func TestTheRunningBinaryIsFoundByALinkToIt(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "tc")
	if err = os.Symlink(exe, link); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(t.TempDir(), "other")
	if err = os.WriteFile(other, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	isOwn := SelfOwn()
	if isOwn == nil || !isOwn(link) || !isOwn(exe) {
		t.Fatal("a link to the running binary, or the binary, is not its own")
	}
	if isOwn(other) || isOwn(filepath.Join(t.TempDir(), "nothing")) || isOwn("no-such-command-anywhere") {
		t.Fatal("a file that is not the running binary is its own")
	}
}

// A hard link to the running binary is the binary too: the same file under a second name.
func TestAHardLinkToTheRunningBinaryIsItsOwn(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(filepath.Dir(exe), "tc-hardlink")
	if err = os.Link(exe, link); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if rerr := os.Remove(link); rerr != nil {
			t.Error(rerr)
		}
	})
	if isOwn := SelfOwn(); isOwn == nil || !isOwn(link) {
		t.Fatal("a hard link to the running binary is not its own")
	}
}
