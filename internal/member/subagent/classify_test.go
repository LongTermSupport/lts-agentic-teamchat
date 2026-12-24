package subagent

import (
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/member/cli"
)

// Every verb of the table is judged: a verb added to cli.Verbs() with no row here fails this
// test, so a new speaking verb cannot reach a sub-agent unclassified.
func TestEveryVerbIsClassified(t *testing.T) {
	for _, v := range cli.Verbs() {
		if _, ok := byName[v.Name]; !ok {
			t.Errorf("verb %q has no classification in subagent.byName", v.Name)
		}
	}
	for name := range byName {
		if !slices.ContainsFunc(cli.Verbs(), func(v cli.Verb) bool { return v.Name == name }) {
			t.Errorf("classification %q names no verb of cli.Verbs()", name)
		}
	}
}

func TestClassify(t *testing.T) {
	rows := []struct {
		name    string
		verb    []string
		args    []string
		denied  bool
		inReply string
	}{
		{"say", []string{"say"}, nil, true, "say"},
		{"ping", []string{"ping"}, nil, true, "ping"},
		{"restart", []string{"restart"}, nil, true, "restart"},
		{"batch", []string{"batch"}, nil, true, "batch"},
		{"report", []string{"report"}, nil, true, "report"},
		{"ask-human", []string{"ask-human"}, nil, true, "ask-human"},
		{"thread", []string{"thread"}, nil, true, "thread"},
		{"recv consumes the inbox", []string{"recv"}, nil, true, "recv"},
		{"inbox reads", []string{"inbox"}, nil, false, ""},
		{"status reads", []string{"status"}, nil, false, ""},
		{"questions lists", []string{"questions"}, []string{"--team", "t"}, false, ""},
		{"questions digest speaks", []string{"questions"}, []string{"--digest"}, true, "questions"},
		{"work list reads", []string{"work"}, []string{"list"}, false, ""},
		{"work add changes", []string{"work"}, []string{"add"}, true, "work"},
		{"work done changes", []string{"work"}, []string{"done"}, true, "work"},
		{"brief speaks", []string{"brief"}, []string{"--to", "seat-c"}, true, "brief"},
		{"a two-word verb", []string{"seat", "handle"}, nil, true, "seat handle"},
		{"kit assemble", []string{"kit", "assemble"}, nil, true, "kit assemble"},
		{"skills check", []string{"skills", "check"}, nil, true, "skills check"},
		{"an unknown verb is denied", []string{"frobnicate"}, nil, true, "frobnicate"},
		{"no verb is denied", nil, nil, true, ""},
	}
	for _, r := range rows {
		t.Run(r.name, func(t *testing.T) {
			got := Classify(r.verb, r.args)
			if got.Deny != r.denied {
				t.Fatalf("Classify(%v, %v) = %+v, want deny %v", r.verb, r.args, got, r.denied)
			}
			if r.denied && !strings.Contains(got.Reason, "final reply") {
				t.Errorf("the reason does not send the sub-agent to its final reply: %q", got.Reason)
			}
			if r.denied && !strings.Contains(got.Reason, r.inReply) {
				t.Errorf("the reason does not name %q: %q", r.inReply, got.Reason)
			}
		})
	}
}

func TestEveryAdminVerbIsDenied(t *testing.T) {
	for _, bin := range []string{"teamchat-admin", "teamchat-loadgen"} {
		if got := ClassifyBinary(bin, []string{"anything"}); !got.Deny {
			t.Errorf("%s was allowed: %+v", bin, got)
		}
	}
}

// A refusal names the verb and the final reply and nothing of the seat: no digit (a seat number),
// no `+` (a handle's separator) and no `!` or `#` (a room's or an event's sigil).
func TestARefusalCarriesNothingOfTheSeat(t *testing.T) {
	for _, v := range cli.Verbs() {
		got := Classify([]string{v.Name}, nil)
		if !got.Deny {
			continue
		}
		if strings.ContainsAny(got.Reason, "0123456789+!#@") {
			t.Errorf("the refusal of %q carries a seat, handle or room character: %q", v.Name, got.Reason)
		}
	}
	for _, text := range []string{"frobnicate", "x1"} {
		if got := Classify([]string{text}, nil); strings.ContainsAny(strings.ReplaceAll(got.Reason, text, ""), "0123456789+!#@") {
			t.Errorf("the refusal of an unknown verb %q carries a seat character: %q", text, got.Reason)
		}
	}
}
