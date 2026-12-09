package skills_test

import (
	"errors"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/skills"
)

func full() skills.Skills {
	return skills.Skills{Version: "v1.2.3", Files: map[string][]byte{
		skills.Member:      []byte("member"),
		skills.Coordinator: []byte("coordinator"),
		skills.Liaison:     []byte("liaison"),
	}}
}

func TestValidateAcceptsAFullSet(t *testing.T) {
	s := full()
	if err := s.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestValidateRefusesAMissingOrEmptyFile(t *testing.T) {
	for _, name := range []string{skills.Member, skills.Coordinator, skills.Liaison} {
		missing := full()
		delete(missing.Files, name)
		if err := missing.Validate(); !errors.Is(err, skills.ErrIncomplete) {
			t.Errorf("missing %s: %v", name, err)
		}
		empty := full()
		empty.Files[name] = nil
		if err := empty.Validate(); !errors.Is(err, skills.ErrIncomplete) {
			t.Errorf("empty %s: %v", name, err)
		}
	}
}

func TestValidateRefusesAnUnknownFileAndNoVersion(t *testing.T) {
	extra := full()
	extra.Files["other/SKILL.md"] = []byte("x")
	if err := extra.Validate(); !errors.Is(err, skills.ErrIncomplete) {
		t.Errorf("unknown file: %v", err)
	}
	none := full()
	none.Version = ""
	if err := none.Validate(); !errors.Is(err, skills.ErrIncomplete) {
		t.Errorf("no version: %v", err)
	}
}
