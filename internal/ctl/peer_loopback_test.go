package ctl

import (
	"net"
	"net/netip"
	"strings"
	"testing"
)

// The peer check says it accepts a connection that is IPv4 loopback, and it is held to that: an
// IPv4 pair that is not loopback is refused with that reason, whichever end is not loopback, and
// before the kernel's table is read.

func TestPeerRefusesAnIPv4ConnectionThatIsNotLoopback(t *testing.T) {
	loop := netip.MustParseAddrPort("127.0.0.1:8448")
	loopClient := netip.MustParseAddrPort("127.0.0.1:51000")
	elsewhere := netip.MustParseAddrPort("192.0.2.10:8448")
	elsewhereClient := netip.MustParseAddrPort("192.0.2.11:51000")
	for name, c := range map[string]struct{ local, remote netip.AddrPort }{
		"neither end is loopback": {elsewhereClient, elsewhere},
		"the server end is not":   {loopClient, elsewhere},
		"the client end is not":   {elsewhereClient, loop},
		"the unspecified address": {netip.MustParseAddrPort("0.0.0.0:51000"), netip.MustParseAddrPort("0.0.0.0:8448")},
		"the mapped form of an address that is not loopback": {
			netip.MustParseAddrPort("[::ffff:192.0.2.11]:51000"), netip.MustParseAddrPort("[::ffff:192.0.2.10]:8448"),
		},
		"another documentation range": {
			netip.MustParseAddrPort("198.51.100.2:51000"), netip.MustParseAddrPort("198.51.100.1:8448"),
		},
	} {
		t.Run(name, func(t *testing.T) {
			p := newProc(t)
			s := &sleeps{}
			err := ProcPeer{Proc: p.root, Sleep: s.sleep}.Check(t.Context(), mustTeamID("alpha"), fakeConn{local: c.local, remote: c.remote})
			if err == nil || !strings.Contains(err.Error(), "is not IPv4 loopback") {
				t.Fatalf("got %v", err)
			}
			if s.n != 0 {
				t.Errorf("the check waited %d times for a table before refusing", s.n)
			}
		})
	}
}

// The accepting side is the whole loopback block, and an IPv4 address written in its mapped form:
// both are the team's own server when the table and the unit say so, so a check narrowed to the
// one address 127.0.0.1 is seen.
func TestPeerAcceptsEveryIPv4LoopbackFormTheTeamsServerHas(t *testing.T) {
	for name, c := range map[string]struct {
		local, remote  netip.AddrPort // the connection's own two ends
		server, client netip.AddrPort // the table's row for it
	}{
		"another address in the loopback block": {
			local: netip.MustParseAddrPort("127.0.0.3:51000"), remote: netip.MustParseAddrPort("127.0.0.2:8448"),
			server: netip.MustParseAddrPort("127.0.0.2:8448"), client: netip.MustParseAddrPort("127.0.0.3:51000"),
		},
		"the mapped form of 127.0.0.1": {
			local: netip.MustParseAddrPort("[::ffff:127.0.0.1]:51000"), remote: netip.MustParseAddrPort("[::ffff:127.0.0.1]:8448"),
			server: hsAddr, client: clientAddr,
		},
	} {
		t.Run(name, func(t *testing.T) {
			p := newProc(t)
			p.socket(c.server, c.client, "61200")
			p.process("812", unitCgroup, "61200")
			err := ProcPeer{Proc: p.root, Sleep: (&sleeps{}).sleep}.Check(t.Context(), mustTeamID("alpha"), fakeConn{local: c.local, remote: c.remote})
			if err != nil {
				t.Fatalf("the team's own server was refused: %v", err)
			}
		})
	}
}

// onlyLocalNotTCP is a connection whose remote end is a TCP address and whose local end is not.
type onlyLocalNotTCP struct{ fakeConn }

func (onlyLocalNotTCP) LocalAddr() net.Addr { return &net.UnixAddr{Name: "local", Net: "unix"} }

func TestPeerRefusesAConnectionWhoseLocalEndAloneIsNotTCP(t *testing.T) {
	p := newProc(t)
	err := ProcPeer{Proc: p.root, Sleep: (&sleeps{}).sleep}.Check(t.Context(), mustTeamID("alpha"),
		onlyLocalNotTCP{fakeConn{local: clientAddr, remote: hsAddr}})
	if err == nil || !strings.Contains(err.Error(), "is not a TCP address") {
		t.Fatalf("got %v", err)
	}
}
