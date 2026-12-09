package fetch_test

import (
	"context"
	"errors"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/skills/fetch"
)

func TestListingFailuresAreFailures(t *testing.T) {
	g := repo(tag("v1.0.0", "o1"))
	g.refsErr = errors.New("listing failed")
	if _, err := latest(g, nil); !errors.Is(err, g.refsErr) {
		t.Fatal(err)
	}
	if _, err := (fetch.Fetcher{Git: g}).Resolve(context.Background(), "refs/tags/v1.0.0", nil); !errors.Is(err, g.refsErr) {
		t.Fatal(err)
	}
	g = repo(tag("v1.0.0", "o1"))
	g.fetchErr = errors.New("network down")
	if _, err := (fetch.Fetcher{Git: g}).Resolve(context.Background(), "refs/tags/v1.0.0", nil); !errors.Is(err, g.fetchErr) {
		t.Fatal(err)
	}
}

func TestAVerifyThatCouldNotJudgeIsAFailure(t *testing.T) {
	g := repo(tag("v1.0.0", "o1"))
	g.verifyErr = errors.New("ssh-keygen missing")
	if _, err := latest(g, nil); !errors.Is(err, fetch.ErrUnverified) || !errors.Is(err, g.verifyErr) {
		t.Fatal(err)
	}
}

func TestResolveRefusesAMovedTag(t *testing.T) {
	g := repo(tag("v1.0.0", "o-new"))
	_, err := fetch.Fetcher{Git: g}.Resolve(context.Background(), "refs/tags/v1.0.0", map[string]string{"refs/tags/v1.0.0": "o-old"})
	if !errors.Is(err, fetch.ErrTagMoved) {
		t.Fatal(err)
	}
}
