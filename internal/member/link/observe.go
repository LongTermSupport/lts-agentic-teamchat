package link

import (
	"errors"
	"strings"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
)

// HookObserver is told the outcome of every hook the link answers: each accepted once, each
// refused once with the kind of its refusal, one of the Kind constants. A hook is accepted when
// its facts were taken and its answer made; it is refused when its payload was unusable, its
// facts were judged and refused, or the link could not answer it.
type HookObserver interface {
	HookAccepted()
	HookRefused(kind string)
}

// The closed set of a refusal's kinds.
const (
	// KindNotStarted: the keeper had not yet told the session's pid.
	KindNotStarted = "not-started"
	// KindChain: the caller does not descend from the session's process.
	KindChain = "chain"
	// KindSocket: the inbox socket is not a socket of the session's processes.
	KindSocket = "socket"
	// KindSecondClaude: a second Claude Code in a run that serves one.
	KindSecondClaude = "second-claude"
	// KindTranscript: the transcript is not the session's own.
	KindTranscript = "transcript"
	// KindSessionID: the session id is not the session's.
	KindSessionID = "session-id"
	// KindSource: the session source is not one the link knows.
	KindSource = "source"
	// KindFacts: the session's facts could not be written.
	KindFacts = "facts"
	// KindUnusable: the hook's payload was not usable.
	KindUnusable = "unusable"
	// KindSchema: the hook's arguments did not decode.
	KindSchema = "schema"
	// KindNoPID: the keeper's pid did not arrive within the op's deadline.
	KindNoPID = "no-pid"
	// KindOther: any other failure to answer.
	KindOther = "other"
)

// refusalKinds names a facts refusal's kind by the text of its template; the session id's
// carries a fill, so it is matched by what comes before it.
var refusalKinds = []struct {
	text, kind string
}{
	{string(msgNotStarted), KindNotStarted},
	{string(msgChain), KindChain},
	{string(msgSocket), KindSocket},
	{string(msgOneClaude), KindSecondClaude},
	{string(msgTranscript), KindTranscript},
	{strings.TrimSuffix(string(msgSessionID), "{}"), KindSessionID},
	{string(msgSource), KindSource},
	{string(msgFacts), KindFacts},
}

// kindOf is the kind of a hook's failure: a facts refusal by its template, any other KindOther.
func kindOf(err error) string {
	xe, ok := errors.AsType[*exits.Error](err)
	if !ok {
		return KindOther
	}
	for _, r := range refusalKinds {
		if strings.HasPrefix(xe.Message, r.text) {
			return r.kind
		}
	}
	return KindOther
}

// refused tells the observer of one refused hook; no observer is a no-op.
func (l *link) refused(kind string) {
	if l.cfg.Hooks != nil {
		l.cfg.Hooks.HookRefused(kind)
	}
}

// settle is where answerHook returns its error: it counts the hook once, as refused by the
// kind of err (an unusable payload being refused as such), or as accepted, and returns err.
func (l *link) settle(usable bool, err error) error {
	switch {
	case !usable:
		l.refused(KindUnusable)
	case err != nil:
		l.refused(kindOf(err))
	case l.cfg.Hooks != nil:
		l.cfg.Hooks.HookAccepted()
	}
	return err
}
