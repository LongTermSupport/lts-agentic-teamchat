package link

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/wire"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
)

// Issue 134: the log names each hook op after a start or resume, with its event and source and
// whether its facts were accepted, so a seat whose first hook never arrived, or was refused, shows
// it. It says which facts the op told by whether each is set, never their values.
func TestHookLogNamesSource(t *testing.T) {
	a := tid(t, "alpha")
	w := newHookWorld(t, a)
	args := w.args(wire.OpHookSessionStart)
	source := state.SourceResume
	args.Source = &source
	if _, done := w.hookCall(wire.OpHookSessionStart, args); done != `{"done":{"exit":0}}` {
		t.Fatalf("SessionStart answered %q", done)
	}
	log := w.log.String()
	want := "link: hook SessionStart (resume): facts accepted: socket told, transcript told, token told"
	if got := strings.Count(log, want); got != 1 {
		t.Errorf("the log has %q %d times, want once:\n%s", want, got, log)
	}
	for _, secret := range []string{heldToken, w.inboxSocket()} {
		if strings.Contains(log, secret) {
			t.Errorf("the log holds %q:\n%s", secret, log)
		}
	}
}
