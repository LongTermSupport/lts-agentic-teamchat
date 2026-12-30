package kit

import (
	"errors"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"
)

const ownNS = "mnt:[4026531841]"

func nsTree(others map[string]string) fstest.MapFS {
	p := fstest.MapFS{}
	link(p, "self/ns/mnt", ownNS)
	for pid, ns := range others {
		p[pid+"/environ"] = &fstest.MapFile{}
		link(p, pid+"/ns/mnt", ns)
	}
	return p
}

// Only the processes whose mount namespace differs from the pruner's own are counted.
func TestCountOtherMountNamespaces(t *testing.T) {
	p := nsTree(map[string]string{"10": ownNS, "11": "mnt:[4026532000]", "12": "mnt:[4026532001]"})
	p["abc/ns/mnt"] = &fstest.MapFile{Mode: fs.ModeSymlink, Data: []byte("mnt:[1]")}
	got, err := CountOtherMountNamespaces(p)
	if err != nil || got != 2 {
		t.Fatalf("got %d, %v; want 2", got, err)
	}
}

// A process that exited while it was read is skipped; one whose link cannot be read is an error.
func TestCountOtherMountNamespacesVanishedAndUnreadable(t *testing.T) {
	p := nsTree(map[string]string{"10": "mnt:[2]", "11": "mnt:[3]"})
	got, err := CountOtherMountNamespaces(failFS{p, map[string]error{"11/ns/mnt": fs.ErrNotExist}})
	if err != nil || got != 1 {
		t.Fatalf("vanished: got %d, %v; want 1", got, err)
	}
	_, err = CountOtherMountNamespaces(failFS{p, map[string]error{"11/ns/mnt": fs.ErrPermission}})
	if !errors.Is(err, fs.ErrPermission) || !strings.Contains(err.Error(), "11/ns/mnt") {
		t.Fatalf("unreadable: err %v", err)
	}
	_, err = CountOtherMountNamespaces(failFS{p, map[string]error{"self/ns/mnt": fs.ErrPermission}})
	if !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("own link unreadable: err %v", err)
	}
}
