package forge_test

import (
	"errors"
	"net/http"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/forge"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// A forge check that ends unresolved names its cause (proto.ForgeCauses), and says whether a
// retry could change it (Final): a repository the account cannot read answers 404, and a
// missing login stays missing.
func TestUnresolvedNamesItsCause(t *testing.T) {
	cases := []struct {
		name    string
		setup   func(r *rig)
		wantErr error
		want    forge.Result
	}{
		{
			"repository 404 is not found or no access, final", func(r *rig) { r.gh.json(tool, 404, `{}`) }, nil,
			forge.Result{Outcome: proto.ReasonUnresolved, Cause: proto.CauseNotFound, Final: true},
		},
		{
			"repository plain 403 may pass: held, not final", func(r *rig) { r.gh.json(tool, http.StatusForbidden, `{}`) }, nil,
			forge.Result{Outcome: proto.ReasonUnresolved, Cause: proto.CauseForgeDown},
		},
		{"a 403 whose body says secondary rate limit is forge-rate", func(r *rig) {
			r.gh.json(tool, http.StatusForbidden, `{"message":"You have exceeded a secondary rate limit."}`)
		}, nil, forge.Result{Outcome: proto.ReasonForgeRate}},
		{
			"gh auth token failing for another reason is transient",
			func(r *rig) { r.run.On(ghArgv, execx.Result{ExitCode: 1, Stderr: []byte("keyring is locked")}) }, forge.ErrLogin,
			forge.Result{Outcome: proto.ReasonUnresolved, Cause: proto.CauseForgeDown},
		},
		{
			"repository 502 is the forge down", func(r *rig) { r.gh.json(tool, http.StatusBadGateway, `{}`) }, forge.ErrDown,
			forge.Result{Outcome: proto.ReasonUnresolved, Cause: proto.CauseForgeDown},
		},
		{"a compare that 404s may be a push still arriving: not final", func(r *rig) {
			r.acme()
			r.gh.json(compare(tool, "main", sha), 404, `{}`)
		}, nil, forge.Result{Outcome: proto.ReasonUnresolved, Cause: proto.CauseNotFound}},
		{"a compare that 500s is the forge down, not final", func(r *rig) {
			r.acme()
			r.gh.json(compare(tool, "main", sha), 500, `{}`)
		}, nil, forge.Result{Outcome: proto.ReasonUnresolved, Cause: proto.CauseForgeDown}},
		{
			"a refused credential twice is no login, final", func(r *rig) { r.gh.json(tool, http.StatusUnauthorized, `{}`) }, nil,
			forge.Result{Outcome: proto.ReasonUnresolved, Cause: proto.CauseNoLogin, Final: true},
		},
		{
			"no gh login is final", func(r *rig) { r.run.On(ghArgv, execx.Result{ExitCode: 1, Stderr: []byte("not logged in")}) }, forge.ErrLogin,
			forge.Result{Outcome: proto.ReasonUnresolved, Cause: proto.CauseNoLogin, Final: true},
		},
		{"a rate answer is its own reason, with no cause", func(r *rig) {
			r.gh.route(tool, func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Retry-After", "3600")
				w.WriteHeader(http.StatusTooManyRequests)
			})
		}, nil, forge.Result{Outcome: proto.ReasonForgeRate}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := newRig(t)
			c.setup(r)
			got, err := r.check(t, need(t, commitRef("acme/tool", sha), orgForge(), ""), orgForge())
			if c.wantErr == nil && err != nil || c.wantErr != nil && !errors.Is(err, c.wantErr) {
				t.Fatalf("error = %v, want %v", err, c.wantErr)
			}
			if got != c.want {
				t.Fatalf("Check = %+v, want %+v", got, c.want)
			}
		})
	}
}

func TestDownAnswersAtOnceWithItsCause(t *testing.T) {
	r := newRig(t)
	r.gh.json(tool, http.StatusBadGateway, `{}`)
	n := need(t, commitRef("acme/tool", sha), orgForge(), "")
	if _, err := r.check(t, n, orgForge()); !errors.Is(err, forge.ErrDown) {
		t.Fatalf("a 502: %v", err)
	}
	res, err := r.check(t, n, orgForge())
	want := forge.Result{Outcome: proto.ReasonUnresolved, Cause: proto.CauseForgeDown}
	if !errors.Is(err, forge.ErrDown) || res != want {
		t.Fatalf("within the down window = %+v, %v; want %+v, ErrDown", res, err, want)
	}
}

func TestNoConnectionIsTheForgeDown(t *testing.T) {
	r := newRig(t)
	r.gh.srv.Close()
	res, err := r.check(t, need(t, commitRef("acme/tool", sha), orgForge(), ""), orgForge())
	want := forge.Result{Outcome: proto.ReasonUnresolved, Cause: proto.CauseForgeDown}
	if !errors.Is(err, forge.ErrDown) || res != want {
		t.Fatalf("no connection = %+v, %v; want %+v", res, err, want)
	}
}

func TestAProvenCheckNamesNoCause(t *testing.T) {
	r := newRig(t)
	r.acme()
	r.gh.json(compare(tool, "main", sha), 200, status("identical"))
	res, err := r.check(t, need(t, commitRef("acme/tool", sha), orgForge(), ""), orgForge())
	if err != nil || res != (forge.Result{Outcome: forge.Proven}) {
		t.Fatalf("Check = %+v, %v", res, err)
	}
}
