package engine

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/records"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/team"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/wire"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

const (
	msgQNotCoordinator  exits.Template = "this member is not the coordinator of team {}, so it posts nothing in questions; ask the coordinator with teamchat say --to-coordinator"
	msgQNoneCoordinated exits.Template = "this member coordinates no team held, so it keeps no questions; run status"
	msgAskNoText        exits.Template = "ask-human reads the question on stdin; teamchat ask-human --skeleton prints its form"
	msgThreadNoText     exits.Template = "thread reads its post on stdin"
	msgThreadPast       exits.Template = "{} is past its limit of 20 posts or 2 days: close it with teamchat close, then ask it afresh with teamchat ask-human, its context summing up {} and linking [[{}]]"

	msgThreadLiaisonNote  exits.Template = "a liaison posts a quiet --note in a question's thread and nothing else: it waits on no one, notifies no one and carries no authority"
	msgThreadQuietNotify  exits.Template = "--quiet contradicts --notify: one posts without the mention, the other with it"
	msgThreadNotifyNoNote exits.Template = "--notify contradicts a thread post that is not a --note: only a note is quiet by default, and any other post already notifies"
	msgThreadQuietWaits   exits.Template = "--quiet contradicts a thread post that waits on the humans; use --note to post without notifying them"
	msgRetitleNoText      exits.Template = "retitle reads the new headline on stdin"
	msgAskRemind          exits.Template = "--remind-after is 600 to 604800 seconds"
	msgAskTooMany         exits.Template = "--for and --re name at most 16 each"
	msgAskRe              exits.Template = "--re names event ids"
	msgAskForHuman        exits.Template = "{} is a human; --for names the seats that asked"
	msgAskNoLiaison       exits.Template = "team {} has no active liaison to hand the question to; ask without --handoff"
	msgAskDirectWait      exits.Template = "team {} hands its questions to its liaison; --direct is allowed after {} more seconds of an unanswered question"
	msgAskHandoffDirect   exits.Template = "--handoff and --direct are opposites; give one"
	msgAskPresence        exits.Template = "team {}: the presence of its liaison {} could not be read, so whether to hand the question over is not known; retry"
	msgQForm              exits.Template = "the question does not follow the form (a headline, then Context: and Question: and Why a human: sections, then Options: numbered 1. to 9.); teamchat ask-human --skeleton prints it"
	msgAskListLine        exits.Template = "line {} of the question runs a list together in one line; a human reads it on a client that shows it as one wall of text, so lay the items out one to a line, each its own block, with a bold lead line"
	msgQWhy               exits.Template = "the Why a human: section starts with one of decision, physical, credential, preference"
	msgQDuplicate         exits.Template = "{} is open with the same question; post in its thread with teamchat thread"
	msgQOpenLimit         exits.Template = "team {} has 64 questions open; close some first"
	msgQBlank             exits.Template = "a thread post that does not close its question has text"
	msgQHeadline          exits.Template = "the headline is one line of 1 to 120 characters"
	msgQName              exits.Template = "{} is not a question name; name one as Q<n>"
	msgQNotKept           exits.Template = "team {} keeps no question {}; run teamchat questions --all"
	msgQNamedTwice        exits.Template = "{} is named twice; name each question once"
	// msgQCloseTooLong is a close refused before any post (issue 162): the closed marker the retitle
	// prefixes would take the headline past its limit.
	msgQCloseTooLong   exits.Template = "{} has a headline too long for the closed marker, so it is not closed: shorten it first with teamchat retitle {}, then close it"
	msgQClosed         exits.Template = "{} is closed already"
	msgQNotClosed      exits.Template = "{} is not closed; only a closed question is reopened"
	msgQOtherSeat      exits.Template = "{} was asked by another seat; only its sender can edit it"
	msgQUnposted       exits.Template = "{} is not posted yet; retitle it once it is"
	msgQNotHuman       exits.Template = "team {} has no human post {} in questions"
	msgQBumpUsage      exits.Template = "bump takes question names or --waiting, and a --min-age of 0 or more"
	msgQThreadNoDigest exits.Template = "--thread names where --digest posts; give both"
	msgQPartial        exits.Template = "questions answered for some teams only; read the team-failed records"
)

// questionsTeam is the team a questions verb acts on (2.x): resolved as a report's, and only a
// team this member coordinates (11 role otherwise).
func (e *Engine) questionsTeam(ctx context.Context, flag *paths.TeamID) (sendTeam, error) {
	st, err := e.reportingTeam(ctx, flag)
	if err != nil {
		return sendTeam{}, err
	}
	if c, ok := st.roster.Coordinator(); !ok || c != st.self {
		return sendTeam{}, exits.New(exits.CodeRole, &st.id, msgQNotCoordinator, exits.Team(st.id))
	}
	return st, nil
}

// threadTeam is questionsTeam for the thread verb, which the team's liaison also posts (Plan 00004
// Task 1.5): the coordinator holds the room whole, the liaison only reads it and posts a quiet note.
func (e *Engine) threadTeam(ctx context.Context, flag *paths.TeamID) (sendTeam, bool, error) {
	st, err := e.reportingTeam(ctx, flag)
	if err != nil {
		return sendTeam{}, false, err
	}
	if l, ok := st.roster.Liaison(); ok && l == st.self {
		return st, true, nil
	}
	if c, ok := st.roster.Coordinator(); !ok || c != st.self {
		return sendTeam{}, false, exits.New(exits.CodeRole, &st.id, msgQNotCoordinator, exits.Team(st.id))
	}
	return st, false, nil
}

// readsOnly is whether the sender only reads the questions room: its post is placed on no index.
func (st sendTeam) readsOnly() bool {
	return st.roster.Sender(st.self, st.anchors.Server) == proto.SenderLiaison
}

// qcompose builds one questions post from the composer and the index's view.
type qcompose func(c proto.Composer, v team.QuestionsView) (proto.Outgoing, error)

// qsent is a questions post as the sender answered it: its event id, nil when queued, and the
// charge time.
type qsent struct {
	id    *string
	since int64
}

// qpost is one questions post (QX4): composed under the team's compose hold, sized, charged
// in one store write and placed on the index before the hold is let go, then posted or
// queued by the deadline. With check, nothing is charged or sent.
func (e *Engine) qpost(ctx context.Context, st sendTeam, kind string, check bool, compose qcompose) (qsent, team.QuestionsView, error) {
	var (
		lk    storeLookup
		lkErr error
	)
	if err := e.do(ctx, func() { lk, lkErr = e.sendable(st.id) }); err != nil {
		return qsent{}, team.QuestionsView{}, exits.New(exits.CodeTimedOut, &st.id, msgTimedOut, exits.Team(st.id))
	}
	if lkErr != nil {
		return qsent{}, team.QuestionsView{}, lkErr
	}
	var (
		entry     state.Sending
		wait      chan sendResult
		queuedNow bool
		checked   team.QuestionsView
	)
	view, err := st.tm.Questions(ctx, func(v team.QuestionsView) ([]team.Placement, error) {
		c := proto.Composer{
			Server: st.anchors.Server, Self: st.self, Token: st.tm.Notices().Token(), Roster: st.roster,
			Lookup: lk.with(st.roster), Questions: v.Index, NowMs: e.cfg.Clock.WallMS(),
		}
		o, err := compose(c, v)
		if err != nil {
			return nil, refusal(st.id, err)
		}
		ent, d, ok := fitEntry(st, kind, o)
		if !ok {
			return nil, d.Error
		}
		if check {
			checked = v
			return nil, nil
		}
		var chargeErr error
		if err := e.do(ctx, func() { wait, queuedNow, chargeErr = e.charge(st, c, o, &ent, false) }); err != nil {
			return nil, err
		}
		if chargeErr != nil {
			return nil, e.chargeFailure(st.id, chargeErr)
		}
		entry = ent
		if p, ok := team.PlacementOf(ent.Txn, ent.Content); ok && !st.readsOnly() {
			return []team.Placement{p}, nil
		}
		return nil, nil
	})
	switch {
	case err != nil && ended(err):
		return qsent{}, team.QuestionsView{}, exits.New(exits.CodeTimedOut, &st.id, msgTimedOut, exits.Team(st.id))
	case err != nil:
		return qsent{}, team.QuestionsView{}, err
	case check:
		return qsent{}, checked, nil
	case queuedNow:
		return qsent{since: entry.SinceMS}, view, nil
	}
	r, ok := e.awaitResult(ctx, st.id, entry.Txn, wait)
	switch {
	case !ok:
		return qsent{since: entry.SinceMS}, view, nil
	case r.err != nil:
		return qsent{}, team.QuestionsView{}, r.err
	}
	return qsent{id: &r.id, since: entry.SinceMS}, view, nil
}

// chargeFailure is a charge's refusal as the op's error: its own, else the store's.
func (e *Engine) chargeFailure(t paths.TeamID, err error) error {
	if xe, ok := errors.AsType[*exits.Error](err); ok {
		return xe
	}
	e.logf("team %s: a questions post was not charged: %v", t, err)
	return exits.New(exits.CodeStore, &t, msgStoreWrite, exits.Team(t))
}

// questionN is a Q<n> argument's number, 64 for a malformed one.
func questionN(t *paths.TeamID, name string) (int64, error) {
	n, ok := proto.ParseQuestion(name)
	if !ok {
		return 0, exits.New(exits.CodeUsage, t, msgQName, exits.Name(name))
	}
	return int64(n), nil
}

// keptQuestion is Q<n> as the index keeps it: 23 for none or a redacted one.
func keptQuestion(st sendTeam, v team.QuestionsView, n int64) (proto.IndexedQuestion, error) {
	q, ok := v.Index.Question(n)
	if !ok || q.Redacted() {
		return proto.IndexedQuestion{}, exits.New(exits.CodeNotFound, &st.id, msgQNotKept, exits.Team(st.id), exits.Name(proto.QuestionName(int(n))))
	}
	return q, nil
}

// questionRecord is the question record of q (QL1, 2.6).
func questionRecord(st sendTeam, q proto.IndexedQuestion, id *string) records.Question {
	n := q.N
	if q.Redacted() {
		return records.Question{Team: st.id, N: &n, State: proto.QuestionClosed, Redacted: true}
	}
	nm := st.namer()
	r := records.Question{
		Team: st.id, N: &n, State: q.State(), ID: id, Headline: q.Headline,
		AskedBy: names(nm, q.AskedBy, nil), For: names(nm, q.AskedBy, nil), Re: records.List[string]{},
		Unanswered: records.List[string]{}, UnansweredMore: q.UnansweredMore, Why: optional(q.Why),
	}
	r.Re = append(r.Re, q.Re...)
	r.Unanswered = append(r.Unanswered, q.Unanswered...)
	if r.ID == nil {
		r.ID = optional(q.EventID)
	}
	if q.AskedMs > 0 {
		r.AskedMS = &q.AskedMs
	}
	if q.RemindAfterS > 0 {
		r.RemindAfterS = &q.RemindAfterS
	}
	if q.Waiting() {
		r.WaitingSinceMS = &q.WaitingMs
	}
	return r
}

// questionAfter is Q<n>'s record after an own post: the index's view, the post's id when it is
// the question, and the charge time as the waiting time of a post that waits on a human (the
// provisional overlay does not set it).
func questionAfter(st sendTeam, v team.QuestionsView, n int64, s qsent, root, waits bool) records.Question {
	q, ok := v.Index.Question(n)
	if !ok {
		return records.Question{Team: st.id, N: &n, State: proto.QuestionOpen, AskedBy: records.List[string]{}, Re: records.List[string]{}, Unanswered: records.List[string]{}, For: records.List[string]{}}
	}
	var id *string
	if root {
		id = s.id
	}
	r := questionRecord(st, q, id)
	if waits && !q.Closed {
		since := s.since
		r.WaitingSinceMS = &since
	}
	return r
}

// writeRecords writes rs and flushes; the op's done.
func writeRecords(out RecordWriter, rs ...records.Record) wire.Done {
	for _, r := range rs {
		if err := out.Record(r); err != nil {
			return internal(err)
		}
	}
	if err := out.Flush(); err != nil {
		return internal(err)
	}
	return wire.Done{}
}

func sentRecord(t paths.TeamID, s qsent) records.Sent {
	return records.Sent{Team: t, ID: s.id, Room: proto.PurposeQuestions, Queued: s.id == nil}
}

// askHuman is 2.1: the coordinator's question, numbered by the index.
func (e *Engine) askHuman(ctx context.Context, a wire.AskArgs, stdin *string, whole int64, out RecordWriter) wire.Done {
	if err := askUsage(a); err != nil {
		return doneOf(err)
	}
	st, err := e.questionsTeam(ctx, a.Team)
	if err != nil {
		return doneOf(err)
	}
	if stdin == nil {
		return doneOf(exits.New(exits.CodeUsage, &st.id, msgAskNoText))
	}
	text, err := e.expandMarkup(ctx, st, *stdin)
	if err != nil {
		return doneOf(err)
	}
	if line, found := ListInOneLine(text); found {
		return doneOf(exits.New(exits.CodeBody, &st.id, msgAskListLine, exits.Count(int64(line))))
	}
	asked, err := askedBy(st, a.For)
	if err != nil {
		return doneOf(err)
	}
	post := proto.QuestionPost{Text: text, AskedBy: asked, Re: a.Re}
	if a.RemindAfterS != nil {
		post.RemindAfterS = *a.RemindAfterS
	}
	away, err := e.liaisonAway(ctx, st)
	if err != nil {
		return doneOf(err)
	}
	var n int64
	s, v, err := e.qpost(ctx, st, state.SendQuestion, a.Check, func(c proto.Composer, v team.QuestionsView) (proto.Outgoing, error) {
		n = v.Index.Next()
		handoff, err := handoffRoute(st, c, away, v.Index, a)
		if err != nil {
			return proto.Outgoing{}, err
		}
		post.Handoff = handoff
		o, err := c.Question(post)
		if err != nil {
			return o, askError(st, n, text, whole, v, err)
		}
		if v.Index.Open() >= proto.MaxOpenQuestions {
			return o, exits.New(exits.CodeOpenLimit, &st.id, msgQOpenLimit, exits.Team(st.id))
		}
		return o, nil
	})
	if err != nil {
		return doneOf(err)
	}
	if a.Check {
		return writeRecords(out, checkedQuestion(st, n, text, asked))
	}
	if s.id == nil {
		return writeRecords(out, sentRecord(st.id, s), questionAfter(st, v, n, s, true, true))
	}
	opened, openedView, err := e.qpost(ctx, st, state.SendThread, false, func(c proto.Composer, _ team.QuestionsView) (proto.Outgoing, error) {
		return c.Thread(proto.ThreadPost{N: n, Text: openerText(n), Note: true, Root: *s.id})
	})
	if err != nil {
		e.logf("team %s: %s is posted but its thread's opener was not: %v", st.id, proto.QuestionName(int(n)), err)
		return writeRecords(out, sentRecord(st.id, s), questionAfter(st, v, n, s, true, true))
	}
	return writeRecords(out, sentRecord(st.id, s), sentRecord(st.id, opened), questionAfter(st, openedView, n, s, true, true))
}

// handoffRoute is whether ask-human hands its question to the liaison (Plan 00004 D3): by default
// when the team has an active liaison, when asked to with --handoff, and not when --direct is
// given, which is refused until a question has waited out the hand-off timeout.
func handoffRoute(st sendTeam, c proto.Composer, away string, index *proto.QuestionIndex, a wire.AskArgs) (bool, error) {
	roster := c.Roster.AsParked(away)
	if a.Direct {
		if wait, ok := proto.DirectAllowed(roster, index, c.NowMs); !ok {
			return false, exits.New(exits.CodeTarget, &st.id, msgAskDirectWait, exits.Team(st.id), exits.Words(strconv.FormatInt(wait, 10)))
		}
		return false, nil
	}
	_, active := roster.Liaison()
	return a.Handoff || active, nil
}

// liaisonAway is the handle of the team's liaison when the homeserver's presence of its account
// says it is absent, else "" (Plan 00004 D10, issue 148): present is online, or last active within
// the roster's liaison_offline_s; an account with no presence recorded, or none of a last activity
// while it is not online, is absent. A presence that cannot be read is no verdict and fails the
// verb by name, so the question is never handed over or kept back on a guess. A team with no
// non-parked liaison reads nothing.
func (e *Engine) liaisonAway(ctx context.Context, st sendTeam) (string, error) {
	l, ok := st.roster.Liaison()
	if !ok {
		return "", nil
	}
	fail := func(cause error) (string, error) {
		e.logf("team %s: the presence of its liaison %s was not read: %v", st.id, l, cause)
		return "", exits.New(exits.CodeUnreachable, &st.id, msgAskPresence, exits.Team(st.id), exits.Name(l))
	}
	if st.tm == nil {
		return fail(errors.New("the team is not held"))
	}
	n := st.tm.Notices()
	ctx, cancel := context.WithTimeout(ctx, presenceWait)
	defer cancel()
	p, found, err := n.Presence(ctx, l)
	switch {
	case err != nil:
		return fail(err)
	case !found:
		return l, nil
	case p == presenceOnline:
		return "", nil
	}
	ago, found, err := n.LastActiveAgo(ctx, l)
	switch {
	case err != nil:
		return fail(err)
	case !found || ago > time.Duration(st.roster.Limits.LiaisonOfflineS)*time.Second:
		return l, nil
	}
	return "", nil
}

// openerText is the first post in Q<n>'s thread, which ask-human posts as soon as the question
// is posted (issue #506): the thread exists from the start, so a link to a post inside it (the
// digest's) opens the thread in a client that opens a thread only for a post in it. A question
// that is queued, not posted, has no root id yet and gets no opener. A refused opener does not
// fail the verb, whose question is posted (a retry would ask it twice): the records then carry
// one sent, not two, and the thread is opened by the first post in it.
func openerText(n int64) string {
	return "Answer " + proto.QuestionName(int(n)) + " in this thread: reply here."
}

// askUsage is ask-human's arguments checked before any team is read.
func askUsage(a wire.AskArgs) error {
	switch {
	case a.Handoff && a.Direct:
		return exits.New(exits.CodeUsage, a.Team, msgAskHandoffDirect)
	case a.RemindAfterS != nil && (*a.RemindAfterS < proto.MinRemindS || *a.RemindAfterS > proto.MaxRemindS):
		return exits.New(exits.CodeUsage, a.Team, msgAskRemind)
	case len(a.For) > proto.MaxAskedBy || len(a.Re) > proto.MaxAskedBy:
		return exits.New(exits.CodeUsage, a.Team, msgAskTooMany)
	case slices.ContainsFunc(a.Re, func(id string) bool { return !proto.ValidEventID(id) }):
		return exits.New(exits.CodeUsage, a.Team, msgAskRe)
	}
	return nil
}

// askedBy is --for's seats as user ids: each one agent of the roster.
func askedBy(st sendTeam, seats []string) ([]string, error) {
	ids := []string{}
	for _, name := range seats {
		found := members(st.roster, st.anchors.Server, name)
		switch {
		case len(found) == 0:
			return nil, exits.New(exits.CodeUnknownMember, &st.id, msgUnknownMember, exits.Name(name))
		case len(found) > 1:
			return nil, exits.New(exits.CodeAmbiguousMember, &st.id, msgAmbiguousMember, exits.Name(name), exits.Team(st.id))
		case st.roster.IsHuman(found[0]):
			return nil, exits.New(exits.CodeUnknownMember, &st.id, msgAskForHuman, exits.Name(name))
		}
		if !slices.Contains(ids, found[0]) {
			ids = append(ids, found[0])
		}
	}
	return ids, nil
}

// askError is a question's refusal as the exit it is (2.1, #365): a size names both sizes, the
// form and the why say which rule, a duplicate names the open question.
func askError(st sendTeam, n int64, text string, whole int64, v team.QuestionsView, err error) error {
	re, ok := errors.AsType[*proto.RefusalError](err)
	if !ok {
		return err
	}
	prefix := int64(len(proto.QuestionName(int(n)) + " "))
	switch {
	case re.Reason == proto.ReasonBody && prefix+int64(len(text)) > proto.MaxQuestionBody:
		return exits.TooLarge(exits.CodeBody, &st.id, prefix+max(whole, int64(len(text))), proto.MaxQuestionBody)
	case re.Reason == proto.ReasonBody && strings.Contains(re.Detail, proto.SectionWhy):
		return exits.New(exits.CodeBody, &st.id, msgQWhy)
	case re.Reason == proto.ReasonBody:
		return exits.New(exits.CodeBody, &st.id, msgQForm)
	case re.Reason == proto.ReasonTarget:
		return exits.New(exits.CodeTarget, &st.id, msgAskNoLiaison, exits.Team(st.id))
	case re.Reason == proto.ReasonDuplicate:
		if open, dup := openDuplicate(v, n, text); dup {
			return exits.New(exits.CodeDuplicate, &st.id, msgQDuplicate, exits.Name(proto.QuestionName(int(open))))
		}
	}
	return err
}

// openDuplicate is the open question that asks what text asks.
func openDuplicate(v team.QuestionsView, n int64, text string) (int64, bool) {
	_, section, err := proto.QuestionForm(n, proto.QuestionName(int(n))+" "+text)
	if err != nil {
		return 0, false
	}
	return v.Index.OpenDuplicate(section)
}

// checkedQuestion is --check's record: the question as it would be posted, n null.
func checkedQuestion(st sendTeam, n int64, text string, asked []string) records.Question {
	nm := st.namer()
	r := records.Question{
		Team: st.id, State: proto.QuestionOpen, AskedBy: names(nm, asked, nil), For: names(nm, asked, nil),
		Re: records.List[string]{}, Unanswered: records.List[string]{},
	}
	if headline, _, err := proto.QuestionForm(n, proto.QuestionName(int(n))+" "+text); err == nil {
		r.Headline = headline
	}
	if why, err := proto.WhyOf(text); err == nil {
		r.Why = &why
	}
	return r
}

// thread is 2.2: a post in Q<n>'s thread, notifying unless --note.
func (e *Engine) thread(ctx context.Context, a wire.ThreadArgs, stdin *string, whole int64, out RecordWriter) wire.Done {
	n, err := questionN(a.Team, a.Q)
	if err != nil {
		return doneOf(err)
	}
	if err = threadChoice(a); err != nil {
		return doneOf(err)
	}
	st, liaison, err := e.threadTeam(ctx, a.Team)
	if err != nil {
		return doneOf(err)
	}
	if liaison && (!a.Note || a.Notify) {
		return doneOf(exits.New(exits.CodeRole, &st.id, msgThreadLiaisonNote))
	}
	if stdin == nil {
		return doneOf(exits.New(exits.CodeUsage, &st.id, msgThreadNoText))
	}
	text, err := e.expandMarkup(ctx, st, *stdin)
	if err != nil {
		return doneOf(err)
	}
	s, v, err := e.qpost(ctx, st, state.SendThread, false, func(c proto.Composer, v team.QuestionsView) (proto.Outgoing, error) {
		q, err := keptQuestion(st, v, n)
		if err != nil {
			return proto.Outgoing{}, err
		}
		if !a.Note && pastThreadLimit(v.Index, q, c.NowMs) {
			return proto.Outgoing{}, threadPast(st, n)
		}
		o, err := c.Thread(proto.ThreadPost{N: n, Text: text, Note: a.Note, Notify: a.Notify, Quiet: a.Quiet})
		return o, threadError(st, text, whole, err)
	})
	if err != nil {
		return doneOf(err)
	}
	return writeRecords(out, sentRecord(st.id, s), questionAfter(st, v, n, s, false, !a.Note))
}

// threadMaxPosts and threadMaxAgeMs are how much a question's thread holds before it is asked
// afresh: a long thread is read from nowhere.
const (
	threadMaxPosts = 20
	threadMaxAgeMs = 2 * 24 * 60 * 60 * 1000
)

// pastThreadLimit is whether q's open thread takes no new waiting post. A reply to a human's
// post is another verb, and is not limited.
func pastThreadLimit(x *proto.QuestionIndex, q proto.IndexedQuestion, nowMs int64) bool {
	if q.Closed {
		return false
	}
	return x.ThreadPosts(q.N) >= threadMaxPosts || q.AskedMs > 0 && nowMs-q.AskedMs >= threadMaxAgeMs
}

// threadPast refuses a waiting post into question n's full thread.
func threadPast(st sendTeam, n int64) error {
	name := exits.Name(proto.QuestionName(int(n)))
	return exits.New(exits.CodeUsage, &st.id, msgThreadPast, name, name, name)
}

// threadChoice refuses a thread's notify flags that contradict it, naming both, before any team
// is read (Plan 00015): the post that waits on the humans is never quiet, and --notify is the
// opt-in of --note alone.
func threadChoice(a wire.ThreadArgs) error {
	switch {
	case a.Quiet && a.Notify:
		return exits.New(exits.CodeUsage, a.Team, msgThreadQuietNotify)
	case a.Notify && !a.Note:
		return exits.New(exits.CodeUsage, a.Team, msgThreadNotifyNoNote)
	case a.Quiet && !a.Note:
		return exits.New(exits.CodeUsage, a.Team, msgThreadQuietWaits)
	}
	return nil
}

// threadError is a thread post's refusal: a size names both sizes, a blank post says so.
func threadError(st sendTeam, text string, whole int64, err error) error {
	re, ok := errors.AsType[*proto.RefusalError](err)
	switch {
	case !ok || re.Reason != proto.ReasonBody:
		return err
	case len(text) > proto.MaxThreadBody:
		return exits.TooLarge(exits.CodeBody, &st.id, max(whole, int64(len(text))), proto.MaxThreadBody)
	}
	return exits.New(exits.CodeBody, &st.id, msgQBlank)
}

// questionsPost is id's questions-room post: fetched when reply's lookup holds it, else fetched
// now.
func questionsPost(ctx context.Context, st sendTeam, id string, fetched *proto.Verdict) (proto.Verdict, error) {
	if fetched != nil {
		return *fetched, nil
	}
	v, err := st.tm.Refetch(ctx, proto.PurposeQuestions, id)
	if err != nil {
		return proto.Verdict{}, fetchErr(ctx, st.id, id, err)
	}
	return v, nil
}

// unkeptQuestion is the number of the question whose root is the thread root of human post id,
// when the index holds that post attached to none and the root is a question's event: the closed
// window dropped the question, so the index cannot place the post. 0 for any other post. A root
// that cannot be fetched is an error, never a post outside the thread.
func (e *Engine) unkeptQuestion(ctx context.Context, st sendTeam, id, root string) (int64, error) {
	if root == "" {
		return 0, nil
	}
	var unattached bool
	if _, err := st.tm.Questions(ctx, func(qv team.QuestionsView) ([]team.Placement, error) {
		attached, known := qv.Index.Attachment(id)
		unattached = known && attached == 0
		return nil, nil
	}); err != nil {
		return 0, err
	}
	if !unattached {
		return 0, nil
	}
	rv, err := st.tm.Refetch(ctx, proto.PurposeQuestions, root)
	if err != nil {
		return 0, fetchErr(ctx, st.id, root, err)
	}
	if rv.Content.Key != proto.KeyQuestion {
		return 0, nil
	}
	return rv.Content.Question.N, nil
}

// replyQuestions is QR1 with the link-back (2.3): a human's top-level post is answered by links
// to question threads alone (replyTopLevel); a human post in a thread attached to Q<n> is
// answered in Q<n>'s thread, then, when the post is not in that thread, linked back to at the
// top level; one in another human thread is answered in a new thread rooted at it. fetched is the
// post as reply's lookup already fetched it, nil when the store held the id.
func (e *Engine) replyQuestions(ctx context.Context, st sendTeam, id string, fetched *proto.Verdict, text string, quiet bool, out RecordWriter) wire.Done {
	id, v, err := answeredHumanPost(ctx, st, id, fetched)
	if err != nil {
		return doneOf(err)
	}
	human := v.Event.Sender
	if v.Human.ThreadRoot == "" {
		return e.replyTopLevel(ctx, st, id, human, text, quiet, out)
	}
	unkept, err := e.unkeptQuestion(ctx, st, id, v.Human.ThreadRoot)
	if err != nil {
		return doneOf(err)
	}
	var (
		n        int64
		linkBack bool
	)
	s, view, err := e.qpost(ctx, st, state.SendThread, false, func(c proto.Composer, qv team.QuestionsView) (proto.Outgoing, error) {
		attached, known := qv.Index.Attachment(id)
		if !known {
			return proto.Outgoing{}, exits.New(exits.CodeNotFound, &st.id, msgQNotHuman, exits.Team(st.id), exits.Name(id))
		}
		n = attached
		post := proto.ThreadPost{N: attached, Answers: id, To: human, Text: text, Quiet: quiet}
		if attached == 0 && unkept == 0 {
			// A post in no question thread is answered by opening one for it (issue 150).
			return proto.Outgoing{}, exits.New(exits.CodeUsage, &st.id, msgReplyNoThread, exits.Name(id), exits.Name(id))
		}
		if attached == 0 {
			post.Root, post.N = v.Human.ThreadRoot, unkept
		} else if q, ok := qv.Index.Question(attached); ok {
			linkBack = v.Human.ThreadRoot != q.EventID
		}
		o, err := c.Thread(post)
		return o, threadError(st, text, int64(len(text)), err)
	})
	if err != nil {
		return doneOf(err)
	}
	recs := []records.Record{sentRecord(st.id, s)}
	if !linkBack || s.id == nil {
		return writeRecords(out, recs...)
	}
	answer := *s.id
	link, _, err := e.qpost(ctx, st, state.SendThread, false, func(c proto.Composer, _ team.QuestionsView) (proto.Outgoing, error) {
		return c.LinkBack(proto.LinkPost{N: n, Post: id, Link: answer, To: human, Permalink: proto.Permalink(view.Room, answer), Quiet: quiet})
	})
	if err != nil {
		e.logf("team %s: the link-back of %s was not sent: %v", st.id, answer, err)
		return doneOf(err)
	}
	return writeRecords(out, append(recs, sentRecord(st.id, link))...)
}

// answeredHumanPost is the human post a questions reply answers, as a verdict, and its id: the post
// itself, or for an edit the original it revises (R10: the homeserver refuses a thread rooted at an
// edit, and the human's thread is the original's; A 7.5 accepts an edit only of a post of the same
// sender in this room). A post that is not a human's is refused.
func answeredHumanPost(ctx context.Context, st sendTeam, id string, fetched *proto.Verdict) (string, proto.Verdict, error) {
	v, err := questionsPost(ctx, st, id, fetched)
	if err != nil {
		return "", proto.Verdict{}, err
	}
	if original := v.Human.Revises; v.Class == proto.SenderHuman && original != "" {
		id = original
		if v, err = st.tm.Refetch(ctx, proto.PurposeQuestions, id); err != nil {
			return "", proto.Verdict{}, fetchErr(ctx, st.id, id, err)
		}
	}
	if v.Class != proto.SenderHuman || v.Event.Sender == "" {
		return "", proto.Verdict{}, exits.New(exits.CodeNotFound, &st.id, msgQNotHuman, exits.Team(st.id), exits.Name(id))
	}
	return id, v, nil
}

// replyTopLevel is the one answer to a human's top-level post (issue 159): the text names question
// threads and nothing else, and teamchat writes the link-only message itself once each is kept.
// Any other text is refused, the refusal naming how a thread is opened and named.
func (e *Engine) replyTopLevel(ctx context.Context, st sendTeam, id, human, text string, quiet bool, out RecordWriter) wire.Done {
	qs, ok := questionNames(text)
	if !ok {
		return doneOf(exits.New(exits.CodeUsage, &st.id, msgReplyTopLevel, exits.Name(id), exits.Name(id), exits.Name(id)))
	}
	for i := 1; i < len(qs); i++ { // sorted, so a question named twice is next to itself
		if qs[i] == qs[i-1] {
			return doneOf(exits.New(exits.CodeUsage, &st.id, msgQNamedTwice, exits.Name(proto.QuestionName(int(qs[i])))))
		}
	}
	s, _, err := e.qpost(ctx, st, state.SendThread, false, func(c proto.Composer, qv team.QuestionsView) (proto.Outgoing, error) {
		for _, n := range qs {
			if _, kept := qv.Index.Question(n); !kept {
				return proto.Outgoing{}, exits.New(exits.CodeNotFound, &st.id, msgQNotKept, exits.Team(st.id), exits.Name(proto.QuestionName(int(n))))
			}
		}
		return c.ThreadLinks(proto.ThreadLinksPost{Post: id, To: human, Room: qv.Room, Qs: qs, Quiet: quiet})
	})
	if err != nil {
		return doneOf(err)
	}
	return writeRecords(out, sentRecord(st.id, s))
}

// questionNames is the question numbers a text names and nothing else: `Q12`, `Q12 Q15`,
// `Q12,Q15`. Any other word, a number written another way, or no name at all is not a naming.
func questionNames(text string) ([]int64, bool) {
	fields := strings.FieldsFunc(text, func(r rune) bool { return r == ',' || r == ' ' || r == '\n' || r == '\t' || r == '\r' })
	if len(fields) == 0 {
		return nil, false
	}
	qs := make([]int64, 0, len(fields))
	for _, f := range fields {
		digits, found := strings.CutPrefix(f, "Q")
		n, err := strconv.ParseInt(digits, 10, 64)
		if !found || err != nil || n < 1 || digits != strconv.FormatInt(n, 10) {
			return nil, false
		}
		qs = append(qs, n)
	}
	slices.Sort(qs)
	return qs, true
}

// closeQuestions is 2.4: each named question closed by a quiet post, then retitled when this
// seat posted its root. Every name is judged before any send.
func (e *Engine) closeQuestions(ctx context.Context, a wire.CloseArgs, stdin *string, out RecordWriter) wire.Done {
	ns := make([]int64, 0, len(a.Qs))
	for _, name := range a.Qs {
		n, err := questionN(a.Team, name)
		if err != nil {
			return doneOf(err)
		}
		ns = append(ns, n)
	}
	st, err := e.questionsTeam(ctx, a.Team)
	if err != nil {
		return doneOf(err)
	}
	note, err := e.expandOptional(ctx, st, stdin)
	if err != nil {
		return doneOf(err)
	}
	var closed []int64
	if _, err := st.tm.Questions(ctx, func(v team.QuestionsView) ([]team.Placement, error) {
		for _, n := range ns {
			q, err := keptQuestion(st, v, n)
			if err != nil {
				return nil, err
			}
			if err := closeFits(st, q, n); err != nil {
				return nil, err
			}
			if q.Closed {
				closed = append(closed, n)
			}
		}
		return nil, nil
	}); err != nil {
		return doneOf(err)
	}
	queued, err := e.queuedPosts(st, closed, false, msgQClosed)
	if err != nil {
		return doneOf(err)
	}
	recs, err := e.closeEach(ctx, st, ns, queued, note)
	if err != nil {
		return doneOf(err)
	}
	return writeRecords(out, recs...)
}

// closeFits is whether the closed marker fits the headline of a question this seat posted: the
// retitle after the closing post is refused past proto.MaxHeadline, which left a question closed
// in state and open in its title (issue 162), so the close is refused before any post. A question
// already closed has its marker, and one of another seat's is not retitled.
func closeFits(st sendTeam, q proto.IndexedQuestion, n int64) error {
	if q.Closed || q.From != st.self || q.EventID == "" ||
		utf8.RuneCountInString(q.Headline)+utf8.RuneCountInString(proto.ClosedTitle) <= proto.MaxHeadline {
		return nil
	}
	return exits.New(exits.CodeBody, &st.id, msgQCloseTooLong, exits.Name(proto.QuestionName(int(n))), exits.Name(proto.QuestionName(int(n))))
}

// closeEach closes each question in ns in turn; one whose closing post is still queued (in queued)
// is answered as queued and posts nothing again.
func (e *Engine) closeEach(ctx context.Context, st sendTeam, ns []int64, queued map[int64]state.Sending, note string) ([]records.Record, error) {
	var recs []records.Record
	for _, n := range ns {
		var (
			rs  []records.Record
			err error
		)
		if ent, ok := queued[n]; ok {
			rs, err = e.queuedRetry(ctx, st, n, ent)
		} else {
			rs, err = e.closeOne(ctx, st, n, note)
		}
		if err != nil {
			return nil, err
		}
		recs = append(recs, rs...)
	}
	return recs, nil
}

// closeOne is one question's closing post, its retitle when this seat posted its root, and
// its question record.
func (e *Engine) closeOne(ctx context.Context, st sendTeam, n int64, note string) ([]records.Record, error) {
	s, v, err := e.qpost(ctx, st, state.SendThread, false, func(c proto.Composer, _ team.QuestionsView) (proto.Outgoing, error) {
		o, err := c.Thread(proto.ThreadPost{N: n, Text: note, Close: true})
		return o, threadError(st, note, int64(len(note)), err)
	})
	if err != nil {
		return nil, err
	}
	recs := []records.Record{sentRecord(st.id, s)}
	retitled := false
	if q, ok := v.Index.Question(n); ok && q.From == st.self && q.EventID != "" {
		rs, rv, err := e.retitlePost(ctx, st, n, q.Headline)
		if err != nil {
			return nil, err
		}
		recs = append(recs, sentRecord(st.id, rs))
		v, retitled = rv, true
	}
	r := questionAfter(st, v, n, s, false, false)
	r.Retitled = &retitled
	return append(recs, r), nil
}

// queuedPosts judges the questions in ns, which the index reads as already in the state a verb
// would put them in (closed for close, open for reopen). The index also reads a question so from
// the placement of an own post still in the outbox (QX3), which is not the homeserver's state. A
// question whose closing (reopening, with reopen) post is still queued is returned with that
// entry, and the verb answers it as queued; any other is refused with msg, as the index says.
func (e *Engine) queuedPosts(st sendTeam, ns []int64, reopen bool, msg exits.Template) (map[int64]state.Sending, error) {
	queued := map[int64]state.Sending{}
	if len(ns) == 0 {
		return queued, nil
	}
	store, err := e.Load(st.id, st.self)
	if err != nil {
		return nil, err
	}
	for _, n := range ns {
		ent, ok := queuedFlagPost(store, n, reopen)
		if !ok {
			return nil, exits.New(exits.CodeTarget, &st.id, msg, exits.Name(proto.QuestionName(int(n))))
		}
		queued[n] = ent
	}
	return queued, nil
}

// queuedFlagPost is the entry of s's outbox that is an own post in question n's thread closing it
// (reopening it, with reopen), false when none is queued.
func queuedFlagPost(s state.Store, n int64, reopen bool) (state.Sending, bool) {
	for _, ent := range s.Outbox.Sending {
		switch ent.Room {
		case proto.PurposeQuestions:
			p, ok := team.PlacementOf(ent.Txn, ent.Content)
			if ok && p.Thread != nil && p.Thread.N == n && (reopen && p.Thread.Reopen || !reopen && p.Thread.Close) {
				return ent, true
			}
		case proto.PurposeMain, proto.PurposeReports:
			// The other rooms' sends are never a post in a question's thread.
		}
	}
	return state.Sending{}, false
}

// queuedRetry is a retry's answer when its post is still queued: the sent record the first call
// gave (queued, no id) and the question as the index reads it, and nothing posted a second time.
func (e *Engine) queuedRetry(ctx context.Context, st sendTeam, n int64, ent state.Sending) ([]records.Record, error) {
	view, err := indexView(ctx, st)
	if err != nil {
		return nil, err
	}
	s := qsent{since: ent.SinceMS}
	return []records.Record{sentRecord(st.id, s), questionAfter(st, view, n, s, false, false)}, nil
}

// reopenQuestion is the coordinator's reopen of one closed question: a quiet reopening post, then
// the retitle back (the closed prefix gone) when this seat posted its root. The question is
// judged before anything is sent.
func (e *Engine) reopenQuestion(ctx context.Context, a wire.ReopenArgs, stdin *string, out RecordWriter) wire.Done {
	n, err := questionN(a.Team, a.Q)
	if err != nil {
		return doneOf(err)
	}
	st, err := e.questionsTeam(ctx, a.Team)
	if err != nil {
		return doneOf(err)
	}
	note, err := e.expandOptional(ctx, st, stdin)
	if err != nil {
		return doneOf(err)
	}
	var open []int64
	if _, err := st.tm.Questions(ctx, func(v team.QuestionsView) ([]team.Placement, error) {
		q, err := keptQuestion(st, v, n)
		if err != nil {
			return nil, err
		}
		if !q.Closed {
			open = append(open, n)
		}
		return nil, nil
	}); err != nil {
		return doneOf(err)
	}
	queued, err := e.queuedPosts(st, open, true, msgQNotClosed)
	if err != nil {
		return doneOf(err)
	}
	if ent, ok := queued[n]; ok {
		rs, err := e.queuedRetry(ctx, st, n, ent)
		if err != nil {
			return doneOf(err)
		}
		return writeRecords(out, rs...)
	}
	s, v, err := e.qpost(ctx, st, state.SendThread, false, func(c proto.Composer, _ team.QuestionsView) (proto.Outgoing, error) {
		o, err := c.Thread(proto.ThreadPost{N: n, Text: note, Reopen: true})
		return o, threadError(st, note, int64(len(note)), err)
	})
	if err != nil {
		return doneOf(err)
	}
	recs := []records.Record{sentRecord(st.id, s)}
	retitled := false
	if q, ok := v.Index.Question(n); ok && q.From == st.self && q.EventID != "" {
		rs, rv, err := e.retitlePost(ctx, st, n, q.Headline)
		if err != nil {
			return doneOf(err)
		}
		recs = append(recs, sentRecord(st.id, rs))
		v, retitled = rv, true
	}
	r := questionAfter(st, v, n, s, false, false)
	r.Retitled = &retitled
	return writeRecords(out, append(recs, r)...)
}

// retitlePost fetches Q<n>'s root and posts its retitle edit under headline.
func (e *Engine) retitlePost(ctx context.Context, st sendTeam, n int64, headline string) (qsent, team.QuestionsView, error) {
	var root string
	if _, err := st.tm.Questions(ctx, func(v team.QuestionsView) ([]team.Placement, error) {
		q, err := keptQuestion(st, v, n)
		switch {
		case err != nil:
			return nil, err
		case q.From != st.self:
			return nil, exits.New(exits.CodeTarget, &st.id, msgQOtherSeat, exits.Name(proto.QuestionName(int(n))))
		case q.EventID == "":
			return nil, exits.New(exits.CodeNotReady, &st.id, msgQUnposted, exits.Name(proto.QuestionName(int(n))))
		}
		root = q.EventID
		return nil, nil
	}); err != nil {
		return qsent{}, team.QuestionsView{}, err
	}
	raw, err := st.tm.FetchEvent(ctx, root)
	if err != nil {
		return qsent{}, team.QuestionsView{}, fetchErr(ctx, st.id, root, err)
	}
	parsed, err := proto.Parse(raw)
	if err != nil {
		return qsent{}, team.QuestionsView{}, exits.New(exits.CodeUntrusted, &st.id, msgQNotKept, exits.Team(st.id), exits.Name(proto.QuestionName(int(n))))
	}
	original, ok := proto.DecodeEvent(parsed)
	if !ok {
		return qsent{}, team.QuestionsView{}, exits.New(exits.CodeUntrusted, &st.id, msgQNotKept, exits.Team(st.id), exits.Name(proto.QuestionName(int(n))))
	}
	return e.qpost(ctx, st, state.SendRetitle, false, func(c proto.Composer, _ team.QuestionsView) (proto.Outgoing, error) {
		o, err := c.Retitle(proto.RetitlePost{N: n, Headline: headline, Original: original})
		if re, ok := errors.AsType[*proto.RefusalError](err); ok && re.Reason == proto.ReasonBody {
			return o, exits.New(exits.CodeBody, &st.id, msgQHeadline)
		}
		return o, err
	})
}

// retitle is 2.5: an own question's new headline, from stdin.
func (e *Engine) retitle(ctx context.Context, a wire.RetitleArgs, stdin *string, out RecordWriter) wire.Done {
	n, err := questionN(a.Team, a.Q)
	if err != nil {
		return doneOf(err)
	}
	st, err := e.questionsTeam(ctx, a.Team)
	if err != nil {
		return doneOf(err)
	}
	if stdin == nil {
		return doneOf(exits.New(exits.CodeUsage, &st.id, msgRetitleNoText))
	}
	if err = e.checkHeadline(ctx, st, *stdin); err != nil {
		return doneOf(err)
	}
	s, v, err := e.retitlePost(ctx, st, n, *stdin)
	if err != nil {
		return doneOf(err)
	}
	r := questionAfter(st, v, n, s, false, false)
	retitled := true
	r.Retitled = &retitled
	return writeRecords(out, sentRecord(st.id, s), r)
}

// bumpTarget is one question bump judged: why it is skipped, "" for a bump.
type bumpTarget struct {
	n        int64
	headline string
	why      string
}

// bump is 2.7: a notifying thread post for each named, or every waiting, question that has
// waited at least --min-age; the others are skipped with why. The sent records come first,
// then every bump record in question order.
func (e *Engine) bump(ctx context.Context, a wire.BumpArgs, out RecordWriter) wire.Done {
	if (len(a.Qs) > 0) == a.Waiting || a.MinAgeS < 0 {
		return doneOf(exits.New(exits.CodeUsage, a.Team, msgQBumpUsage))
	}
	ns := make([]int64, 0, len(a.Qs))
	for _, name := range a.Qs {
		n, err := questionN(a.Team, name)
		if err != nil {
			return doneOf(err)
		}
		ns = append(ns, n)
	}
	st, err := e.questionsTeam(ctx, a.Team)
	if err != nil {
		return doneOf(err)
	}
	targets, err := e.bumpTargets(ctx, st, ns, a)
	if err != nil {
		return doneOf(err)
	}
	bumpNote, err := e.expandOptional(ctx, st, a.Note)
	if err != nil {
		return doneOf(err)
	}
	var sent, bumps []records.Record
	for _, j := range targets {
		name := proto.QuestionName(int(j.n))
		if j.why != "" {
			bumps = append(bumps, records.Bump{Team: st.id, Q: name, Why: &j.why})
			continue
		}
		text := name + " still waiting: " + j.headline
		if bumpNote != "" {
			text += "\n\n" + bumpNote
		}
		s, _, err := e.qpost(ctx, st, state.SendThread, false, func(c proto.Composer, _ team.QuestionsView) (proto.Outgoing, error) {
			o, err := c.Thread(proto.ThreadPost{N: j.n, Text: text})
			return o, threadError(st, text, int64(len(text)), err)
		})
		if err != nil {
			return doneOf(err)
		}
		sent = append(sent, sentRecord(st.id, s))
		bumps = append(bumps, records.Bump{Team: st.id, Q: name, Bumped: true})
	}
	return writeRecords(out, append(sent, bumps...)...)
}

// bumpTargets judges bump's questions under one compose hold: every name kept (23 otherwise).
func (e *Engine) bumpTargets(ctx context.Context, st sendTeam, ns []int64, a wire.BumpArgs) ([]bumpTarget, error) {
	var targets []bumpTarget
	now := e.cfg.Clock.WallMS()
	_, err := st.tm.Questions(ctx, func(v team.QuestionsView) ([]team.Placement, error) {
		if a.Waiting {
			ns = waitingNumbers(v.Index)
		}
		for _, n := range ns {
			q, err := keptQuestion(st, v, n)
			if err != nil {
				return nil, err
			}
			j := bumpTarget{n: n, headline: q.Headline}
			switch {
			case !q.Waiting():
				j.why = records.BumpAnswered
			case now-q.WaitingMs < a.MinAgeS*1000:
				j.why = records.BumpYoung
			case pastThreadLimit(v.Index, q, now):
				return nil, threadPast(st, n)
			}
			targets = append(targets, j)
		}
		return nil, nil
	})
	return targets, err
}

// waitingNumbers are the index's waiting questions, oldest waiting first.
func waitingNumbers(x *proto.QuestionIndex) []int64 {
	var qs []proto.IndexedQuestion
	for n := int64(1); n < x.Next(); n++ {
		if q, ok := x.Question(n); ok && !q.Redacted() && q.Waiting() {
			qs = append(qs, q)
		}
	}
	slices.SortStableFunc(qs, func(a, b proto.IndexedQuestion) int { return cmpInt64(a.WaitingMs, b.WaitingMs) })
	ns := make([]int64, 0, len(qs))
	for _, q := range qs {
		ns = append(ns, q.N)
	}
	return ns
}

func cmpInt64(a, b int64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// questions is QL1 with 2.6's --waiting, --for and --digest: the questions of each team this
// member coordinates (the flag's, or every one held).
func (e *Engine) questions(ctx context.Context, a wire.QuestionsArgs, out RecordWriter) wire.Done {
	switch {
	case a.Digest:
		return e.digestVerb(ctx, a, out)
	case a.Thread != nil:
		return doneOf(exits.New(exits.CodeUsage, a.Team, msgQThreadNoDigest))
	}
	teams, err := e.coordinated(ctx, a.Team)
	if err != nil {
		return doneOf(err)
	}
	var (
		recs   []records.Record
		failed []error
	)
	for _, st := range teams {
		rs, err := e.teamQuestions(ctx, st, a)
		if err != nil {
			failed = append(failed, err)
			recs = append(recs, records.TeamFailedOf(st.id, err))
			continue
		}
		recs = append(recs, rs...)
	}
	switch {
	case len(failed) == len(teams):
		return doneOf(failed[0])
	case len(failed) > 0:
		if d := writeRecords(out, recs...); d.Error != nil {
			return d
		}
		return doneOf(exits.New(exits.CodePartial, nil, msgQPartial))
	}
	return writeRecords(out, recs...)
}

// coordinated are the held teams this member coordinates by their verified rosters: with the
// flag that team (11 when it does not), else every one (11 for none).
func (e *Engine) coordinated(ctx context.Context, flag *paths.TeamID) ([]sendTeam, error) {
	if flag != nil {
		st, err := e.questionsTeam(ctx, flag)
		if err != nil {
			return nil, err
		}
		return []sendTeam{st}, nil
	}
	cands, err := e.candidates(ctx, nil)
	if err != nil {
		return nil, err
	}
	var teams []sendTeam
	for _, c := range cands {
		r, ok, verified := c.roster()
		if coord, has := r.Coordinator(); ok && verified && has && coord == c.self {
			teams = append(teams, sendTeam{id: c.id, tm: c.tm, roster: r, self: c.self, anchors: c.anchors})
		}
	}
	if len(teams) == 0 {
		return nil, exits.New(exits.CodeRole, nil, msgQNoneCoordinated)
	}
	return teams, nil
}

// unattachedMs is how far back questions lists unattached human posts (QL1): 14 days.
const unattachedMs = 14 * 24 * 3600 * 1000

// maxListed is QL1's bound on the records of one team, after which a more record follows.
const maxListed = 256

// indexView is the team's questions index at the head, read under its compose hold.
func indexView(ctx context.Context, st sendTeam) (team.QuestionsView, error) {
	var view team.QuestionsView
	_, err := st.tm.Questions(ctx, func(v team.QuestionsView) ([]team.Placement, error) {
		view = v
		return nil, nil
	})
	return view, err
}

// teamQuestions are one team's records.
func (e *Engine) teamQuestions(ctx context.Context, st sendTeam, a wire.QuestionsArgs) ([]records.Record, error) {
	view, err := indexView(ctx, st)
	if err != nil {
		return nil, err
	}
	forID := ""
	if a.For != nil {
		ids, err := askedBy(st, []string{*a.For})
		if err != nil {
			return nil, err
		}
		forID = ids[0]
	}
	x := view.Index
	var ns []int64
	if a.Waiting {
		ns = waitingNumbers(x)
	} else {
		for n := int64(1); n < x.Next(); n++ {
			ns = append(ns, n)
		}
	}
	var recs []records.Record
	for _, n := range ns {
		q, ok := x.Question(n)
		switch {
		case !ok, !a.All && !a.Waiting && q.Closed, forID != "" && !slices.Contains(q.AskedBy, forID):
			continue
		}
		recs = append(recs, questionRecord(st, q, nil))
	}
	if !a.Waiting && forID == "" {
		since := e.cfg.Clock.WallMS() - unattachedMs
		for _, u := range x.Unattached() {
			if u.SentMs >= since {
				recs = append(recs, records.Unattached{Team: st.id, ID: u.ID, From: st.namer().name(u.From), SentMS: u.SentMs})
			}
		}
	}
	if len(recs) > maxListed {
		recs = append(recs[:maxListed], records.More{Pending: int64(len(recs) - maxListed)})
	}
	return recs, nil
}
