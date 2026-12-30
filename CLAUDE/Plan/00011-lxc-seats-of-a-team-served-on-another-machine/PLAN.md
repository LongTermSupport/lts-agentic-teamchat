# Plan 00011: LXC seats of a team served on another machine

**Status**: In Progress (designed against this repository's code; open decisions have defaults)
**Created**: 2026-12-09
**Owner**: dev
**Priority**: High (a host carrying a remote team's seats needs a hand restart after every reboot)

## Overview

Issue [70](https://github.com/LongTermSupport/lts-agentic-teamchat/issues/70): an LXC member seat of a
team whose homeserver runs on another machine cannot be declared, so after a reboot nothing restarts
it. The host's play refuses an `teamchat_lxc_members` entry whose team is not one of the teams the
host itself runs, and `declare` refuses it too (`declare.readLXCMember`: "is not a team declared
present"). The record and boot units (`teamchat-lxc-record.service`, `teamchat-lxc-boot.service`) are
enabled only while such a member is declared, so a host that carries only a remote team's seats gets
neither.

The fix has two halves that must land together: this repository (the declaration and the seat's own
record carry what the host needs about a team it does not run) and the fedora-desktop play that drives
`teamchat-admin` (it accepts the member, hands the declaration over, and enables the two units for it).
The fedora-desktop half is a branch of that repository, landed by the coordinator.

## Goals

- A declaration names an LXC member of a team served elsewhere (`served_by` in `teamchat_teams`), and
  `lxc apply` places its session unit and records the seat, exactly as for a local team's member.
- What the host needs about that team (the homeserver address and the seat's credentials) comes from
  the seat's own record, not from a local team definition.
- On a host with no local team, a reboot brings the member's session back: the record unit records the
  running containers at shutdown and the boot unit restarts them and reconciles the recorded seats.
- The class "a host path keyed on the host running the team" has a detector, so the next such gap is
  caught before it ships.

## Non-Goals

- Running or installing the remote team on this host, or reaching the remote host (`served_by` is
  already `ccy-teams`' route).
- Changing how a local team's members are applied.
- Moving credentials into a new store: the seat's record is the one place a seat's credentials live.

## Decisions (owner may change any)

- **D1** A member of a `served_by` team is declared in `teamchat_lxc_members` like any other member,
  its team named in `teamchat_teams` with `served_by`. Default: no new key.
- **D2** For such a member `lxc apply` places the unit and the record entry and starts nothing on the
  homeserver side; the seat's bundle is the placed one (`seat place-issued`), whose own record names
  the homeserver. A member whose bundle is not placed is held back by name, never started half made.
- **D3** The boot path reads only the LXC record and the seat records, never the declaration, so a host
  with no local team restores seats without a team definition (the property to prove first).

## Tasks

Each task: the test first and seen red, then the code. Defence Before Fix for the class: Task 1.1 names
it and writes its detector before any fix.

### Phase 1: the gap, read and pinned

- [x] ✅ **Task 1.1**: Read, and write down in the journal, what an LXC seat needs from its team at
  apply, at record and at boot (`declare`, `internal/host/lxc` apply, record, boot, reconcile,
  `unitfiles`), and which of those reads a local team definition. Name the class and write its detector
  (an analyzer or test that fails when a host path needs a locally run team where the seat's record
  would do); prove it red on the present gap.
- [x] ✅ **Task 1.2**: A test over a declaration with no local team and one LXC member of a `served_by`
  team: it must decode (red today at `readLXCMember`).

### Phase 2: this repository

- [x] ✅ **Task 2.1**: `declare` accepts an LXC member of a served-elsewhere team.
- [x] ✅ **Task 2.2** (adopt in internal/host/lxc/apply.go; the bundle read and the bridge facts are Phase 5): `lxc apply` places the unit and the record entry for it, from the seat's own
  record; a member with no placed bundle is held back by name.
- [x] ✅ **Task 2.3** (TestBootRestoresAnAdoptedSeatWithNoLocalTeam, through reconcile): The record and boot verbs restore it with no local team (D3), proved by a test
  over a host with a record and no team.
- [x] ✅ **Task 2.4** (the declaration comments in declare/declare.go name the served entry's keys and the remote member; no separate page): Docs: the declaration key table and the remote-seat example, placeholders only.

### Phase 3: the fedora-desktop play

- [ ] ⬜ **Task 3.1**: `playbooks/imports/play-teamchat.yml` accepts a member of a `served_by` team
  (the assertion near the declaration check), hands it to `lxc apply`, and enables the record and boot
  units while any LXC member is declared, local team or not. A branch `ci/<topic>` of that repository
  from its protected line, signed, CI green, landed by the coordinator.
- [ ] ⬜ **Task 3.2**: Its own plan or journal entry there records the run the host agent makes.

### Phase 4: review

- [x] ✅ **Task 4.1** (one reader who had not written either half reviewed this repository's commits
  and the play half in the sibling repository together: no blocking finding, nine notes, in
  `subagent-reports/review-00011.md`; it read the code and tests and ran nothing, and the coverage
  floor is the gate's; the notes that concern this repository are recorded below and the ones that
  concern the play are with its owner): Independent review of both diffs; every blocking finding
  resolved; coverage at or above the floor.
- [ ] ⬜ **Task 4.2**: The review's notes about the play half reach its owner: a remote member declared
  absent is skipped by the play when it is the team's only member, so it is neither refused nor
  honoured; a stale comment in the play's header about what a served entry carries; the play's inputs
  documentation omits the served entry's `coordinator` and `duties`. Not mine to change here.

### Phase 5: findings of the independent review

- [x] ✅ **Task 5.1** (blocking) (adopt reads the placed bundle from the guest and refuses the seat by name when absent; the test world places it, a new test has none): A seat whose bundle was never placed is adopted on a first apply
  and recorded joined. Adopt checks the guest for the placed bundle and holds the seat back by name
  when it is not there (D2); the adopt test then fails for the right reason on a seat with none.
- [x] ✅ **Task 5.2** (blocking) (a served entry takes `coordinator` and `duties`, checked by `checkDuties`, and RemoteInputs carries them into the copy): A remote seat's duty is written as worker whatever it is. The
  duty of a seat of a served team comes from the declaration (the served entry takes `coordinator`
  and `duties` as a team does), or the seat is refused by name; never defaulted.
- [x] ✅ **Task 5.3** (the boot test goes on through `RecordStarted` (ADDED) and `Reconcile` (STARTED, unit reset and started) on a host with no local team; written to pass, it failed once on a wrong expectation of mine, so it does run): The boot test goes on to `RecordStarted` and `Reconcile`, so the restored
  session is proved (Task 2.3).
- [x] ✅ **Task 5.4** (refuseRemoteAbsent now honours `--only-teams` and `--member`, seen red with the scoping disabled; LIMIT: a remote seat cannot be removed on purpose today, declaring one absent refuses every run that reaches it, and no removal route is invented here; it is stated in the function's comment too): A remote seat declared absent is refused only when the run reaches it
  (`--only-teams`, `--member` scope it), and a remote seat can be removed on purpose, by a stated
  route; the limit is recorded in the plan until then.
- [x] ✅ **Task 5.5** (mixed host, `--only-teams` naming either team, `--member` naming a remote seat, and the absent-scope table; written to pass and mutation-checked by removing the three scope filters in `validate`, `remoteTeams` and `addMembers`, which failed three tests, then restored; the refusal scope tests were seen red): Tests for a mixed local and remote host, `--only-teams` and `--member`.
- [x] ✅ **Task 5.6** (the check can run in part: the link-is-the-bridge and has-an-address facts need no team, so a remote seat now gets `guestfacts.Bridged`, seen red first; only the address-inside-the-team's-networks half is skipped, because the team's effective networks are held by the machine that runs it; the class statement follows): The reason the bridge-link part of the source check is skipped for a remote
  seat is stated, or the check is run; the class statement (no analyzer can express it) is moved
  into this plan from the journal.

**Stated limits of a remote seat (from the review).** The apply-time reach check does not run for a
remote seat: its reach is the remote team's, and no certificate for that team is held here, so a
guest that cannot reach its remote homeserver is not detected at apply. The source check runs only
the bridge half (Task 5.6). A scoped run (`--only-teams`) leaves out the served teams it does not
name and acts on the ones it does. `RemoteInputs` is used in process only; read from the decode path
and not run, encoding it through `Input.Encode` and decoding it with no served set probably refuses a
remote member, so a future caller that encodes it should carry the served set and prove it with a
round-trip test.

**Class statement (Defence Before Fix).** The class is a host path that needs a locally run team
where the seat's own record would do. A syntactic analyzer cannot tell which team reads are
legitimate, so no detector can express this class as a rule. The fixture set is the detector: the
`farWorld` fixtures in `internal/host/lxc/remote_test.go` and `declare/servedmember_test.go` run
decode, apply present, apply absent and the refusal with no local team, and fail when a path reaches
for one. Any new host path over LXC members adds its case there. It was red before the fix
(`readLXCMember` refused the member).

## Success Criteria

- [ ] A host with no local team and a declared LXC member of a remote team restores it at boot:
  `ccy-sessions verify-restore` reports it UP and the seat shows present in its team's `status`.
- [ ] The detector is blocking in QA and was seen red on the original gap.
- [ ] Every new test was seen red before its code; the go-qa gate is green; the fedora-desktop CI is
  green.

## Risks

- **The seat's record may not hold the homeserver address today**, which would make D2 a wire change
  first. Task 1.1 settles that before any code.
- **The two repositories land separately**: the play must not enable the units for a member this
  repository's `declare` still refuses. The play's change ships after this repository's release.

## Delivery & Milestones

- Phase 1 and 2: the pull request that merges the declaration, apply and boot changes.
- Phase 3: the fedora-desktop branch, landed by the coordinator.
