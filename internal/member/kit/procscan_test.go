package kit

import (
	"errors"
	"io/fs"
	"slices"
	"strings"
	"syscall"
	"testing"
	"testing/fstest"
)

const scanRoot = "/var/lib/teamchat/kit"

// The kits the scan tests name: digest-shaped, as a kit's directory is.
var (
	k1, k2, k3, k7, k8, k9 = dg("1"), dg("2"), dg("3"), dg("7"), dg("8"), dg("9")
	ka, kb, kc, kf, kq     = dg("a"), dg("b"), dg("c"), dg("f"), dg("e")
)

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

// ReadLink fails the chosen links with the chosen error, and reads the rest from the tree beneath.
func (f failFS) ReadLink(name string) (string, error) {
	if err, ok := f.fail[name]; ok {
		return "", err
	}
	return fs.ReadLink(f.FS, name)
}

// Lstat completes fs.ReadLinkFS, which fs.ReadLink needs both methods of.
func (f failFS) Lstat(name string) (fs.FileInfo, error) { return fs.Lstat(f.FS, name) }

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
		"10": {nul("HOME=/root", "TEAMCHAT_KIT="+scanRoot+"/"+k1+""), nul("sh")},
		"11": {nul("HOME=/root"), nul("run", scanRoot+"/"+k2+"/bin/teamchat", "-x")},
		"12": {nul("A=" + scanRoot + "/" + k3 + ""), nul("--kit=" + scanRoot + "/" + k3 + "")},
	})
	got := scan(t, p)
	want := []Use{{10, k1}, {11, k2}, {12, k3}}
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
		"12": {nul("A=" + scanRoot + "/" + k2 + ".assembling/f"), nul(scanRoot)},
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
		"100": {nul("A=" + scanRoot + "/" + kb), nul(scanRoot + "/" + kb + "/x")},
		"9":   {nul("A=" + scanRoot + "/" + kf), nul(scanRoot + "/" + ka + "/x")},
		"20":  {nul("A=" + scanRoot + "/" + kc), nul("x")},
	})
	p["abc/environ"] = &fstest.MapFile{Data: nul("A=" + scanRoot + "/" + kq)}
	p["self"] = &fstest.MapFile{Mode: fs.ModeDir}
	p["version"] = &fstest.MapFile{Data: []byte("Linux")}
	got := scan(t, p)
	want := []Use{{9, ka}, {9, kf}, {20, kc}, {100, kb}}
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
		"10": {nul("A=" + scanRoot + "/" + k1 + ""), nul("x")},
		"11": {nul("A=" + scanRoot + "/" + k2 + ""), nul("x")},
	})
	for _, file := range []string{"11/environ", "11/cmdline"} {
		got, err := ScanUses(failFS{p, map[string]error{file: fs.ErrNotExist}}, scanRoot)
		if err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		if want := []Use{{10, k1}}; !slices.Equal(got, want) {
			t.Fatalf("%s: got %+v, want %+v", file, got, want)
		}
	}
}

// A read that could not look is a failure naming the pid and file, never "nothing uses it".
func TestScanUsesReadErrorFails(t *testing.T) {
	p := proc(map[string][2][]byte{
		"10": {nul("A=" + scanRoot + "/" + k1 + ""), nul("x")},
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

func link(p fstest.MapFS, name, target string) {
	p[name] = &fstest.MapFile{Mode: fs.ModeSymlink, Data: []byte(target)}
}

// The kit's root may occur anywhere in a word or a list value, not only at its start.
func TestScanUsesRootInsideWord(t *testing.T) {
	p := proc(map[string][2][]byte{
		"10": {nul("PATH=/usr/bin:" + scanRoot + "/" + k2 + "/bin:/bin"), nul("claude", "--plugin-dir="+scanRoot+"/"+k1+"/plugin")},
		"11": {nul("A=" + scanRoot + "x/d9:" + scanRoot + "/b=c:" + scanRoot + "/ws pace"), nul("x")},
	})
	got := scan(t, p)
	want := []Use{{10, k1}, {10, k2}}
	if !slices.Equal(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

// A kit held only by the working directory, the executable or an open file is in use.
func TestScanUsesLinks(t *testing.T) {
	p := proc(map[string][2][]byte{"10": {nul("x"), nul("x")}, "11": {nul("x"), nul("x")}})
	link(p, "10/cwd", scanRoot+"/"+k1+"/work")
	link(p, "10/exe", scanRoot+"/"+k2+"/bin/teamchat (deleted)")
	link(p, "10/fd/3", scanRoot+"/"+k3+"/log")
	link(p, "10/fd/4", "/tmp/other")
	link(p, "10/fd/5", scanRoot+"x/d8")
	link(p, "10/fd/6", "socket:["+scanRoot+"/d7]")
	link(p, "11/cwd", scanRoot+"/current/x")
	got := scan(t, p)
	want := []Use{{10, k1}, {10, k2}, {10, k3}}
	if !slices.Equal(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

// A link that is gone (a kernel thread's exe, an fd that closed) or a process whose fd directory is
// gone contributes nothing; a link that could not be read fails the scan naming it.
func TestScanUsesLinkErrors(t *testing.T) {
	p := proc(map[string][2][]byte{"10": {nul("A=" + scanRoot + "/" + k1 + ""), nul("x")}})
	link(p, "10/cwd", "/")
	link(p, "10/exe", "/bin/x")
	link(p, "10/fd/3", "/dev/null")
	for _, name := range []string{"10/cwd", "10/exe", "10/fd/3", "10/fd"} {
		for _, gone := range []error{fs.ErrNotExist, &fs.PathError{Op: "readlink", Path: name, Err: syscall.ESRCH}} {
			got, err := ScanUses(failFS{p, map[string]error{name: gone}}, scanRoot)
			if err != nil || !slices.Equal(got, []Use{{10, k1}}) {
				t.Fatalf("%s gone: got %+v, %v", name, got, err)
			}
		}
		got, err := ScanUses(failFS{p, map[string]error{name: fs.ErrPermission}}, scanRoot)
		if !errors.Is(err, fs.ErrPermission) || !strings.Contains(err.Error(), name) || got != nil {
			t.Fatalf("%s denied: got %+v, %v", name, got, err)
		}
	}
}

// ESRCH from environ or cmdline means the process is gone, as ErrNotExist does.
func TestScanUsesESRCHSkipped(t *testing.T) {
	p := proc(map[string][2][]byte{
		"10": {nul("A=" + scanRoot + "/" + k1 + ""), nul("x")},
		"11": {nul("A=" + scanRoot + "/" + k2 + ""), nul("x")},
	})
	for _, file := range []string{"11/environ", "11/cmdline"} {
		esrch := &fs.PathError{Op: "open", Path: file, Err: syscall.ESRCH}
		got, err := ScanUses(failFS{p, map[string]error{file: esrch}}, scanRoot)
		if err != nil || !slices.Equal(got, []Use{{10, k1}}) {
			t.Fatalf("%s: got %+v, %v", file, got, err)
		}
	}
}

// A kit named at the end of a shell string, in quoted or JSON text, or before any other character
// that is not a digest character, is still named: the digest-shaped prefix is the kit.
func TestScanUsesTakesTheDigestPrefixOfTheText(t *testing.T) {
	p := proc(map[string][2][]byte{
		"10": {nul("x"), nul("sh", "-c", "cd "+scanRoot+"/"+k1+" && run")},
		"11": {nul("x"), nul(`{"kit":"` + scanRoot + "/" + k2 + `"}`)},
		"12": {nul("A=" + scanRoot + "/" + k3 + "=x"), nul("x")},
		"13": {nul("x"), nul("echo '" + scanRoot + "/" + k7 + "';")},
		"14": {nul("x"), nul(scanRoot + "/" + k8 + ".assembling")},
		"15": {nul("x"), nul(scanRoot + "/" + k9[:15])},
	})
	got := scan(t, p)
	want := []Use{{10, k1}, {11, k2}, {12, k3}, {13, k7}}
	if !slices.Equal(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

// A doubled or dot segment between the root and the digest is the same path to the kernel, so it
// names the kit; a ".." segment is not skipped through.
func TestScanUsesSkipsDoubledAndDotSegments(t *testing.T) {
	p := proc(map[string][2][]byte{
		"10": {nul("x"), nul(scanRoot + "//" + k1 + "/x")},
		"11": {nul("x"), nul(scanRoot + "/./" + k2)},
		"12": {nul("x"), nul(scanRoot + "/.//" + k3)},
		"13": {nul("x"), nul(scanRoot + "/../" + k7)},
	})
	got := scan(t, p)
	want := []Use{{10, k1}, {11, k2}, {12, k3}}
	if !slices.Equal(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}
