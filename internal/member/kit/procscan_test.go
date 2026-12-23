package kit

import (
	"errors"
	"io/fs"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

const scanRoot = "/var/lib/teamchat/kit"

// failFS fails the open of chosen files with the chosen error, after the directory listing named them.
type failFS struct {
	fs.FS
	fail map[string]error
}

func (f failFS) Open(name string) (fs.File, error) {
	if err, ok := f.fail[name]; ok {
		return nil, err
	}
	return f.FS.Open(name)
}

func nul(parts ...string) []byte { return []byte(strings.Join(parts, "\x00") + "\x00") }

func proc(entries map[string][2][]byte) fstest.MapFS {
	m := fstest.MapFS{}
	for pid, ec := range entries {
		m[pid+"/environ"] = &fstest.MapFile{Data: ec[0]}
		m[pid+"/cmdline"] = &fstest.MapFile{Data: ec[1]}
	}
	return m
}

func scan(t *testing.T, p fs.FS) []Use {
	t.Helper()
	got, err := ScanUses(p, scanRoot)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// A process names a kit by an environment value or by a command-line word, at the kit or below it.
func TestScanUsesEnvironAndCmdline(t *testing.T) {
	p := proc(map[string][2][]byte{
		"10": {nul("HOME=/root", "TEAMCHAT_KIT="+scanRoot+"/d1"), nul("sh")},
		"11": {nul("HOME=/root"), nul("run", scanRoot+"/d2/bin/teamchat", "-x")},
		"12": {nul("A=" + scanRoot + "/d3"), nul("--kit=" + scanRoot + "/d3")},
	})
	got := scan(t, p)
	want := []Use{{10, "d1"}, {11, "d2"}, {12, "d3"}}
	if !slices.Equal(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

// Only a whole path element names a kit; a shared prefix, the current link and a kit being assembled
// are not digest kits.
func TestScanUsesIgnoresNonKits(t *testing.T) {
	p := proc(map[string][2][]byte{
		"10": {nul("A=" + scanRoot + "x"), nul("x")},
		"11": {nul("A=" + scanRoot + "/current"), nul(scanRoot + "/current/bin/x")},
		"12": {nul("A=" + scanRoot + "/d2.assembling/f"), nul(scanRoot)},
		"13": {nul("A=" + scanRoot + "/"), nul(scanRoot + "x/d1")},
		"14": {nul("A=/other/kit/d1"), nul("x")},
	})
	if got := scan(t, p); len(got) != 0 {
		t.Fatalf("got %+v, want none", got)
	}
}

// Several words of one process naming one kit give one Use; the result is ordered by pid then kit.
func TestScanUsesOrderAndDedupe(t *testing.T) {
	p := proc(map[string][2][]byte{
		"100": {nul("A=" + scanRoot + "/b"), nul(scanRoot + "/b/x")},
		"9":   {nul("A=" + scanRoot + "/z"), nul(scanRoot + "/a/x")},
		"20":  {nul("A=" + scanRoot + "/c"), nul("x")},
	})
	p["abc/environ"] = &fstest.MapFile{Data: nul("A=" + scanRoot + "/q")}
	p["self"] = &fstest.MapFile{Mode: fs.ModeDir}
	p["version"] = &fstest.MapFile{Data: []byte("Linux")}
	got := scan(t, p)
	want := []Use{{9, "a"}, {9, "z"}, {20, "c"}, {100, "b"}}
	if !slices.Equal(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

// A kernel thread has an empty environ and cmdline; a pid directory with neither file is also no use.
func TestScanUsesKernelThread(t *testing.T) {
	p := proc(map[string][2][]byte{"2": {nil, nil}})
	p["3/stat"] = &fstest.MapFile{Data: []byte("x")}
	if got := scan(t, p); len(got) != 0 {
		t.Fatalf("got %+v, want none", got)
	}
}

// A process that exited between the listing and the read is gone: its absence is the answer.
func TestScanUsesVanishedProcessSkipped(t *testing.T) {
	p := proc(map[string][2][]byte{
		"10": {nul("A=" + scanRoot + "/d1"), nul("x")},
		"11": {nul("A=" + scanRoot + "/d2"), nul("x")},
	})
	for _, file := range []string{"11/environ", "11/cmdline"} {
		got, err := ScanUses(failFS{p, map[string]error{file: fs.ErrNotExist}}, scanRoot)
		if err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		if want := []Use{{10, "d1"}}; !slices.Equal(got, want) {
			t.Fatalf("%s: got %+v, want %+v", file, got, want)
		}
	}
}

// A read that could not look is a failure naming the pid and file, never "nothing uses it".
func TestScanUsesReadErrorFails(t *testing.T) {
	p := proc(map[string][2][]byte{
		"10": {nul("A=" + scanRoot + "/d1"), nul("x")},
		"11": {nul("x"), nul("x")},
	})
	for _, file := range []string{"11/environ", "11/cmdline"} {
		got, err := ScanUses(failFS{p, map[string]error{file: fs.ErrPermission}}, scanRoot)
		if !errors.Is(err, fs.ErrPermission) {
			t.Fatalf("%s: err = %v, want permission", file, err)
		}
		if !strings.Contains(err.Error(), file) {
			t.Fatalf("%s: error %q does not name the file", file, err)
		}
		if got != nil {
			t.Fatalf("%s: got %+v with an error, want none", file, got)
		}
	}
}

// A file over 1 MiB is an error, not a silent truncation; exactly 1 MiB is read.
func TestScanUsesReadCap(t *testing.T) {
	exact := make([]byte, 1<<20)
	p := proc(map[string][2][]byte{"10": {exact, nul("x")}})
	if _, err := ScanUses(p, scanRoot); err != nil {
		t.Fatalf("exactly the cap: %v", err)
	}
	p = proc(map[string][2][]byte{"10": {nul("x"), make([]byte, 1<<20+1)}})
	got, err := ScanUses(p, scanRoot)
	if err == nil || !strings.Contains(err.Error(), "10/cmdline") {
		t.Fatalf("err = %v, want one naming 10/cmdline", err)
	}
	if got != nil {
		t.Fatalf("got %+v with an error", got)
	}
}
