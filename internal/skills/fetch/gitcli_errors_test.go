package fetch_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/skills"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/skills/fetch"
)

func TestRealGitConfigurationFailuresAreFailures(t *testing.T) {
	r := newRealRepo(t)
	ctx := t.Context()
	for _, remote := range []string{"", "--upload-pack=x"} {
		if err := (fetch.GitCLI{Dir: r.clone, Remote: remote}).Fetch(ctx); err == nil {
			t.Errorf("remote %q fetched", remote)
		}
	}
	if _, err := (fetch.GitCLI{Dir: r.clone}).Verify(ctx, "refs/tags/v1.0.0"); err == nil {
		t.Error("verified with no allowed signers")
	}
	g := fetch.GitCLI{Dir: filepath.Join(r.keys, "not-a-repository"), AllowedSigners: r.signers}
	if _, err := g.Refs(ctx); err == nil {
		t.Error("listed refs of a directory that is no repository")
	}
	if _, err := g.ReadFiles(ctx, "deadbeef", skills.Required); err == nil {
		t.Error("read files of a missing object")
	}
}

func TestRealGitVerifyOfAMissingTagIsAnErrorNotAVerdict(t *testing.T) {
	r := newRealRepo(t)
	g := fetch.GitCLI{Dir: r.clone, Remote: r.origin, AllowedSigners: r.signers}
	if v, err := g.Verify(context.Background(), "refs/tags/v7.7.7"); err == nil {
		t.Fatalf("a verdict %d for a tag that does not exist", v)
	}
}

func TestRealGitWithNoTagsListsNone(t *testing.T) {
	r := newRealRepo(t)
	refs, err := fetch.GitCLI{Dir: r.clone}.Refs(context.Background())
	if err != nil || len(refs) != 0 {
		t.Fatalf("%v %v", refs, err)
	}
}
