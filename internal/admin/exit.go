package admin

import (
	"errors"
	"slices"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"
	"github.com/LongTermSupport/lts-agentic-teamchat/declare"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/apply"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/backup"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/carry"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/host"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/host/lxc"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/restore"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/restore/drill"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/rooms"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/teamlock"
	"github.com/LongTermSupport/lts-agentic-teamchat/matrix"
)

// ExitCodeOf is C 3.3's exit code for a failure (RE9, AP11, CV3): a team lock held is 75; a
// child's failure is its class's code; drift the rooms engine, apply or the host steps refused,
// a verb's own refusal, a restore under way (RG2) or refused (RS15), a restore drill refused, a
// backup of a server not running, and an approve the gate refused, is 70, a homeserver that did not answer usably or
// kept rate-limiting, or was lost during a backup or a restore (RS15), is 69, anything else 1. The
// matrix client's own ExitCode is the member side's table and is not used (n2a-D13). An LXC
// member offline that the run targeted is 69, but only when every joined error is one: else the
// first error that is not offline decides (n3b-D3).
func ExitCodeOf(err error) term.ExitCode {
	if offline(err) {
		if err = decisive(err); offline(err) {
			return ExitUnreachable
		}
	}
	if code, ok := verbExit(err); ok {
		return code
	}
	if e, ok := errors.AsType[*rooms.Error](err); ok && e.Drift {
		return ExitRefused
	}
	if e, ok := errors.AsType[*apply.Error](err); ok && e.Drift {
		return ExitRefused
	}
	if e, ok := errors.AsType[*declare.RefusedError](err); ok && e != nil {
		return ExitRefused
	}
	return term.ExitFailure
}

// verbExit is the code of a failure the verbs' own layer names: the lock and its guard, a lost
// homeserver, the child, a refusal of a verb's or of the host steps. A lost homeserver comes
// before the child, so a backup's or the matrix client's 69 wins over any child error it wraps
// (RS15); a child that answered keeps its own class's code.
func verbExit(err error) (term.ExitCode, bool) {
	if errors.Is(err, teamlock.ErrBusy) {
		return ExitBusy, true
	}
	if slices.ContainsFunc(refusedSentinels, func(s error) bool { return errors.Is(err, s) }) {
		return ExitRefused, true
	}
	if errors.Is(err, backup.ErrLost) || errors.Is(err, matrix.ErrUnreachable) || errors.Is(err, matrix.ErrRateLimited) {
		return ExitUnreachable, true
	}
	if e, ok := errors.AsType[*ChildError](err); ok {
		return classExit[e.Class], true
	}
	if e, ok := errors.AsType[*refusal](err); ok && e != nil {
		return ExitRefused, true
	}
	if e, ok := errors.AsType[*configError](err); ok && e != nil {
		return ExitConfig, true
	}
	if e, ok := errors.AsType[*host.Error](err); ok && e.Drift {
		return ExitRefused, true
	}
	return 0, false
}

// refusedSentinels are the other layers' refusals that are 70: a restore under way (RG2) or
// refused (RS15), a restore drill refused, a backup of a server not running, a carry record
// present (SG1, SG3) and a carry verb's refusal.
var refusedSentinels = []error{restore.ErrPending, restore.ErrRefused, drill.ErrRefused, backup.ErrNotRunning, carry.ErrSealed, carry.ErrRefused}

func offline(err error) bool {
	e, ok := errors.AsType[*lxc.OfflineError](err)
	return ok && e != nil
}

// decisive is n3b-D3's error of a join: the first, depth first, that is not offline, or err when
// every one is. A wrap is followed down to the join it holds.
func decisive(err error) error {
	if w, ok := err.(interface{ Unwrap() error }); ok {
		if inner := w.Unwrap(); offline(inner) {
			return decisive(inner)
		}
		return err
	}
	j, ok := err.(interface{ Unwrap() []error })
	if !ok {
		return err
	}
	for _, e := range j.Unwrap() {
		if d := decisive(e); !offline(d) {
			return d
		}
	}
	return err
}
