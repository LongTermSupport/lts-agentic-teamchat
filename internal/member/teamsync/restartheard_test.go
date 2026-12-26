package teamsync

import (
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// Plan 00013 Task 2.3: the host's restart receipt is read from the meta room as a receipt of the
// request it names. The host is no roster member, so the verdict drops it; it is read from the
// sender some member's roster entry names (D5), and only from that one. Which seat's host it
// speaks for is the engine's check, against the request's row.
func TestARestartReceiptIsReadFromTheNamedSenderOnly(t *testing.T) {
	host := "@desk-receipts:" + server
	roster := baseRoster()
	m := roster.Members[user(peer)]
	m.ReceiptSender = host
	roster.Members[user(peer)] = m
	judge := proto.Judge{Server: server, Self: user(me), Roster: roster}
	of := "$" + "ppppppppppppppppppppppppppppppppppppppppppp"
	event := func(sender string, r proto.RestartReceipt) proto.Value {
		content, err := proto.RestartReceiptContent(r)
		check(t, err)
		v, err := proto.Parse([]byte(`{"type":"m.room.message","event_id":"$eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee","sender":"` + sender +
			`","origin_server_ts":1234,"content":` + string(content.Compact()) + `}`))
		check(t, err)
		return v
	}
	done := proto.RestartReceipt{Of: of, Outcome: proto.RestartDone}
	refused := proto.RestartReceipt{Of: of, Outcome: proto.RestartRefused, Reason: "rate-limited"}
	cases := []struct {
		name string
		ev   proto.Value
		want state.Heard
		ok   bool
	}{
		{"the named sender's done", event(host, done), state.Heard{Restart: true, Of: of, From: host, State: proto.RestartDone, AtMS: 1234}, true},
		{"the named sender's refusal", event(host, refused), state.Heard{Restart: true, Of: of, From: host, State: proto.RestartRefused, Reason: "rate-limited", AtMS: 1234}, true},
		{"a roster member's", event(user(peer), done), state.Heard{}, false},
		{"the coordinator's", event(user(coord), done), state.Heard{}, false},
		{"another identity", event("@other-host:"+server, done), state.Heard{}, false},
	}
	for _, c := range cases {
		got, ok := restartHeardOf(judge, c.ev)
		if ok != c.ok || got != c.want {
			t.Errorf("%s: restartHeardOf = %+v, %v; want %+v, %v", c.name, got, ok, c.want, c.ok)
		}
	}
	judge.Roster = baseRoster()
	if _, ok := restartHeardOf(judge, event(host, done)); ok {
		t.Error("a receipt counted from a team record that names no receipt sender")
	}
}

// Plan 00003 Task 3.3: a model verdict event among the meta room's events is no restart receipt, even
// from the sender a receipt would be read from, and changes the answer for no event around it.
func TestAVerdictEventBetweenOtherMetaEventsChangesNoAnswer(t *testing.T) {
	host := "@desk-receipts:" + server
	roster := baseRoster()
	m := roster.Members[user(peer)]
	m.ReceiptSender = host
	roster.Members[user(peer)] = m
	judge := proto.Judge{Server: server, Self: user(me), Roster: roster}
	content, err := proto.ModelVerdictContent("below")
	check(t, err)
	for _, sender := range []string{host, user(peer), user(coord)} {
		v, err := proto.Parse([]byte(`{"type":"m.room.message","event_id":"$eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee","sender":"` + sender +
			`","origin_server_ts":1234,"content":` + string(content.Compact()) + `}`))
		check(t, err)
		if got, ok := restartHeardOf(judge, v); ok {
			t.Errorf("a verdict event of %s was read as a restart receipt: %+v", sender, got)
		}
	}
}
