package teamsync

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/team"
)

func TestEachSessionErrorOfTheHealthsIsNamedInOrder(t *testing.T) {
	hs := []team.Health{{SessionErr: "first ended"}, {}, {SessionErr: "second ended"}}
	got := announceStateNamed(hs, "", teamLogShown)
	first := strings.Index(got, `health 0: session error "first ended"`)
	second := strings.Index(got, `health 2: session error "second ended"`)
	if first < 0 || second < 0 || first > second {
		t.Errorf("want both session errors named, health 0 first; got %q", got)
	}
	if strings.Contains(got, "health 1:") {
		t.Errorf("a health with no session error is not named as one; got %q", got)
	}
}

func TestHealthsWithNoSessionErrorAreSaidSo(t *testing.T) {
	got := announceStateNamed([]team.Health{{}, {}}, "", teamLogShown)
	if !strings.Contains(got, "no health has a session error") {
		t.Errorf("want it said that no health has a session error; got %q", got)
	}
}

func TestNoHealthsAtAllAreSaidSo(t *testing.T) {
	got := announceStateNamed(nil, "", teamLogShown)
	if !strings.Contains(got, "no health has been reported") {
		t.Errorf("want it said that no health has been reported; got %q", got)
	}
}

func TestTheTeamLogIsNamedAfterTheHealths(t *testing.T) {
	got := announceStateNamed(nil, "one\ntwo\n", teamLogShown)
	if want := teamLogNamed("one\ntwo\n", teamLogShown); !strings.HasSuffix(got, want) {
		t.Errorf("want the text to end with the named log %q; got %q", want, got)
	}
}
