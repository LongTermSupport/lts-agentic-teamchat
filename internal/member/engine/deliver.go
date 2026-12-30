package engine

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/deliver"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/records"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/team"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// SessionFacts are what the session's hooks and its token message tell the link (DV1): the
// inbox socket, its token and the transcript, and whether the session is idle (its last hook
// was Stop, or SessionStart with no prompt since).
type SessionFacts struct {
	// Socket, Token and Transcript are kept as set before when empty.
	Socket, Token, Transcript string
	// Idle is always taken.
	Idle bool
	// Seq numbers the link's facts, in the order its hooks told them: facts numbered below the
	// last taken are dropped, so a late retry never undoes newer facts (issue 73). 0 is always
	// taken.
	Seq int64
}

// sessionFacts are the session's facts on the state goroutine; gone is a connect that said
// the socket is gone, until a hook tells a socket again; seq is the highest Seq taken.
type sessionFacts struct {
	socket, token, transcript string
	idle, gone                bool
	seq                       int64
	// gapLogged is the live gap last written to the log, once gapSeen: the log says why the
	// engine is not live once for each change of the reason.
	gapLogged string
	gapSeen   bool
}

// The first missing fact of live delivery, in the order delivery needs them; LiveGap is empty
// when delivery is live. Each names a fact by whether it is told, never its value.
const (
	GapDelivery   = "delivery is not by socket"
	GapInbox      = "no inbox to deliver through"
	GapSocket     = "no socket told"
	GapToken      = "no token told"
	GapTranscript = "no transcript told"
	GapGone       = "the socket was found gone"
)

// stall is B 2.7.3's stall: failing since the first failed write after the last full one,
// stalled once every write failed for stallAfter.
type stall struct {
	failing, stalled bool
	since            time.Duration
}

// deliveryState is one team's trailing facts held for its next delivery (answered, held back,
// gap, the stop told), when a delivery of facts alone last went, and until when its restored
// items wait for a re-fetch that failed.
type deliveryState struct {
	answered   []proto.Answered
	heldBack   map[string]int64
	stopTold   string
	trailingAt time.Duration
	fetchAfter time.Duration
	gap        bool
	// gapSpan is the times the held gaps' messages lie between; unknown once any gap held came
	// without its times.
	gapSpan      gapSpan
	trailingSent bool
	// seen is when the link first saw each deliverable item pending (coalesce.go).
	seen map[string]time.Duration
	// typed are the rooms a human was last told typing in, at what boot time, and typingEnded when
	// the last typing stopped (coalesce.go).
	typed       map[string]time.Duration
	typingEnded time.Duration
	// noReceipt are the sends warned of (receiptwarn.go), oldest first, held until a delivery
	// carries them.
	noReceipt []proto.NoReceipt
	// mailWaiting are the room seat's notices taken, oldest first, held in memory until a delivery
	// carries them, at most proto.MaxTrailingLines in one.
	mailWaiting []proto.MailWaiting
	// forgeRefs are the references of the held fetches this link judged, and forgeTold the held
	// fetches already told to the session, by item id (forgeholdfact.go); memory only.
	forgeRefs map[string]string
	forgeTold map[string]bool
	// forgeUnshown are the held fetches already named in the log as unable to render.
	forgeUnshown map[string]bool
	// notGivenTold are the refused messages already named to the session, by event id
	// (notgivenfact.go); memory only.
	notGivenTold map[string]bool
}

// hold keeps a persisted batch's trailing facts, with its answered lines (answeredLines).
func (d *deliveryState) hold(b team.Batch, answered []proto.Answered) {
	d.answered = append(d.answered, answered...)
	for from, n := range b.HeldBack {
		if d.heldBack == nil {
			d.heldBack = map[string]int64{}
		}
		d.heldBack[from] += n
	}
	if b.Gap {
		d.gapSpan = d.gapSpan.with(d.gap, b.GapSinceMS, b.GapUntilMS)
	}
	d.gap = d.gap || b.Gap
	d.mailWaiting = append(d.mailWaiting, b.MailWaiting...)
}

// gapSpan is the times between which held gaps lost messages: known only while every gap held
// came with its times (Plan 00267 Task 8.1).
type gapSpan struct {
	sinceMS, untilMS int64
	unknown          bool
}

// with is the span widened by one more gap's times; held is whether a gap was held before it.
func (g gapSpan) with(held bool, sinceMS, untilMS int64) gapSpan {
	switch {
	case g.unknown || sinceMS == 0 && untilMS == 0:
		return gapSpan{unknown: true}
	case !held:
		return gapSpan{sinceMS: sinceMS, untilMS: untilMS}
	}
	return gapSpan{sinceMS: min(g.sinceMS, sinceMS), untilMS: max(g.untilMS, untilMS)}
}

// stopDue is whether a stopped line is owed: the team is stopped and that stop was not told.
func (d *deliveryState) stopDue(stopped string) bool { return stopped != "" && stopped != d.stopTold }

// factsAt is when the team's trailing facts alone are due as a delivery (n3e-D14: at most once
// per trailingEvery); false with no fact held. untold is whether a held fetch or a refused message
// is yet to be told.
func (d *deliveryState) factsAt(stopped string, untold bool) (time.Duration, bool) {
	if len(d.answered) == 0 && len(d.heldBack) == 0 && len(d.noReceipt) == 0 && len(d.mailWaiting) == 0 && !untold && !d.gap && !d.stopDue(stopped) {
		return 0, false
	}
	if !d.trailingSent {
		return 0, true
	}
	return d.trailingAt + trailingEvery, true
}

// told is what one delivery carried of the team's facts, for its full write to take out.
type told struct {
	facts     deliver.Facts
	answered  int
	heldBack  map[string]int64
	stopped   string
	noReceipt int
	// mailWaiting is how many of the held mail waiting lines the delivery carried.
	mailWaiting int
	// forge are the held fetches the delivery named, by item id.
	forge []string
	// notGiven are the refused messages the delivery named, by event id.
	notGiven []string
	// unshown are the held fetches that cannot render as a line and were not yet named: the
	// caller logs each once.
	unshown []string
}

// take is the facts for a delivery now, each answer's sender named; held-back lines sorted by
// sender. forge and notGiven are the held fetches and refused messages yet to be told, their
// senders named here too.
func (d *deliveryState) take(stopped string, n namer, forge []proto.ForgeHold, notGiven []proto.NotGiven) told {
	t := told{answered: len(d.answered), heldBack: maps.Clone(d.heldBack), noReceipt: len(d.noReceipt)}
	t.facts = deliver.Facts{Gap: d.gap, NoReceipt: slices.Clone(d.noReceipt)}
	t.facts.MailWaiting = slices.Clone(d.mailWaiting[:min(len(d.mailWaiting), proto.MaxTrailingLines)])
	t.mailWaiting = len(t.facts.MailWaiting)
	for _, f := range forge {
		f.From = n.from(f.From)
		if !f.Renders() {
			// A sender the roster cannot name still gets its line, under a placeholder: one hold must
			// not fail the delivery's other facts. A hold that renders no better is left untold.
			f.From = unnamedSender
		}
		if !f.Renders() {
			if !d.forgeUnshown[f.ID] {
				if d.forgeUnshown == nil {
					d.forgeUnshown = map[string]bool{}
				}
				d.forgeUnshown[f.ID] = true
				t.unshown = append(t.unshown, f.ID)
			}
			continue
		}
		t.forge = append(t.forge, f.ID)
		t.facts.ForgeHolds = append(t.facts.ForgeHolds, f)
	}
	t.name(notGiven, n)
	if d.gap && !d.gapSpan.unknown {
		t.facts.GapSinceMS, t.facts.GapUntilMS = d.gapSpan.sinceMS, d.gapSpan.untilMS
	}
	for _, a := range d.answered {
		a.From = n.from(a.From)
		t.facts.Answered = append(t.facts.Answered, a)
	}
	for _, from := range slices.Sorted(maps.Keys(d.heldBack)) {
		t.facts.HeldBack = append(t.facts.HeldBack, proto.HeldBack{From: n.from(from), Count: int(d.heldBack[from])})
	}
	if d.stopDue(stopped) {
		t.facts.Stopped, t.stopped = true, stopped
	}
	return t
}

// name puts the refused messages in the delivery, their senders named by n. One that renders
// under no sender is counted told and left to `teamchat dropped`.
func (t *told) name(notGiven []proto.NotGiven, n namer) {
	for _, x := range notGiven {
		if x.From = n.from(x.From); !x.Renders() {
			x.From = unnamedSender
		}
		t.notGiven = append(t.notGiven, x.ID)
		if x.Renders() {
			t.facts.NotGiven = append(t.facts.NotGiven, x)
		}
	}
}

// sent takes out what a fully written delivery told; one of facts alone starts the minute.
func (d *deliveryState) sent(t told, factsOnly bool, now time.Duration) {
	d.answered = slices.Clone(d.answered[min(t.answered, len(d.answered)):])
	d.noReceipt = slices.Clone(d.noReceipt[min(t.noReceipt, len(d.noReceipt)):])
	d.mailWaiting = slices.Clone(d.mailWaiting[min(t.mailWaiting, len(d.mailWaiting)):])
	for from, n := range t.heldBack {
		if d.heldBack[from] -= n; d.heldBack[from] <= 0 {
			delete(d.heldBack, from)
		}
	}
	d.toldForge(t.forge)
	d.toldNotGiven(t.notGiven)
	if t.facts.Gap {
		d.gap, d.gapSpan = false, gapSpan{}
	}
	if t.stopped != "" {
		d.stopTold = t.stopped
	}
	if factsOnly {
		d.trailingAt, d.trailingSent = now, true
	}
}

// drop forgets facts that do not render, so they never hold the team's deliveries.
func (d *deliveryState) drop(stopped string) {
	d.answered, d.heldBack, d.gap, d.gapSpan, d.noReceipt, d.mailWaiting = nil, nil, false, gapSpan{}, nil, nil
	if stopped != "" {
		d.stopTold = stopped
	}
}

// sender is deliver's Namer over the verified roster: an agent's handle and its role, the
// admin as `admin` twice, a human's localpart with no role.
func (n namer) sender(id string) (string, string) { return n.from(id), n.role(id) }

func (n namer) from(id string) string {
	if id == proto.AdminID(n.server) {
		return proto.RoleAdmin
	}
	if h, ok := proto.AgentHandle(id, n.server); ok {
		return h.String()
	}
	if local, ok := proto.Localpart(id, n.server); ok {
		return local
	}
	return id
}

func (n namer) role(id string) string {
	if id == proto.AdminID(n.server) {
		return proto.RoleAdmin
	}
	return n.roster.Members[id].Role
}

// awaitingIDs are the items of s awaiting a delivery's proof (n3e-6 D1): they stay in pending,
// handed to the delivery's nonce, and no recv, ack, return, redaction or restart moves them.
func awaitingIDs(s *state.Store) map[string]bool {
	out := map[string]bool{}
	if s == nil {
		return out
	}
	for _, a := range s.Awaiting {
		for _, id := range a.IDs {
			out[id] = true
		}
	}
	return out
}

// seenIDs are the items of s the session may have seen, which a redaction leaves for their own
// settlement: those awaiting a delivery's proof, those handed to a recv (its ack settles them)
// and those declared missing (a late proof finds them).
func seenIDs(s *state.Store) map[string]bool {
	out := awaitingIDs(s)
	if s == nil {
		return out
	}
	for _, p := range s.Pending {
		if p.Handed != nil {
			out[p.ID] = true
		}
	}
	for _, m := range s.Missed {
		for _, id := range m.IDs {
			out[id] = true
		}
	}
	return out
}

// deliverable is whether item id of s can still be delivered: pending, not handed, not held.
func deliverable(s *state.Store, id string) bool {
	return slices.ContainsFunc(s.Pending, func(p state.Pending) bool { return p.ID == id && p.Handed == nil && !p.Held })
}

// takePending removes ids from s's pending, and is the items removed.
func takePending(s *state.Store, ids []string) []state.Pending {
	var left []state.Pending
	s.Pending = slices.DeleteFunc(s.Pending, func(p state.Pending) bool {
		if slices.Contains(ids, p.ID) {
			left = append(left, p)
			return true
		}
		return false
	})
	return left
}

// deliveryItems are h's deliverable items at wall for deliver.Build, in the store's order: a
// verdict from memory (nil for a restored item not fetched again), a TIMEOUT from its key and
// the outbox. An item held to a later slot (NotBefore) waits for it, as in lookAt, so a due
// item's delivery never carries it early. Question is the question the item is in, as the
// team's index places it (R34).
func deliveryItems(h *held, wall int64) []deliver.Item {
	var out []deliver.Item
	quote := quoterOf(h)
	for _, p := range h.store.Pending {
		if p.Handed != nil || p.Held || p.NotBefore > wall {
			continue
		}
		v, known := h.content[p.ID]
		it := deliver.Item{Pending: p, Question: itemQuestion(h, p, v).Entry(), Quote: quote}
		if p.Item == records.KindTimeout {
			it.Timeout = timeoutOf(p, h.store.Outbox.Pings)
		} else if known {
			it.Verdict = &v
			it.Image, it.ImageRefused = h.images[p.ID].path, h.images[p.ID].refused
		}
		out = append(out, it)
	}
	return out
}

// maxQuotes bounds the quote cache: the oldest first line goes when a newer one would pass it.
const maxQuotes = 512

// quoteCache is the first line of each message this link has held, by event id, kept after the
// message is delivered and its content dropped (issue 129). Memory only, bounded by maxQuotes.
type quoteCache struct {
	text  map[string]string
	order []string
}

// remember keeps v's content in memory for delivery and its first line in the quote cache.
func (h *held) remember(id string, v proto.Verdict) {
	h.content[id] = v
	q := proto.Quote(contentText(v))
	if q == "" {
		return
	}
	if h.quotes.text == nil {
		h.quotes.text = map[string]string{}
	}
	if _, ok := h.quotes.text[id]; !ok {
		h.quotes.order = append(h.quotes.order, id)
	}
	h.quotes.text[id] = q
	for len(h.quotes.order) > maxQuotes {
		delete(h.quotes.text, h.quotes.order[0])
		h.quotes.order = h.quotes.order[1:]
	}
}

// rememberAll is remember for each item of a written batch.
func (h *held) rememberAll(added map[string]proto.Verdict) {
	for id, v := range added {
		h.remember(id, v)
	}
}

// dropContent forgets the content of an item that was delivered; its first line stays quotable.
func (h *held) dropContent(id string) {
	delete(h.content, id)
	delete(h.images, id)
}

// forgetItem drops an item that is never to be shown, its content and its quote both: a redacted
// or dropped item is not quotable.
func (h *held) forgetItem(id string) {
	delete(h.content, id)
	delete(h.images, id)
	if _, ok := h.quotes.text[id]; !ok {
		return
	}
	delete(h.quotes.text, id)
	h.quotes.order = slices.DeleteFunc(h.quotes.order, func(o string) bool { return o == id })
}

// contentText is the text of v an entry quotes: a human post's body, else an agent item's text,
// else its body.
func contentText(v proto.Verdict) string {
	switch {
	case v.Human.Body != "":
		return v.Human.Body
	case v.Content.Text.Text != "":
		return v.Content.Text.Text
	default:
		return v.Content.Body
	}
}

// quoterOf gives the text an entry may quote of the event it replies to or its thread root: the
// content this link holds of it, else the first line it kept of it once delivered, else the
// headline of the question it roots; "" for none.
func quoterOf(h *held) func(string) string {
	return func(id string) string {
		if v, ok := h.content[id]; ok {
			return contentText(v)
		}
		if q, ok := h.quotes.text[id]; ok {
			return q
		}
		if h.team == nil {
			return ""
		}
		return h.team.QuestionRoot(id)
	}
}

// itemQuestion is the question a pending item of the questions room is in, from the team's
// index (team.Team.QuestionIn, the one resolver): a human post by its id and relations, a
// reminder by its question's id (its key's event); nothing for main's items or with no team. A
// relayed item is placed by no index here: its relay's account names its question (deliver).
func itemQuestion(h *held, p state.Pending, v proto.Verdict) team.InQuestion {
	if p.Room == proto.PurposeMain || h.team == nil {
		return team.InQuestion{}
	}
	id := p.ID
	if i := strings.IndexByte(id, '~'); i >= 0 {
		id = id[:i]
	}
	return h.team.QuestionIn(id, v.Human)
}

// timeoutOf is a TIMEOUT's account from its key (proto.TimeoutKey); nil for a key without one,
// which fails its slot.
func timeoutOf(p state.Pending, pings []state.Ping) *deliver.Timeout {
	event, silent, keyed := strings.Cut(p.ID, "~")
	if !keyed {
		return nil
	}
	t := &deliver.Timeout{Silent: silent}
	for _, ping := range pings {
		if ping.ID == event {
			t.Ping = ping
		}
	}
	return t
}

// newNonce is a delivery's nonce, 8 hex from crypto/rand, distinct from every nonce s still
// watches (awaiting and missed); s nil for a membership notice.
func newNonce(s *state.Store) (string, error) {
	for {
		var b [4]byte
		if _, err := rand.Read(b[:]); err != nil {
			return "", fmt.Errorf("engine: the nonce: %w", err)
		}
		n := hex.EncodeToString(b[:])
		if s == nil || !nonceUsed(s, n) {
			return n, nil
		}
	}
}

func nonceUsed(s *state.Store, n string) bool {
	return slices.ContainsFunc(s.Awaiting, func(a state.Awaiting) bool { return a.Nonce == n }) ||
		slices.ContainsFunc(s.Missed, func(m state.Missed) bool { return m.Nonce == n })
}

// transcriptSize is the transcript's size before a delivery, from an lstat; 0 for a transcript
// not yet created (n3e-D10).
func transcriptSize(path string) (int64, error) {
	fi, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("engine: the transcript's size: %w", err)
	}
	return fi.Size(), nil
}

// delivers is whether this link delivers to a socket: socket mode with a dialer.
func (e *Engine) delivers() bool {
	return e.cfg.Delivery == state.DeliverySocket && e.cfg.Inbox != nil
}

// liveLocked is Live on the state goroutine.
func (e *Engine) liveLocked() bool { return e.liveGapLocked() == "" }

// liveGapLocked is LiveGap on the state goroutine.
func (e *Engine) liveGapLocked() string {
	s := e.sess
	switch {
	case e.cfg.Delivery != state.DeliverySocket:
		return GapDelivery
	case e.cfg.Inbox == nil:
		return GapInbox
	case s.socket == "":
		return GapSocket
	case s.token == "":
		return GapToken
	case s.transcript == "":
		return GapTranscript
	case s.gone:
		return GapGone
	}
	return ""
}

// socketGapLocked is the live gap of a socket-delivery engine, empty for another delivery, which
// is not live by design and has no fact to name.
func (e *Engine) socketGapLocked() string {
	if e.cfg.Delivery != state.DeliverySocket {
		return ""
	}
	return e.liveGapLocked()
}

// LiveGap is the first fact delivery lacks to be live (the Gap constants), empty when it is live,
// so a seat that is present but not live can say why (issue 134).
func (e *Engine) LiveGap() string {
	gap := GapDelivery
	if err := e.do(context.Background(), func() { gap = e.liveGapLocked() }); err != nil {
		return GapDelivery
	}
	return gap
}

// noteLiveGap writes one log line when the reason delivery is not live changes, or when it
// becomes live; on the state goroutine. A wait session is not live by design and says nothing.
func (e *Engine) noteLiveGap() {
	if e.cfg.Delivery != state.DeliverySocket {
		return
	}
	gap := e.liveGapLocked()
	if e.sess.gapSeen && e.sess.gapLogged == gap {
		return
	}
	e.sess.gapSeen, e.sess.gapLogged = true, gap
	if gap == "" {
		e.logf("delivery live")
		return
	}
	e.logf("delivery not live: %s", gap)
}

// Live is whether delivery is live (DV1): socket mode with a dialer, the socket, its token and
// the transcript all told, and no connect since has found the socket gone. An ended engine is
// not live.
func (e *Engine) Live() bool {
	live := false
	if err := e.do(context.Background(), func() { live = e.liveLocked() }); err != nil {
		return false
	}
	return live
}

// SetSession takes the session's facts (the link hands it every accepted hook op's facts and
// the keeper's token, on its run context) and pokes the delivery loop. A socket told clears
// gone; facts numbered below the last taken are dropped.
func (e *Engine) SetSession(ctx context.Context, f SessionFacts) error {
	return e.do(ctx, func() { e.takeSession(f) })
}

// takeSession is SetSession on the state goroutine.
func (e *Engine) takeSession(f SessionFacts) {
	if f.Seq != 0 && f.Seq < e.sess.seq {
		e.logf("session facts %d dropped as older than %d", f.Seq, e.sess.seq)
		return
	}
	e.sess.seq = max(e.sess.seq, f.Seq)
	if f.Seq != 0 && e.cfg.SessionTaken != nil {
		e.cfg.SessionTaken(f.Seq)
	}
	if f.Socket != "" {
		e.sess.socket, e.sess.gone = f.Socket, false
	}
	if f.Token != "" {
		e.sess.token = f.Token
	}
	if f.Transcript != "" {
		e.sess.transcript = f.Transcript
	}
	e.setIdle(f.Idle)
	e.poke()
	e.publish()
}

// poke wakes the delivery loop's idle wait; pokes while it works are one. It is the poke's
// number, which settled reaches once a whole pass has run since.
func (e *Engine) poke() int64 {
	// Counted before the send, so the loop that takes this kick reads at least n.
	n := e.pokes.Add(1)
	select {
	case e.kick <- struct{}{}:
	default:
	}
	return n
}

// failed is a delivery's or notice's failed write, on the state goroutine: the stall starts at
// the first, and is shown once every write failed for stallAfter.
func (e *Engine) failed() {
	now := e.cfg.Clock.Boot()
	if !e.stall.failing {
		e.stall.failing, e.stall.since = true, now
	}
	if !e.stall.stalled && now-e.stall.since >= stallAfter {
		e.stall.stalled = true
		e.publish()
	}
}

// wrote is a full write, on the state goroutine: the stall ends.
func (e *Engine) wrote() {
	e.stall.failing = false
	if e.stall.stalled {
		e.stall.stalled = false
		e.publish()
	}
}

// countRender counts items dropped because a slot of their entry fails (DV2's
// unusable.render), with a link.log line for each, on the state goroutine.
func (e *Engine) countRender(h *held, ids []string) {
	if len(ids) == 0 {
		return
	}
	for _, id := range ids {
		h.forgetItem(id)
		e.logf("team %s: item %s is dropped: a slot of its entry does not render (unusable.render)", h.id, id)
	}
	e.unusable.Render += int64(len(ids))
	if e.cfg.OnUnusable != nil {
		e.cfg.OnUnusable(e.unusable)
	}
}

// notice is a session-level notice of teamchat's own: MEMBERSHIP, or the operator's signal.
type notice interface {
	Render(nonce string) (string, error)
}

// memberReq is a SendMembership or SendSignal waiting for its turn in the delivery loop; what
// names the notice in link.log.
type memberReq struct {
	m     notice
	what  string
	reply chan memberAnswer
}

type memberAnswer struct {
	written bool
	err     error
}

func (r memberReq) answer(written bool, err error) { r.reply <- memberAnswer{written, err} }

// SendMembership is DV6's session-level send: the notice rendered with a fresh nonce and
// written to the session's socket in the delivery loop's turn, sharing its 2 s pace. It is true
// only after a full write; false with no error when the link is not in socket mode or delivery
// is not live, or the socket refused or is gone; an error is a notice that does not render or a
// context that ended. Nothing is persisted (n3e-D7).
func (e *Engine) SendMembership(ctx context.Context, m proto.Membership) (bool, error) {
	return e.sendNotice(ctx, m, "membership notice")
}

// SendSignal is the operator's signal (Plan 00265 R87) sent as SendMembership sends its
// notice, with the same answers.
func (e *Engine) SendSignal(ctx context.Context, s proto.OperatorSignal) (bool, error) {
	return e.sendNotice(ctx, s, "operator signal")
}

func (e *Engine) sendNotice(ctx context.Context, m notice, what string) (bool, error) {
	live := false
	if err := e.do(ctx, func() { live = e.liveLocked() }); err != nil {
		return false, err
	}
	if !live {
		return false, nil
	}
	req := memberReq{m: m, what: what, reply: make(chan memberAnswer, 1)}
	select {
	case e.members <- req:
	case <-ctx.Done():
		return false, ctx.Err()
	case <-e.done:
		return false, ErrStopped
	}
	select {
	case a := <-req.reply:
		return a.written, a.err
	case <-ctx.Done():
		return false, ctx.Err()
	case <-e.done:
		return false, ErrStopped
	}
}

// imageWait bounds the images of one delivery together: an image not fetched within it is told as
// failed, never held back and never dropped without a word (issue 151).
const imageWait = 30 * time.Second

// imageWant is a human's image post to fetch for a delivery.
type imageWant struct{ id, room string }

// imageOutcome is what became of an image post's fetch: the path of the file, or the proto.Image*
// reason it was refused. Exactly one is set.
type imageOutcome struct{ path, refused string }

// imageRefusal is the closed reason (proto.Image*) for a media fetch that failed with err, from
// its exit, so an entry never carries the failure's own words.
func imageRefusal(err error) string {
	e, ok := errors.AsType[*exits.Error](err)
	if !ok {
		return proto.ImageFailed
	}
	switch e.Code {
	case exits.CodeSize:
		return proto.ImageTooBig
	case exits.CodeSchema:
		return proto.ImageNotImage
	case exits.CodeNotFound:
		return proto.ImageGone
	}
	return proto.ImageFailed
}

// fetchImages fetches, through the team's own media call, each human image post of j (those its
// look found, and the restored ones its re-fetch has just judged), one after another within
// imageWait. It runs off the state goroutine, being network work; prepare stores what it returns.
func (e *Engine) fetchImages(ctx context.Context, j *job, got map[key]fetched) map[string]imageOutcome {
	wants := append([]imageWant(nil), j.images...)
	for _, p := range j.items {
		if f, ok := got[key{j.id, p.ID}]; ok && f.err == nil && f.v.Human.Image && !j.known[p.ID] {
			wants = append(wants, imageWant{id: p.ID, room: p.Room})
		}
	}
	out := make(map[string]imageOutcome, len(wants))
	if len(wants) == 0 {
		return out
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stop := e.cfg.Clock.AfterFunc(imageWait, cancel)
	defer stop()
	for _, w := range wants {
		room := w.room
		m, err := j.tm.Media(ctx, w.id, &room, nil)
		if err != nil {
			e.logf("team %s: the image of %s was not fetched: %v", j.id, w.id, err)
			out[w.id] = imageOutcome{refused: imageRefusal(err)}
			continue
		}
		out[w.id] = imageOutcome{path: m.Path}
	}
	return out
}
