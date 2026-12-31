package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/wire"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// A send refusal's message names its cause and the next step; the reason is the object's code
// alone (fedora-desktop#421, rule project_refusal_reason_text).
const (
	msgVersion  exits.Template = "the message's wire version is not the team's; this is a bug: tell a human"
	msgSchema   exits.Template = "the message's form is not one its verb allows: an answer (ack, nack, done, blocked) goes with teamchat reply <ping id> --verb, any other verb with teamchat ping"
	msgSize     exits.Template = "the message is over the protocol's size limit; shorten the text or name fewer addressees"
	msgEdit     exits.Template = "an edit is not a message a member sends; this is a bug: tell a human"
	msgSender   exits.Template = "this member is not an active agent of team {}, so it sends nothing there; run status"
	msgRole     exits.Template = "this member's role may not send that; teamchat help names who sends each verb"
	msgProbe    exits.Template = "{} is the probe's verb; no member sends it"
	msgTarget   exits.Template = "an addressee is not one this message may go to (parked, gone, the sender itself, named twice, or too many); run status for the members"
	msgVerb     exits.Template = "the verb is not one of the protocol's; teamchat help ping lists them"
	msgStale    exits.Template = "the message is older than its verb's timeout; send it again"
	msgLeak     exits.Template = "the text holds what looks like a secret (a token or a key); remove it and send again"
	msgLeakAt   exits.Template = "line {} of the text holds what looks like a secret (rule {}); remove it and send again"
	msgBody     exits.Template = "the text is not in its room's form; teamchat help names each verb's form"
	msgBodyWhy  exits.Template = "the text is not in its room's form: {}; teamchat help names each verb's form"
	msgNoReason exits.Template = "teamchat refused the send for a reason it does not explain; this is a bug: tell a human"

	msgRefMissing     exits.Template = "{} needs {}: one of {}"
	msgRefMissingEcho exits.Template = "{} needs {}: one of {}; the ping it answers carried {}, which an answer normally gives back"
	msgRefForbidden   exits.Template = "{} takes no reference; drop {}"
	msgRefForm        exits.Template = "{} takes a reference of the form {}; {} is not one"
	msgRefBranch      exits.Template = "--branch goes only with a path: or commit: reference, and must be a branch name"
	msgRefExcluded    exits.Template = "{} is in a repository team {} excludes; reference another repository"
	msgRefNotListed   exits.Template = "{} is outside team {}'s repositories, and {} takes only theirs; reference a repository the team lists"
	msgRefPathPrefix  exits.Template = "{} is outside team {}'s path prefixes; reference a path under one of them"
	msgRefAllowlist   exits.Template = "{} is outside what team {} allows references to; reference one of the team's repositories"
	msgRefUnexplained exits.Template = "{} does not fit {}; teamchat help ping and teamchat help reply list each verb's reference forms"
)

// The ways a sender gives a reference: reply's flag, and ping's argument after the verb.
const (
	refFlag = "--ref"
	refArg  = "a reference after the verb"
)

// refAsked is what a send asked of its reference, for its refusal's message: the verb, how a
// reference is given, the reference sent, and for an answer the reference of the ping it
// answers when it is known. The zero value is a send re-checked from the queue.
type refAsked struct {
	verb, how, sent, pinged string
}

// plainRefusals are the reasons whose message needs no fill: the code and template of each.
var plainRefusals = map[string]struct {
	code string
	msg  exits.Template
}{
	proto.ReasonVersion:    {exits.CodeSchema, msgVersion},
	proto.ReasonSchema:     {exits.CodeSchema, msgSchema},
	proto.ReasonSize:       {exits.CodeSize, msgSize},
	proto.ReasonEdit:       {exits.CodeSchema, msgEdit},
	proto.ReasonRole:       {exits.CodeRole, msgRole},
	proto.ReasonTarget:     {exits.CodeTarget, msgTarget},
	proto.ReasonVerb:       {exits.CodeVerb, msgVerb},
	proto.ReasonStale:      {exits.CodeSchema, msgStale},
	proto.ReasonSecret:     {exits.CodeSecret, msgLeak},
	proto.ReasonBody:       {exits.CodeBody, msgBody},
	proto.ReasonDuplicate:  {exits.CodeDuplicate, msgDuplicate},
	proto.ReasonForgeRate:  {exits.CodeForgeRate, msgForgeRate},
	proto.ReasonUnresolved: {exits.CodeForge, msgUnresolved},
	proto.ReasonProvenance: {exits.CodeProvenance, msgProvenance},
}

// refusal is a composer's or Admit's refusal as the send's exit (A 7.6's send refusals, B
// 2.2.4), each reason with its own message; any other error is returned as it is.
func refusal(t paths.TeamID, err error) error {
	return refusalFor(t, err, refAsked{})
}

// refusalFor is refusal for a send that asked asked of its reference.
func refusalFor(t paths.TeamID, err error, asked refAsked) error {
	re, ok := errors.AsType[*proto.RefusalError](err)
	if !ok {
		return err
	}
	if verb, probes := proto.ProbeOnlyVerb(re.Detail); probes && re.Reason == proto.ReasonRole {
		return exits.New(exits.CodeRole, &t, msgProbe, exits.Name(verb))
	}
	if re.Reason == proto.ReasonBody && re.Detail != "" {
		return exits.New(exits.CodeBody, &t, msgBodyWhy, exits.Said(re.Detail))
	}
	if re.Reason == proto.ReasonSecret && re.Line > 0 {
		return exits.New(exits.CodeSecret, &t, msgLeakAt, exits.Count(int64(re.Line)), exits.Name(re.Detail))
	}
	if p, plain := plainRefusals[re.Reason]; plain {
		return exits.New(p.code, &t, p.msg)
	}
	switch re.Reason {
	case proto.ReasonSender:
		return exits.New(exits.CodeRole, &t, msgSender, exits.Team(t))
	case proto.ReasonRate:
		return exits.New(exits.CodeRate, &t, msgRate, exits.Team(t))
	case proto.ReasonRef, proto.ReasonAllowlist, proto.ReasonExcluded:
		return refRefusal(t, re, asked)
	}
	return exits.New(exits.CodeInternal, &t, msgNoReason)
}

// refRefusal is a reference refusal's message, chosen by its cause (the refusal's Detail).
func refRefusal(t paths.TeamID, re *proto.RefusalError, asked refAsked) *exits.Error {
	verb, how, sent := words(asked.verb, "the verb"), words(asked.how, "a reference"), refName(asked.sent)
	team := exits.Team(t)
	cause := re.Detail
	if re.Reason == proto.ReasonExcluded {
		cause = proto.RefCauseExcluded
	}
	switch cause {
	case proto.RefCauseMissing:
		if asked.pinged != "" {
			return exits.New(exits.CodeRef, &t, msgRefMissingEcho, verb, how, refForms(asked.verb), exits.Name(asked.pinged))
		}
		return exits.New(exits.CodeRef, &t, msgRefMissing, verb, how, refForms(asked.verb))
	case proto.RefCauseForbidden:
		return exits.New(exits.CodeRef, &t, msgRefForbidden, verb, how)
	case proto.RefCauseForm:
		return exits.New(exits.CodeRef, &t, msgRefForm, verb, refForms(asked.verb), sent)
	case proto.RefCauseBranch:
		return exits.New(exits.CodeRef, &t, msgRefBranch)
	case proto.RefCauseExcluded:
		return exits.New(exits.CodeRef, &t, msgRefExcluded, sent, team)
	case proto.RefCauseNotListed:
		return exits.New(exits.CodeRef, &t, msgRefNotListed, sent, team, verb)
	case proto.RefCausePathPrefix:
		return exits.New(exits.CodeRef, &t, msgRefPathPrefix, sent, team)
	}
	if re.Reason == proto.ReasonAllowlist {
		return exits.New(exits.CodeRef, &t, msgRefAllowlist, sent, team)
	}
	return exits.New(exits.CodeRef, &t, msgRefUnexplained, sent, verb)
}

// words is s as a fill, or fallback for none.
func words(s, fallback string) exits.Fill {
	if s == "" {
		return exits.Words(fallback)
	}
	if s == refFlag {
		return exits.Name(s)
	}
	return exits.Words(s)
}

// refName is a reference sent as a fill, or "the reference" for none.
func refName(ref string) exits.Fill {
	if ref == "" {
		return exits.Words("the reference")
	}
	return exits.Name(ref)
}

// refForms are the spellings of the forms verb's reference may take, every form for a verb the
// protocol does not name.
func refForms(verb string) exits.Fill {
	forms := proto.RefForms
	if rule, known := proto.Verbs[verb]; known {
		forms = rule.RefForms()
	}
	fills := make([]exits.Fill, 0, len(forms))
	for _, form := range forms {
		fills = append(fills, exits.Name(proto.RefSpellings[form]))
	}
	return exits.Join(" or ", fills...)
}

const (
	msgMailAccount exits.Template = "this seat is a mail account: it serves verify and status only, not {}"
	msgRoomSeat    exits.Template = "this seat is the comms room seat: it posts only the closed-form mail notice, so {} is not for it"
	msgMailAlone   exits.Template = "team {} is a comms seat that was taken down: a comms seat's engine holds that one team only"
)

// commsAllowed are the only ops a mail account's engine serves (Plan 00024 Task 1.12), and
// roomSeatAllowed the only ones the room seat's does (Task 1.6): the reads that carry no words of
// its own, and the harness's hooks. Each is an allow-list: an op added to the link later is refused
// here until someone allows it on purpose.
var (
	commsAllowed    = []string{wire.OpVerify, wire.OpStatus}
	roomSeatAllowed = []string{
		wire.OpRecv, wire.OpInbox, wire.OpStatus, wire.OpWait, wire.OpVerify, wire.OpMailNotice,
		wire.OpHookSessionStart, wire.OpHookPrompt, wire.OpHookStop, wire.OpHookSessionEnd, wire.OpHookPreToolUse,
	}
)

// kind is h's seat's comms kind: its bundle's at the add, or what its team has learned since (a
// bundle that was torn at the add and read later). "" for an ordinary seat.
func (h *held) kind() string {
	if h.commsKind != "" {
		return h.commsKind
	}
	if h.team != nil {
		return h.team.CommsKind()
	}
	return ""
}

// isMail is whether h's seat is a mail account. It stays true for the life of the team, taken down
// or not: that is a different question from whether the team still counts toward the one-team rule
// (countsAsComms).
func (h *held) isMail() bool { return proto.IsMailKind(h.kind()) }

// isCommsSeat is whether h's seat is any seat of the comms channel that the engine holds alone: a
// mail account or the room seat. The allow-list of its kind gates the engine and every handler's
// refusal of a taken-down team rests on this one.
func (h *held) isCommsSeat() bool { return h.isMail() || h.kind() == proto.KindRoomSeat }

// countsAsComms is whether h is a comms seat the engine still serves: one the one-team rule has
// not taken down. The engine-wide allow-list gate applies while one is held; a taken-down one is
// refused by the handlers (takenDown) and does not judge the team beside it.
func (h *held) countsAsComms() bool { return h.isCommsSeat() && h.aloneErr == "" }

// takenDown is whether the one-team rule took h down after its add. Every handler that resolves a
// team refuses it (eligible, heldFor, stoppedErr, provable), so no request that names it reaches a
// handler as an ordinary seat's.
func (h *held) takenDown() bool { return h.aloneErr != "" }

// enforceMailAlone judges the one-team rule again, on the state goroutine, for a team that learned
// it is a mail account after its add (a bundle that was torn then and read since). The learner is
// taken down alone, its goroutine cancelled and the reason shown as its health, so the team beside
// it is served as an ordinary team and not refused for a neighbour's file. With two live teams it
// takes down every mail team, a mail team that was first and alone included: two live teams of which
// one is a mail account is the state the rule forbids, and the engine does not guess which of them
// was meant. It runs on a Serve, so status reads stale until the next request.
func (e *Engine) enforceMailAlone() {
	live := 0
	for _, h := range e.teams {
		if !h.removed && !h.takenDown() {
			live++
		}
	}
	if live < 2 {
		return
	}
	for id, h := range e.teams {
		if h.removed || !h.countsAsComms() {
			continue
		}
		h.aloneErr = fmt.Sprintf("%v: team %s learned it is a comms seat beside another team", ErrMailAccountAlone, id)
		e.logf("team %s: %s", id, h.aloneErr)
		if h.cancel != nil {
			h.cancel()
		}
		e.publish()
	}
}

// mailRefusal is the refusal of op when this engine holds a mail account's team, and nothing when it
// does not or op is on the allow-list. It judges the op before its args are read, so no shape of
// args opens a refused op. The engine holds a mail team alone (checkMailAlone), so the refusal is
// for the one team it serves.
func (e *Engine) mailRefusal(ctx context.Context, req wire.Request) (wire.Done, bool) {
	op := req.Op
	// A request that names a team is judged on the name alone, leniently read: a shape the strict
	// decode refuses later is refused there, and a name that is no key reads as no name.
	var named struct {
		Team *paths.TeamID `json:"team"`
	}
	if json.Unmarshal(req.Args, &named) != nil {
		named.Team = nil
	}
	kind := ""
	var downed error
	if err := e.do(ctx, func() {
		e.enforceMailAlone()
		for id, h := range e.teams {
			if h.removed {
				continue
			}
			if h.countsAsComms() {
				kind = h.kind()
			}
			if h.takenDown() && named.Team != nil && *named.Team == id && op != wire.OpStatus {
				downed = exits.New(exits.CodeUsage, named.Team, msgMailAlone, exits.Team(id))
			}
		}
	}); err != nil {
		return doneOf(err), true
	}
	if downed != nil {
		return doneOf(downed), true
	}
	switch {
	case kind == proto.KindRoomSeat && !slices.Contains(roomSeatAllowed, op):
		return doneOf(exits.New(exits.CodeUsage, nil, msgRoomSeat, exits.Name(op))), true
	case proto.IsMailKind(kind) && !slices.Contains(commsAllowed, op):
		return doneOf(exits.New(exits.CodeUsage, nil, msgMailAccount, exits.Name(op))), true
	}
	return wire.Done{}, false
}
