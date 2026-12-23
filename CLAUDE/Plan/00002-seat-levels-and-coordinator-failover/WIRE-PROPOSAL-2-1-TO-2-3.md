# Wire proposal for Tasks 2.1, 2.2 and 2.3 of Plan 00002

**Status**: Proposed, for go-qa.8's review before any code. Nothing here is built.
**Authority**: the coordinator's ruling is that the wire names and wording are this team's to
propose, reviewed by go-qa.8, then built. A wire name is reversible until a release carries it. A
frozen fixture changes only with the review's approval stated in the commit that changes it.
Basis: the code of `origin/main`, read for this document, and the earlier report
`subagent-reports/261223-task23-sonnet.md` (on branch `ci/land-plans-1`), which blocked Task 2.3 on
exactly the two formats proposed in section 4.

Corrections to the names the brief used: the strictly decoded stores are in `member/state`
(`member/state/store.go`, `session.go`), the published package, not `internal/state`. The delivery
envelope writer is `proto/envelope.go` (`Entry.Lines`, `kindLines`), fed by
`internal/member/deliver/deliver.go` (`entry`) and `internal/member/engine/deliver.go`
(`timeoutOf`).

## 1. Summary of what changes on a wire or in a frozen format

| Task | Store (strict decode)                                           | Delivery envelope                                                  | Room events                                                                       | Existing frozen fixture changed                    |
| ---- | --------------------------------------------------------------- | ------------------------------------------------------------------ | --------------------------------------------------------------------------------- | -------------------------------------------------- |
| 2.1  | none                                                            | none                                                               | none                                                                              | none                                               |
| 2.2  | none (HELD, section 3)                                          | none                                                               | HELD: a retitle edit by a seat other than the question's sender would be honoured | none                                               |
| 2.3  | `Ping.coordinator` and `SendingPing.coordinator`, both optional | one new TIMEOUT line, `coordinator-now:`, only when it can be said | none                                                                              | none: the new line exists only in two new fixtures |

The design rule that keeps every existing fixture byte-identical: the new field and the new line
are each written only when their claim holds, and are absent otherwise. A ping to a seat that never
led, a question reminder, and a store written before the field all produce exactly what they
produce today. A fixture changes only where a new fixture is added beside it.

## 2. Task 2.1: the standby's link follows the questions room and keeps the index

No new wire, store key or fixture. This is a change of who holds the room.

Today `wantedRoom` (`internal/member/teamsync/questions.go`) gives the coordinator the whole room
and the liaison a read-only hold that never writes the index; every other seat holds none. A
standby therefore has no index when it is promoted, and Task 1.7's `resumeUnanswered` has to build
one from the room's head.

Who is joined to the questions room today, read from the code: a member joins it only through
`qread`/`qenter`, which run only for a seat whose `wantedRoom` names a room, so the non-parked
coordinator and the non-parked liaison. No other seat's link joins it. Whether the homeserver
side already invites or admits a standby (the admin tool's room setup) was not read for this
document and is not determinable from the member code; it is a check the build starts with, on a
real server, because a follower that cannot join holds nothing.

Consequence to state, not hide: a standby that follows reads every question and every human answer
in the room while it follows, which today only the coordinator and the liaison do. That widens who
sees the human's posts to the declared standbys. It is the same disclosure the liaison already has,
and a standby is a seat the team named to take the human surface over, but it is a change of
audience and the reviewer is asked to approve it (section 5).

Proposal: a third hold, the follower. A seat that is a declared standby (it is in
`Roster.Failover.Standbys`, and `Roster.DeclaresStandby()` holds) and is not the coordinator
folds the questions room into its own index and keeps that index in its store (the existing
questions keys, `checkQuestionsRoom`, unchanged), but never posts. The index is the same one a
coordinator keeps, so a promotion finds it current and the resume only has to cover the gap since
the last sync.

- `heldRoom` carries one role value, not two booleans: `role` is one of `roleNone`,
  `roleCoordinator`, `roleReader` (the liaison), `roleFollower`, with `room` set for all but none.
  `qstate.reader` is replaced by the same value. Every consumer is a `switch` over the role that
  names all four cases (the repository's exhaustive-switch rule, so a fifth role fails the build at
  every site); no site tests a bool. `wantedRoom(r, self)` returns `roleFollower` for a
  non-coordinator, non-liaison seat named in `r.Failover.Standbys` while `r.DeclaresStandby()`.
- `setQRole` treats follower to coordinator as a promotion that keeps the held index (no drop, no
  rebuild; `resume` stays set so Task 1.7's replay still runs for the gap) and coordinator to
  follower as a demotion that keeps the index (the hand-back; today `qdemote` drops it).
- `qstart` stops dropping the store for a follower (`dropOwed` is for a seat that holds none or
  only reads).
- Every site that reads `qstate.reader`, each becoming a four-case switch (`questions.go` lines near 198, 239, 435, 580 to 590, 694,
  724, 743, 759, 769, and `questions_compose.go` near 83) is audited: a follower is like the
  reader in that it never composes (the verbs stay refused for it), and like the coordinator in
  that its index is folded and written.
- A seat that is not a declared standby, a team that declares none, and the liaison are unchanged.

Tests, first, each seen red:

1. `TestWantedRoomFollowsForADeclaredStandby`: a table over (coordinator, liaison, declared
   standby, standby on a team declaring none, plain worker). Only the standby row is new.
2. `TestAFollowerKeepsTheIndexInItsStore`: fake homeserver, standby fed three questions posts;
   its store holds the index at the room's head; no post is composed.
3. `TestAPromotedFollowerKeepsItsIndex`: promotion keeps the index, `resumeUnanswered` reads only
   past the index's last event, and a human post made while the primary was away is delivered
   once.
4. `TestADemotedFollowerKeepsItsIndex`: the hand-back leaves the standby's index in place and its
   verbs refused.
5. `TestAFollowerCannotCompose`: `questions_compose.go`'s role refusal fires for a follower.
6. `TestAFollowerReadsTheWholeRoomWhileFollowing`: a standby's fold includes a human post and an
   answer, so the audience change above is pinned, not incidental.
7. Existing Task 1.7 and 4.2 tests pass unchanged.

Acceptance: tests 1 to 7 green; no `proto/testdata` or `member/state` frozen sample differs
(`git diff --stat` on those paths is empty); coverage at or above the floor.

Files and functions: `internal/member/teamsync/questions.go` (`wantedRoom`, `heldRoom`,
`setQRole`, `qstart`, `qdemote`, the `reader` sites above), `internal/member/teamsync/builder.go`
(`resumeAtHead`, `resumeUnanswered`: read from the held index's last event when one is held),
`internal/member/teamsync/questions_compose.go`.

Risks: (a) a follower's store grows by the index (bounded by the index's own caps, QX6), on every
standby; (b) a follower that falls behind a long sync gap holds a stale index: the existing
"the index's token was refused: built again" path covers it and is tested in 2; (c) a mistaken
`reader` audit would let a follower post: test 5 and the roster-role refusal in the composer are
two independent stops.

## 3. Task 2.2: the acting coordinator may retitle any open question (HELD: an owner decision)

**Status of this section: HELD as drafted.** It is not tied to 2.1 or 2.3 and nothing in them
depends on it. It is not built, and no code or fixture of it is started, until the owner decides
that the capability is wanted at all, with the display gap below in view. The text below is the
proposal as drafted, kept so the decision is made on something concrete; the reviewer's findings
on it (W5, W6) are folded in.

The alternative to price, not proposed: no cross-sender edit. The stand-in posts a visible
companion post in the question's thread naming the new headline, and the index folds the companion
post as the headline (a new, small event shape the index accepts only from the acting coordinator).
A human sees the companion in any client, so there is no display gap, at the cost of a thread
post per retitle and one new wire shape. Before any build of either form, a check against a real
homeserver and Element shows what a human actually sees: the proposal's claim about `m.replace`
below is from the client's documented behaviour, not observed here. The owner decides between the
cross-sender edit, the companion post and neither.

Today only the question's own sender may retitle it, in three places: `Composer.Retitle`
(`proto/send.go`) refuses unless `r.Original.Sender == c.Self && q.From == c.Self`;
`QuestionIndex.retitle` (`proto/questions_fold.go`) accepts only `q.From == v.Event.Sender`;
`retitlePost` (`internal/member/engine/questionsverbs.go`) refuses `q.From != st.self` with
`msgQOtherSeat`. After a takeover the stand-in cannot retitle a question the primary asked, and
after a hand-back the primary cannot retitle the stand-in's.

Proposal: the edit event keeps its form (a quiet `m.replace` of the root, `DecodeRetitle`
unchanged) and the sender rule becomes: the sender of the root, or a seat the judge classed as the
team's coordinator (`Verdict.Class == SenderCoordinator`, already computed by the judge from the
verified roster, `proto/verdict.go`). One rule, chosen on purpose: the acting coordinator only,
the seat the roster names as coordinator when the edit is judged. A seat that is only named in
`Failover.Primary` or `Failover.Standbys` while another seat leads (the primary away, or a standby
while the primary leads) may not retitle another's question. The skills and
`docs/coordinator-failover.md` say so in those words.

- `QuestionIndex.retitle`: `q.From != v.Event.Sender` becomes `q.From != v.Event.Sender && v.Class != SenderCoordinator`. The `n`, `asked_by`, `re`, `why` and `Question:` hash checks stay,
  so the edit can change the headline and nothing else.
- `Composer.Retitle`: the `r.Original.Sender == c.Self` condition is replaced, not dropped, by
  `r.Original.Sender == q.From`: the original the caller supplies must be sent by the question's
  recorded sender, so a mismatched `Original` (another seat's post, or a reply) is refused. Keep
  `q.EventID == r.Original.ID`, and keep `class != SenderCoordinator`. The refusal text for a
  non-coordinator is unchanged; a mismatched original is refused with the existing "not the
  question's root" wording.
- `retitlePost`: drop the `q.From != st.self` case; `msgQOtherSeat` stays for the closing verbs,
  which are not widened here (closing another seat's question still retitles only an own root; a
  later task if wanted).
- `QuestionIndex.retitle` keeps `q.From` as the question's sender; an edit by another coordinator
  does not change `From`, so who may edit next is still decided by the same rule.

Wire effect: an edit event looks as today. An older reader's index (a coordinator or liaison on an
older binary) refuses a cross-sender edit (`retitle` returns false) and keeps the old headline;
nothing else breaks, and a mixed team converges when every seat is updated. No store key is added;
the persisted index already holds the headline.

Decision point for the reviewer, the one real risk of 2.2: a Matrix client such as Element
applies an `m.replace` only from the root's own sender, so a human reading the room in such a
client keeps seeing the old title on a cross-sender edit while every teamchat seat sees the new
one. The alternative (a new event type that every client would show as a separate post) is a
larger wire change and is not proposed here; the companion post above is its cheaper form. The
section is held (see the top), so the display gap is the owner's to weigh.

A second risk, replay, accepted as a cost of the one rule above: `Class` is judged on the roster
at the time of judging. An index rebuilt from history after a hand-back drops the stand-in's
earlier cross-sender retitle, because the stand-in is no longer the coordinator when the rebuild
judges it, so that headline reverts to the asker's on a rebuild. The earlier draft's `Verdict.Leader`
(any seat in `Failover.Primary` or `Standbys`) is withdrawn: it would let a standby retitle while
the primary leads, which is the rule chosen against. Test 5 pins the reversion so it is a known
behaviour and not a surprise; if the owner finds it unacceptable the rule is revisited, not
widened silently.

Tests, first, each seen red:

1. `TestRetitleByTheActingCoordinatorOfAnotherSeatsQuestion` (`proto`, fold): edit by a coordinator
   class sender changes the headline; red today.
2. `TestRetitleByAWorkerOfAnotherSeatsQuestionChangesNothing`: a worker sender, same edit, no change
   (green today and stays).
3. `TestRetitleByTheOwnSenderStillWorks`: unchanged behaviour.
4. `TestCrossSenderRetitleCannotChangeAnythingButTheHeadline`: a changed `why`, `re`, `asked_by` or
   hash is refused as today.
5. `TestRetitleByAStandInRevertsOnARebuildAfterHandBack`: stand-in retitles, roster hands back,
   the index is rebuilt from the room, the headline is the asker's again (the accepted cost).
6. `TestRetitleByADeclaredStandbyWhileThePrimaryLeadsIsRefused`: the row for W6, a seat in
   `Failover.Standbys` with the primary as coordinator; no change, in the fold and in the composer.
7. `TestComposeRetitleOfAnotherSeatsQuestion` (`proto`, composer): composes for a coordinator,
   refuses a worker, and refuses an `Original` whose sender is not `q.From` (a mismatched
   original, including one with the right id and another sender); the old "was asked by another
   seat" refusal test is rewritten for the worker.
8. `TestRetitleVerbOnAnotherSeatsQuestion` (`engine`): the verb posts the edit and reports
   `retitled`.
9. An older-index fixture: the index that folds the same edit with only the old rule keeps the old
   headline, no error.

Acceptance (only once the owner has decided): tests 1 to 9 green; the existing `proto/testdata`
fixtures byte-identical; the questions skills (both coordinator copies) and
`docs/coordinator-failover.md` say the acting coordinator, and only the acting coordinator, may
retitle any open question.

Files: `proto/send.go` (`Composer.Retitle`), `proto/questions_fold.go` (`retitle`),
`proto/content.go` (comment
of `Retitles` and `DecodeRetitle`: "its question" becomes "a question"),
`internal/member/engine/questionsverbs.go` (`retitlePost`), `internal/member/kit/coordinator.txt`
and `plugin/plugin/teamchat/skills/coordinator/SKILL.md` (kept identical, under the 32 KiB cap).

## 4. Task 2.3: a timeout on a ping to a coordinator that has since changed names the new one

### 4.1 The store field

`state.Ping` (`member/state/store.go`) records `to` and not what each addressee was. In release N
the field is decoded and checked and never written; in release N+1 it is written as the table says
(the expand and contract plan is below). Add one
optional key to it, and the same key to the in-flight record so a restart before the post is
answered does not lose it:

| Where                    | Name          | Type                                              | Written when                                                                                                                                                                                                                                                      | Decode rule                                                                                                                                                           |
| ------------------------ | ------------- | ------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `Ping` and `SendingPing` | `coordinator` | string, a user id, `json:"coordinator,omitempty"` | at queue time (`internal/member/engine/send.go`, where `SendingPing` is built), only when the sender's held roster is verified current (`proto.ClaimCoordinator(current, coordinator)` is `CoordinatorNamed`) and the named coordinator is one of the ping's `to` | absent is `""` and decodes as a store does today; present must be a user id of the team's server that is one of `to`, else the strict decode refuses the file by name |

`recordPosted` (`internal/member/engine/sender.go`) copies it from `entry.Ping` into the
`state.Ping` it adds. `Ping.check` and `SendingPing.check` gain the one rule above. It is a
user id, not a role word, so no role vocabulary is stored and a coordinator that is renamed or
re-declared is still compared by identity. A ping to several addressees records at most the one
that was the coordinator; the others are unchanged. The key holds the recorded coordinator only
when that coordinator is one of `to`; with several addressees (the ping goes to each in `to`) it
names at most one of them, and the TIMEOUT line (4.2) is written only for the entry of that one.

Decode of old stores: a store file written before the field has no key and decodes to `""`:
tested with the existing frozen sample, which stays byte-identical. Encode omits it when empty,
so a store with no such ping round-trips unchanged.

What a refusal does, read from the code. `decodeStrict` (`member/state/strict.go`) uses
`DisallowUnknownFields`, so a binary that does not know `coordinator` refuses the whole store
file with an `InvalidError` of code `schema`. The engine does not then fail to start: `load`
(`internal/member/engine/teams.go`) sets the team `refused`, its health `Stopped = "store"`, and
logs "the store is refused". That team gets no goroutine, receives nothing and sends nothing (the
send path answers `CodeStore`), and the other teams of the same engine run. So a rolled-back
binary runs without the team whose store holds the key, loudly in status and the log, and it never
rewrites the store. The strict decoder is not loosened to avoid this.

Expand, then contract, so that no rollback meets a key it cannot read (a one-way upgrade is
withdrawn):

1. Release N decodes `coordinator` (the field, its rule, the refusal tests) and never writes it:
   the queue-time write is not in N. A store written by N has no such key, so every older and
   newer binary reads it.
2. Release N+1 writes it. N+1 ships only after N is the floor of every pin and every kit that
   can run against these stores (the member binaries, the keeper's pin, the image's kit), so no
   binary that cannot decode the key is left to read a store N+1 wrote.
3. The plan records in its Decisions: never roll back below N once N+1 has written the key. The
   repair for a refused store is stated in `docs/coordinator-failover.md`: run N or later against
   it (the key is then read), or, with the team's pending pings accepted as lost, remove the
   team's store (note N1 below: no copy of it is kept); the strict decoder is never
   loosened and the file is not edited by hand.

Reviewer notes N1 and N2, on the two points above:

- N1, the repair text. No copy of a member's store is kept anywhere in this repository: the
  team backup (`internal/backup/take.go`, `readSources`) holds five files (the declaration, the
  server config, the roster, the rooms file and the token, with the team's CA), none of them a
  seat's `store.json`, and the keeper deletes a store when a seat is removed
  (`internal/member/keeper/seats.go`, `deleteStore`). So "restore from the last copy the keeper
  holds" is not supported by the code and `docs/coordinator-failover.md` must not say it. What
  the code supports is: run N or later against the store, or remove the team's store
  (`StoreWriter.Remove`, which the engine's drop of a team and the keeper's seat removal use),
  accepting that its pending pings, awaiting items and queued sends are lost (the engine logs
  their counts when it drops a team). The repair text is read that way until a store copy exists.
- N2, who checks that N is the floor. Nothing checks it today, so it is a unit to build before
  N+1, not a promise: a drift test in the pin chain, of the kind the ccy release drift test is,
  that refuses the N+1 tag while any pin (the member binaries, the keeper's pin, the image's kit)
  is below N. Release N+1 is not tagged until that test exists and is green.

The `V` of the store is not raised: that would refuse the same file by version rather than by
key, with the same effect and without the expand step.

### 4.2 The envelope line

One new line in a TIMEOUT entry of a ping (never in a question reminder), after `silent:` and
before `authority:`; `kindLines` writes it, `Entry` gains `CoordinatorNow string`, the handle (the
`<repo>.<n>+<seat>.<place>` form the other lines show, not its localpart) of the current
coordinator.

Format, exact, a statement of fact and not an instruction, the handle written once:
`coordinator-now: the seat you pinged led this team when you sent it; the coordinator now is <handle>`

What to do about it is left to the authority line, unchanged, which already says "send it again,
ask someone else, or go on".

Conditions, all required, else the line is absent and the entry is today's:

1. the ping's `coordinator` key is set and equals the silent addressee's user id (so, for a ping
   to several addressees where two are silent, the line is written only on the entry of the one
   whose id equals the recorded `coordinator`; each silent addressee has its own TIMEOUT entry,
   keyed by event and silent seat, so `silent:` holds that entry's one seat, and the other silent
   addressee's entry has no line);
2. the team's held roster is verified current and names a coordinator
   (`proto.ClaimCoordinator(current, name) == CoordinatorNamed`);
3. that coordinator is not the silent addressee;
4. that coordinator is not the entry's own recipient, the seat this session is. A standby
   promoted after pinging the primary would otherwise be told "the coordinator now is" itself.
   In that case nothing is written: no line, the entry is today's, and the model reads the
   unchanged TIMEOUT. No different sentence is written for the case.

A roster not verified current says nothing (no line), and a verified roster naming no coordinator
says nothing (no line): no "no coordinator" wording is written, so the rule in
`qa/rules/coordinatorabsence.go` has nothing to flag, and the new switch is a `ClaimCoordinator`
case as that rule needs. The sentence names no role word beyond "coordinator" and no invented
state.

Slot grammar (`Entry.Lines`): a new slot `coordinator` checks `Kind == KindTimeout`, not a
reminder, `validHandle(CoordinatorNow)`, `CoordinatorNow != Silent` and `CoordinatorNow` is not
the entry's own recipient handle. A violation is a
`SlotError{Slot: "coordinator"}`, the way `silent` is.

The authority line is unchanged: its "send it again, ask someone else, or go on" already covers
the action.

### 4.3 How the value reaches the entry

- `deliver.Timeout` (`internal/member/deliver/deliver.go`) gains `Coordinator string`, set by the
  engine, and `entry` copies it to `Entry.CoordinatorNow`.
- `timeoutOf` (`internal/member/engine/deliver.go`) takes the held team's current coordinator and
  sets `Timeout.Coordinator` only when conditions 1 to 4 hold; it is the one place they are
  decided, through `ClaimCoordinator(teamRole.Current, coordinator)`, fed from `held.health`
  (`teamRole` in `internal/member/engine/hookview.go`).
- `owedTimeouts` (`internal/member/engine/timeout.go`) is not changed: the line is decided when
  the entry is built for delivery, so a TIMEOUT written while the roster is unverified and
  delivered after a verification still names the coordinator, and one delivered while unverified
  names none.

### 4.4 Fixtures

Every existing fixture is byte-identical. New fixtures sit beside them.

`proto/testdata/envelope/timeout.txt` (before and after, unchanged):

```
teamchat delivery 3f9c2a71: 1 message on myteam (0 from humans, 0 from agents, 0 pings, 0 notices, 1 timeouts): myrepo.2+desk.podman (TIMEOUT)
== 3f9c2a71 TIMEOUT, 1 entry: your own pings and questions not answered in time ==
<<teamchat 3f9c2a71 1/1>>
kind: TIMEOUT (a ping you sent was not answered in time)
team: myteam
to: this session, as myrepo.3+desk.lxc
id: $ppppppppppppppppppppppppppppppppppppppppppp
verb: review
ref: commit:example-org/myrepo@0123456789abcdef0123456789abcdef01234567
silent: myrepo.2+desk.podman
authority: none. A fact about your own ping: send it again, ask someone else, or go on.
<<end teamchat 3f9c2a71 1/1>>
```

`proto/testdata/envelope/timeout-reminder.txt`: unchanged (a reminder never has the line).

There are two TIMEOUT fixture families, not one, and they differ: the framed proto fixture above
(`id: $ppp...`, `verb: review`, a commit `ref:`) and
`internal/member/deliver/testdata/timeout.txt` (`id: $ttt...`, `verb: ack`, `ref: -`), which the
deliver tests build through the real builder. Both stay byte-identical, and each gets its own new
file beside it, because a single shared file cannot match both texts.

New `proto/testdata/envelope/timeout-coordinator.txt`, the first fixture of its kind, to be
generated by `corpus_test.go` entry `timeout-coordinator` from `timeoutEntry()` with
`CoordinatorNow` set to a second worker handle (`myrepo.4+desk.podman`):

```
teamchat delivery 3f9c2a71: 1 message on myteam (0 from humans, 0 from agents, 0 pings, 0 notices, 1 timeouts): myrepo.2+desk.podman (TIMEOUT)
== 3f9c2a71 TIMEOUT, 1 entry: your own pings and questions not answered in time ==
<<teamchat 3f9c2a71 1/1>>
kind: TIMEOUT (a ping you sent was not answered in time)
team: myteam
to: this session, as myrepo.3+desk.lxc
id: $ppppppppppppppppppppppppppppppppppppppppppp
verb: review
ref: commit:example-org/myrepo@0123456789abcdef0123456789abcdef01234567
silent: myrepo.2+desk.podman
coordinator-now: the seat you pinged led this team when you sent it; the coordinator now is myrepo.4+desk.podman
authority: none. A fact about your own ping: send it again, ask someone else, or go on.
<<end teamchat 3f9c2a71 1/1>>
```

New `internal/member/deliver/testdata/timeout-coordinator.txt`, beside `timeout.txt`, the same
text with that fixture's own fields (`id: $ttt...`, `verb: ack`, `ref: -`) and the same
`coordinator-now:` line before `authority:`; `deliver_test.go`'s pinned map gains the key
`timeout-coordinator`, which pins it through the real builder. The fixture additions are therefore
two, and the commit that adds each states the review's approval of its line (the reviewer is
asked about both, section 5).

The first line's size and the delivery caps (`MaxEntryBytes` 9 KiB) are untouched: the line is
under 200 bytes.

`proto/testdata/envelope/frame.txt` states no TIMEOUT line grammar and is unchanged.
Both copies of the teamchat skill (`plugin/plugin/teamchat/skills/teamchat/SKILL.md`, which has the
line "TIMEOUT: a fact about your own ping or question") gain one clause naming `coordinator-now:`.

`member/state` frozen sample (`store_test.go`'s literal): unchanged; a second sample carrying
`"coordinator":"@myrepo.2+desk.podman:..."` is added beside it as an accepting case, and a third
with `coordinator` not in `to` as a refusing case (store samples, not envelope fixtures; their
approval is stated in the commit of the expand release, 4.1).

### 4.5 A delivery to an old reader

The envelope is written by the receiving member's own binary from its own store and health; it is
not exchanged between seats. A session reads lines as text, and its skill describes a TIMEOUT as
"a fact about your own ping". An older kit's skill that does not mention `coordinator-now:` sees
one more `name: text` line before `authority:`; the line is a fact and the action in it is the
action the unchanged authority line already allows. No old reader refuses it, because nothing
parses the envelope but the model reading it. The kit level (Task 1.6a) is not raised: nothing is
sent to another member.

### 4.6 Tests, first, each seen red

1. `member/state`: `TestAnOldPingDecodesWithNoCoordinator` (existing sample, field `""`, re-encodes
   byte-identical); `TestAPingRecordsItsCoordinator` round trip; refusals: `coordinator` not in
   `to`, not a user of the team's server, set on a `SendingPing` with a different target list.
   Release N (expand): `TestReleaseNDecodesCoordinatorAndNeverWritesIt`: N's decoder accepts a
   store carrying the key, and N's encoder omits it, so a store N rewrites has no `coordinator`
   (the sample with the key decodes, re-encodes without it). Release N+1 adds the write and the
   test that the key is written.
2. `engine`: `TestAPingToTheVerifiedCoordinatorRecordsIt` (N+1 only; in N the same ping records
   nothing); `TestAPingToAWorkerRecordsNothing`;
   `TestAPingWhenTheRosterIsNotVerifiedRecordsNothing`; `TestAPingSurvivesARestartWithItsCoordinator`
   (the in-flight record).
3. `proto`: `TestATimeoutEntryNamesTheCoordinatorNow` (fixture `timeout-coordinator`);
   `TestTimeoutRefusesACoordinatorNowThatIsTheSilentOne`, a reminder with it, a non-TIMEOUT with it,
   an invalid handle, a `CoordinatorNow` equal to the entry's own recipient handle; each a named
   `SlotError{Slot: "coordinator"}`.
4. `engine` and `deliver`: `TestATimeoutToAFormerCoordinatorNamesTheNewOne`; no line when the
   current coordinator is the same seat, when the roster is not verified current, when there is no
   coordinator, for a ping with no recorded coordinator, for a reminder; the promoted-standby
   case, `TestATimeoutToTheFormerCoordinatorWritesNoLineToItsNewCoordinator` (the recipient pinged
   the primary, is now the coordinator itself: no line, the entry is today's); and the several
   addressees case, `TestATimeoutOfTwoSilentAddresseesNamesTheCoordinatorOnlyOnTheRecordedOne`
   (a ping to two seats, both silent, the recorded coordinator is one: two entries, the line on
   that entry only).
5. `qa/rules`: the analyzer `coordinatorabsence` testdata gains the new switch as a passing case;
   the build is run through the project gate to see it green.
6. All existing fixtures and the frozen store sample pass unchanged.

Acceptance: 1 to 6 green; `git diff --stat` shows the existing `proto/testdata/envelope/*.txt` and
the store sample untouched, only additions; the go-qa gate green; the review's approval is stated
in the commit message of each of the two envelope fixture additions
(`proto/testdata/envelope/timeout-coordinator.txt` and
`internal/member/deliver/testdata/timeout-coordinator.txt`), each with its own approval line;
`internal/member/deliver/testdata/timeout.txt` is byte-identical; the release plan below holds
(N decodes and never writes; N+1 ships only after N is every floor).

Files and functions: `member/state/store.go` (`Ping`, `SendingPing`, `Ping.check`,
`SendingPing.check`), `internal/member/engine/send.go` (where `SendingPing` is built, near line
645), `internal/member/engine/sender.go` (`recordPosted`), `internal/member/engine/deliver.go`
(`timeoutOf`), `internal/member/engine/hookview.go` (`teamRole`, read only),
`internal/member/deliver/deliver.go` (`Timeout`, `entry`), `proto/envelope.go` (`Entry`,
`kindLines`), `proto/membership.go` (`ClaimCoordinator`, called only),
`proto/corpus_test.go` and `proto/envelope_test.go` (fixture entry), `proto/testdata/envelope/`
(one new file), `internal/member/deliver/deliver_test.go` and
`internal/member/deliver/testdata/` (one new file), `member/state/store_test.go`,
`docs/coordinator-failover.md`.

## 5. Order and what the reviewer is asked

Order: 2.3's store decode (release N, expand) and its line first, the write (release N+1,
contract) only after N is the floor of every pin and kit, then 2.1; each on its own commit, each
test first. 2.2 is held and is not in the order until the owner decides. 2.1 and 2.3 do not
depend on it.

The reviewer is asked to approve, line by line: the field name `coordinator` and its decode rule
(section 4.1); the expand and contract release plan and the "never roll back below N" record
(4.1); the line name `coordinator-now:` and its exact sentence, with the recipient and
several-addressee conditions (4.2); both new fixtures (4.4); and the follower hold in place of
the reader's, with the wider audience of the questions room (2). Section 3 (2.2) is not asked of
the reviewer: it is the owner's decision, held.

Acceptance needed before 2.1 is built: a following standby reads every human post in the questions room (an access change): coordinator's or owner's word, not yet given.

## 6. Not decided here

- Closing another seat's question (the closing verbs still retitle only an own root).
- Whether a ping to several seats should record more than one coordinator (it cannot: a team has
  one coordinator at a time).
- Any change to the kit level.
