# Plan 00004: team liaison seat

**Status**: In Progress
**Created**: 2026-12-08
**Owner**: dev
**Priority**: Medium

## Overview

On a busy team the coordinator is the only seat that talks to the humans, and between two human
messages it receives many from agents, so a question meant for a human is buried in its thread.
Issue [92](https://github.com/LongTermSupport/lts-agentic-teamchat/issues/92) asks for a
**liaison** seat per team: it gives the humans progress updates and asks their questions on the
coordinator's behalf. It does no development, has read-only code and no write credentials. While a
liaison is active the coordinator hands human-facing work to it and loses `AskUserQuestion`.

This plan builds it in steps, each released alone. Step one adds the role and the hand-off, so a
coordinator can give the liaison a question and the liaison asks it. Later steps add progress
updates, the tool guard, and the read-only mount. An earlier design written in the repository this
code came from was read as background only; every claim about code was checked against this
repository. Nothing of it is copied: the names below are this repository's.

What exists today and is touched: roles are `proto.RoleCoordinator`, `RoleWorker`, `RoleProbe`
(`proto/roster.go`); `questionsSpec` in `proto/rooms.go` makes the coordinator the only agent poster
in the questions room; `proto/filter.go` wakes only the coordinator for questions-room posts; the
human verbs are `ask-human`, `thread`, `questions`, `reply` (`internal/member/engine/questionsverbs.go`,
`member/cli/verbs.go`, `internal/member/wire/request.go`); role text for the session frame is in
`internal/member/hooktext/hooktext.go`; the kit hook list (`internal/member/kit/kit.go`) has four
events and no PreToolUse guard; the coordinator skill is `internal/member/kit/coordinator.txt`
with its shipped copy under `plugin/plugin/teamchat/skills/coordinator`; roles are assigned in
`internal/apply` and `internal/health/view`; `duty/duty.go` has the closed set coordinator, worker,
host.

## Goals

- A team may name one liaison seat; a liaison without a coordinator is refused.
- The coordinator's `ask-human` goes to the liaison while one is active; the liaison posts it in the
  questions room verbatim and passes the answer back.
- The liaison gives a progress update on request or at hand-over, read from the reports room.
- A liaison cannot edit, commit or dispatch; a coordinator with an active liaison cannot ask the
  human directly except by `--direct`.
- A team with no liaison behaves byte for byte as today.

## Non-Goals

- A liaison that serves more than one team.
- Timed digests: updates come on request or at hand-over only.
- Building the declaration writer and the launcher: outside this repository; this plan names the
  contract (Task 1.8).
- Failover of the liaison seat; a lost liaison means the coordinator asks directly.
- Roles of issues [91](https://github.com/LongTermSupport/lts-agentic-teamchat/issues/91) and
  [18](https://github.com/LongTermSupport/lts-agentic-teamchat/issues/18) beyond placing the liaison
  in plan 00002's level model (Task 5.2).

## Dependencies

- Plan 00002 (seat levels and coordinator failover) also changes role assignment, the roster and
  the frame texts; issue [57](https://github.com/LongTermSupport/lts-agentic-teamchat/issues/57)
  edits the same frame texts. Sequence so only one edits `hooktext` and `proto/roster.go` at a time.
- The external declaration and launch tool must learn the liaison seat (Task 1.8).

## Decisions (owner may change any; each is the issue's default)

- **D1. One liaison per team, one session per liaison seat.** Keeps every relay and the guard
  inside one team. Owner may change.
- **D2. A liaison without a coordinator is refused** at apply. A coordinator removed later leaves the
  liaison told so; it tells the human rather than act. Owner may change.
- **D3. The coordinator's `ask-human` goes to the liaison; `--direct` only after a hand-off timeout
  or while the liaison is inactive.** The coordinator stays unbusy; a stuck liaison cannot trap a
  question. Owner may change.
- **D4. An answer typed in the liaison's terminal is information only;** a decision needing
  authority is confirmed in the questions room. Keeps authority on the HUMAN/PEER rule. Owner may
  change.
- **D5. A hand-off is posted verbatim**, with a separate liaison note allowed. The coordinator's
  words are not reworded. Owner may change.
- **D6. Progress updates on request or hand-over, no timed digests.** Nothing wakes agents on a clock.
  Owner may change.
- **D7. Timers per team: offline 600 s, relay 900 s, hand-off 1800 s,** stated as roster limits with
  these defaults. Owner may change.
- **D8. Built in teamchat only, all Go.** No other implementation.
- **D9. (not in the issue) `liaison` is a new roster role value, not only a duty.** The questions
  room's power levels and wake filter read the roster, which carries roles, so the role must be on
  the wire. An old kit that sees an unknown role distrusts the whole roster, as Task 1.2 built it, so kits are released before a team declares a liaison. Owner may change.
- **D10. (not in the issue) The liaison is active when it is non-parked and present,** by the same
  presence reading the coordinator uses; inactive means `--direct` is allowed. Owner may change.
  Built (issue 148): `ask-human` reads the liaison account's homeserver presence; present is online,
  or last active within the roster's `liaison_offline_s`; no presence recorded, or none of a last
  activity while not online, is absent; a presence that cannot be read fails the verb by name. The
  hand-off timeout counts from the newest open question, not the oldest.

## Tasks

Each task: the test file first, seen failing, then the code. Each phase ends merged to `main`
through its `ci/<topic>` branch.

### Phase 1: the role (smallest useful slice, released alone)

- [x] ✅ **Task 1.0** (met by the exact-text tests already in the tree, no second layer written): Golden tests that pin a roster with no liaison: envelopes, wake decisions,
  `questionsSpec` output, frame text, status line and `ask-human` outcomes are unchanged. They are
  written first and stay green through every later phase. The pinning tests are
  `proto/rooms_test.go` (`TestDesiredMembership`, `TestDesiredStateSideRooms`: the questions room's
  members, topic and power levels as literal JSON), `internal/member/hooktext/hooktext_test.go`
  (`TestFrame`, `TestTeamLines`), `internal/member/statusline/statusline_test.go`, and
  `internal/member/engine/questionsverbs_test.go` (`TestAskHumanRefusals` and the reply cases).
  A change to any of them in a later task is a change of the no-liaison behaviour and is refused in
  review.
- [x] ✅ **Task 1.1** (analyzer `project_role_branch`, swept; the seat role functions are `ForSeat`, `IsCoordinator` and `IsWorker` in `internal/roles`): Name the defect class before the fix (Defence Before Fix): "a role compared
  with `RoleCoordinator` or `RoleWorker` where a third role would fall into the worker branch"
  (`internal/apply/apply.go`, `internal/apply/member.go`, `internal/health/view/view.go`,
  `internal/loadgen/team.go`, `internal/member/link/membership.go`, `internal/member/guest/handle.go`,
  `internal/member/statusline/segment.go`). Write the `qa/rules` analyzer, prove it red, sweep, make
  it blocking, then proceed.
- [x] ✅ **Task 1.2** (`proto.RoleLiaison`, validation in `validMembers`, `proto/liaison_test.go`): `proto.RoleLiaison` and roster decode, encode and validation (`proto/roster.go`):
  at most one live; refused when the member is declared `human_text` false. A liaison with no
  coordinator is refused at apply (D2, Task 1.3), not by the roster: a coordinator removed later must
  not make the team untrusted. An old kit refuses a roster with the new role (the existing unknown
  role rule), so it cannot be told to treat the liaison as a worker; the mitigation is releasing the
  kit before any team declares one (Risks). Until Task 1.5 the liaison is no sender class.
- [x] ✅ **Task 1.3** (`duty.Liaison`, `roles.Liaison` and `roles.ForDuty`, the checks in `declare/duties.go`): `duty` gains `liaison`; `declare` accepts one liaison per team, given in `duties`
  (so it is gated with the other duties and optional in an old approval file, which already has no
  `duties` key). It is refused on a host member, as a second liaison, and in a team that names no
  coordinator (D2). Role convergence in `internal/apply` (`DeriveRoster`, the member notice) and
  `internal/health/view` assigns a seat's role through `roles.ForDuty` only.
- [x] ✅ **Task 1.4** (`Roster.Liaison`, `questionsSpec`, `readsQuestions` in `proto/filter.go`; the wake rule is Phase 2's relay): Questions room (`questionsSpec`, `proto/filter.go`): the liaison is a poster
  at the coordinator's level and syncs the room once it is ready; the coordinator stays a member.
  Without a liaison the output is as today (Task 1.0). The room topic names the liaison. Who is
  woken for a human post while the liaison is active reads the engine's and teamsync's coordinator
  branches, and is built with the relay in Phase 2, not here.
- [x] ✅ **Task 1.5** (the sender class `proto.SenderLiaison` and the refusal and drop of every agent verb; the liaison's one questions-room post is a quiet note in a question's thread, `thread Q<n> --note`, decided by the coordinator: `Composer.Thread` takes a bare note only, `ask-human`, `reply` and `questions` stay the coordinator's, the note is placed on no index and leaves no `questions_unechoed`, and no index folds a liaison's post, `Judge.questionIndex`; the hand-off needs no post of its own, Task 2.1): Verb rules (`internal/member/engine/questionsverbs.go`, `member/cli/verbs.go`; the wire
  request is unchanged, the verbs' arguments are the same): `thread` accepts the liaison for a quiet `--note` only
  (the coordinator's ruling replaced the plan's first wording, in which `questions` and `reply` also
  accepted it and `ask-human` took `--handoff`: the hand-off is the coordinator's own question, Task 2.1);
  every other agent verb from a liaison is refused on send and dropped on receipt (the sender-class
  table in `proto`). One refusal test per verb first.
- [x] ✅ **Task 1.6** (frame line and status line letter built; the guest's seat-by-role picker and the load rig take coordinator and worker only and are left so, for want of a use): Session frame, status line and guest: `hooktext` role line for the liaison
  (read-only, no development, hands answers back), the letter `l` in `statusline/segment.go`, the
  liaison in `internal/member/guest/handle.go`, `internal/loadgen/team.go` for the rig.
- [x] ✅ **Task 1.7** (`internal/member/kit/liaison.txt`, `paths.LiaisonSkillName`, `proto.LiaisonSkill`; the liaison's frame line names the skill; a kit now holds a third skill, so a consumer that lists a kit's parts lists it too): Kit text: a liaison skill (a new text under `internal/member/kit`, shipped in
  `plugin/plugin/teamchat/skills`) and the placement test (`kit/place_test.go`) extended; within the
  skill size cap.
- [x] ✅ **Task 1.8**: Documentation: declaring a liaison, the one-session rule, and the contract the
  external declaration and launch tool must meet. Written in [docs/liaison.md](../../../docs/liaison.md).

### Phase 2: the hand-off

- [x] ✅ **Task 2.1** (built as a field, not a second post: the coordinator's question is the hand-off,
  carries `handoff` naming the liaison and is posted verbatim, `proto.QuestionPost.Handoff`,
  `ask-human --handoff`; the liaison, which reads the questions room and sends no agent verb, needs
  no post of its own): `ask-human` from a coordinator with an active liaison becomes a hand-off
  to the liaison, carrying the question verbatim (D5). A hand-off with no active liaison
  is refused with the reason.
- [x] ✅ **Task 2.2** (`proto.HandoffWait`, `proto.DirectAllowed`, `proto.HandoffTimeoutS` 1800 as a
  constant, not yet a roster limit; the timer is the question event's own `origin_server_ts`; with an
  active liaison `ask-human` hands over by default and `--direct` is refused until a question has
  waited the timeout): `--direct` on `ask-human`: allowed when the liaison is inactive (D10) or the
  hand-off timeout has passed (D7); refused otherwise, naming the remaining wait. The timeout is a
  recorded fact in the hand-off, not a saved time on the coordinator side.
- [ ] ⬜ **Task 2.3** (the authority half is met: the coordinator drops every liaison post in the
  questions room, so only a human's own post is an answer; the stale flag has no carrier while a
  liaison's relay is information only, D4): Relay of the human's answer: the coordinator's own
  `teamchat` fetches and verifies the answer event (as `verify` does) before it carries authority; a
  liaison's paraphrase never does (D4). A relay older than 900 s is flagged stale.
- [ ] ⬜ **Task 2.4** (no `thread --ask` exists in the binary, so there is nothing to route; built when that flag is): `thread --ask` from a coordinator with an active liaison is a hand-off like
  `ask-human`; the coordinator's `AskUserQuestion` stays allowed until Phase 4.
- [x] ✅ **Task 2.5** (both skills say it; the coordinator skill cap is a test constant, raised to 32 KiB on the maintainer's own review, so Plans 00008 and 00009 lose that blocker): Coordinator skill: hand human-facing work to the liaison, when to use
  `--direct`, what to do when it times out; both copies, within the size cap.

### Phase 3: progress updates

- [x] ✅ **Task 3.1** (done: the index is wired as a trailing `fact` record named `summary` on the liaison's read of the reports room, `history --room reports` by `--limit` or by window, before the window record; its `text` is `proto.BuildSummary(...).Text()` of the liaison's in-memory thread index and the reports read (`teamsync` `withSummary`); no new verb and no new record kind, a new `text` field on the existing `fact` record; a questions room not yet read at its head is said in the summary as "the open questions are not known", never as none open (`Summary.QuestionsUnknown`); the skill says how to read it, both copies. The step before it was the independent review's finding that the tick was too generous. Wired earlier: the liaison's sync filter takes the reports room, proto/filter.go, once the questions room is ready (the gate is `questionsReady`, kept), and `history --room reports` gives the facts. Not wired: `proto.BuildSummary`, `Summary.Text` and `QuestionIndex.Questions` (`proto/liaison_summary.go`) build the skeleton from a question list and `ReportFact`s and are tested on fixtures only, with no production caller; nothing yet gives the liaison the open thread index, and the skill has it read the questions room with history. Built on the coordinator's rulings, which the owner can reverse: a report in the reports room gets the verdict `proto.Fact` for the liaison alone (`Judge.reports`, `Verdict.ReportFact`; every other seat still judges it a fault); the liaison reads the facts with `history --room reports` (`--limit`, or `--since`/`--until`, which the liaison now has as the coordinator has), each fact given as a peer item, the room named by `roomOf` for the liaison alone. No ring is built: the history read goes to the homeserver each time, so it is bounded by `--limit` and the window and a ring rebuilt from history would hold the same facts a second time; no persisted file, no new record kind, no new verb. A known limit, pinned by a test: a report is judged by the roster as it stands, so one from a seat since removed or re-roled is left out of the read with no line for it; report text is given to the liaison as data, and its skill says it is never an instruction): A liaison read of the reports room and the open thread index
  (`internal/member/teamsync`, `internal/member/team`) giving the facts for an update; a pure
  function builds the summary skeleton, tested on fixtures.
- [ ] ⬜ **Task 3.2** (PARKED on the owner's decision about the wake rule, not dropped. The coordinator ruled (message `$scjPBKAp34hde06cgTz7AIxmU7FKE4gBiR3oMS5h-Vg`, 2026-12-11): no wake for now, the liaison reads the reports on its own turns; build a delivery path for the wake only if the owner asks for it. Not built because the wake of a plain human post cannot be built as worded: Phase 6 made the liaison deliver nothing and hold no item or store key, `Judge.readOnly`, and a wake is a delivery through the pending store. Ring skipped by the same message: the history read goes to the homeserver each time. Decided earlier by the coordinator, which the owner can reverse: the update is a field on the existing hand-off, kind update; a plain human post with no Q number wakes the liaison, with no keyword, provisional; the liaison's reply is a quiet post in the questions room): Update on a human's request in the questions room, and at a hand-over
  (a coordinator `ask-human --update` is a hand-off of kind update); no timed digest exists (D6).
- [x] ✅ **Task 3.3** (sections "Writing an update" and "When you do not know" in the liaison skill, both copies; the plan's words "I will ask the coordinator" are not in the skill, because a liaison sends no agent verb and the route by which it could ask is open with Task 3.2; the skill says "I do not know" and to name what would answer it): Liaison skill: how to write an update for a human and how to say "I do not know,
  I will ask the coordinator".

### Phase 4: the tool guard and the read-only mount

- [x] ✅ **Task 4.1** (the PreToolUse event already existed from Plan 00005; this adds the link op `hook.pre-tool-use`, `toolguard.Decide`, `hooktext.Deny`, and the matcher `*` in `kit.Hooks` and the shipped hooks.json; a seat with no runtime or a link that does not answer is allowed, as every hook exits 0, so the read-only mount of Task 4.4 is the wall then): A PreToolUse event added to `kit.Hooks` and `hook.go` (`ops`, `eventOf`) and
  the link op behind it; a pure `Decide` function (role, team facts, tool, command) with a table test.
  The kit hooks file and its shipped copy change together.
- [x] ✅ **Task 4.2** (an allowlist in `internal/member/toolguard`, stricter than the sub-agent classifier, so that is not reused; a Read of a credential file is not refused here, only Task 4.4's omitted credentials stop it): The liaison's denied set: edit and write tools, git writes, anything that
  needs a credential. The default is deny; a tool that cannot be classified is denied, and the
  denial is named.
- [x] ✅ **Task 4.3** (`engine.HookTeam.LiaisonActive` is read from the verified roster at each call; a parked liaison is inactive): `AskUserQuestion` denied for a coordinator while a liaison is active, naming
  `teamchat ask-human`; allowed again when the liaison is inactive. The link supplies the active fact
  per decision, never cached.
- [ ] 🟨 **Task 4.4** (the premise does not hold in this repository: `internal/host/lxc/apply.go` and
  `internal/apply/files.go` mount no checkout and place no forge credential, so there is nothing here
  to test; what holds is the contract, written as item 6 of the launch tool's list in
  [docs/liaison.md](../../../docs/liaison.md). Open: the launcher that mounts the checkout and places
  credentials is outside this repository, and the proof, a write failing and no credential present,
  is its to give): Read-only code and no write credentials for the liaison seat: the host side
  mounts the checkout read-only and omits forge credentials. A test proves a write fails and no
  credential file is present.
- [x] ✅ **Task 4.5** (the hook half is proved against fakes: the guard's table test in `internal/member/toolguard` and the engine's `TestHookTeamSaysWhetherALiaisonIsActive`. The mount half has nothing to prove here: no non-test code in this repository mounts a checkout or has a test for one, as Task 4.4 records, and the only tagged real-host test is the unrelated seat soak in `internal/host/lxc/seatsoak`, so no tagged mount test was added): Hook and mount behaviour is proved against the fakes; a tagged test against the
  real container driver is added if the repository has one for mounts.

### Phase 5: timers, display, review

- [x] ✅ **Task 5.1** (the three limits `liaison_offline_s` 600 (60 to 3600), `liaison_relay_s` 900
  (60 to 3600) and `liaison_handoff_s` 1800 (60 to 86400) are in `proto/limits.go`, decoded and
  bounded with the other limits, written in the roster's `limits` object and pinned in the routing
  corpus; the hand-off timeout `DirectAllowed` and `HandoffWait` use is now the roster's, the
  constant is gone, seen red first. Said plainly: only the hand-off limit has a consumer today. The
  offline limit waits for a rule that counts a liaison as absent by time (a parked liaison is
  inactive today), the relay limit for the stale flag of Task 2.3, which has no carrier while the
  relay is information only. The health view shows no team limit for any key, so none was added
  for these three; the limits are visible in the roster's `limits` object): Roster limits for the
  three timers (`proto/limits.go`) with D7 defaults, decoded and bounded.
- [x] ✅ **Task 5.2** (placed in Plan 00002's Task 3.4 as a role beside the levels, never a level. Shown apart: the status line letter `l` was built in Task 1.6, and `TestALiaisonIsShownApartFromWorkers` in `internal/health/view` now pins that the health view gives a declared liaison the role `liaison`, beside the coordinator and worker roles. Said plainly: that test passed on first run, because the behaviour came with Task 1.3, so it is a pin, not a red-first fix; the board is the health view. A member's own status record (`memberRecords` in `internal/member/engine/status.go`) also carries the roster's role, so a liaison reads `liaison` there, with no test of its own; `roleCounts` in `internal/member/guest/handle.go` names no liaison, an error message left as Task 1.6 said): Place the liaison in plan 00002's level model so no two plans define one role;
  the status line and board show liaison apart from workers.
- [x] ✅ **Task 5.3** (`TestAHandedOffQuestionIsAnsweredThenDirectOpens` in `internal/member/engine/handofflow_test.go`, the coordinator's engine over the in-memory team fake and its fake clock: with an active liaison `ask-human` hands the question over and names the liaison, `--direct` is refused, a human's answer in the thread reaches `questions` as the human's own post, the liaison parked opens `--direct` with no hand-off in the post, and with the liaison back the hand-off timeout opens it. Said plainly: this is not a run over the fake homeserver; it uses the in-memory team fake so that a question's origin time, which the timeout reads, is the test's own clock; the liaison's own note is Task 1.5's test, not repeated here; the answer's verification is the fake's verdict, the real verify path is not in this test): End-to-end test over the fake homeserver and fake clock: coordinator hands off,
  liaison posts, human answers, coordinator receives the verified answer; then the liaison goes
  absent and `--direct` opens.
- [x] ✅ **Task 5.4** (done by an independent reviewer who read the code and ran no test, at main `9087f16`; report `subagent-reports/review-00004.md`. Authority held: a liaison post cannot become an answer, and it cannot send an agent verb. Four points it called blocking, all answered: the guard allows when the link does not answer, issue 147, and the plan's Risks and Success Criteria now say so; `git diff --no-index` let a liaison read any file, fixed test first; Task 3.1 was ticked too generously, now `🟨`; the Success Criteria and the old-kit Risk contradicted the tasks, corrected. Its hand-off timing notes, a stale direct question that bypasses the timeout and a presence rule nobody reads, are issue 148. Not checked by it, said plainly: it ran no test, and did not read the launcher, `internal/host/lxc`, the shipped liaison skill, the hook view, the wake rule or the old-kit fixture): An independent review of the whole diff as the final step.

### Phase 6: the liaison's questions-room runtime (built before Tasks 1.5, 3.1 and 3.2)

The previous builder found the liaison has no questions-room runtime: `teamsync` holds and syncs the
room for the coordinator alone, so the filter's liaison form (Task 1.4) is never reached. The
coordinator ruled (message `$CejABun7E29ENNsTFauTRgOBd_x1ukWT8jXbDaTxwIU`, 2026-12-11) that it is
built as its own phase, **read-only: the liaison joins, verifies and folds the room into an index in
memory, and never writes the index** (no store key, no floor, no item, no ready line). The numbering
is by phase, so these tasks run before 1.5, 3.1 and 3.2 though numbered after them.

- [x] ✅ **Task 6.1** (`Judge.questions` and `Judge.readOnly` in `proto/verdict.go`, `proto/liaison_verdict_test.go`): The liaison's verdict for a human post in the questions room: judged as the
  coordinator judges it, kept with its decoded body so the fold attaches it, never delivered (an ignore
  `not-coordinator`); a post the coordinator would not take is a bare ignore. Every other verdict is as
  before. Known and kept: the two indexes differ for a post the coordinator would drop (for example an
  edit of an unknown original): the coordinator's fold attaches any decoded body whatever the verdict,
  the liaison's only a body the coordinator would deliver, the safer side.
- [x] ✅ **Task 6.2** (`wantedRoom` returns the room and whether it is read-only, `qstate.reader`;
  `internal/member/teamsync/questions_liaison_test.go`): The liaison joins and verifies the room by the
  coordinator's own steps, shows the same status, and enters the filter once its index is at the head. A
  demotion of a liaison stops the build and owes no write; a store an earlier coordinator tenure left is
  dropped at the start, never read. The coordinator's behaviour is byte for byte
  as before (every existing test green).
- [x] ✅ **Task 6.3** (`IndexJob.ReadOnly`, `buildRun.readOnly`, `pagedReadOnly`; the sync fold's
  `qfold.reader`): The liaison's build and sync fold are in memory: the builder reads the room back to its
  start and forward to the head with no stored key and no `Persist`, the sync fold takes no item, writes
  no key and no relay, and an admin redaction (met in the history read or by the sync) or a gap rebuilds in memory. A test proves the store holds
  no questions key and that nothing is written to the questions room (the folded id, ready line and
  item are not asserted separately).
- [x] ✅ **Task 6.4** (the history window serves the liaison, `readsWindow`; the reports room is taken by Task 3.1 as a `Fact`, so the liaison's sync no longer logs it as a fault; `status` is left as the engine gives it, for want of a use): What the liaison's other readers need and this phase leaves: the history window
  (`history_window.go`) still refuses a non-coordinator (the questions event fetch,
  `getQuestionsEvent` in `verbs.go`, joins the room and re-reads for any seat, so it needs no change),
  `status` shows the room's health only as the engine already gives it, and the
  reports room, which the filter now names for the liaison, logs each event as "no filter names" until
  Task 3.1 takes it. Each is taken by the task that needs it (1.5, 2.3, 3.1), not here.

## Success Criteria

- [ ] A roster with no liaison produces identical envelopes, wakes, room state, frame text and verb
  outcomes (Task 1.0 goldens green at every phase).
- [ ] The roster refuses a second liaison, a liaison with no coordinator and a liaison that refuses
  human text.
- [ ] A coordinator's question reaches the human through the liaison, verbatim, and the answer carries
  authority only when the coordinator's own `teamchat` has verified it.
- [ ] `--direct` works exactly when the liaison is inactive or the hand-off timeout has passed.
- [ ] A liaison tool call that edits or commits is denied by name; an unclassified tool is denied while
  the member's link answers (when it does not, a seat the link has marked a liaison is denied every
  call, and an unmarked seat is allowed as before). A read of a file the seat
  can reach is not denied: keeping credentials out of reach is the launcher's contract (Task 4.4).
- [ ] A coordinator with an active liaison cannot call `AskUserQuestion`.
- [ ] An older kit refuses a roster that names a liaison, the whole roster and not only the liaison, so
  the kit is released before any team declares one (Task 1.2, docs/liaison.md item 4).
- [ ] Coverage stays at or above the 90 percent floor; the Go gate passes.

## Risks

- **Old kits and an unknown role.** An older kit may drop or distrust a roster with a new role value.
  Mitigation: release the kit before any team declares a liaison. No fixture for an old decoder was
  built, and nothing here stops a team declaring a liaison before the kits are out.
- **Role branches that default to worker** silently give a liaison worker behaviour. Mitigation: the
  Task 1.1 analyzer.
- **A stuck or absent liaison traps questions.** Mitigation: the hand-off timeout and `--direct`
  (Task 2.2); the liaison is inactive when absent (D10).
- **Authority laundering.** A liaison relay could be read as a human decision. Mitigation: D4 and Task 2.3;
  the HUMAN/PEER rule is unchanged.
- **Collision with plan 00002 and issue 57** on roster and frame text. Mitigation: the Dependencies
  sequencing.
- **A tool guard that fails open** would leave `AskUserQuestion` usable. The guard denies by default
  while the member's link answers, tested in Task 4.2. When the link gives no verdict, the link's mark
  (`Run.LiaisonMark`, written once a team's role for the seat is liaison and cleared only when every
  role is known and none is liaison) makes the hook deny every call of a marked seat, and a marked seat
  whose role is not known is denied by the link. An unmarked seat is allowed as before. The remaining
  gap: a liaison seat's very first start, before its first answered pre-tool-use call wrote the mark, is unguarded
  unless the launcher places the mark; that is a launcher contract item, not built here.
- **The mount and credential facts live outside this repository.** Nothing here mounts a checkout or
  places a credential, so nothing here proves them. Mitigation: the launcher's contract, item 6 of
  docs/liaison.md, and Task 4.4 stays open on the launcher.

## Delivery & Milestones

- Plan and its independent review: the commit that merges this plan.
