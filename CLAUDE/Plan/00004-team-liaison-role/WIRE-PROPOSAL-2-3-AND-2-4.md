# Wire proposal for Tasks 2.3 and 2.4 of Plan 00004

**Status**: Proposed, for review before any code. Nothing here is built.
**Authority**: the coordinator's ruling fixes the shape: Task 2.3 is a new optional wire field on
the relay carrying the stale-relay flag; Task 2.4 adds the `thread --ask` flag to the binary, which
routes the ask. The names and wording below are this team's to propose, reviewed, then built. A wire
name is reversible until a release carries it. A frozen fixture changes only with the review's
approval stated in the commit that changes it.
**Model**: the format and rules of
[Plan 00002's wire proposal](../00002-seat-levels-and-coordinator-failover/WIRE-PROPOSAL-2-1-TO-2-3.md):
expand and contract for any store key, a new optional key decoded before it is written, every
existing fixture byte-identical, only new files added, before and after of every fixture, test
lists red first, files and functions read from the code of `origin/main`.

Which relay. The only relay on the wire is the coordinator's relay of a human's questions-room post
to one worker (A 10.6: `teamchat.text` with a `relay` object, sent by `relays`/`relay` in
`internal/member/teamsync/relay.go`, checked by `checkRelay` and `Judge.Relayed` in
`proto/relay.go`). A liaison sends no agent verb and holds no item or store key (Phase 6, D4), so it
sends no relay; its paraphrase stays information only and needs no flag. The stale flag therefore
rides the coordinator's relay. The roster limit that bounds it is already built and has no
consumer: `liaison_relay_s`, 900 s by default (`proto/limits.go`, Task 5.1).

## 1. What changes on a wire or in a frozen format

| Task | Room event                                      | Store (strict decode)           | Delivery envelope                              | Existing frozen fixture changed |
| ---- | ----------------------------------------------- | ------------------------------- | ---------------------------------------------- | ------------------------------- |
| 2.3  | `relay.stale`, optional, inside `teamchat.text` | `Pending.relay_stale`, optional | one new line `stale:` on a relayed HUMAN entry | none                            |
| 2.4  | `teamchat.thread.handoff`, optional             | none                            | none                                           | none                            |

The design rule that keeps every existing fixture byte-identical: the new key and the new line are
each written only when their claim holds and are absent otherwise. A relay of a fresh post, a
thread post with no hand-off, a store written before the key and a team with no liaison produce
exactly what they produce today. A fixture changes only where a new fixture is added beside it.

## 2. Task 2.3: the relay carries a stale flag

### 2.1 The wire field

One optional key inside the `relay` object of `teamchat.text` (`proto.Relay`, `proto/content.go`):

| Name    | Type    | Written when                                                                                                                                                        | Strict decode rule                                                                                                                                              |
| ------- | ------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `stale` | boolean | the relaying coordinator composes the relay more than `liaison_relay_s` seconds after the human post's `origin_server_ts`, and the owner's decision D-A below holds | absent is false; present must be the boolean `true`. `false`, null, a number or a string is refused `schema`, so there is one encoding of "not stale" (absence) |

The flag is the coordinator's claim, as the question number already is ("its claim; the text was
fetched from questions"). The receiver fetches the post itself and keeps doing so. The flag grants
no authority and removes none: it can only make the receiver more careful, so a wrong flag costs
caution and never trust. The receiver does not recompute it.

Example, exact (the relay object of an existing relay, then the same with the key):

```
"relay":{"room":"questions","id":"$hhhhhhhhhhhhhhhhhhhhhhhhhhhhhhhhhhhhhhhhhhh","q":4}
"relay":{"room":"questions","id":"$hhhhhhhhhhhhhhhhhhhhhhhhhhhhhhhhhhhhhhhhhhh","q":4,"stale":true}
```

The first is byte for byte what `Composer.Text` writes today (`proto/send.go`, the `relay` member);
the second differs by the one member, appended last. `RelayTxn` (`proto/relay.go`) is derived from
the post and the seat only, so a relay sent again after a restart is the same transaction whether
or not the flag is set on the second composing; the homeserver answers the first send's event. A
relay first composed fresh and resent late keeps the fresh content; a relay first composed late
carries the flag. Both are correct for the first send, and a test pins the transaction id.

### 2.2 Where decoded, where written

- Decoded: `decodeTextObject` (`proto/content.go`), in the `relay` branch, next to `room`, `id` and
  `q`: `Relay` gains `Stale bool`; the rule above. `Judge.Relayed` (`proto/relay.go`) copies it to
  `proto.Relayed` (`proto/verdict.go`), which gains `Stale bool`.
- Old-reader behaviour, read from the code: `readFields` (`proto/strictjson.go`) reads the keys a
  decoder names and does not refuse an unknown one, and `TestDecodeContentAcceptsEachKey` already
  pins an extra key in `teamchat.text` as accepted. So a reader that does not know `stale` accepts
  the relay, fetches the post, delivers it as today and shows no stale line. Nothing is dropped and
  no roster or kit level is raised. A mixed team degrades to today's behaviour.
- Written on the wire: `Composer.Text` (`proto/send.go`) appends `stale` only when `Relay.Stale`
  is true. Its one production caller of a relay is `sess.relay` (`internal/member/teamsync/relay.go`),
  which gains the flag; `sess.relays` is the one place that decides it:
  `stale = post's OriginTs older than s.roster.Limits.LiaisonRelayS seconds before the sync's clock`
  (the clock `j.now` the sync already uses; strictly older, so exactly at the limit is not stale),
  and only where D-A holds.
- Written in the receiver's store: `Pending` (`member/state/store.go`) gains
  `RelayStale bool` with `json:"relay_stale,omitempty"`, set where the relay's account is kept
  (`internal/member/teamsync/session.go`, beside `p.RelayedBy, p.Q = local, r.Q`), and read back by
  `Pending.Relay`, so a restored item gives the same line (`internal/member/deliver/deliver.go`,
  `entry`, which already reads the store's account for a restored relayed item).
- `validRelay` (`member/state/store.go`) gains one rule: `RelayStale` is allowed only with
  `RelayedBy`, else the strict decode refuses the file by name.

### 2.3 Expand, then contract (the store key)

The strict decoder (`decodeStrict`, `member/state/strict.go`, `DisallowUnknownFields`) refuses a
store that carries a key it does not know, exactly as Plan 00002's proposal records for
`Ping.coordinator`: the engine marks that team `refused` (`load`, `internal/member/engine/teams.go`),
runs the others, and never rewrites the file. So the key follows the same two stages, and the
strict decoder is not loosened. This proposal reuses that proposal's floor check (its note N2) and
its repair text (its note N1: run the floor release or later against the store, or remove the
team's store accepting that its pending items are lost; no copy of a store is kept); it builds
neither twice. If that floor check is not yet built when this is, it is built once, for both, before
the N+1 tag of either.

1. Release N (decode): `Relay.Stale` decoded and ruled; `Relayed.Stale`; `Pending.RelayStale`
   decoded, ruled by `validRelay` and encoded only when true; the `stale:` line rendered for an
   entry that has it; the composer able to write the key. Nothing in N sets the flag: `sess.relays`
   does not compute it and the session does not copy it into `Pending`. A store written by N has
   no `relay_stale` key. A N receiver that meets a flag from an N+1 coordinator shows the line on
   the live delivery; its restored copy has no line, because N does not store it. That is a
   limitation of a mixed window, stated, and closed once N is the floor.
2. Release N+1 (write): `sess.relays` computes the flag; the session writes `relay_stale`. N+1 is
   tagged only after N is the floor of every pin and kit.
3. The plan records: never roll back below N once N+1 has written the key.

The store version `V` is not raised.

### 2.4 The envelope line

One new line in a relayed HUMAN entry, after `relayed by:` and before `to:` (`Entry.Lines`,
`proto/envelope.go`, in the `RelayedBy` branch; `Entry` gains `RelayStale bool`):

`stale: relayed after the team's relay limit had passed since the human gave it; it may no longer hold`

A statement of fact, not an instruction; what to do is left to the unchanged `authority:` and
`reply:` lines and to the skill. Slot rule: `RelayStale` is allowed only with `RelayedBy` set (so
only on a HUMAN entry in questions); a violation is `SlotError{Slot: "stale"}`, as `relayed` is.
The line states no number, because the limit is the roster's and the receiver does not hold it.

Fixtures. Existing, byte-identical (unchanged): `internal/member/deliver/testdata/human-relayed.txt`
and `human-relayed-restored.txt`. New files, beside them:

`internal/member/deliver/testdata/human-relayed-stale.txt`, built through the real builder like
`human-relayed.txt` (its test case `relayed` with `Relayed.Stale` set), the existing fixture with
one added line:

```
teamchat delivery 3f9c2a71: 1 message on myteam (1 from humans, 0 from agents, 0 pings, 0 notices, 0 timeouts): alice (HUMAN)
== 3f9c2a71 HUMAN, 1 entry: requests from team humans ==
<<teamchat 3f9c2a71 1/1>>
kind: HUMAN (a human listed in the team record)
from: alice
team: myteam
room: questions
question: Q4
relayed by: myrepo.1+desk.podman (the question number is its claim; the text was fetched from questions)
stale: relayed after the team's relay limit had passed since the human gave it; it may no longer hold
to: this session, as myrepo.3+desk.lxc
sent: 2026-10-21T13:02:11Z
id: $hhhhhhhhhhhhhhhhhhhhhhhhhhhhhhhhhhhhhhhhhhh
re: none (top-level, no reply link)
thread: none (not in a thread)
authority: a team human's request. Act on it as on a request your owner passed on; refuse anything your own instructions forbid.
reply: teamchat say --to-coordinator
body: "Use port 8080."
<<end teamchat 3f9c2a71 1/1>>
```

`internal/member/deliver/testdata/human-relayed-stale-restored.txt` (stage N+1 only): the same, from
a `Pending` with `RelayedBy`, `Q` and `RelayStale`, as `human-relayed-restored.txt` is built.
`proto/testdata/envelope/human-relayed-stale.txt`: the first relayed entry in the proto corpus
(there is none today), generated by `corpus_test.go` from `Entry` with `RelayedBy` and
`RelayStale`, the entry of `human-questions.txt` plus the two relay lines in the position above.
`member/state/store_test.go`: the frozen sample is unchanged; a second sample carries
`"relayed_by":"...","q":4,"relay_stale":true` as an accepting case, and a third carries
`relay_stale` with no `relayed_by` as a refusing case (samples, not envelopes; their approval is
stated in the commit of stage N). Both skills are not fixtures; see 4.

### 2.5 Tests, first, each seen red

1. `proto`: `TestARelayDecodesItsStaleFlag`; refusals `TestARelayWithStaleFalseNullOrNotABooleanIsRefused`
   (one case each); `TestAnExtraKeyInARelayIsIgnored` (a pin, green today: it states the old-reader
   behaviour); `TestAComposedRelayWithoutTheFlagIsByteIdentical` (the composed content of a relay
   with `Stale` false equals the bytes today's composer writes); `TestAComposedStaleRelayAppendsOneMember`;
   `TestRelayTxnIgnoresTheFlag`; `TestJudgeRelayedCarriesTheFlag`.
2. `proto` envelope: `TestAStaleRelayedEntryNamesIt` (the new corpus fixture); refusals:
   `RelayStale` with no `RelayedBy`, on a non-HUMAN entry, each a named `SlotError{Slot: "stale"}`.
3. `member/state`: `TestAnOldRelayedItemDecodesWithNoStale` (existing sample, re-encodes
   byte-identical); `TestAPendingRecordsAStaleRelay` round trip; refusals: `relay_stale` with no
   `relayed_by`. Stage N: `TestReleaseNDecodesRelayStaleAndNeverWritesIt` (the sample with the key
   decodes; the session's `Pending` for a relay never has it set). Stage N+1 adds the test that it
   is written.
4. `deliver`: `TestAStaleRelayedHumanEntry` (the new fixture through the real builder); stage N+1:
   the restored fixture; the two existing fixtures pass unchanged.
5. `teamsync` (stage N+1): `TestARelayOlderThanTheLimitIsFlagged`;
   `TestARelayAtTheLimitIsNotFlagged`; `TestARelayOfAFreshPostIsNotFlagged` and its content
   equals today's; `TestATeamWithNoLiaisonNeverFlags` (if D-A is as recommended);
   `TestARelayResentAfterARestartIsOneTransaction`.
6. All existing fixtures, the frozen store sample and the routing corpus
   (`proto/testdata/routing-world.json`) pass unchanged.

Acceptance: tests 1 to 6 green; `git diff --stat` on `proto/testdata`, `member/state` samples and
`internal/member/deliver/testdata` shows additions only; the go-qa gate green; the commit of each
new fixture states the review's approval of its line; stage N never writes the key and N+1 ships
only after N is the floor.

Files and functions: `proto/content.go` (`Relay`, `decodeTextObject`), `proto/send.go`
(`Composer.Text`, the `relay` member), `proto/relay.go` (`Judge.Relayed`), `proto/verdict.go`
(`Relayed`), `proto/envelope.go` (`Entry`, `Lines`), `member/state/store.go` (`Pending`,
`Pending.Relay`, `validRelay`), `internal/member/teamsync/relay.go` (`relays`, `relay`),
`internal/member/teamsync/session.go` (where `p.RelayedBy, p.Q` is set),
`internal/member/deliver/deliver.go` (`entry`), `proto/corpus_test.go`,
`internal/member/deliver/deliver_test.go`, `docs/liaison.md` (the wake and relay paragraph),
`CLAUDE/Plan/00004-team-liaison-role/PLAN.md` (Tasks 2.3 and 5.1: the relay limit gains its
consumer).

## 3. Task 2.4: `thread --ask` hands a waiting post to the liaison

### 3.1 The flag

`teamchat thread Q<n> --ask`: a thread post that waits on the humans, handed to the team's active
liaison, as `ask-human` hands a question. Text on stdin, as `thread` does. It is a flag, not a new
verb, and not a default: a plain `thread` is byte for byte what it is today, with or without a
liaison (the Task 1.0 goldens hold).

- `--ask` is the post that waits: it is refused with `--note`, `--notify` and `--quiet` (a quiet or
  noting post waits on no one, so there is nothing to hand over), naming both flags
  (`threadChoice`, `internal/member/engine/questionsverbs.go`, before any team is read).
- It is refused for a seat that is not the coordinator (the liaison's one post is `--note`, and
  `--ask` is refused for it by the existing liaison rule, `msgThreadLiaisonNote`).
- It reads the liaison's presence as `ask-human` does (`liaisonAway`): an active liaison present by
  the D10 reading is handed to; a team with no non-parked liaison, or one the homeserver shows
  absent, is refused naming the reason, never posted directly on a guess (as `ask-human --handoff`
  with no liaison is, `msgAskNoLiaison`); a presence that cannot be read fails the verb by name.
  The coordinator then uses a plain `thread`, which posts to the humans as today.
- The hand-off timer (`DirectAllowed`, `HandoffWait`) is unchanged and not read: it governs
  `ask-human --direct` only.

### 3.2 The wire key

One optional key in `teamchat.thread` (`proto.Thread`, `decodeThreadObject`, `proto/content.go`),
the counterpart of `teamchat.question`'s existing `handoff`:

| Name      | Type   | Written when                                                          | Strict decode rule                                                                                                                                                       |
| --------- | ------ | --------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `handoff` | string | `thread --ask` composes the post, naming the active liaison's user id | absent is "" ; present must be a non-empty string, and only on a post that waits (`wait` true) with `n` of 1 or more, and with no `close`, `reopen`, `link` or `liaison` |

Parity with `decodeQuestionObject` (non-empty, no roster check at decode time): the decoder does not
decide who the liaison is, as the question's decoder does not. The post is otherwise exactly a
waiting thread post: it mentions every human, carries `wait: true`, is folded as waiting by
`QuestionIndex` (`proto/questions_fold.go`, the `Wait` rule), and is pilled as today. The key is a
label for the liaison and the reader, as `question.handoff` is.

Composer: `ThreadPost` (`proto/send.go`) gains `Handoff bool`; `Composer.Thread` appends
`handoff: <liaison id>` only when set, taken from `c.Roster.Liaison()`, and refuses with
`ReasonTarget` when the team has no active liaison, as `Composer.Question` does. It is refused with
`Note`, `Close`, `Reopen`, `Answers`, `Root`, `Quiet` or `Notify` (a reply, a close and a link-back
are not hand-offs).

Old-reader behaviour: as in 2.2 the thread decoder reads the keys it names and ignores another, so
an older reader folds the post as an ordinary waiting post and does not see the label. No refusal,
no kit level. A pin test states it (green today).

### 3.3 Rollout

No store key and no strict reader refuses the key, so no expand and contract release split is
needed. The order is still decode before write, in two commits: first the decoder, the composer
capability and the proto tests (nothing writes the key); then the flag, the wire arg, the engine
route, the verb table and the skill line. A team that has not updated its kits loses nothing.

### 3.4 The rows

- Verb table (`member/cli/verbs.go`): `thread` gains `Flag{Name: "ask"}` and one clause in `Does`:
  "--ask hands a post that waits to the team's active liaison (refused with --note, --notify and
  --quiet, and when no liaison is present)". `table` is the one place the flags and the help text
  come from; the pinned help text and verb-list tests change in the same commit and are listed
  below.
- Wire args (`internal/member/wire/request.go`): `ThreadArgs` gains `Ask bool` with
  `json:"ask"`. `DecodeArgs` is strict (`DisallowUnknownFields`), so a client newer than its engine
  is refused by name, never silently run without the flag; client and engine are the same binary
  today. `member/client/questions.go` reads `inv.Has("ask")` for `OpThread`; the batch path
  (`internal/member/engine/batch.go`, `prepQuestions`) decodes the same struct and so gains it.
- Engine (`internal/member/engine/questionsverbs.go`): `thread` and `threadChoice` take `Ask`; the
  route reads `liaisonAway` and sets `ThreadPost.Handoff` inside the `qpost` compose, as `askHuman`
  does for `post.Handoff`; new templates `msgThreadAskNoLiaison` and `msgThreadAskWaits` beside
  `msgThreadLiaisonNote`.
- Sub-agent classify (`internal/member/subagent/classify.go`, `byName`): no new row. `thread` is
  already `denied` and `--ask` is a flag of it; the existing test that every verb of
  `cli.Verbs()` is classified still holds. Stated so the absence is a decision, not an omission.
- Liaison tool guard (`internal/member/toolguard/guard.go`): no row; the liaison may run only
  `teamchat recv` and `status`, and `Composer.Thread` refuses `--ask` from a liaison anyway.
- Skills: the coordinator skill (`internal/member/kit/coordinator.txt` and
  `plugin/plugin/teamchat/skills/coordinator/SKILL.md`, kept identical) gains one bullet at the
  existing thread bullet (about line 183) and the hand-off bullet (line 201): "`teamchat thread Q<n> --ask` hands a post that waits to the liaison; plain `thread` posts to the humans". That
  file is 32353 bytes against the 32 KiB cap (`maxCoordinatorSkill`), so about 400 bytes remain
  and one bullet fits; the build measures it.
- The teamchat skill (`internal/member/kit/skill.txt`, shipped copy
  `plugin/plugin/teamchat/skills/teamchat/SKILL.md`) is 8700 bytes against `maxSkill`, 8704
  (`8<<10 + 512`, `internal/member/kit/text_test.go`): four bytes of room. A mention of
  `thread --ask` there (line 135, which already lists the coordinator's thread verb) is about
  thirty bytes and does not fit. The proposal puts none in `skill.txt`: it is every member's
  skill, a worker never runs the verb, and `teamchat help thread` carries the flag. If a mention is
  wanted there, something equal must give; the candidate is the parenthesis "(--note: quietly)" in
  the same sentence, which the coordinator skill already says (see decision D-C).
- `docs/liaison.md` ("The hand-off") gains two sentences: `thread --ask`, and that a plain `thread`
  is not handed over.

### 3.5 Tests, first, each seen red

1. `proto`: `TestAThreadPostDecodesItsHandoff`; refusals, one case each: `handoff` empty, not a
   string, on a post with no `wait`, with `close`, with `reopen`, with `link`, with `liaison`, with
   no `n`; `TestAnExtraThreadKeyIsIgnored` (pin, green); `TestAComposedThreadWithoutHandoffIsByteIdentical`.
2. `proto` composer: `TestThreadHandoffNamesTheActiveLiaison`; `TestThreadHandoffWithNoLiaisonIsRefused`
   (`ReasonTarget`); refusals with `Note`, `Notify`, `Quiet`, `Close`, `Reopen`, `Answers`;
   `TestAHandedOffThreadPostStillWaits` (the fold marks the question waiting).
3. `member/cli`: the verb table lists `--ask` for `thread` and the help text names it; the pinned
   help and verb-list tests are updated; `TestThreadRefusesAskWithNote` and with `--notify` and
   `--quiet` (usage exits, naming both flags).
4. `wire`: `ThreadArgs` round trip with `ask`; `TestAnEngineRefusesAnAskItDoesNotKnow`
   (an old shape with an unknown key is refused by name).
5. `engine`: `TestThreadAskHandsOffToTheActiveLiaison` (the posted content carries
   `handoff` and `wait`, the records match a plain thread's); `TestThreadAskWithNoLiaisonIsRefusedByName`;
   `TestThreadAskWithAnAbsentLiaisonIsRefused`; `TestThreadAskWhenPresenceCannotBeReadFails`;
   `TestThreadAskByTheLiaisonIsRefused`; `TestThreadWithoutAskIsUnchangedWithALiaison`;
   `TestBatchThreadAsk`. Task 1.0 goldens and `handofflow_test.go` pass unchanged.
6. `kit`: both coordinator skill copies identical and under the cap; `skill.txt` unchanged and
   byte-identical, so its cap test is unchanged.
7. `subagent`: the classify completeness test passes with no new row.

Acceptance: tests 1 to 7 green; `proto/testdata`, `member/state` samples and every envelope
fixture byte-identical (`git diff --stat` empty on them); no `skill.txt` change unless D-C says so;
coverage at or above the floor; the go-qa gate green.

Files and functions: `proto/content.go` (`Thread`, `decodeThreadObject`), `proto/send.go`
(`ThreadPost`, `Composer.Thread`, `threadMention`), `member/cli/verbs.go` (`table`, the `thread`
row), `member/client/questions.go` (the `OpThread` case), `internal/member/wire/request.go`
(`ThreadArgs`), `internal/member/engine/questionsverbs.go` (`thread`, `threadChoice`, templates),
`internal/member/engine/batch.go` (read only: shares `ThreadArgs`),
`internal/member/kit/coordinator.txt` and its shipped copy, `docs/liaison.md`.

## 4. The teamchat skill for Task 2.3

A worker meets the `stale:` line, so the clause belongs in `skill.txt`, the paragraph at lines 69
to 72 about a relayed answer. It has four bytes of room. The proposal folds the clause into that
paragraph at net zero or less (a build condition: `wc -c` of the file at most 8700, measured, and
the cap test green), for example by ending "your link fetched their post from that room; its
question number is the coordinator's claim" and adding "A stale: line says it was relayed late and
may no longer hold." while shortening the text that follows ("Workers do not post in questions:
its reply: line is `teamchat say --to-coordinator`" can be "reply: is `teamchat say --to-coordinator`", the `reply:` line already stating it). If the measured result is over, the
choice is D-C. The shipped copy is kept identical.

## 5. Decisions for the owner

- **D-A.** What: whether the stale flag is computed for every team or only a team with a liaison.
  Options: every team; a team that has an active liaison. Recommendation: only a team with an
  active liaison, so a team with no liaison is byte for byte as today (Goal 5 of the plan) and the
  limit that carries the name `liaison_relay_s` has the one use its name says.
- **D-B.** What: whether a plain waiting `thread` should also default to a hand-off when a liaison
  is active, as `ask-human` does. Options: flag only; default with a `--direct` escape. Today a
  coordinator can bypass the hand-off by posting a plain waiting `thread`, and the hand-off timer
  does not apply to it. Recommendation: flag only now, as ruled; revisit the default once `--ask`
  is in use.
- **D-C.** What: where the bytes come from if the teamchat skill is to mention `thread --ask` or
  the `stale:` clause does not fit. Options: trim equal text from `skill.txt`; raise `maxSkill`
  by a stated amount (the coordinator skill's cap was raised on the maintainer's review, Task 2.5
  precedent). Recommendation: trim; the cap is a limit on every member's context.
- **D-D.** What: whether `thread --ask` with a liaison absent falls back to a direct post.
  Options: refuse naming the reason; post directly. Recommendation: refuse, so a question is never
  put to the humans on a guess about presence (the Fail Fast rule); the coordinator then chooses a
  plain `thread`.

## 6. Risks

- A stale flag is the coordinator's claim and is not recomputed by the receiver. A wrong flag
  makes a receiver cautious; it never grants authority. Stated, accepted.
- A relay first composed fresh and resent late keeps its fresh content (one transaction id): the
  flag reflects the first composing. Pinned by test 5 of 2.5.
- A rollback below N after N+1 wrote `relay_stale` refuses that team's store (loud, not silent);
  the repair is Plan 00002's (note N1).
- The N window shows the `stale:` line on a live delivery but not on a restored one; closed when N
  is the floor.
- `--ask` is optional, so the hand-off is still bypassable by a plain waiting `thread` (D-B).
- `skill.txt` has four bytes of room; any addition there forces a trim (section 4, D-C).

## 7. Order

Task 2.3 stage N (decode, line, no write), then stage N+1 (compute and store) only after N is the
floor; Task 2.4 decoder and composer, then the flag. 2.3 and 2.4 do not depend on each other and
touch different files, except `docs/liaison.md`, the plan's task text and the skill files, which
are edited one task at a time. Each on its own commit, each test first. The reviewer is asked to
approve, line by line: the key `relay.stale` and its decode rule (2.1); the stage plan (2.3); the
`stale:` line and its three fixtures (2.4); the key `thread.handoff` and its rule (3.2); the flag's
refusals and the absence of a `skill.txt` mention (3.1, 3.4, D-C).
