# Plan 00002: seat levels and coordinator failover

**Status**: In Progress (designed against this repository's code; OQ1 and OQ7 are answered yes; Phase 1 waits for the extraction to finish, by the owner's direction)
**Created**: 2026-12-08
**Owner**: dev
**Priority**: Medium

## Overview

A team has one coordinator. When the machine that seat runs on is off, the seats on other machines
have nobody to report to and nobody answers the humans' questions room. Issue
[18](https://github.com/LongTermSupport/lts-agentic-teamchat/issues/18) asks for levelled seat roles
(L1 worker or devops, L2 per-machine coordinator, L3 controller) with two-tier failover.

This plan builds that in steps. Step one is small and useful alone: **one declared standby** that acts
as a worker while the primary coordinator is present, becomes the roster's coordinator when the
primary has been absent, and hands back when the primary has been present again. Levels (more than
one standby, a lead per site) come after, once step one has run in use. [DESIGN.md](DESIGN.md) holds
the model, the options with reasons, the failure modes and the tests.

An earlier design for this work, written in the repository this code came from, was read as
background only. Every claim it made about code was checked again here; DESIGN.md section 2 records
the verdicts. The earlier text is not carried into this repository.

## The model

- A team declares its `coordinator` (the primary) and one `standbys` entry, both approved by the owner.
- The roster names exactly one coordinator at every moment. The host health tick, the only process
  that may write the roster, switches the role: to the standby when the primary has been absent, back
  when the primary has stayed present. No seat promotes itself.
- Absence is a run of consecutive presence readings, never one reading and never a saved time.
- No new role value or notice event goes on the wire; one optional roster key says who is primary,
  who stands in, and whether a hand-back is pending. Old kits keep working.

## Goals

- A team keeps a coordinator while either of two approved seats is present.
- The roster never names two coordinators.
- A human post made to a coordinator that had vanished is delivered to the seat that takes over.
- Every switch shows in the main room and in the questions room's topic.
- A team that declares no standby behaves exactly as today.

## Non-Goals

- A team whose homeserver is on the machine that goes away: with no bus there is nothing to coordinate over.
- A coordinator whose link is up but whose session is stuck (a later probe, Task 2.4).
- Renaming `coordinator` on the wire.
- The declaration writer and approval tool for hot edits, and the launcher: they are outside this repository.
- Roles other than coordinator and worker (issues [91](https://github.com/LongTermSupport/lts-agentic-teamchat/issues/91) and [92](https://github.com/LongTermSupport/lts-agentic-teamchat/issues/92)) beyond placing them in the level model (Task 3.4).

## Dependencies

- Owner answers to OQ1 and OQ7 (Task 0.1), and later OQ3 (Task 3.1).
- Issue [57](https://github.com/LongTermSupport/lts-agentic-teamchat/issues/57) edits the same frame texts (`internal/member/hooktext`, `proto/membership.go`): sequence the two so only one edits them at a time.
- Issue [23](https://github.com/LongTermSupport/lts-agentic-teamchat/issues/23) (coordinator model floor): the standby's launch is held to it once it exists.
- The external tool that writes declarations and launches seats must learn the `standbys` field and the `standby` duty. This plan names the contract; it cannot build that side.

## Tasks

### Phase 0: decisions and facts

- [x] ✅ **Task 0.1**: Answered by the owner, option 1 for both ("1", relayed and verified by the team's coordinator): yes to OQ1 and yes to OQ7, with the owner told of each switch. The owner also said to finish the extraction before adding features like this, so Phase 1 does not start until the extraction is done. The questions were: OQ1 (a switch with no human present: approving the standby is the word for every switch between the two approved seats) and OQ7 (may the online indicator decide a takeover, which reverses the display-only wording in `member/cli/statusnotes.go`). OQ2, OQ4, OQ5, OQ6, OQ8 and OQ9 have recommended answers in DESIGN.md section 4 and stay the owner's to overrule.
- [ ] ⬜ **Task 0.2**: Prove the facts DESIGN.md section 2 marks unproven: the real homeserver's presence ageing and what a kill leaves (a tagged test against the real server), whether any request other than a sync marks a member online, that a member can set only its own presence, and that a homeserver restart is visible to the tick.
- [ ] ⬜ **Task 0.3**: Settle where a "team is resting" fact lives (wind-down has no host-side state today); OQ5 depends on it.

### Phase 1: one standby

Each task: test first, seen failing, then the code. No Go toolchain is needed to write the plan; the tasks need CI or a toolchain.

- [x] ✅ **Task 1.1** (built in `declare/standbys.go` with the wiring in `declare.go`, `gate.go` and `input.go`, test first in `declare/standbys_test.go`: `standbys` is none or one agent handle, never a host member, never the coordinator, never the liaison, and only for a team that declares a coordinator; gated as an ordered value, so a changed standby is one difference; optional in an old approval file, which then approves none; carried in `team.json`, the input and `approved.json`, and written only when set. A team served elsewhere takes none. Of the rows of DESIGN.md section 3, the two a declaration alone decides are built: the stand-in becoming the declared coordinator consumes its entry, and a coordinator changed to a third seat leaves it. The refusal of removing an acting stand-in needs the fact that one is acting, which only the host tick holds, so it is Task 1.5's; nothing reads `standbys` yet, as role derivation takes it in Task 1.4): Declaration field `standbys` (`declare`): one entry, held to every rule a coordinator passes; gated as an ordered value, optional in an old approval file so an old approval approves no standby; the edit table of DESIGN.md section 3.
- [x] ✅ **Task 1.2** (built in the new package `internal/failover`, table test first in `decide_test.go`: `Decide(Facts, State, Reading)` returns a `Decision` and the state to save, changes none of its inputs, and reads no clock, file or network. Each row of the state table of DESIGN.md section 1 and each failure row of section 6 is a case: takeover, no takeover at 9 readings, a parked or lost seat absent at once and never a target, an old-kit standby not promoted, an unknown reading or a break (a gap of more than 3 tick periods, a restart) ending runs, both absent, the returning marker set and withdrawn, the hand-back after 10 readings and after 60 while damped, a stand-in absent handing back at once, a third seat acting, a recorded switch finished with no new reading, and a target gone ineligible giving way to the primary. The numbers are constants in `types.go`. The damper's window length is not in DESIGN.md, which fixes only its 2 hand-backs and 60 readings; it is 360 ticks here, the plan's choice and the owner's to overrule. Nothing calls `Decide` yet; the tick that does is Task 1.5): The switch decision as one pure function (declaration, roster facts, saved runs, one reading), its table test written first.
- [x] ✅ **Task 1.3** (fake side built, test first in `internal/matrix/fakehs/presenceage_test.go`: `Options` gained `PresenceIdle` and `PresenceOffline`, and a read of an account's presence, by the route or by `Server.Presence`, ages it on the fake clock: online turns unavailable once the idle time has passed since its last sync or presence write, and offline once the offline time has passed after that; an unavailable one turns offline once the offline time has passed; an offline one stays; each account ages on its own activity; with neither timer set a presence stays as last set, as before. How the real server orders its two timers is Task 0.2's to prove, so the fake's order is a stated assumption until then): The fake homeserver ages presence on the fake clock; the tagged test of Task 0.2 proves the real server does the same.
- [x] ✅ **Task 1.4** (detector first: the analyzer `project_acting_coordinator_write` in `qa/rules/actingcoordinator.go`, fixtures under `qa/rules/testdata/src/fix/internal/{apply,restore,actingbad}`, forbids writing the roster file's `Coordinator` or `CoordinatorWanted` anywhere but `internal/apply`'s `run.assignActing`, its `DecodeRosterFile` and the whole of `internal/restore`, which copies a record from a backup. Its sweep of the repository was red on the four writes in the old `roles`, which is replaced by `assignActing` and is green after; the rule is in `rules.All()`, so the gate blocks on it. `assignActing` keeps a declared standby that already acts while it is a member (`actingTarget`) and otherwise converges to the declared coordinator as before, so a caller with no reading, an apply or a member change, finishes what is recorded and never starts or ends a stand-in's time; the tests are `internal/apply/standin_test.go`. The three sites that ask `roles.ForDuty` with the roster's acting seat were already one assigner of the role and read the roster, so they are unchanged. Recording a switch with its target before any write is the tick's act and so is Task 1.5's: nothing in this repository starts a switch yet. The sweep also found two functions of the link's hooks missing from the start-path scope table that its test demands; both are now in scope): Role convergence (`internal/apply` `roles`) is replaced, not wrapped, so one function assigns roles. A detector for "a role assigned from the declaration in two places" lands first (Defence Before Fix).
- [x] ✅ **Task 1.5** (the decision half, built test first: the view child carries the seats' presence and the standby facts as optional keys of its wire format, `internal/health/view/view.go` and `internal/admin/answerops.go`; the tick's runs file `internal/failover/store.go` at `paths.FailoverFile`, removed with the team; `internal/health/failover.go` reads the two seats, breaks the runs on a new boot, a restarted homeserver or a gap of more than three tick periods, and hands the decision to the `Failover` seam under the team lock; a failed view, a recorded restore, a busy lock or an unreadable runs file decides nothing, a failed switch is a status problem and is decided again at the next tick). The seam is passed by nothing in the host yet, so the decision stays switched off; the facts it does not yet read are the recorded switch and the returning marker, which Tasks 1.5a and 1.7 bring.
- [x] ✅ **Task 1.5a** (built test first: `apply.RunSwitch` in `internal/apply/switch.go` records the switch in the roster's `Pending` record before any write and finishes it through `assignActing`, a later run finishing a recorded one with no new reading and pointing it at the target the decision now names; the child serves `failover.switch` and `admin.ChildFailover` is the tick's seam over it, `internal/admin/switch.go`; the view carries the recorded switch in the standby facts to `Facts.Pending`; the host passes the seam only while `TEAMCHAT_FAILOVER=1` is set in the admin binary's environment, `internal/admin/wire/failover.go`, off when unset. The tick's team lock stays unguarded (HB3: the tick keeps reporting during a restore); the failover step asks `Config.FailoverGuard` under that held lock before it acts, and the host gives it `restore.Guard`, `carry.Guard` and `carry.DrillImportGuard` joined, so a restore, a carry, a drill import or a seal makes no switch and a guard that cannot tell is the same): The seam's writer: a switch is recorded with its target in the roster's `Pending` record before any write, so a later run finishes it with no new reading, under the team lock that respects the restore guard, through `assignActing`; the view carries the recorded switch to the decision; crash points tested; then the host passes the seam, behind its switch.
- [x] ✅ **Task 1.6** (built test first: the optional `failover` roster key in `proto/roster.go`, `Roster.Failover` with the primary, the standbys in order and the returning marker, decoded strictly, validated against the members, written by `Encode` only when set, with the frozen fixture `proto/testdata/roster-failover.json` and a test that a roster read without the key is an ordinary team; `apply.DeriveRoster` names the declared coordinator and the declared standbys that are members reading human text, so the key is rewritten with every roster and survives a restore, a carry and a backup, which keep the declaration and the roster file from which it is derived)
- [x] ✅ **Task 1.6a** (built test first: a standby with no fresh kit announce is not promoted. `proto/kitannounce.go` defines the quiet meta event `teamchat.kit_announce`, taken from a coordinator or a worker alone, and `KitAnnouncePeriod` (10 minutes) and `KitAnnounceFresh` (three periods); `internal/member/teamsync/announce.go` posts one when a link starts and again each period; `internal/health/view/announce.go` gives the declared seats with an announce no older than the bound by the homeserver's timestamp, carried as `announced` on the child's wire; `internal/health/failover.go` sets `Seat.OldKit` for the standby from it. The kit level stays 1, so no frozen fixture changes. The window in which a stale announce is believed is the 30-minute bound, then it fails closed; it is in the security review's scope for the reviewer to judge. A binding to the seat's device is not built: a seat logs in on one fixed device, so a restart is not a new device and nothing in the view tells a run from the one before it.)
- [x] ✅ **Task 1.7** (built test first: `proto.QuestionIndex.UnansweredPosts` names the human posts no agent answered, each question's oldest `MaxUnanswered` and the posts attached to none, and counts the newer ones the index holds no id for; a seat promoted to the questions room on a roster that `DeclaresStandby` owes them, and when its index is built at the head `resumeUnanswered` in `internal/member/teamsync/builder.go` fetches each, judges it as a replay and takes it as an item, the judge ignoring a post the member already holds or delivered; a post gone from the room and the posts beyond the named ones are said in the log with the verb that lists them. A team that declares no standby keeps the rule that a joiner is given the posts after its join. The role line and the questions-room ready line say such posts "may not have been delivered", true on every team)
- [ ] ⬜ **Task 1.8**: Notices and lines to a session, in three builds, each landed on its own (DESIGN.md section 6 describes the sender line and the fence; the wording of the role notices is this task's to write, from the facts of sections 1 and 3); every "no coordinator" wording passes `qa/rules/coordinatorabsence.go`, so a clause is written in a case of `proto.ClaimCoordinator` and an absence is never told from a record not verified current:
  - [x] ✅ **Task 1.8a** (built test first, each layer seen red on behaviour: `proto.MembershipTeam` gained `StandingFor`, `Returning` and `Was`, and `roleLine` writes the standing-in line, the primary-returning line, "your time standing in is over" and "you no longer lead", refusing a bad `standing` or `was` slot by name, in `proto/membership.go`; `readFacts` in `internal/member/teamsync/facts.go` sets `StandingFor` and `Returning` from the roster only for a seat that leads, is not the declared primary and is a declared standby, and `team.Health` carries them to `engine.TeamRole` and `HookTeam`; `state.Told` gained the optional `standing` map, omitted when empty and validated to a coordinator team and a handle, in `member/state/session.go`; `tellTeam` in `internal/member/link/membership.go` tells a change of standing as a role line once and records it. A team that declares no standby is told nothing new, since no seat stands in. The session frame names none of it yet, so the first notice after a frame carries a stand-in's line; the frame line is Task 1.9): The role notices: a seat that stands in is told it is standing in for the declared primary, the stand-in is told when the primary is returning (the roster's returning marker) and when the stand-in time is withdrawn, and a former coordinator is told it no longer leads. The facts reach the notice from the roster's `failover` key through the team's health and the told state; the told state is decoded strictly and its frozen sample is the literal in `member/state/session_test.go`, so a new key is optional and omitted when empty, and a test shows a told state without it still decodes. The lines are `proto.MembershipTeam` variants beside `roleLine`.
  - [x] ✅ **Task 1.8b** (built test first: `proto.ReceiptLine` gained `Demoted`, which writes ", you are no longer the coordinator" inside the parentheses of a `bounced (role)` row and is refused on any other state or reason; `deliver.Facts.Demoted` carries it onto the `role` rows, and `deliverloop.go` in the engine sets it from the seat's current role being a worker. A worker's own composer refuses a coordinator-only verb, so a `role` bounce to a seat that now reads as a worker came from a roster that was stale when it sent. A seat that still coordinates is not told, and a ping already sent is not re-addressed): A sender whose coordinator-only message is dropped because it was demoted is told "you are no longer the coordinator", one line, one test; a ping already sent is not re-addressed.
  - [x] ✅ **Task 1.8c** (built test first, each layer seen red on behaviour, and the fence's own guard mutated to never fence and seen red: `proto.FenceAfter` is 3 minutes in `proto/fence.go`, and a test in `internal/failover` holds three times it inside the shortest takeover, `AbsentAfter - 1` health ticks of a minute; `team.Health` gained `StandbyDeclared`, set at each verification from the roster, and `Fenced`, which `fenceIfDue` in `internal/member/teamsync/teamsync.go` raises from `backoff` once a failure streak is `FenceAfter` old for a verified coordinator on a team that declares a standby, and `recovered` ends when a sync answer is handled; `TeamRole` and `HookTeam` carry it; `state.Told` gained the optional `fenced` map of true entries for coordinator teams; `tellTeam` in `internal/member/link/membership.go` tells `proto.FenceLost` once, and `proto.FenceBack` once when it ends, on a role line that says who leads, the worker's line carrying the coordinator clause as `ClaimCoordinator` decides it. A worker is never fenced. It narrows the window and cannot close it): The fence: a link whose sync has failed longer than a bound well inside the shortest takeover time tells its session it has lost the team's bus, that a standby is declared and that it is to treat itself as not the coordinator until the roster is verified again, and says who leads when sync returns. It is an instruction, not a lock; the bound is a named constant checked against the takeover time by a test.
- [x] ✅ **Task 1.9** (built test first, each layer seen red on behaviour: `duty.Standby` is derived from `standbys` in `declare.Team.DutyOf` and refused if declared, and it is a worker on the wire in `internal/roles`; the add, desired and status validators list it; `proto.questionsSpec` names a stand-in and its primary in the topic; the status line draws a standby `(s)`, the stand-in `(c) (standing in)` and the replaced primary `(w) (away)` in `internal/member/statusline/segment.go`; `hooktext.FrameTeam.StandingFor` makes the stand-in's own frame say "coordinator: S, standing in for P", carried from the hook view by `link.frameTeams`. A worker's frame line is unchanged: saying the coordinator is a stand-in needs a roster-wide fact for every seat, not built here): Duty `standby` (`duty`, desired state, keeper, status); the status line letters and marks; the session frame line; the questions room topic.
- [ ] ⬜ **Task 1.9b**: The worker's frame line says the coordinator is a stand-in ("coordinator: S, standing in for P"), not only the stand-in's own frame. It needs a roster-wide fact that reaches every seat's link (the roster's `Failover` already names the primary and the standbys), so it is its own task, not urgent; it edits the frame texts that issue 57 also edits, so it is sequenced with that issue.
- [ ] ⬜ **Task 1.10**: The tick reads the "team is resting" fact (Task 0.3) and acts as OQ5 is answered.
- [ ] ⬜ **Task 1.11**: The coordinator skill, both copies: the "standing in" section, the hand-back step, the reworded rule on a change of coordinator, the stand-in's limits; within the skill size cap.
- [ ] ⬜ **Task 1.12**: End-to-end test over the fake homeserver and fake clock (DESIGN.md section 5).
- [ ] ⬜ **Task 1.13**: Documentation for a team's owner: declaring a standby, putting the homeserver on the machine that stays up, what to expect; and the contract for the external declaration and launch tool.
- [ ] ⬜ **Task 1.14**: After Phase 1, the CI gap of issue 149: a whole-table test of the project rules runs whenever a file in its scope changes, or on every merge, so a stale table is reported on the change that made it. Task 1.4's change met it once: a table test over the link's start-path files was not run on a change to those files.

### Phase 2: a smoother takeover

- [ ] ⬜ **Task 2.1**: The standby's link follows the questions room and keeps the index while standing by.
- [ ] ⬜ **Task 2.2**: The acting coordinator may retitle any open question.
- [ ] ⬜ **Task 2.3**: A timeout on a ping to a coordinator that has since changed names the new coordinator.
- [ ] ⬜ **Task 2.4**: A stuck primary: decide from Phase 1 in use whether a probe the coordinator's link must answer is worth building.

### Phase 3: levels

- [ ] ⬜ **Task 3.1**: The owner answers OQ3 (one stand-in for the team, or one lead per machine).
- [ ] ⬜ **Task 3.2**: A standby order longer than one; the first present seat acts.
- [ ] ⬜ **Task 3.3**: Site leads, one per site, leading their site's workers as OQ3 is answered; "report to" told to each worker.
- [ ] ⬜ **Task 3.4** (the liaison of [Plan 00004](../00004-team-liaison-role/PLAN.md) is placed: it is a role beside the levels, not a level. It is never a standby or a site lead, never holds the coordinator role, and a failover or a lead's report-to never counts or addresses it; the roster's `liaison` role stays the one definition): Place the roles of issues 91 and 92 in the level model so no two plans define one role; settle OQ4 (role names) with them.
- [ ] ⬜ **Task 3.5**: Display of levels.

### Phase 4: review

- [ ] ⬜ **Task 4.1**: An independent review of the whole diff as the final step. Its scope names, for the reviewer to judge explicitly: the bounded window in which a stale kit announce is believed (`proto.KitAnnounceFresh`, 30 minutes, then the level is unknown and a switch is refused); the failover step's guard against a restore, a carry, a drill import and a seal; the recorded switch finished by any later run with no new reading; and that `TEAMCHAT_FAILOVER` ships off until the owner approves it.

## Success Criteria

- [ ] With the primary absent and the standby present, the roster names the standby as coordinator after the absent run, proved end to end on the fake clock.
- [ ] No test leaves the roster naming two coordinators.
- [ ] A human post made to the vanished primary is delivered to the stand-in at its promotion.
- [ ] A crash at any point of a switch is finished by the next run with no new reading.
- [ ] A team that declares no standby behaves exactly as today.
- [ ] A kit that predates the change still trusts a roster that carries the new key.

## Delivery & Milestones

- Plan and its independent review: the commit that merges this plan.
