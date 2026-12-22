package engine

//startpath:out-file the engine's work once a team is held (delivery, sends, status, questions, reports, the state goroutine): not the add of a team, whose errors are returned to the verb that asked

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/records"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/wire"
	"github.com/LongTermSupport/lts-agentic-teamchat/matrix"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

const (
	msgReplyNoText    exits.Template = "reply reads its text on stdin, and none was given; or answer a ping with --verb"
	msgReplyVerbStdin exits.Template = "reply --verb reads no text"
	msgReplyRef       exits.Template = "--ref goes with --verb"
	msgAnswerTo       exits.Template = "an answer goes to its ping's sender: drop --to-coordinator"
	msgAnswerVerb     exits.Template = "reply --verb takes ack, nack, done or blocked, not {}"
	msgTimeoutReply   exits.Template = "a TIMEOUT is not a message; ping the member again"
	msgNotAnswerable  exits.Template = "{} is not a ping that expects an answer; reply without --verb"
	msgFormerMember   exits.Template = "the carried item's sender {} is not a member of team {}"
	msgOwnEvent       exits.Template = "{} is this member's own event"
	msgNoSuchItem     exits.Template = "team {} has no item {} in main"
	msgNoSuchItemQ    exits.Template = "team {} has no item {} in main or questions"
	msgOverheard      exits.Template = "team {}'s {} was not addressed to this member, so it is no item to reply to (history's `for_me` is false); write to its sender with teamchat say --to {}"
	msgJudgedOut      exits.Template = "team {}'s {} is no item of this member: its link {} it by rule `{}`, so it was never delivered"
	msgFetchFailed    exits.Template = "team {}'s homeserver did not answer for {}; try again later"
	msgReplyVerbQuiet exits.Template = "--quiet contradicts --verb: an answer to a ping mentions no human, so there is nothing to silence"
	msgReplyQuestions exits.Template = "a reply to a post in questions takes neither --verb nor --to-coordinator"
	// msgReplyNoThread is the rule that a human's post in no question thread is answered by a
	// question thread opened for it, never by a direct reply (issue 150).
	msgReplyNoThread exits.Template = "post {} is in no question thread, so it is not answered by a reply: open one with teamchat ask-human --re {}"
	msgReplyRoom     exits.Template = "{} is a post in a room reply does not answer in; reply answers in main or questions"
	// msgReplyTopLevel is the rule that nothing but links to question threads goes under a human's
	// top-level post, and teamchat writes those from question numbers alone (issue 159).
	msgReplyTopLevel exits.Template = "post {} is a human's top-level post: it is answered in question threads, never by text under it; open one with teamchat ask-human --re {}, or add to one with teamchat thread Q<n>, then name the threads: echo 'Q12 Q15' | teamchat reply {}"
)

// replied is what a reply knows of the item it answers, from the store or from a fetch: its
// room, its sender (a carried item's original sender), and a ping's verb and, when fetched, its
// reference (the ledger does not keep one), which an answer's refusal names.
type replied struct {
	room, from string
	ping       bool
	verb, ref  string
	// post is a questions-room post as fetched for an id the store did not hold (QR1), so the
	// reply does not fetch it twice; nil when the store held it.
	post *proto.Verdict
}

// reply is SD1 (n3d-D13): the team, room and addressee from the ledger where it holds the id,
// else from one fetch; a plain reply in main to the item's sender, or with --verb an answer in
// the ping's thread; then send's steps.
func (e *Engine) reply(ctx context.Context, a wire.ReplyArgs, stdin *string, out RecordWriter) wire.Done {
	p, err := e.prepReply(ctx, a, stdin)
	if err != nil {
		return doneOf(err)
	}
	return e.sendPrepared(ctx, p, out)
}

// prepReply is reply's checks and resolution, up to its composer. A reply to a post in questions
// is later: its post is composed against the questions index as it stands when it is sent.
func (e *Engine) prepReply(ctx context.Context, a wire.ReplyArgs, stdin *string) (prepared, error) {
	text, err := replyText(a, stdin)
	if err != nil {
		return prepared{}, err
	}
	t, _, err := e.single(ctx, a.Team, a.ID)
	if err != nil {
		return prepared{}, err
	}
	st, err := e.replyTeam(ctx, t)
	if err != nil {
		return prepared{}, err
	}
	it, err := e.repliedTo(ctx, st, a.ID)
	if err != nil {
		return prepared{}, err
	}
	switch it.room {
	case proto.PurposeMain:
	case proto.PurposeQuestions:
		if a.Verb != nil || a.ToCoordinator {
			return prepared{}, exits.New(exits.CodeUsage, &t, msgReplyQuestions)
		}
		if text, err = e.expandMarkup(ctx, st, text); err != nil {
			return prepared{}, err
		}
		return prepared{later: func(ctx context.Context, out RecordWriter) wire.Done {
			return e.replyQuestions(ctx, st, a.ID, it.post, text, a.Quiet, out)
		}}, nil
	default:
		return prepared{}, exits.New(exits.CodeUsage, &t, msgReplyRoom, exits.Name(it.room))
	}
	if a.Verb != nil {
		return answerPing(st, a, it)
	}
	to := []string{it.from}
	if a.ToCoordinator {
		c, ok := st.roster.Coordinator()
		switch {
		case !ok && st.cachedOnly:
			// The cache is not known to be current: no absence is claimed from it (issue 192).
			return prepared{}, exits.New(exits.CodeUnreachable, &t, msgNoRoster, exits.Team(t))
		case !ok:
			return prepared{}, exits.New(exits.CodeUnknownMember, &t, msgNoCoordinator, exits.Team(t))
		}
		if c != st.self && !slices.Contains(to, c) {
			to = append(to, c)
		}
	}
	if text, err = e.expandForHumans(ctx, st, to, text); err != nil {
		return prepared{}, err
	}
	return prepared{st: st, kind: state.SendText, compose: func(c proto.Composer) (proto.Outgoing, error) {
		return c.Text(proto.Text{To: to, Text: text, Quiet: a.Quiet}, a.ID, text)
	}}, nil
}

// answerPing is reply --verb: an answer to a ping that expects one, to its sender.
func answerPing(st sendTeam, a wire.ReplyArgs, it replied) (prepared, error) {
	if rule, known := proto.Verbs[it.verb]; !it.ping || !known || !rule.ExpectsAnswer {
		return prepared{}, exits.New(exits.CodeRe, &st.id, msgNotAnswerable, exits.Name(a.ID))
	}
	p := proto.Ping{Verb: *a.Verb, To: []string{it.from}}
	if a.Ref != nil {
		p.Ref = proto.LowercaseRefRepo(*a.Ref) // A 9.1: a sender lowercases OWNER/REPO
	}
	body := pingBody(p, st.namer())
	asked := refAsked{verb: p.Verb, how: refFlag, sent: p.Ref, pinged: it.ref}
	return prepared{st: st, kind: state.SendPing, compose: func(c proto.Composer) (proto.Outgoing, error) {
		o, err := c.Ping(p, a.ID, body)
		return o, refusalFor(st.id, err, asked)
	}}, nil
}

// replyText is the checks a reply's arguments take before any team is read: a TIMEOUT's key
// (n3d-D26), --verb's own rules (n3d-D14, n3d-D15), and a plain reply's text.
func replyText(a wire.ReplyArgs, stdin *string) (string, error) {
	switch {
	case strings.Contains(a.ID, "~"):
		return "", exits.New(exits.CodeUsage, a.Team, msgTimeoutReply)
	case a.Verb != nil && a.Quiet:
		return "", exits.New(exits.CodeUsage, a.Team, msgReplyVerbQuiet)
	case a.Verb == nil && a.Ref != nil:
		return "", exits.New(exits.CodeUsage, a.Team, msgReplyRef)
	case a.Verb == nil:
		return stdinText(a.Team, stdin, msgReplyNoText)
	case stdin != nil:
		return "", exits.New(exits.CodeUsage, a.Team, msgReplyVerbStdin)
	case a.ToCoordinator:
		return "", exits.New(exits.CodeUsage, a.Team, msgAnswerTo)
	case !proto.IsAnswerVerb(*a.Verb):
		return "", exits.New(exits.CodeVerb, a.Team, msgAnswerVerb, exits.Words(*a.Verb))
	}
	return "", nil
}

// replyTeam is team t as a send reads it: its goroutine, and its verified or cached roster.
func (e *Engine) replyTeam(ctx context.Context, t paths.TeamID) (sendTeam, error) {
	cands, err := e.candidates(ctx, &t)
	if err != nil {
		return sendTeam{}, err
	}
	var stopped error
	// A stopped team is its stop, as a say is, before anything is fetched through it.
	if err := e.do(ctx, func() { _, stopped = e.sendable(t) }); err != nil {
		return sendTeam{}, err
	}
	if stopped != nil {
		return sendTeam{}, stopped
	}
	c := cands[0]
	r, ok, verified := c.roster()
	if !ok {
		return sendTeam{}, exits.New(exits.CodeUnreachable, &t, msgNoRoster, exits.Team(t))
	}
	return sendTeam{id: c.id, tm: c.tm, roster: r, self: c.self, anchors: c.anchors, cachedOnly: !verified}, nil
}

// repliedTo is the item id as the store holds it, or fetched: an id in no ledger, and a notice
// (which may carry a v1 item), are read from the homeserver.
func (e *Engine) repliedTo(ctx context.Context, st sendTeam, id string) (replied, error) {
	var (
		stored state.Ledger
		known  bool
	)
	if err := e.do(ctx, func() {
		if h := e.teams[st.id]; h != nil && h.store != nil {
			stored, known = storedItem(h.store, id)
		}
	}); err != nil {
		return replied{}, exits.New(exits.CodeTimedOut, &st.id, msgTimedOut, exits.Team(st.id))
	}
	if known && stored.Item != records.KindNotice {
		it := replied{room: stored.Room, from: stored.From, ping: stored.Item == records.KindPing}
		if stored.Verb != nil {
			it.verb = *stored.Verb
		}
		return it, nil
	}
	return e.fetched(ctx, st, id)
}

// storedItem is id's ledger or pending entry.
func storedItem(s *state.Store, id string) (state.Ledger, bool) {
	if i := slices.IndexFunc(s.Ledger, func(l state.Ledger) bool { return l.ID == id }); i >= 0 {
		return s.Ledger[i], true
	}
	if i := slices.IndexFunc(s.Pending, func(p state.Pending) bool { return p.ID == id }); i >= 0 {
		return ledgerOfPending(s.Pending[i]), true
	}
	return state.Ledger{}, false
}

func ledgerOfPending(p state.Pending) state.Ledger {
	return state.LedgerOf(p, p.SentMS)
}

// fetched is id judged again by its team (Team.Refetch, off the state goroutine): 23 for none
// or a verdict with no item, 64 for an own event, 20 for no answer; a carried item is its
// original sender's, who must still be a member (A 7.7). An id main does not have is looked up
// in questions by the coordinator of a team that has the room (QR1): a post delivered before a
// relaunch and gone from the ledger, or one `questions` lists, is answered there. A member that
// does not coordinate never asks questions.
func (e *Engine) fetched(ctx context.Context, st sendTeam, id string) (replied, error) {
	v, err := st.tm.Refetch(ctx, proto.PurposeMain, id)
	if errors.Is(err, matrix.ErrNotFound) && st.coordinatesQuestions() {
		return fetchedQuestions(ctx, st, id)
	}
	if err != nil {
		return replied{}, fetchErr(ctx, st.id, id, err)
	}
	switch {
	case v.Event.Sender == st.self:
		return replied{}, exits.New(exits.CodeUsage, &st.id, msgOwnEvent, exits.Name(id))
	case v.Outcome != proto.Deliver && v.Outcome != proto.Record:
		return replied{}, notAnItem(st, id, v)
	case v.Carried:
		k := v.Content.Carried
		if _, member := st.roster.Members[k.From]; !member && !st.roster.IsHuman(k.From) {
			return replied{}, exits.New(exits.CodeTarget, &st.id, msgFormerMember, exits.Name(k.From), exits.Team(st.id))
		}
		return replied{room: proto.PurposeMain, from: k.From, ping: k.Kind == proto.CarriedPing, verb: k.Verb, ref: k.Ref}, nil
	}
	p := v.Content.Ping
	return replied{room: proto.PurposeMain, from: v.Event.Sender, ping: v.Kind == proto.KindPing, verb: p.Verb, ref: p.Ref}, nil
}

// coordinatesQuestions is whether this member coordinates a team whose roster names a
// questions room: the one member that reads it by sync, and so the one a reply looks in.
func (st sendTeam) coordinatesQuestions() bool {
	c, ok := st.roster.Coordinator()
	return ok && c == st.self && st.roster.Rooms.Questions != ""
}

// fetchedQuestions is id fetched from questions after main had none: 23 naming both rooms when
// questions has none either. Whether it is a human post is replyQuestions' check.
func fetchedQuestions(ctx context.Context, st sendTeam, id string) (replied, error) {
	v, err := st.tm.Refetch(ctx, proto.PurposeQuestions, id)
	switch {
	case errors.Is(err, matrix.ErrNotFound):
		return replied{}, exits.New(exits.CodeNotFound, &st.id, msgNoSuchItemQ, exits.Team(st.id), exits.Name(id))
	case err != nil:
		return replied{}, fetchErr(ctx, st.id, id, err)
	}
	return replied{room: proto.PurposeQuestions, from: v.Event.Sender, post: &v}, nil
}

// notAnItem is 23 for a fetched event this member's judge does not take, saying why (issue
// #422): history lists the whole room, so an id it shows may be overheard or judged out.
func notAnItem(st sendTeam, id string, v proto.Verdict) error {
	switch {
	case v.Outcome == proto.Ignore && v.Reason == proto.IgnoreNotAddressed:
		from := v.Event.Sender
		if local, ok := proto.Localpart(from, st.anchors.Server); ok {
			from = local
		}
		return exits.New(exits.CodeNotFound, &st.id, msgOverheard, exits.Team(st.id), exits.Name(id), exits.Name(from))
	case v.Outcome == proto.Drop && v.Reason != "":
		return exits.New(exits.CodeNotFound, &st.id, msgJudgedOut, exits.Team(st.id), exits.Name(id), exits.Words("dropped"), exits.Words(v.Reason))
	case v.Outcome == proto.Ignore && v.Reason != "":
		return exits.New(exits.CodeNotFound, &st.id, msgJudgedOut, exits.Team(st.id), exits.Name(id), exits.Words("ignored"), exits.Words(v.Reason))
	}
	return exits.New(exits.CodeNotFound, &st.id, msgNoSuchItem, exits.Team(st.id), exits.Name(id))
}

// fetchErr is a failed fetch's exit: the team's own refusal, 23 for a 404, the request's end as
// timed-out, else 20 unreachable.
func fetchErr(ctx context.Context, t paths.TeamID, id string, err error) error {
	switch {
	case errors.Is(err, matrix.ErrNotFound):
		return exits.New(exits.CodeNotFound, &t, msgNoSuchItem, exits.Team(t), exits.Name(id))
	case ctx.Err() != nil:
		return exits.New(exits.CodeTimedOut, &t, msgTimedOut, exits.Team(t))
	}
	if xe, ok := errors.AsType[*exits.Error](err); ok {
		return xe
	}
	return exits.New(exits.CodeUnreachable, &t, msgFetchFailed, exits.Team(t), exits.Name(id))
}
