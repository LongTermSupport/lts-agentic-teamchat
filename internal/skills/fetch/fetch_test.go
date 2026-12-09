package fetch_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/skills"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/skills/fetch"
)

// fakeGit is a skill repository in memory.
type fakeGit struct {
	refs     []fetch.Ref
	verdicts map[string]fetch.Verdict // by ref name; a missing one is Good
	files    map[string]map[string][]byte
	fetchErr error
	verified []string
	readErr  error

	refsErr   error
	verifyErr error
}

func (g *fakeGit) Fetch(context.Context) error { return g.fetchErr }

func (g *fakeGit) Refs(context.Context) ([]fetch.Ref, error) { return g.refs, g.refsErr }

func (g *fakeGit) Verify(_ context.Context, ref string) (fetch.Verdict, error) {
	g.verified = append(g.verified, ref)
	if g.verifyErr != nil {
		return 0, g.verifyErr
	}
	if v, ok := g.verdicts[ref]; ok {
		return v, nil
	}
	return fetch.Good, nil
}

func (g *fakeGit) ReadFiles(_ context.Context, object string, names []string) (map[string][]byte, error) {
	if g.readErr != nil {
		return nil, g.readErr
	}
	out := map[string][]byte{}
	for _, n := range names {
		out[n] = g.files[object][n]
	}
	return out, nil
}

func tag(name, object string) fetch.Ref {
	return fetch.Ref{Name: "refs/tags/" + name, Type: fetch.Annotated, Object: object}
}

func content(tagText string) map[string][]byte {
	return map[string][]byte{
		skills.Member:      []byte("member " + tagText),
		skills.Coordinator: []byte("coordinator " + tagText),
		skills.Liaison:     []byte("liaison " + tagText),
	}
}

func repo(refs ...fetch.Ref) *fakeGit {
	g := &fakeGit{refs: refs, verdicts: map[string]fetch.Verdict{}, files: map[string]map[string][]byte{}}
	for _, r := range refs {
		g.files[r.Object] = content(r.Name)
	}
	return g
}

func latest(g *fakeGit, accepted map[string]string) (fetch.Result, error) {
	return fetch.Fetcher{Git: g}.Latest(context.Background(), accepted)
}

func TestLatestTakesTheNewestBySemanticVersion(t *testing.T) {
	g := repo(tag("v1.2.0", "o1"), tag("v1.10.0", "o2"), tag("v1.9.9", "o3"))
	res, err := latest(g, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Skills.Version != "v1.10.0" || res.Tag != "refs/tags/v1.10.0" || res.Object != "o2" {
		t.Fatalf("%+v", res)
	}
	if string(res.Skills.Files[skills.Coordinator]) != "coordinator refs/tags/v1.10.0" {
		t.Fatalf("%s", res.Skills.Files[skills.Coordinator])
	}
	if err := res.Skills.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestLatestSkipsPrereleasesAsNotStable(t *testing.T) {
	g := repo(tag("v1.0.0", "o1"), tag("v2.0.0-rc1", "o2"))
	res, err := latest(g, nil)
	if err != nil || res.Skills.Version != "v1.0.0" {
		t.Fatalf("%+v %v", res, err)
	}
}

func TestLatestWithNoStableTagIsRefused(t *testing.T) {
	if _, err := latest(repo(tag("v2.0.0-rc1", "o")), nil); !errors.Is(err, fetch.ErrNoStableTag) {
		t.Fatal(err)
	}
}

func TestUnsignedTagIsRefusedByName(t *testing.T) {
	g := repo(tag("v1.0.0", "o1"))
	g.verdicts["refs/tags/v1.0.0"] = fetch.Unsigned
	if _, err := latest(g, nil); !errors.Is(err, fetch.ErrUnsigned) {
		t.Fatal(err)
	}
}

func TestTagSignedByAnotherKeyIsRefusedByName(t *testing.T) {
	g := repo(tag("v1.0.0", "o1"))
	g.verdicts["refs/tags/v1.0.0"] = fetch.WrongSigner
	if _, err := latest(g, nil); !errors.Is(err, fetch.ErrWrongSigner) {
		t.Fatal(err)
	}
}

func TestLightweightTagIsRefusedByName(t *testing.T) {
	g := repo(fetch.Ref{Name: "refs/tags/v1.0.0", Type: fetch.Lightweight, Object: "o1"})
	if _, err := latest(g, nil); !errors.Is(err, fetch.ErrLightweight) {
		t.Fatal(err)
	}
}

func TestMovedTagIsRefusedByName(t *testing.T) {
	g := repo(tag("v1.0.0", "o-new"))
	_, err := latest(g, map[string]string{"refs/tags/v1.0.0": "o-old"})
	if !errors.Is(err, fetch.ErrTagMoved) {
		t.Fatal(err)
	}
}

func TestAnOlderTagThatMovedIsRefusedToo(t *testing.T) {
	g := repo(tag("v1.0.0", "o-new"), tag("v1.1.0", "o2"))
	_, err := latest(g, map[string]string{"refs/tags/v1.0.0": "o-old"})
	if !errors.Is(err, fetch.ErrTagMoved) {
		t.Fatal(err)
	}
}

func TestAnUnmovedAcceptedTagPasses(t *testing.T) {
	g := repo(tag("v1.0.0", "o1"))
	if _, err := latest(g, map[string]string{"refs/tags/v1.0.0": "o1"}); err != nil {
		t.Fatal(err)
	}
}

func TestABranchTipIsRefusedByName(t *testing.T) {
	g := repo(tag("v1.0.0", "o1"))
	g.refs = append(g.refs, fetch.Ref{Name: "refs/heads/main", Type: fetch.Commit, Object: "o9"})
	if _, err := latest(g, nil); !errors.Is(err, fetch.ErrNotATag) {
		t.Fatal(err)
	}
}

func TestMalformedTagsAreRefusedByName(t *testing.T) {
	for _, name := range []string{"v1.2", "1.2.3", "release", "v01.2.3", "v1.2.3.4", "v1.2.3-", "v1.2.x"} {
		if _, err := latest(repo(tag(name, "o")), nil); !errors.Is(err, fetch.ErrMalformedTag) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// A newer tag that fails is a refusal naming it, never a fall back to an older good tag.
func TestANewerFailingTagDoesNotFallBack(t *testing.T) {
	g := repo(tag("v1.0.0", "o1"), tag("v1.1.0", "o2"))
	g.verdicts["refs/tags/v1.1.0"] = fetch.Unsigned
	_, err := latest(g, nil)
	if !errors.Is(err, fetch.ErrUnsigned) {
		t.Fatal(err)
	}
	if got := err.Error(); !strings.Contains(got, "v1.1.0") {
		t.Fatalf("the refusal does not name the tag: %s", got)
	}
	for _, v := range g.verified {
		if v == "refs/tags/v1.0.0" {
			t.Fatal("the older tag was tried")
		}
	}
}

func TestFetchAndReadFailuresAreFailures(t *testing.T) {
	g := repo(tag("v1.0.0", "o1"))
	g.fetchErr = errors.New("network down")
	if _, err := latest(g, nil); !errors.Is(err, g.fetchErr) {
		t.Fatal(err)
	}
	g = repo(tag("v1.0.0", "o1"))
	g.readErr = errors.New("read failed")
	if _, err := latest(g, nil); !errors.Is(err, g.readErr) {
		t.Fatal(err)
	}
}

func TestAnUnknownVerdictIsAFailure(t *testing.T) {
	g := repo(tag("v1.0.0", "o1"))
	g.verdicts["refs/tags/v1.0.0"] = fetch.Verdict(99)
	if _, err := latest(g, nil); err == nil {
		t.Fatal("a verdict that is not good passed")
	}
}

func TestAMissingSkillFileIsRefused(t *testing.T) {
	g := repo(tag("v1.0.0", "o1"))
	delete(g.files["o1"], skills.Liaison)
	if _, err := latest(g, nil); !errors.Is(err, skills.ErrIncomplete) {
		t.Fatal(err)
	}
}

func TestResolveAPinnedTag(t *testing.T) {
	g := repo(tag("v1.0.0", "o1"), tag("v1.1.0", "o2"))
	res, err := fetch.Fetcher{Git: g}.Resolve(context.Background(), "refs/tags/v1.0.0", nil)
	if err != nil || res.Skills.Version != "v1.0.0" {
		t.Fatalf("%+v %v", res, err)
	}
	for _, ref := range []string{"refs/heads/main", "main", "v1.0.0", "refs/tags/v1.0.0-rc1", "refs/tags/v9.9.9"} {
		if _, err := (fetch.Fetcher{Git: g}).Resolve(context.Background(), ref, nil); err == nil {
			t.Errorf("%s resolved", ref)
		}
	}
	if _, err := (fetch.Fetcher{Git: g}).Resolve(context.Background(), "refs/heads/main", nil); !errors.Is(err, fetch.ErrNotATag) {
		t.Error("a branch is not refused as not a tag")
	}
	if _, err := (fetch.Fetcher{Git: g}).Resolve(context.Background(), "refs/tags/v1.0.0-rc1", nil); !errors.Is(err, fetch.ErrNotStable) {
		t.Error("a pre-release pin is not refused as not stable")
	}
}
