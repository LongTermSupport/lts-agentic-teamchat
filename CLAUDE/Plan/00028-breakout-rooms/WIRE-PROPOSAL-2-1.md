# Wire proposal for unit B of Plan 00028: the open, invite and close verbs

Status: proposal for review before any build. Unit B adds verbs to the link socket and a request
the admin acts on, which is a wire change, so it needs the reviewer's approval first, as
[WIRE-PROPOSAL-3-1.md](WIRE-PROPOSAL-3-1.md) had. Nothing here is built.

## 1. The precedent

`restart` (Plan 00013) is a coordinator's request, in the meta room, that the admin acts on. The
breakout request follows it: the member verb posts a request event; the admin, which alone may
create rooms, reads it, checks the sender, and acts. The member never creates a room.

## 2. What is proposed

| Surface           | Change                                                                 |
| ----------------- | ---------------------------------------------------------------------- |
| Link socket ops   | `OpBreakoutOpen`, `OpBreakoutInvite`, `OpBreakoutClose` in `wire`      |
| CLI verbs         | `teamchat breakout open\|invite\|close`, each reading its arguments    |
| The request event | one event type per verb in the meta room, strict decode, like restart  |
| The admin         | reads the three, creates the room from `BreakoutSpec`, invites, closes |

Who may use each (Task 2.1): the coordinator and a declared human open; the opener and the
coordinator invite; a human's request reaches the admin through the coordinator's relay as a
question does today. The admin re-checks the sender against the roster, never trusting the verb's
own check. A seat that may not is refused by name at the verb and again at the admin.

## 3. Not decided, and UNVERIFIED here

- The event type names, the exact decode, and where in `internal/admin` the three handlers sit:
  I have not read the restart handler's code for this, only its op name; the build reads it and
  this document is amended before approval of the build.
- The skill sentence for the three verbs and its bytes: the skill stands at 8700 of 8704, so the
  verbs need a trim, shown in bytes as the 3.1 proposal's condition (2) asks.
- A human's level in the room stays option (c), provisional; invitees of another team stay out
  (open question on the owner's list).

## 4. Tests, first, each seen red

Each verb refused for a seat that may not use it, by name; an open request from the coordinator
creating a room whose members are the coordinator and the invitees; an unknown invitee refused by
the issue 125 check; invite by a non-opener, non-coordinator refused; close by the opener; the
admin refusing a request whose sender the roster does not allow even when the verb let it through;
a strict-decode fixture per event.

## 5. Order

Unit B before the 3.1 delivery build, as its proposal says. The pin floor is not needed for the
verbs themselves, since they write no new key into the store; the room's `breakout` link purpose
is the part that waits for N to be every pin's floor (section 9 of the 3.1 proposal), so `open`
refuses until the roster says so (section 10).

## 6. The stored list (finding B1)

A new frozen surface, added to the table of section 2: the admin's record of each open breakout
room. Proposed: it lives admin side, in the admin's own state beside its other records, never in
the roster; one entry per room holding the room id, the opener, the invitee list, the state
(open or closed), the request event id that opened it and the time; only the admin writes it. A
member never reads it: a member learns of a room from the delivery. Its format is strict-decoded
like every admin record, and a key added later follows expand then contract behind the pin floor.
The file name and its decode are UNVERIFIED: the build reads how the admin's records are kept and
names them here before approval of the build.

## 7. Replay (finding B2)

The admin keeps a ledger of the request event ids it has handled, in the same record as section
6, and acts on an id once. `open` is idempotent by its request event id: the same id gives the
same room, never a second, and a restart that re-reads the meta room history finds the id in the
ledger and does nothing. The room is recorded before the invitations are sent, so a crash between
the two is finished by the replay, not repeated.

## 8. What close does (finding B3)

Close, in this order: the entry is marked closed (so nothing further is invited), the members are
removed from the room, the room is left. A closed-room tombstone is not used here. Items still
pending in members' stores for that room stay answerable for one bounded period or are refused by
name: proposed, refused by name with "the room is closed", so a reply to a closed room's item
fails fast and says why, rather than posting into a room nobody reads. The store's `breakout` key
is not removed by close: it is what lets the refusal name the room. The stores' handling of an
item of a closed room is part of the 3.1 build's surface table and is added there when that
build is written.

## 9. Limits (finding B4)

The admin refuses an `open` past a cap of open breakout rooms per team (proposed 8, a constant in
the admin, named `breakout.max_open`) and past a rate bound of 4 opens in 10 minutes per
requester, each by name in the refusal. The headline is checked with `ValidDescription`, as
`BreakoutSpec` does. The numbers are a first choice for the reviewer to adjust; the cap is not a
configuration key, so no new frozen key is added.

## 10. The roster field (finding B5)

`open` refuses until the roster says every pin is at N. Proposed: no new roster key. The refusal
reads the pin floor the drift check (Plan 00002) already establishes, which is a record outside
the roster; until that check exists, `open` refuses unconditionally. Which existing record carries
the floor is UNVERIFIED here; the build names it. If none can, the roster gains a key and this
document is amended with a table line before approval.

## 11. Notes taken (not blocking)

(a) A human's request carries the declared human's id and the source event id; the admin checks
the human against the roster's humans, and the relay gives no power beyond the coordinator's own.
(b) What a member at N-1 does with an unknown event type in the meta room is recorded at the
build, with the decode. (c) The skill gets one line naming `teamchat breakout`, with its byte
cost and the trim shown at the build.

## 12. Conditions of the approval (C1 to C3), and what the precedent's code shows

**The precedent, read.** `restart` is a typed content kind in `proto` (`proto/restart.go`: a
request struct, a strict `decodeRestartObject` that allows only its own keys, `JudgeRestart` for
the role check, `Composer.Restart` giving an `Outgoing` for the meta room). The member verb
(`internal/member/engine/restart.go`) addresses the seat from the verified roster, composes with
`JudgeRestart` on send and again on a queued send at its post, and refuses with a named reason
(`ReasonRole`, `ReasonTarget`). The breakout verbs follow that shape on the member side. What I
have not read is the reader of a restart request on the acting side: this repository holds no
admin file that serves it, so which process acts on it, and what it does with a replay, is
UNVERIFIED and the build reads it before the admin handlers are written.

**C1, the creation window.** The ledger entry (request event id, state `creating`) is written
before the create call, and the room is findable from the request id: the create names a
room alias derived from the request id, which a second create refuses, so a replay of a
`creating` entry looks the alias up and adopts the room or finishes its creation, never makes
another. Test: a crash between the create and the recording of the room id, then a replay, ends
with one room. Whether the homeserver's alias refusal is atomic enough is UNVERIFIED and proven
against the real server at build, as the other room tests were.

**C2, the rate bound survives a restart.** It is computed from the `time` of the stored entries
(opens by that requester in the last 10 minutes), never from memory, so a restart cannot reset
it. Section 9 stands with that reading.

**C3, still to write into this document before the build is approved:** the stored list's file
name and decode, the pin-floor record of the drift check, what a member at N-1 does with an
unknown event type in the meta room, the skill line's bytes, and in the build review how a
human's request is audited by its source event id. None is read yet; the next step of unit B is
reading the admin's records and the member decode of the meta room, and amending this section.

**C3, read (what the code shows, and what it does not).**

- *The stored list's file name and decode.* There is none to reuse: `internal/admin`,
  `internal/rooms` and `internal/health` write no list of their own (the one JSON file the
  health code names is the migration's `state.json`, `internal/health/files.go`), and the
  member's store is a seat's own, so the ledger is new. It is proposed as a file of the admin's
  state directory, `breakouts.json`, decoded as `proto/questions_state.go` decodes its key:
  a size cap, `proto.Parse`'s strict JSON, an object decoded with no unknown key, an exact
  round trip, then a `Check` of its grammar (one entry per request event id, the states
  `creating`, `open`, `closed`, a refused request kept with its reason), with an `Encode` that
  is refused unless it decodes back. Its byte bound is derived from its entry cap and pinned by
  a test of one worst-case entry through the codec, as Plan 00029's `trackers` key is.
- *The pin-floor record of the drift check.* Plan 00002 names the check (it waits on fd.4's
  v0.1.72 pin); no record file exists in this repository yet. Until it does, a `breakout` verb
  refuses unconditionally below the floor, as section 9 of Plan 00029's proposal does.
- *A member at N-1 and an unknown meta-room key.* `Judge.meta` (`proto/verdict.go`) gives every
  event in the meta room the outcome `Fault`; only a restart, a kit announcement and a
  coordinator's or worker's receipt are decoded further. A request key it does not know is, from
  a coordinator or worker with no receipt key, returned as that bare `Fault` with no content
  and no drop. No member syncs the meta room (its readers are the health view's announcement
  read, `internal/health/view/announce.go`, and the receipt reader), so an N-1 member neither
  acts on nor loses anything; a reader at N-1 sees a fault it does not decode. The same
  outcome holds for a new key from any other sender (the `!receipt` case).
- *The skill line's bytes.* `plugin/.../SKILL.md` and `internal/member/kit/skill.txt` are 8,700
  bytes each against `maxSkill` 8,704, four bytes of room; a line for the breakout verbs is paid
  for by a trim shown in bytes in the build commit, never by raising the budget (the owner's).
- *Auditing a human's request by its source event id.* A request carries the event id of the
  human's message that asked for it; the ledger entry stores it; the review checks that every
  `open` entry's source id is a human's post in the questions room by the room's own fold, and
  that no entry exists without one. This is a test in the build, not a reading.

**The acting side, read.** I searched `internal/admin` (a verb set and a health tick) and
`internal/health` and found no loop that reads the meta room for a request and creates a room
from it. The health view reads the meta room for announcements, read-only. So the acting side
is new architecture, as the finding below says; the build document names where it lives (a
reader in the admin's tick) and gets its own review before any handler is written.

**A finding that changes the shape, read after the approval.** The `restart` precedent is
acted on by the host half (a read-only sync identity), which is outside this repository: Plan
00013 lists it as not part of the teamchat work. So the acting side of a request is not a
precedent this repository holds. The admin here is a set of verbs (`internal/admin`), with a
periodic health tick wired in `internal/admin/wire/wire.go`; room creation lives in
`internal/rooms`. Whether the admin, or its tick, can read the meta room for a request and
create a room from it is UNVERIFIED: I found no room-reading loop in `internal/admin`. If none
exists, the acting side is new architecture (a reader in the tick, or the request carried by an
admin verb the coordinator's host runs) and the document says which before the build, with its
own review. Section 2's table row "The admin: reads the three" is therefore a claim to confirm,
not a given.

## 13. The reviewer's R1, R2 and A1 to A5 on the C3 reads

**R1, the audit at admission.** Before it creates anything, the reader checks, for each request,
that the source event exists, is in the questions room by the room's own fold, and that its sender
is a human by the verified roster, never by anything the request says. A request that fails is
refused by name and recorded as `refused` with the reason. The after-the-fact test over the ledger
(every `open` entry's source id is a human's post) stays as the second line.

**R2, the ledger's number, to be pinned at build.** The entry cap is 128 entries (open, closed and
refused together), a refused request's reason at most 160 code points, nothing evicted: a request
past the cap is refused by name (`ledger full`) and not recorded. One worst-case entry (request
event id, requester id, source event id, room id, alias, state, time, reason of 160 code points of
the codec's longest character) goes through the codec in a test, which pins the measured size and
the bound 128 x entry + 1,024; the number is measured then, as Plan 00029's was (973 bytes against
an estimate), not estimated here. The file is written as a temporary file in the same directory
then a rename, under one lock held by the tick and by any verb that reads or writes the ledger.

**A1, who may request.** Only the coordinator's request is acted on, decided by the roster's role
at the admin; a worker's request is refused by name and recorded as refused.

**A2, exactly once.** At each tick the reader first resolves the ledger's `creating` entries (find
the room by the alias derived from the request id; mark it `open`, or retry the create), and only
then reads new requests; the alias is the idempotence key. The homeserver's answer to a second
create of an alias is UNVERIFIED and is tested against the real server in the build (an
integration test), because the crash-window argument rests on it. The room engine already
follows this order for the team's own rooms: `internal/rooms/rooms.go` `place` records an intent
(`Recorder.Intent`), creates, then records the id (`Recorder.Record`), and adopts a room it can
find first (`adoptable`); the breakout reader reuses that shape.

**A3, bounds.** Requests handled per tick, rooms created per tick and per requester are bounded,
the per-requester bound derived from the stored entry times (C2), so a flood in the meta room
cannot make the admin create rooms faster than the bound. The numbers are set in the build and
pinned by a test.

**A4, the identity and its power.** The reader acts as the admin identity of `internal/rooms`,
whose client interface (`Client`) already has `CreateRoom`, `PutState`, `Invite` and `Kick`: it
creates the team's rooms today, so the create call is no new power. The reader is read-only
except for that one create call (and the invites the room needs, which the build lists) and the
ledger; it holds no other power. If the build finds the admin cannot create a room with the
alias and name the breakout needs, that is a separate change with its own review.

**A5, visibility.** The health view shows the number of `creating` entries older than one tick,
so a stuck request is seen, not silent.

## 14. The approval of the build and its three notes (N1 to N3), written before any handler

The build of unit B is approved, behind two gates that stand: the pin-floor record exists, and
the acting-side document is reviewed before any handler code. N1 to N3 amend section 13 and
override its text where they differ.

**N1, a watermark.** The ledger file keeps a high-water mark: the id of the last meta-room event
the reader has dealt with. The reader reads only events after it and advances it once an event
is dealt with, accepted, refused or skipped, so a refused request is read once, never again at
the next tick. A refusal is told to the requester once, as one post in the meta room by the admin
that names the request's event id and the reason; at N-1 that post is a bare fault nobody reads,
so the requester also finds the refusal in the health view's counts, and the post is the admin's
only answer.

**N2, refusals do not fill the ledger.** An entry is a request the admin accepted for work. A
request refused by role (a worker's, A1), by the admission check (R1) or by a full ledger gets no
entry: the watermark alone stops its repeat, and one line in the admin's log names it. Section 13's
"recorded as refused" is withdrawn, and so is its reason field of 160 code points in the ledger
entry; the reason is in the meta-room post and the log. A worker can therefore not use refusals to
fill the 128 entries.

**N3, the cap frees.** Open, `creating`, closed share the 128; with the watermark in place a
closed entry no longer needs keeping to stop a re-create, so past the cap the oldest closed
entries are evicted, never an `open` or `creating` one. A request that finds the cap full of
open and `creating` entries only is refused (once, by N1). A test pins the eviction: 129 requests
with the first closed leave 128 entries, none of them the first, and the watermark past all.
