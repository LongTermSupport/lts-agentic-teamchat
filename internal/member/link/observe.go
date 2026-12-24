package link

import (
	"errors"
	"strings"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
)

// HookObserver is told the outcome of every hook the link answers: each accepted once, each
// refused once with the kind of its refusal, one of the Kind constants. A hook is accepted when
// its facts were taken, whether or not its answer then succeeded: accepted facts are the sign that
// the session's own Claude Code ran it. It is refused when its payload was unusable, its facts
// were judged and refused, or the link could not take them. A pre-tool-use hook skips the check
// that judges the facts, so it is told as ToolHook, neither accepted nor refused; so is a session
// end of reason clear or resume, which judges none.
type HookObserver interface {
	HookAccepted()
	HookRefused(kind string)
	ToolHook()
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

// observers are who is told each hook's outcome: the config's observer, and the engine's, whose
// liveness alarm counts them. The engine is absent only before the launch made it.
func (l *link) observers() []HookObserver {
	var out []HookObserver
	if l.cfg.Hooks != nil {
		out = append(out, l.cfg.Hooks)
	}
	if l.eng != nil {
		out = append(out, l.eng.HookObserver())
	}
	return out
}

// refused tells the observers of one refused hook.
func (l *link) refused(kind string) {
	for _, o := range l.observers() {
		o.HookRefused(kind)
	}
}

// toolHook tells the observers of one pre-tool-use hook.
func (l *link) toolHook() {
	for _, o := range l.observers() {
		o.ToolHook()
	}
}

// settle is where answerHook returns its error: it counts the hook once and returns err. A hook is
// refused by the kind of err when its payload was unusable (as such) or its facts were refused
// (accepted false); it is accepted when err is nil or the facts were accepted (accepted true) and
// a later step of the answer failed.
func (l *link) settle(usable, accepted bool, err error) error {
	switch {
	case !usable:
		l.refused(KindUnusable)
	case errors.Is(err, errNoFactsJudged):
		l.toolHook()
		return nil
	case err != nil && !accepted:
		l.refused(kindOf(err))
	default:
		for _, o := range l.observers() {
			o.HookAccepted()
		}
	}
	return err
}
