package ctl

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The admin-token peer check refuses every connection it cannot judge. These tests give it the
// tables and processes it cannot judge, and hold each refusal to the reason it names.

// notTCP is a connection whose addresses are not TCP addresses.
type notTCP struct{ net.Conn }

func (notTCP) LocalAddr() net.Addr  { return &net.UnixAddr{Name: "local", Net: "unix"} }
func (notTCP) RemoteAddr() net.Addr { return &net.UnixAddr{Name: "remote", Net: "unix"} }

func TestPeerRefusesAConnectionThatIsNotTCP(t *testing.T) {
	p := newProc(t)
	err := ProcPeer{Proc: p.root, Sleep: (&sleeps{}).sleep}.Check(t.Context(), mustTeamID("alpha"), notTCP{})
	if err == nil || !strings.Contains(err.Error(), "is not a TCP address") {
		t.Fatalf("got %v", err)
	}
}

func TestPeerRefusesAConnectionThatIsNotIPv4(t *testing.T) {
	p := newProc(t)
	v6 := netip.MustParseAddrPort("[::1]:8448")
	err := ProcPeer{Proc: p.root, Sleep: (&sleeps{}).sleep}.Check(t.Context(), mustTeamID("alpha"),
		fakeConn{local: netip.MustParseAddrPort("[::1]:51000"), remote: v6})
	if err == nil || !strings.Contains(err.Error(), "is not IPv4 loopback") {
		t.Fatalf("got %v", err)
	}
}

func TestPeerRefusesWhenTheKernelTableIsNotThere(t *testing.T) {
	err := ProcPeer{Proc: t.TempDir(), Sleep: (&sleeps{}).sleep}.Check(t.Context(), mustTeamID("alpha"),
		fakeConn{local: clientAddr, remote: hsAddr})
	if err == nil || !strings.Contains(err.Error(), "net/tcp") || !strings.Contains(err.Error(), "it is not there") {
		t.Fatalf("got %v", err)
	}
}

func TestPeerRefusesATableLineItCannotRead(t *testing.T) {
	for name, c := range map[string]struct {
		row  string
		want string
	}{
		"too few fields": {"   1: 0100007F:2100 0100007F:C738\n", "a line has"},
		"a uid that is not a number": {
			"   1: " + tcpAddr(hsAddr) + " " + tcpAddr(clientAddr) + " 01 00000000:00000000 00:00000000 00000000 abc        0 4242\n",
			"is not a number",
		},
		"a negative uid": {
			"   1: " + tcpAddr(hsAddr) + " " + tcpAddr(clientAddr) + " 01 00000000:00000000 00:00000000 00000000 -5        0 4242\n",
			"is not a number",
		},
	} {
		t.Run(name, func(t *testing.T) {
			p := newProc(t)
			raw, err := os.ReadFile(filepath.Join(p.root, "net/tcp"))
			if err != nil {
				t.Fatal(err)
			}
			p.write("net/tcp", string(raw)+c.row)
			err = p.check(&sleeps{})
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("got %v, want one naming %q", err, c.want)
			}
		})
	}
}

func TestPeerWaitEndsWithTheReasonTheWaitFailed(t *testing.T) {
	p := newProc(t)
	stop := errors.New("the check was cancelled")
	err := ProcPeer{Proc: p.root, Sleep: func(context.Context, time.Duration) error { return stop }}.Check(
		t.Context(), mustTeamID("alpha"), fakeConn{local: clientAddr, remote: hsAddr})
	if !errors.Is(err, stop) {
		t.Fatalf("got %v", err)
	}
}

func TestPeerPassesByProcessesThatEndWhileRead(t *testing.T) {
	p := newProc(t)
	p.socket(hsAddr, clientAddr, "61200")
	// Ended before its cgroup was read.
	if err := os.MkdirAll(filepath.Join(p.root, "5"), 0o700); err != nil {
		t.Fatal(err)
	}
	// Ended after its cgroup was read, before its status was.
	p.write("6/cgroup", "0::"+unitCgroup+"\n")
	p.process("812", unitCgroup, "61200")
	if err := p.check(&sleeps{}); err != nil {
		t.Fatalf("a process that ended refused the team's own server: %v", err)
	}
}

// A name that is not a number is not a process: with the unit's cgroup and the socket owner's uid
// in it, it is still no process of the unit, so with no other process the server is refused.
func TestPeerTakesAnEntryThatIsNotANumberForNoProcess(t *testing.T) {
	p := newProc(t)
	p.socket(hsAddr, clientAddr, "61200")
	p.process("self", unitCgroup, "61200")
	if err := p.check(&sleeps{}); err == nil || !strings.Contains(err.Error(), "is not teamchat-server@alpha.service") {
		t.Fatalf("got %v", err)
	}
}

// A cgroup file with no line of the unified hierarchy holds the process in no unit: with the
// socket owner's uid and no other process, the server is refused.
func TestPeerTakesACgroupFileWithoutAUnifiedLineForNoMember(t *testing.T) {
	p := newProc(t)
	p.socket(hsAddr, clientAddr, "61200")
	p.write("8/cgroup", "1:name=systemd:"+unitCgroup+"\n")
	p.write("8/status", "Name:\tx\nUid:\t61200\t61200\t61200\t61200\n")
	if err := p.check(&sleeps{}); err == nil || !strings.Contains(err.Error(), "is not teamchat-server@alpha.service") {
		t.Fatalf("got %v", err)
	}
}

// onlyRemoteNotTCP is a connection whose local end is a TCP address and whose remote end is not.
type onlyRemoteNotTCP struct{ fakeConn }

func (onlyRemoteNotTCP) RemoteAddr() net.Addr { return &net.UnixAddr{Name: "remote", Net: "unix"} }

func TestPeerRefusesAConnectionWhoseRemoteEndAloneIsNotTCP(t *testing.T) {
	p := newProc(t)
	err := ProcPeer{Proc: p.root, Sleep: (&sleeps{}).sleep}.Check(t.Context(), mustTeamID("alpha"),
		onlyRemoteNotTCP{fakeConn{local: clientAddr, remote: hsAddr}})
	if err == nil || !strings.Contains(err.Error(), "is not a TCP address") {
		t.Fatalf("got %v", err)
	}
}

func TestPeerRefusesWhenTheUnitsProcessesCannotBeRead(t *testing.T) {
	for name, c := range map[string]func(p procTree){
		"the cgroup file is a directory": func(p procTree) {
			if err := os.MkdirAll(filepath.Join(p.root, "7/cgroup"), 0o700); err != nil {
				t.Fatal(err)
			}
		},
		"the status file is a directory": func(p procTree) {
			p.write("7/cgroup", "0::"+unitCgroup+"\n")
			if err := os.MkdirAll(filepath.Join(p.root, "7/status"), 0o700); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			p := newProc(t)
			p.socket(hsAddr, clientAddr, "61200")
			c(p)
			err := p.check(&sleeps{})
			if err == nil || !strings.Contains(err.Error(), "not a regular file") {
				t.Fatalf("got %v", err)
			}
		})
	}
}

func TestUnitRunsAsRefusesAProcDirectoryItCannotList(t *testing.T) {
	if _, err := unitRunsAs(filepath.Join(t.TempDir(), "absent"), unitCgroup, 61200); err == nil {
		t.Fatal("a /proc that cannot be listed was taken for a unit with no process")
	}
}

func TestEffectiveUIDRefusesAStatusItCannotReadAnEffectiveUIDFrom(t *testing.T) {
	for name, status := range map[string]string{
		"no Uid line":                  "Name:\ttuwunel\n",
		"a Uid line with one field":    "Name:\tx\nUid:\t1000\n",
		"an effective uid that is not": "Name:\tx\nUid:\t1000\tabc\t1000\t1000\n",
	} {
		t.Run(name, func(t *testing.T) {
			p := newProc(t)
			p.write("7/status", status)
			uid, err := effectiveUID(filepath.Join(p.root, "7"))
			if err == nil || !strings.Contains(err.Error(), "has no effective uid") {
				t.Fatalf("got %d, %v", uid, err)
			}
		})
	}
	p := newProc(t)
	p.write("7/status", "Name:\tx\nUid:\t1000\t61200\t1000\t1000\n")
	if uid, err := effectiveUID(filepath.Join(p.root, "7")); err != nil || uid != 61200 {
		t.Errorf("got %d, %v, want the second field 61200", uid, err)
	}
}
