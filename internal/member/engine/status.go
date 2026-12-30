package engine

import (
	"context"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/colour"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/records"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/team"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/wire"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/reissue"
	"github.com/LongTermSupport/lts-agentic-teamchat/matrix"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// The trust a team record shows: main verified (the roster is held), main refused, or not yet
// verified. B 2.2.2 names the key, not its set.
const (
	trustTrusted    = "trusted"
	trustUntrusted  = "untrusted"
	trustUnverified = "unverified"
)

// The states a room record shows beside the team's own (team.Questions*, the reports room's):
// joined, the roster names no such room, or (questions) this member does not coordinate it.
const (
	roomJoined         = "joined"
	roomAbsent         = "absent"
	roomNotCoordinator = "not-coordinator"
)

// failures maps the exits code that stopped a team to status.json's closed set; a stop the set
// has no word for (a refused store) shows only in status and the keeper's report.
var failures = map[string]string{
	exits.CodeToken:     state.FailedUnauthorized,
	exits.CodeForbidden: state.FailedForbidden,
	exits.CodeUntrusted: state.FailedTrust,
	exits.CodeBundle:    state.FailedBundle,
}

func compareTeams(a, b paths.TeamID) int { return strings.Compare(a.String(), b.String()) }

// order is the held teams by id, so every listing is stable.
func (e *Engine) order() []paths.TeamID {
	return slices.SortedFunc(maps.Keys(e.teams), compareTeams)
}

// handle is h's handle, "" while seat.json was never read.
func (h *held) handle() string {
	hd, ok := proto.AgentHandle(h.userID, paths.ServerName(h.id))
	if !ok {
		return ""
	}
	return hd.String()
}

// member is h's short member name for the status line (B27), nil while seat.json was never
// read.
func (h *held) member() *string {
	hd, ok := proto.AgentHandle(h.userID, paths.ServerName(h.id))
	if !ok {
		return nil
	}
	short := hd.Short()
	return &short
}

// teamColour is the colour the status line draws team t in: the admin's override held in
// health, else the automatic colour of its name (B27, n3e-D2).
func teamColour(t paths.TeamID, override *string) string {
	if override != nil && colour.Stored(*override) {
		return *override
	}
	return colour.Auto(t.String())
}

// pending is how many items the store owes, those awaiting a delivery's proof not counted.
func (h *held) pending() int64 {
	if h.store == nil {
		return 0
	}
	awaiting := awaitingIDs(h.store)
	n := int64(0)
	for _, p := range h.store.Pending {
		if !awaiting[p.ID] {
			n++
		}
	}
	return n
}

// awaiting is how many items the store holds that were written to the session's socket and await
// a delivery's proof: the items pending leaves out (issue 97).
func (h *held) awaiting() int64 {
	if h.store == nil {
		return 0
	}
	ids := awaitingIDs(h.store)
	n := int64(0)
	for _, p := range h.store.Pending {
		if ids[p.ID] {
			n++
		}
	}
	return n
}

// seatHolds is what the link holds the seat by, on the state goroutine (issue 112).
func (e *Engine) seatHolds() []SeatHold {
	if e.cfg.SeatHolds == nil {
		return nil
	}
	return e.cfg.SeatHolds()
}

// holdCause is the holds' causes as one down cause, "" for none.
func holdCause(holds []SeatHold) string {
	causes := make([]string, 0, len(holds))
	for _, h := range holds {
		causes = append(causes, h.Cause)
	}
	return strings.Join(causes, "; ")
}

// Refresh shows the seat's holds as they are now: a hold the link made or let go has no engine
// change of its own to publish it.
func (e *Engine) Refresh(ctx context.Context) error {
	return e.do(ctx, e.publish)
}

// publish tells the keeper each held team's report that changed and offers status.json the
// newest status; on the state goroutine, after every change.
func (e *Engine) publish() {
	e.noteLiveGap()
	e.offerStatus(e.buildStatus())
	e.tellTeams()
	e.proofChanged()
	e.armAlarm()
}

// buildStatus is status.json's content as it is now, its written_ms left for the write, and
// tells the keeper each held team's report that changed.
func (e *Engine) buildStatus() state.Status {
	rows := []state.StatusTeam{}
	holds := e.seatHolds()
	for _, id := range e.order() {
		h := e.teams[id]
		if h.removed {
			continue
		}
		rows = append(rows, e.statusRow(h, len(holds) > 0))
		handle := h.handle()
		if handle == "" {
			continue
		}
		report := wire.State{Team: id, Handle: handle, Pending: h.pending(), Delivery: e.cfg.Delivery, Store: state.StoreOK}
		if h.health.LastSyncOKMS > 0 {
			ms := h.health.LastSyncOKMS
			report.LastSyncOKMS = &ms
		}
		report.Down = downCause(h.shown())
		if report.Down == nil && len(holds) > 0 {
			cause := state.ClipDown(holdCause(holds))
			report.Down = &cause
		}
		if h.refused {
			report.Store = state.StoreRefused
		}
		if last, ok := e.sent[id]; !ok || !sameState(last, report) {
			e.sent[id] = report
			e.cfg.OnState(report)
		}
	}
	for _, id := range e.unheld() {
		rows = append(rows, state.StatusTeam{Team: id, Down: true, Delivery: state.DeliveryNone, Colour: teamColour(id, nil)})
	}
	return state.Status{
		Run: e.cfg.Run, Desired: e.desired, UnusableHookStdin: e.unusable.HookStdin, UnusableHookLast: e.unusable.HookLast, Teams: rows, SecondClaude: e.secondShown(),
	}
}

// downCause is the keeper's report's down for a team of health hl (R60): a stop's code, else the
// cause its goroutine named for it down, clipped to what report.json takes; nil while it is up.
func downCause(hl team.Health) *string {
	var cause string
	switch {
	case hl.Stopped != "":
		cause = "stopped: " + hl.Stopped
	case hl.Down:
		cause = state.ClipDown(hl.DownCause)
	default:
		return nil
	}
	return &cause
}

func sameState(a, b wire.State) bool {
	sync := (a.LastSyncOKMS == nil) == (b.LastSyncOKMS == nil) && (a.LastSyncOKMS == nil || *a.LastSyncOKMS == *b.LastSyncOKMS)
	down := (a.Down == nil) == (b.Down == nil) && (a.Down == nil || *a.Down == *b.Down)
	a.LastSyncOKMS, b.LastSyncOKMS, a.Down, b.Down = nil, nil, nil, nil
	return sync && down && a == b
}

func (e *Engine) statusRow(h *held, owed bool) state.StatusTeam {
	row := state.StatusTeam{Team: h.id, Down: h.shown().Down || owed, Delivery: e.cfg.Delivery, Live: e.liveLocked(), Pending: h.pending(), Awaiting: h.awaiting()}
	row.LiveGap = e.socketGapLocked()
	row.Stalled = e.stall.stalled && row.Pending > 0
	row.Member, row.Colour = h.member(), teamColour(h.id, h.health.Colour)
	if handle := h.handle(); handle != "" {
		row.Handle = &handle
	}
	if h.health.Role != "" {
		role := h.health.Role
		row.Role = &role
	}
	if h.duty != "" {
		d := h.duty
		row.Duty = &d
	}
	if f, ok := failures[h.shown().Stopped]; ok {
		row.Failed = &f
	}
	row.Missing = h.missing()
	return row
}

// Refuse shows an add the keeper refused, its seat held by another run (RC1, n3c-D21), in
// status and status.json; the NOTICE is n3e's (n3c-D23).
func (e *Engine) Refuse(ctx context.Context, t paths.TeamID, holder paths.RunID) error {
	return e.do(ctx, func() {
		if _, ok := e.teams[t]; ok {
			return
		}
		e.refused[t] = holder
		e.logf("team %s: the add was refused, the seat is held by run %s", t, holder)
		e.publish()
	})
}

// AddFailed shows a team whose add failed after the keeper handed it over (nothing is held for
// it) as a team that is down, in status and status.json, so a seat that never got its team does
// not look healthy (issue 112).
func (e *Engine) AddFailed(ctx context.Context, t paths.TeamID, cause error) error {
	return e.do(ctx, func() {
		if _, ok := e.teams[t]; ok {
			return
		}
		e.addFailed[t] = struct{}{}
		e.logf("team %s: the add failed, no seat is held: %v", t, cause)
		e.publish()
	})
}

// unheld is the teams status shows with no seat held: the adds the keeper refused and the adds
// that failed, in team order, each once.
func (e *Engine) unheld() []paths.TeamID {
	ids := map[paths.TeamID]struct{}{}
	for id := range e.refused {
		ids[id] = struct{}{}
	}
	for id := range e.addFailed {
		ids[id] = struct{}{}
	}
	// A team added since is shown as the held team it now is, never also as a failed or refused add.
	for id := range ids {
		if h, ok := e.teams[id]; ok && !h.removed {
			delete(ids, id)
		}
	}
	return slices.SortedFunc(maps.Keys(ids), compareTeams)
}

// SetDesired is the keeper's last read of the desired membership (RC1's link half).
func (e *Engine) SetDesired(ctx context.Context, d state.ReportDesired) error {
	return e.do(ctx, func() {
		e.desired = d.State
		e.hooks.desired = d
		e.publish()
	})
}

// teamView is one held team as status reads it, copied off the state goroutine.
type teamView struct {
	id      paths.TeamID
	tm      team.Team
	userID  string
	handle  string
	health  team.Health
	counts  team.Counts
	pending int64
	// awaiting is the items written to the socket and awaiting a delivery's proof (issue 97).
	awaiting int64
	// mainRoom is the seat's main room id, "" while seat.json could not be read.
	mainRoom string

	seenTwice int64
	// holds is what the link holds the seat by; bundleErr is why seat.json did not read, "" when
	// it did.
	holds     []SeatHold
	bundleErr string
	pings     []state.Ping
	answers   map[string][]answerNote
	sending   []state.Sending
	unsent    int64
	// alarm is the liveness alarm's state as problems (alarm.go).
	alarm []records.TeamProblem
	// deliveries and deliveredItems are the team's turn counters (Plan 00008 D5).
	deliveries, deliveredItems int64
	// presence is each roster agent's presence as the homeserver answered status (A 6.6).
	presence map[string]string
	// kits is each member's highest kit seen since the link started (Plan 00267 C7).
	kits map[string]int64
	// second is the second Claude Code the link refused, nil for none (issue 183).
	second *state.StatusSecondClaude
}

// The presence a member record shows beside the three Matrix names: none recorded, or the read
// failed.
const (
	presenceOnline  = matrix.PresenceOnline
	presenceUnknown = "unknown"
)

// presenceWait bounds one team's presence reads, so a homeserver that does not answer delays
// status by at most this.
const presenceWait = 5 * time.Second

// presences is each agent of v's verified roster's presence, read from the homeserver off the
// state goroutine (A 6.6: a direct read touches no presence; this member's own included, so
// its record shows its own link's sync as the others see it). A failed read is logged and left
// out, which the record shows as unknown.
func (e *Engine) presences(ctx context.Context, v teamView) map[string]string {
	if v.tm == nil {
		return nil
	}
	n := v.tm.Notices()
	roster, verified := n.Roster()
	if !verified {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, presenceWait)
	defer cancel()
	out := map[string]string{}
	server := paths.ServerName(v.id)
	for _, id := range slices.Sorted(maps.Keys(roster.Members)) {
		if _, agent := proto.AgentHandle(id, server); !agent {
			continue
		}
		p, found, err := n.Presence(ctx, id)
		if err != nil {
			e.logf("status: team %s: the presence of %s was not read: %v", v.id, id, err)
			continue
		}
		if found {
			out[id] = p
		}
	}
	return out
}

// status is LN5: per held team its team, member and room records, then the refused adds, then
// the runtime record. The roster is read off the state goroutine, from the team's memory.
func (e *Engine) status(ctx context.Context, only *paths.TeamID, out RecordWriter) wire.Done {
	var (
		views    []teamView
		refused  []paths.TeamID
		unusable state.Unusable
		live     bool
		gap      string
	)
	if err := e.do(ctx, func() {
		views, refused = e.snapshot(only)
		unusable = e.unusable
		live = e.liveLocked()
		gap = e.socketGapLocked()
	}); err != nil {
		return internal(err)
	}
	if only != nil && len(views) == 0 && len(refused) == 0 {
		return notHeld(*only)
	}
	var recs []records.Record
	for _, v := range views {
		v.presence = e.presences(ctx, v)
		if v.tm != nil {
			v.kits = v.tm.Kits()
		}
		recs = append(recs, teamRecords(v, e.cfg.Delivery, live, gap)...)
	}
	for _, id := range refused {
		recs = append(recs, records.Team{Team: id, Name: id.String(), Trust: trustUnverified, Delivery: state.DeliveryNone, Down: true})
	}
	if rt, err := e.cfg.Runtime(); err != nil {
		e.logf("status: the runtime cost was not read: %v", err)
	} else {
		rt.Unusable = records.Unusable{HookStdin: unusable.HookStdin, Render: unusable.Render}
		recs = append(recs, rt)
	}
	if err := writeAll(out, recs); err != nil {
		return internal(err)
	}
	if err := out.Flush(); err != nil {
		return internal(err)
	}
	return wire.Done{}
}

// snapshot is the held teams and refused adds status shows, on the state goroutine.
func (e *Engine) snapshot(only *paths.TeamID) ([]teamView, []paths.TeamID) {
	var (
		views   []teamView
		refused []paths.TeamID
	)
	now := e.cfg.Clock.WallMS()
	for _, id := range e.order() {
		h := e.teams[id]
		if h.removed || only != nil && *only != id {
			continue
		}
		pings, answers := shownPings(h, now)
		v := teamView{
			holds: e.seatHolds(), bundleErr: h.bundleErr,
			id: id, tm: h.team, userID: h.userID, handle: h.handle(), mainRoom: h.anchors.MainRoom, health: h.shown(),
			counts: h.counts, pending: h.pending(), awaiting: h.awaiting(), pings: pings, answers: answers, unsent: h.unsent,
			seenTwice: h.seenTwice, deliveries: h.deliveries, deliveredItems: h.deliveredItems,
			second: e.secondShown(),
			alarm:  e.alarmProblems(),
		}
		if h.store != nil {
			v.sending = slices.Clone(h.store.Outbox.Sending)
		}
		views = append(views, v)
	}
	for _, id := range e.unheld() {
		if only == nil || *only == id {
			refused = append(refused, id)
		}
	}
	return views, refused
}

func writeAll(out RecordWriter, rs []records.Record) error {
	for _, r := range rs {
		if err := out.Record(r); err != nil {
			return err
		}
	}
	return nil
}

func teamRecords(v teamView, delivery string, live bool, liveGap string) []records.Record {
	var (
		roster   proto.Roster
		verified bool
	)
	if v.tm != nil {
		roster, verified = v.tm.Notices().Roster()
	}
	tr := records.Team{
		Team: v.id, Name: v.id.String(), Handle: v.handle, Role: v.health.Role, Trust: trustUnverified,
		Delivery: delivery, Live: live, LiveGap: liveGap, Pending: v.pending, Awaiting: v.awaiting, Down: v.health.Down || v.health.Stopped != "" || len(v.holds) > 0,
		Counts: records.TeamCounts{
			Ignored: v.counts.Ignored, Dropped: v.counts.Dropped, DroppedBy: droppedBy(v.counts), Unheard: v.counts.Unheard,
			Gaps: v.counts.Gaps, Redacted: v.counts.Redacted, Unsent: v.unsent,
			SeenTwice: v.seenTwice, HumanOverLimit: v.counts.HumanOverLimit,
			Deliveries: v.deliveries, DeliveredItems: v.deliveredItems,
		},
	}
	tr.Problems = teamProblems(v)
	switch {
	case v.health.Stopped == exits.CodeUntrusted:
		tr.Trust = trustUntrusted
	case verified:
		tr.Trust = trustTrusted
		if roster.Name != "" {
			tr.Name = roster.Name
		}
		if m, ok := roster.Members[v.userID]; ok && tr.Role == "" {
			tr.Role = m.Role
		}
	}
	server := paths.ServerName(v.id)
	out := []records.Record{tr}
	if verified {
		out = append(out, memberRecords(v, roster, server)...)
	}
	n := namer{server: server, roster: roster, verified: verified}
	out = append(out, outboxRecords(v.id, v.pings, v.answers, n)...)
	return append(out, queuedRecords(v.id, v.sending, n)...)
}

// teamProblems are the faults the retired v1 config check named, as status shows them: a bad bundle
// (seat.json or its token missing, unreadable or malformed, which stops the team) and no gh login
// for the forge checks. Each carries the next step.
func teamProblems(v teamView) []records.TeamProblem {
	var out []records.TeamProblem
	for _, h := range v.holds {
		out = append(out, records.TeamProblem{What: h.Cause, Fix: h.Fix})
	}
	if v.health.Stopped == exits.CodeBundle {
		fix := "ccy-teams apply " + v.id.String()
		if v.handle != "" {
			fix = reissue.Fix(v.id, v.handle)
		}
		out = append(out, records.TeamProblem{
			What: "the seat bundle (seat.json and its token) of team " + v.id.String() + " is missing, unreadable or malformed" + bundleCause(v.bundleErr) + ": the team is stopped",
			Fix:  fix + ", then restart the member",
		})
	}
	if v.health.ForgeLogin {
		out = append(out, records.TeamProblem{
			What: "gh has no login for the forge checks: referenced pings are bounced unresolved (no-login) at once",
			Fix:  "log gh in as this seat's user (gh auth login --hostname github.com); this clears when the next forge check succeeds",
		})
	}
	if v.health.MailFault != "" {
		out = append(out, records.TeamProblem{
			What: "the room seat cannot read its mail, and takes none until it can: " + v.health.MailFault,
			Fix:  "have the owner check that the roster names this seat as the room seat; this clears when the next read finds where its mail begins",
		})
	}
	if v.second != nil {
		out = append(out, secondProblem(*v.second))
	}
	return append(out, v.alarm...)
}

// secondProblem is the refusal of a second Claude Code (issue 183) as a problem with its next
// step: only the run's first Claude Code conversation receives deliveries, and when that has
// ended nothing in the run does, so only a new run mends it.
func secondProblem(s state.StatusSecondClaude) records.TeamProblem {
	// The count is a floor: the link writes it at the first refusal and each power of ten.
	times := "at least " + strconv.FormatInt(s.Count, 10) + " times"
	if s.Count == 1 {
		times = "at least once"
	}
	pid := "pid " + strconv.Itoa(s.PID)
	if s.FirstGone {
		return records.TeamProblem{
			What: "a second Claude Code (" + pid + ") was refused, " + times + ", and the first Claude Code has ended: nothing in this run receives deliveries",
			Fix:  "start the seat in a new run; a second Claude Code is never taken into a run that had a first",
		}
	}
	return records.TeamProblem{
		What: "a second Claude Code (" + pid + ") was refused, " + times + ": only the first Claude Code conversation of this run receives deliveries",
		Fix:  "work in the first Claude Code's terminal, or end it and start the seat once in a new run",
	}
}

// bundleCause is the reason seat.json did not read, as the problem's text says it, "" for none.
func bundleCause(cause string) string {
	if cause == "" {
		return ""
	}
	return " (" + cause + ")"
}

// droppedBy is the team's drops by reason as status shows them: a copy, empty for none.
func droppedBy(c team.Counts) map[string]int64 {
	out := maps.Clone(c.DroppedBy)
	if out == nil {
		out = map[string]int64{}
	}
	return out
}

// memberRecords are a verified team's member and room records.
func memberRecords(v teamView, roster proto.Roster, server string) []records.Record {
	var out []records.Record
	for _, id := range slices.Sorted(maps.Keys(roster.Members)) {
		hd, ok := proto.AgentHandle(id, server)
		if !ok {
			continue
		}
		p, found := v.presence[id]
		if !found {
			p = presenceUnknown
		}
		m := records.Member{
			Team: v.id, Handle: hd.String(), Role: roster.Members[id].Role, Present: p == presenceOnline, Presence: p,
			Nickname: roster.Members[id].Nickname,
		}
		if kit, seen := v.kits[id]; seen {
			m.Kit = &kit
		}
		out = append(out, m)
	}
	rooms := []records.Room{
		{Team: v.id, Purpose: proto.PurposeMain, State: roomJoined},
		questionsRoomRecord(v, roster), sideRoomRecord(v, roster, proto.PurposeReports, v.tm.ReportsRoom),
		sideRoomRecord(v, roster, proto.PurposeMeta, v.tm.MetaRoom),
	}
	for _, rec := range rooms {
		rec.Server = server
		if id := shownRoomID(v, roster, rec.Purpose); id != "" {
			rec.RoomID = &id
		}
		out = append(out, rec)
	}
	return out
}

// shownRoomID is the id of v's room for purpose (issue #450): main's from the seat, a side room's
// from the verified roster; "" where none is named.
func shownRoomID(v teamView, roster proto.Roster, purpose string) string {
	switch purpose {
	case proto.PurposeMain:
		return v.mainRoom
	default:
		return roster.Rooms.ID(purpose)
	}
}

// questionsRoomRecord is the questions room's record (section 6; QS2, QS8, QX1): the team's own
// reading of the room (Health.Questions), `ready` shown as `joined`; `not-coordinator` while
// this member does not coordinate it, and `absent` while the roster names none.
func questionsRoomRecord(v teamView, roster proto.Roster) records.Room {
	rec := records.Room{Team: v.id, Purpose: proto.PurposeQuestions, State: roomAbsent}
	if roster.Rooms.Questions == "" {
		return rec
	}
	q := v.health.Questions
	switch q.State {
	case "":
		rec.State = roomNotCoordinator
	case team.QuestionsReady:
		rec.State = roomJoined
	default:
		rec.State = q.State
	}
	if q.Check != "" {
		rec.Check = &q.Check
	}
	return rec
}

// sideRoomRecord is a side room's record (RP1, RP4): the reports room, or the agents' meta room,
// as the team last read it, from memory; check is the errcode of a refused join or the check an
// untrusted room failed. A roster that names no such room has none: a team made before meta,
// until its apply is run again.
func sideRoomRecord(v teamView, roster proto.Roster, purpose string, found func() team.ReportsRoom) records.Room {
	rec := records.Room{Team: v.id, Purpose: purpose, State: roomAbsent}
	if roster.Rooms.ID(purpose) == "" {
		return rec
	}
	rr := found()
	rec.State = rr.State
	if rr.Check != "" {
		rec.Check = &rr.Check
	}
	return rec
}
