# Plan 00003: team roles and minimum models

**Status**: In Progress (Phase 0 done apart from the real-session fixture; designed against this repository's code; every open decision takes its recommended default, flagged below)
**Created**: 2026-12-08
**Owner**: dev
**Priority**: Medium

## Overview

A team has two roles on the wire today, `coordinator` and `worker` (`proto/roster.go`: `RoleCoordinator`, `RoleWorker`, `RoleProbe`), and three duties in the declaration (`duty/duty.go`: `Coordinator`, `Worker`, `Host`). Issue [91](https://github.com/LongTermSupport/lts-agentic-teamchat/issues/91) asks for explicit roles with written contracts, two new roles, and a **minimum model and effort** per role enforced at assignment, at launch and at run time. The new roles are an **outside collaborator** (an agent from a repository outside the team, a colleague and not a teammate) and a **deployer** (a host session holding the owner's permissions, whose job is to deploy and to be the last sanity check before anything is deployed). A **reviewer** role rides along (D1).

An earlier design, written in the repository this code was extracted from, was read as background only. It was Python and shell and described launchers and a pane this repository does not hold; nothing in it is carried over except the questions it posed. Every claim about code below was checked against this repository.

The work is built in slices that each ship alone. Phase 1 is the model ladder and the per-team policy with no behaviour change. Phase 2 enforces floors at assignment and launch. Phase 3 enforces at run time. Phase 4 adds the roles and their communication gates on the wire. Phase 5 is the deployer's gate. Rooms for channels and the management room are Phase 6, and depend on how plans for the questions and reports rooms have landed.

## Goals

- A closed role set with a written contract each: coordinator, worker, reviewer, outside collaborator, deployer.
- A model and effort ladder: one pure package that orders models, parses an observed model id, and answers "does this meet that floor"; an unknown id fails closed, by name.
- A floor per role, per team, declared and approved like the rest of the declaration; a team that declares none behaves exactly as today.
- Enforcement at assignment (a declaration that gives a role to a seat below the floor is refused), at launch (the keeper refuses, or pins `--model` and `--effort`), and at run time (an observed model below the floor demotes the seat, loudly).
- Communication gates: hub and spoke by default, the deployer locked harder, at send and at delivery, so a disallowed envelope never reaches a conversation.
- A deployer whose pre-deploy verdict is a Go command with a closed result.
- A team that sets no policy sees no change.

## Non-Goals

- Drawing a settings pane or any interface; this repository holds the declaration and the commands.
- A security boundary against a hostile session on the owner's account. This is a control against mistakes and silent fallbacks.
- Changing a running session's model from outside. Claude Code cannot be told to; a session below a new floor is relaunched.
- A protocol major bump. New keys and role values follow the upgrade-first rule: every decoder learns them before any writer writes them.
- The external tool that writes declarations and launches seats; this plan names the contract and cannot build that side.
- Standby and level roles, which are [plan 00002](../00002-seat-levels-and-coordinator-failover/PLAN.md); Task 4.1 places this plan's roles in that model so no two plans define one role.

## Decisions (owner may change; each is the issue's recommended default)

Decided by the coordinator, which the owner can reverse: the host reads the keeper's `report.json`; `suspended` is a roster role value under Task 4.2; plan 00002 Tasks 1.4 and 1.5 come first.

| #       | Decision                                                                                                 | Default                                                                                                                                     | Reason                                                                       |
| ------- | -------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------- |
| D1      | Add a reviewer role now                                                                                  | Yes                                                                                                                                         | Every new role costs one fleet-wide decoder upgrade; one upgrade carries all |
| D2      | Does a higher family meet a floor whatever its version                                                   | Yes, family first, version only within a family                                                                                             | A newer family is not a downgrade                                            |
| D3      | Absolute deployer floor no team may go below                                                             | Yes, `sonnet` at medium; the smallest family never deploys; default stays `opus-5.5` at medium                                              | A hard bottom stops a team policy undoing the point                          |
| D4      | Default coordinator floor                                                                                | None at rollout                                                                                                                             | No existing coordinator is demoted by an upgrade                             |
| D5      | Deployers per team                                                                                       | Default 1, a team may allow up to 4                                                                                                         | One gate, one last check                                                     |
| D6      | Deployer only on a host session                                                                          | Yes                                                                                                                                         | A container member never runs deploys                                        |
| D7      | Deploy authority per deploy or standing                                                                  | Per deploy: a human's post naming the commit, verified in history                                                                           | Standing authority is silent authority                                       |
| D8      | Who may authorise a deploy                                                                               | An explicit `authorisers` list, required when the deployer is enabled                                                                       | No default human                                                             |
| D9      | May the deployer answer a human who addressed it                                                         | Yes, answers only; it starts messages to the coordinator alone                                                                              | Courtesy without a new channel                                               |
| D10     | Optional allowances: workers talk, reviewers talk, collaborators with workers, collaborators with humans | Offered, all off by default, none can name the deployer                                                                                     | Hub and spoke stays the default                                              |
| D11     | Existing teams: hub and spoke at first policy write                                                      | Yes, for every team                                                                                                                         | The safe default; one toggle opens it                                        |
| D12     | Collaborator: may send `review`, may start messages to humans                                            | `review` to the coordinator yes; to humans answers only unless the allowance is on                                                          | A colleague reports to the lead                                              |
| D13     | Restoring a demoted role                                                                                 | By hand, through the full assignment check                                                                                                  | Automatic restore hides a flapping model                                     |
| D14     | Maximum model enforced at run time                                                                       | No; enforced at launch and assignment, reported at run time                                                                                 | A cap is cost control, not safety                                            |
| D15     | Gate check with no QA record for the commit                                                              | The gate runs the QA                                                                                                                        | A missing record is not a pass                                               |
| D16     | A delivery-gate drop tells the sender                                                                    | No; logged and counted                                                                                                                      | The sender was already refused at send                                       |
| D17     | An effort the status line does not report                                                                | Fails the floor, closed                                                                                                                     | The launcher pins effort under a floor, so it is reported                    |
| D18     | Which process demotes at run time                                                                        | The host health tick (the one writer of the roster), never the session itself                                                               | One writer, as plan 00002 settles                                            |
| D20-D26 | Management room, room history visibility, terminal notes                                                 | Taken at Phase 6 only; defaults: the coordinator posts the terminal note itself as a labelled claim, never authority and never a human post | The owner asked for a record, not proof                                      |

D19 (collaborator confidentiality, private invite-only channel rooms enforced by the homeserver beside the send and delivery gate) was decided by the owner and is Phase 6.

## Dependencies

- Issue [18](https://github.com/LongTermSupport/lts-agentic-teamchat/issues/18) (plan 00002): the roster role convergence is replaced there, in `internal/apply` and the copy in `internal/health/view`. Sequence so one plan edits it at a time; Phase 4 here follows it.
- Issue [23](https://github.com/LongTermSupport/lts-agentic-teamchat/issues/23): the coordinator floor is Task 2.4 here and closes it.
- Issue [57](https://github.com/LongTermSupport/lts-agentic-teamchat/issues/57): the role frame edits `internal/member/hooktext` and `proto/membership.go`, which Phase 4 also edits.
- The external declaration and launch tool must learn the new declaration keys; Task 6.1 writes the contract.

## Tasks

Every task: the test file first, seen failing, then the code. Coverage floor 90 percent. A path named in a guard test calls `internal/pkgexists.Named` first.

### Phase 0: facts

- [x] ✅ **Task 0.1** (code facts recorded in the journal; the real status line input is a parked fixture for a session that has one): Settle what the member can observe. Read the status line input and the conversation record in `internal/member/statusline` and `internal/member/faketranscript`; record in the plan's journal whether the observed model id and effort are present in each, and how a fallback is shown. A tagged test against a real Claude session if one is available, otherwise a fixture the owner supplies is a parked item.
- [x] ✅ **Task 0.2**: Confirm how `internal/member/agent` `claude.Prepare` builds its argv and where `--model` and `--effort` can be appended, and which environment variables override them; the answer decides Task 2.2.
- [x] ✅ **Task 0.3** (`project_role_literal`, `qa/rules/roleliteral.go`; the sweep found no instance): Detector first (Defence Before Fix): a rule in `qa/rules` that no role string literal is compared outside the role package's table, so a role named in two places cannot drift. Red on a planted case, swept, blocking; then Phase 1.

### Phase 1: the ladder and the declared policy (no behaviour change)

- [x] ✅ **Task 1.1**: New package `modelladder` (built under `internal/`, so no other module imports it until the owner chooses to publish it). Test first: id grammar, families in order, versions within a family, effort levels in order, `Meets(observed, floor)` per D2, unknown id or family returns a named error never a pass. Fuzz the parser.
- [x] ✅ **Task 1.2** (built under `internal/roles` with the role set, whether a role is on the wire, host need and floors; the verbs a role may send are the matrix of Task 4.3 and are added there): New package `roles` holding the closed role set and each role's contract as data: the verbs it may send, to which classes, what it may do, its default floor (D3, D4) and absolute floor. Test first with a table over every role. `duty` maps onto it; `duty.All` and `proto.Role*` are checked equal to it by one test.
- [x] ✅ **Task 1.3** (`declare/policy.go`; `deployers` 0 to 4 with 0 meaning off, `authorisers` required above 0 and each one of the team's humans, `allow` a closed list of four): Declaration field `policy` in `declare` (`declare/declare.go`, `values.go`, `gate.go`): per-role floors, deployer count, authorisers, allowances; every rule checked at decode (floor not below the absolute floor, count at most 4, authorisers non-empty when the deployer is on). Optional in an old approval file, so an old approval approves no policy; gated as an ordered value like the duties. Table test first.
- [x] ✅ **Task 1.4** (`team policy --team T`, `internal/admin/teampolicy.go`, tab-separated lines; the golden is in its test): A read-only command in `teamchat-admin` that prints a team's effective policy and each seat's role against it (`internal/admin` verbs). No writes yet. Golden test for the output.
- [x] ✅ **Task 1.5** (`docs/team-policy.md`): Documentation for a team's owner: what a floor is, the default of none, the absolute deployer floor.

Ships: a release with the ladder, the policy declaration and the read-only view.

### Phase 2: enforcement at assignment and launch

- [x] ✅ **Task 2.1** (`roles.CheckAssign` and `roles.EffectiveFloor`; the declaration gained an optional per-seat `models` key, `declare/models.go`, and a seat below the floor of its role is refused where it is declared, naming the seat and the role; the apply path reads the checked declaration, so it needs no second check): Assignment check, one function `roles.CheckAssign(role, observedOrDeclared, policy)`; wired into the declaration apply path (`internal/apply`) so a declaration that names a seat below the floor is refused with the seat and role named. Test first with a fake apply world.
- [x] ✅ **Task 2.2** (`teamchat run --role --floor --floor-effort`, all optional; `internal/member/agent/floor.go`; ccy's half is [issue 158](https://github.com/LongTermSupport/lts-agentic-ccy/issues/158)): Launch check in the keeper (`internal/member/keeper`, `prepare.go`): the launch frame carries the seat's role and floor; `agent.claude.Prepare` appends `--model` and `--effort` when a floor exists, refuses a launch whose argument or environment would override them below the floor, and names the cause on stderr with the keeper's exit-code convention (`internal/member/exits`). Golden launch test beside `launch_golden_test.go`.
- [x] ✅ **Task 2.3**: The deployer's launch is refused unless the member is a host handle (`duty.HostHandle`) (D6). Built at the launch line: `--role deployer` is accepted only with `--kind host`, the kind that is the host type of handle.
- [x] ✅ **Task 2.4**: Coordinator floor and closing issue 23: with a coordinator floor declared, the coordinator's assignment and launch both use Task 2.1 and 2.2; the default stays none (D4). Both paths are role-generic, so no new code: the assignment is tested for the coordinator in `declare/models_test.go` and `internal/roles/roles_test.go`, the launch accepts `--role coordinator` in `member/cli/launch_test.go`. Issue 23 also asks for a notice to the team, which is Task 3.4, so it stays open until then.
- [x] ✅ **Task 2.5**: Session frame text states the role, its contract and its floor (`internal/member/hooktext`); every wording passes the existing `qa/rules` wording rules. The frame already states the role; the keeper now records a launch's floor in the run (`Run.Floor`, one line) and SessionStart states it (`hooktext.FloorLine`), or says the record does not read.

Ships: floors enforced for any team that declares one.

### Phase 3: enforcement at run time

- [x] ✅ **Task 3.1**: The status line input's model and effort are read in `internal/member/statusline` and written to a run file the keeper owns; fixtures for present, absent and fallback shapes. An absent effort under a floor fails the floor (D17). The input's `model.id` and `effort.level` are written to the run's `observed.json` (`state.Observed`), only on a change; the keeper's evaluation of it is Task 3.2.
- [x] ✅ **Task 3.2**: The keeper evaluates `ok`, `unverified` and `below` against the floor on each observation and writes the result beside the run state; fake clock and fake transcript, never a sleep. `modelladder.Judge` is the pure judgement; the keeper reads `observed.json` every 5 s of its clock while the session runs and writes `verdict.json` (`state.Verdict`) when it changes.
- [ ] ⬜ **Task 3.3**: Wire the result into the health tick (`internal/health`, the view in `internal/health/view`): `below` for a role marks the seat suspended in the roster through the one role writer (D18); a suspended seat's privileged sends are refused. Crash points tested: a half-written demotion is finished by the next run. NOT BUILT, blocked on plan 00002 Task 1.4 and 1.5 (the one role writer) and on a suspended wire value (Task 4.2); see the journal.
- [ ] ⬜ **Task 3.4**: Notices: the seat is told once, the team's main room is told, the status line shows the mark (`internal/member/statusline/segment.go`). Restore is by hand through Task 2.1 (D13). Part built: the status line notes a below verdict (`segment.go`). Left: the seat notice, the room notice and the suspended mark, which follow Task 3.3.
- [ ] ⬜ **Task 3.5**: The report carries the launch's floor. Root: the host cannot tell a launch with no floor from one whose keeper never judged, because the report does not carry the floor; a floor-holding seat that is never judged is never told and never demoted. What stops it coming back: the keeper writes a floor mark (or the report carries the floor), the host raises a problem line for a floor-holding seat with a floor and no verdict, and a test holds that a seat with no floor raises none. Owner-visible: it closes the third fail-open case, "never judged and not told".
- [ ] ⬜ **Task 3.6**: The demotion reads the roster's own role per handle. Root: the record's member role is the wire role of the seat (`roles.ForDuty`: coordinator, liaison or worker), so a suspended, reviewer, collaborator or deployer seat reads as a worker in the view. Today a suspended seat's verdict events are dropped by the view's quiet rule before the verdict map is built, so no re-mark happens; that is the one thing stopping it, and it is a rule of another file. A demotion must not rest on it alone: were it to take its roles from the record, a change to that rule would suspend an already suspended seat again each tick. What stops it coming back: the seat facts carry the roster's role for the demotion and for the verdict line alike, a test with a suspended seat holds that it is never marked again and a row holds that a suspended seat with a stale word raises no verdict line, and the record's role set is guarded over the projection's whole domain (`status/wireroles_test.go`). First task of unit 3c, before the demotion seam. Part built: the view carries the roster's own role per handle (`View.Roles`) and the verdict line reads it; left: the demotion's seat facts and its never-marked-again test, which come with the seam.
- [ ] ⬜ **Task 3.7**: One table of roles with both facts: accepted as a verdict sender, and holds a floor. Root: the view's accepted senders (`classify` accepts the coordinator and the worker only; the roster's `Sender` also classes the probe and the liaison) and `holdsAFloor` are two lists of the same fact. Today reviewer, collaborator and deployer hold a floor and are not sender classes, so a verdict of such a seat is dropped as quiet: a floor-holding role quiet today is never judged and never told, as with Task 3.5. They are not on the wire yet (Phase 4). What stops it coming back: the floor reads the contract's one table and the view's senders (the roster's `Sender`) are tied to it by a test, a test names the class of every role the roster accepts so a later role must choose, a tripwire holds that every floor-holding role is either accepted by `classify` or in one named set "not on the wire yet" and that no role in that set is a sender class, and Phase 4's roles task says the tripwire goes green by widening, never by editing the set. Whether the roster's `Sender` classes those roles is a change of who may speak, not built here; it is on the owner's list (default: as built).

Ships: a session that falls below its floor loses the role and everyone is told.

### Phase 4: new roles and communication gates on the wire

- [ ] ⬜ **Task 4.1**: Place reviewer, collaborator and deployer in plan 00002's level model; settle the role names with it. One role definition only.
- [ ] ⬜ **Task 4.2**: Decode first (upgrade-first). The tripwire of Task 3.7 (`internal/roles/senders_test.go`) goes green by widening the roster's sender classes to the role, never by editing a role's contract to quiet it. `proto/roster.go` learns the role values `reviewer`, `collaborator`, `deployer` and an optional roster `policy` key; `Encode`, validation, the frozen old-decoder fixture and `proto/roster_test.go`: an older kit still trusts a roster carrying them. Writers wait for Task 4.3. Part built (`proto/rosterpolicy.go`, `proto/rosterpolicy_test.go`, fixture `testdata/roster-roles-policy.json`): decode, validation and `Encode` of the roles `reviewer`, `collaborator`, `deployer`, `suspended` and of `policy` (floors, deployers, authorisers, allow; key written only when set). Left: an older kit refuses a role value it does not know, so no roster may carry one until the kit that decodes them is released (writers wait); `Sender` classes for the new roles (all read as none) and any count of deployers against the policy belong to Task 4.3.
- [ ] ⬜ **Task 4.3**: Flipping a role's `OnWire` in its contract (with the writers of Phase 4) is the moment the tripwire of Task 3.7 goes live for it. The matrix of who may send to whom, as data in `roles`, and its use in `proto` (`reach.go`, `verbs.go`: `VerbRule.SentBy`, `Roster.AddressableFor`) at send and at delivery (`internal/member/deliver`). Full table test (every role pair, every verb); the deployer receives only from the coordinator and humans and sends only to the coordinator; no allowance can name it (D10).
- [ ] ⬜ **Task 4.4**: Hub and spoke becomes the default for every team at its first policy write (D11), announced in the main room. A delivery drop is logged and counted, the sender not told (D16).
- [ ] ⬜ **Task 4.5**: Role frame lines, the membership notice (`proto/membership.go` `roleLine`) and both coordinator skill copies learn the roles and the copy-to-coordinator rule for non-coordinators.
- [ ] ⬜ **Task 4.6**: Collaborator rules: `review` to the coordinator, answers to humans only (D12), relay through the coordinator.

Ships: the new roles exist and the gates hold.

### Phase 5: the deployer's gate

- [ ] ⬜ **Task 5.1**: A `deploy-gate` command (a package and a thin `cmd/` entry) with a closed result set `pass`, `refuse`, `blocked`. Checks run against fixture repositories; each check names an item id; a pass with any concern is refused; evidence resolves at the commit.
- [ ] ⬜ **Task 5.2**: Deploy authority per deploy (D7, D8): a human's post naming the commit, verified in the room history against the authorisers list; a post by a non-authoriser, or an edited one, refuses.
- [ ] ⬜ **Task 5.3**: The `deploy` verb and the deployer's skill section; a suspended deployer answers `blocked`.
- [ ] ⬜ **Task 5.4**: The guard that a deploy command run by an agent requires a fresh `pass` verdict; its contract is written for the external deploy tool.

Ships: a deployer that cannot deploy without a verified human and a pass.

### Phase 6: rooms and the management room

- [ ] ⬜ **Task 6.1**: The contract for the external declaration and launch tool: the new keys, the seat store for deployer tokens kept outside any shared checkout.
- [ ] ⬜ **Task 6.2**: Channel rooms (workers, management, deployment, one liaison room per collaborator) created and reconciled by one function in `internal/rooms`; removes before adds, a read-only mode for health, drift denied at send and delivery. Fake-homeserver tests first.
- [ ] ⬜ **Task 6.3**: Management room: capped briefs and questions, human replies recorded, a terminal answer noted by the coordinator as its own labelled claim (D26 default). Built on the questions and reports rooms, not beside them.

### Phase 7: review

- [ ] ⬜ **Task 7.1**: An independent review of the whole diff as the final step; findings resolved or put to the owner.

## Success Criteria

- [ ] A session below a role's floor cannot be assigned it, cannot launch into it, and loses it at run time, with the seat, the room and the status line told.
- [ ] A worker's message to the deployer is refused at send with the rule named, and a raw one is dropped at delivery.
- [ ] An agent cannot deploy without a fresh pass carrying a verified human's authority.
- [ ] A team that declares no policy behaves exactly as today; no existing coordinator is demoted by the upgrade.
- [ ] A kit that predates a phase still trusts a roster carrying its new keys.
- [ ] A worker's account cannot read, join or post in the deployment room, and room drift is reported and denied.
- [ ] Coverage at the floor and the Go gate green at every phase.

## Risks and Mitigations

| Risk                                                | Impact | Mitigation                                                                      |
| --------------------------------------------------- | ------ | ------------------------------------------------------------------------------- |
| The status line omits model or effort in some cases | Medium | Task 0.1 settles it; the launcher pins effort and an unknown fails closed (D17) |
| Hub and spoke breaks a working team                 | Medium | Applied at first policy write, announced, one toggle (D11)                      |
| A mixed fleet sees a new roster as untrusted        | High   | Decode first, writers wait, frozen old-decoder fixture (Task 4.2)               |
| A usage-limit downgrade demotes a deployer mid-run  | Medium | A suspended deployer answers `blocked`; the half-run is visible                 |
| Two plans define one role                           | Medium | Task 4.1 and the Task 0.3 detector                                              |
| A new model family name                             | Low    | Fails closed, named; one table line and a test                                  |

## Delivery & Milestones

- Plan filed; phases ship in order, each as its own merged slice.
