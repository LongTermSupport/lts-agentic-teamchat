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

| Task | Store (strict decode)                                           | Delivery envelope                                                  | Room events                                                                            | Existing frozen fixture changed                 |
| ---- | --------------------------------------------------------------- | ------------------------------------------------------------------ | -------------------------------------------------------------------------------------- | ----------------------------------------------- |
| 2.1  | none                                                            | none                                                               | none                                                                                   | none                                            |
| 2.2  | none                                                            | none                                                               | a retitle edit by a seat other than the question's sender is now honoured by the index | none                                            |
| 2.3  | `Ping.coordinator` and `SendingPing.coordinator`, both optional | one new TIMEOUT line, `coordinator-now:`, only when it can be said | none                                                                                   | none: the new line exists only in a new fixture |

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

Proposal: a third hold, the follower. A seat that is a declared standby (it is in
`Roster.Failover.Standbys`, and `Roster.DeclaresStandby()` holds) and is not the coordinator
folds the questions room into its own index and keeps that index in its store (the existing
questions keys, `checkQuestionsRoom`, unchanged), but never posts. The index is the same one a
coordinator keeps, so a promotion finds it current and the resume only has to cover the gap since
the last sync.

- `heldRoom` gains `follower bool`. `wantedRoom(r, self)` returns it for a non-coordinator,
  non-liaison seat named in `r.Failover.Standbys` while `r.DeclaresStandby()`.
- `setQRole` treats follower to coordinator as a promotion that keeps the held index (no drop, no
  rebuild; `resume` stays set so Task 1.7's replay still runs for the gap) and coordinator to
  follower as a demotion that keeps the index (the hand-back; today `qdemote` drops it).
- `qstart` stops dropping the store for a follower (`dropOwed` is for a seat that holds none or
  only reads).
- Every site that reads `qstate.reader` (`questions.go` lines near 198, 239, 435, 580 to 590, 694,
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
6. Existing Task 1.7 and 4.2 tests pass unchanged.

Acceptance: tests 1 to 6 green; no `proto/testdata` or `member/state` frozen sample differs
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

## 3. Task 2.2: the acting coordinator may retitle any open question

Today only the question's own sender may retitle it, in three places: `Composer.Retitle`
(`proto/send.go`) refuses unless `r.Original.Sender == c.Self && q.From == c.Self`;
`QuestionIndex.retitle` (`proto/questions_fold.go`) accepts only `q.From == v.Event.Sender`;
`retitlePost` (`internal/member/engine/questionsverbs.go`) refuses `q.From != st.self` with
`msgQOtherSeat`. After a takeover the stand-in cannot retitle a question the primary asked, and
after a hand-back the primary cannot retitle the stand-in's.

Proposal: the edit event keeps its form (a quiet `m.replace` of the root, `DecodeRetitle`
unchanged) and the sender rule becomes: the sender of the root, or a seat the judge classed as the
team's coordinator (`Verdict.Class == SenderCoordinator`, already computed by the judge from the
verified roster, `proto/verdict.go`).

- `QuestionIndex.retitle`: `q.From != v.Event.Sender` becomes `q.From != v.Event.Sender && v.Class != SenderCoordinator`. The `n`, `asked_by`, `re`, `why` and `Question:` hash checks stay,
  so the edit can change the headline and nothing else.
- `Composer.Retitle`: drop the two `Self` conditions; keep `class != SenderCoordinator` and
  `q.EventID == r.Original.ID`. The refusal text for a non-coordinator is unchanged.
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
larger wire change and is not proposed. If the reviewer finds the display gap not acceptable,
2.2 is held and the plan records it, not widened silently.

A second risk, replay: `Class` is judged on the roster at the time of judging. An index rebuilt
from history while the roster names a different coordinator drops a stand-in's earlier cross-sender
retitle, so a headline can revert on a rebuild. Proposed fix, inside this task: the judge also
classes as retitle-capable a sender named in `Roster.Failover.Primary` or `Failover.Standbys`;
`Verdict` gains `Leader bool`, set by the judge, and `retitle` reads `v.Leader` instead of the
class. A seat that never was a declared coordinator-capable seat cannot retitle another's
question. Tests 5 and 6 below fix the behaviour.

Tests, first, each seen red:

1. `TestRetitleByTheActingCoordinatorOfAnotherSeatsQuestion` (`proto`, fold): edit by a coordinator
   class sender changes the headline; red today.
2. `TestRetitleByAWorkerOfAnotherSeatsQuestionChangesNothing`: a worker sender, same edit, no change
   (green today and stays).
3. `TestRetitleByTheOwnSenderStillWorks`: unchanged behaviour.
4. `TestCrossSenderRetitleCannotChangeAnythingButTheHeadline`: a changed `why`, `re`, `asked_by` or
   hash is refused as today.
5. `TestRetitleSurvivesARebuildAfterHandBack`: stand-in retitles, roster hands back, the index is
   rebuilt from the room, the stand-in's headline holds.
6. `TestRetitleByAnUndeclaredFormerCoordinatorIsRefusedOnRebuild`.
7. `TestComposeRetitleOfAnotherSeatsQuestion` (`proto`, composer): composes for a coordinator,
   refuses a worker; the old "was asked by another seat" refusal test is rewritten for the worker.
8. `TestRetitleVerbOnAnotherSeatsQuestion` (`engine`): the verb posts the edit and reports
   `retitled`.
9. An older-index fixture: the index that folds the same edit with only the old rule keeps the old
   headline, no error.

Acceptance: tests 1 to 9 green; the existing `proto/testdata` fixtures byte-identical; the
questions skills (both coordinator copies) say a coordinator may retitle any open question.

Files: `proto/send.go` (`Composer.Retitle`), `proto/questions_fold.go` (`retitle`),
`proto/verdict.go` and the judge that sets `Class` (`Verdict.Leader`), `proto/content.go` (comment
of `Retitles` and `DecodeRetitle`: "its question" becomes "a question"),
`internal/member/engine/questionsverbs.go` (`retitlePost`), `internal/member/kit/coordinator.txt`
and `plugin/plugin/teamchat/skills/coordinator/SKILL.md` (kept identical, under the 32 KiB cap).

## 4. Task 2.3: a timeout on a ping to a coordinator that has since changed names the new one

### 4.1 The store field

`state.Ping` (`member/state/store.go`) records `to` and not what each addressee was. Add one
optional key to it, and the same key to the in-flight record so a restart before the post is
answered does not lose it:

| Where                    | Name          | Type                                              | Written when                                                                                                                                                                                                                                                      | Decode rule                                                                                                                                                           |
| ------------------------ | ------------- | ------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `Ping` and `SendingPing` | `coordinator` | string, a user id, `json:"coordinator,omitempty"` | at queue time (`internal/member/engine/send.go`, where `SendingPing` is built), only when the sender's held roster is verified current (`proto.ClaimCoordinator(current, coordinator)` is `CoordinatorNamed`) and the named coordinator is one of the ping's `to` | absent is `""` and decodes as a store does today; present must be a user id of the team's server that is one of `to`, else the strict decode refuses the file by name |

`recordPosted` (`internal/member/engine/sender.go`) copies it from `entry.Ping` into the
`state.Ping` it adds. `Ping.check` and `SendingPing.check` gain the one rule above. It is a
user id, not a role word, so no role vocabulary is stored and a coordinator that is renamed or
re-declared is still compared by identity. A ping to several addressees records at most the one
that was the coordinator; the others are unchanged.

Decode of old stores: a store file written before the field has no key and decodes to `""`:
tested with the existing frozen sample, which stays byte-identical. Encode omits it when empty,
so a store with no such ping round-trips unchanged.

Downgrade, said plainly: a store with the key, read by an older binary, is refused by that
binary's strict decoder (unknown key). The store's `V` is not raised, because that would refuse
the same file at the new binary's older siblings by version rather than by key, with the same
effect; the plan accepts the refusal as the strict decode's behaviour and states it in
`docs/coordinator-failover.md`. The key appears only for a ping sent to a coordinator, so it is
common, not rare: this is a one-way upgrade. If the reviewer wants a downgrade path, the
alternative is a sibling file for the claim, which is more code and not proposed.

### 4.2 The envelope line

One new line in a TIMEOUT entry of a ping (never in a question reminder), after `silent:` and
before `authority:`; `kindLines` writes it, `Entry` gains `CoordinatorNow string`, the localpart of
the current coordinator.

Format: `coordinator-now: <localpart> (<sentence>)`

Sentence, exact: `the seat you pinged led this team when you sent it and no longer does; send the ping to the coordinator now`

Conditions, all required, else the line is absent and the entry is today's:

1. the ping's `coordinator` key is set and equals the silent addressee's user id;
2. the team's held roster is verified current and names a coordinator
   (`proto.ClaimCoordinator(current, name) == CoordinatorNamed`);
3. that coordinator is not the silent addressee.

A roster not verified current says nothing (no line), and a verified roster naming no coordinator
says nothing (no line): no "no coordinator" wording is written, so the rule in
`qa/rules/coordinatorabsence.go` has nothing to flag, and the new switch is a `ClaimCoordinator`
case as that rule needs. The sentence names no role word beyond "coordinator" and no invented
state.

Slot grammar (`Entry.Lines`): a new slot `coordinator` checks `Kind == KindTimeout`, not a
reminder, `validHandle(CoordinatorNow)`, and `CoordinatorNow != Silent`. A violation is a
`SlotError{Slot: "coordinator"}`, the way `silent` is.

The authority line is unchanged: its "send it again, ask someone else, or go on" already covers
the action.

### 4.3 How the value reaches the entry

- `deliver.Timeout` (`internal/member/deliver/deliver.go`) gains `Coordinator string`, set by the
  engine, and `entry` copies it to `Entry.CoordinatorNow`.
- `timeoutOf` (`internal/member/engine/deliver.go`) takes the held team's current coordinator and
  sets `Timeout.Coordinator` only when conditions 1 to 3 hold; it is the one place they are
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
kind: TIMEOUT (a ping you sent was not answered in time)
team: myteam
to: this session, as myrepo.3+desk.lxc
id: $ppppppppppppppppppppppppppppppppppppppppppp
verb: review
ref: commit:example-org/myrepo@0123456789abcdef0123456789abcdef01234567
silent: myrepo.2+desk.podman
authority: none. A fact about your own ping: send it again, ask someone else, or go on.
```

`proto/testdata/envelope/timeout-reminder.txt`: unchanged (a reminder never has the line).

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
coordinator-now: myrepo.4+desk.podman (the seat you pinged led this team when you sent it and no longer does; send the ping to the coordinator now)
authority: none. A fact about your own ping: send it again, ask someone else, or go on.
<<end teamchat 3f9c2a71 1/1>>
```

The first line's size and the delivery caps (`MaxEntryBytes` 9 KiB) are untouched: the line is
under 200 bytes. `internal/member/deliver/deliver_test.go`'s pinned map gains the key
`timeout-coordinator`, which pins the same text through the real builder.

`proto/testdata/envelope/frame.txt` states no TIMEOUT line grammar and is unchanged.
Both copies of the teamchat skill (`plugin/plugin/teamchat/skills/teamchat/SKILL.md`, which has the
line "TIMEOUT: a fact about your own ping or question") gain one clause naming `coordinator-now:`.

`member/state` frozen sample (`store_test.go`'s literal): unchanged; a second sample carrying
`"coordinator":"@myrepo.2+desk.podman:..."` is added beside it as an accepting case, and a third
with `coordinator` not in `to` as a refusing case.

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
2. `engine`: `TestAPingToTheVerifiedCoordinatorRecordsIt`; `TestAPingToAWorkerRecordsNothing`;
   `TestAPingWhenTheRosterIsNotVerifiedRecordsNothing`; `TestAPingSurvivesARestartWithItsCoordinator`
   (the in-flight record).
3. `proto`: `TestATimeoutEntryNamesTheCoordinatorNow` (fixture `timeout-coordinator`);
   `TestTimeoutRefusesACoordinatorNowThatIsTheSilentOne`, a reminder with it, a non-TIMEOUT with it,
   an invalid handle; each a named `SlotError{Slot: "coordinator"}`.
4. `engine` and `deliver`: `TestATimeoutToAFormerCoordinatorNamesTheNewOne`; no line when the
   current coordinator is the same seat, when the roster is not verified current, when there is no
   coordinator, for a ping with no recorded coordinator, for a reminder.
5. `qa/rules`: the analyzer `coordinatorabsence` testdata gains the new switch as a passing case;
   the build is run through the project gate to see it green.
6. All existing fixtures and the frozen store sample pass unchanged.

Acceptance: 1 to 6 green; `git diff --stat` shows the existing `proto/testdata/envelope/*.txt` and
the store sample untouched, only additions; the go-qa gate green; the review's approval is stated
in the commit message of each of the three fixture additions.

Files and functions: `member/state/store.go` (`Ping`, `SendingPing`, `Ping.check`,
`SendingPing.check`), `internal/member/engine/send.go` (where `SendingPing` is built, near line
645), `internal/member/engine/sender.go` (`recordPosted`), `internal/member/engine/deliver.go`
(`timeoutOf`), `internal/member/engine/hookview.go` (`teamRole`, read only),
`internal/member/deliver/deliver.go` (`Timeout`, `entry`), `proto/envelope.go` (`Entry`,
`kindLines`), `proto/membership.go` (`ClaimCoordinator`, called only),
`proto/corpus_test.go` and `proto/envelope_test.go` (fixture entry), `proto/testdata/envelope/`
(one new file), `member/state/store_test.go`, `docs/coordinator-failover.md`.

## 5. Order and what the reviewer is asked

Order: 2.3's store field and line first (the only change of a frozen format), then 2.1, then 2.2,
each on its own commit, each test first. 2.1 and 2.3 are independent of 2.2.

The reviewer is asked to approve, line by line: the field name `coordinator` and its decode rule
(section 4.1); the line name `coordinator-now:` and its exact sentence (4.2); the one-way
upgrade of the store (4.1, "Downgrade"); the cross-sender `m.replace` and its display gap in
Matrix clients (3, "Decision point"); the proposed `Verdict.Leader` for rebuild stability (3);
and the follower hold in place of the reader's (2).

## 6. Not decided here

- Closing another seat's question (the closing verbs still retitle only an own root).
- Whether a ping to several seats should record more than one coordinator (it cannot: a team has
  one coordinator at a time).
- Any change to the kit level.
