# Plan 00007: runtime ad hoc teams on a bus guest

**Status**: Not Started (designed against this repository's code; every open decision takes the issue's recommended default while the owner is away, and each is the owner's to change)
**Created**: 2026-12-08
**Owner**: dev
**Priority**: Medium

## Overview

A team exists today only because the host's declaration lists it and a play approves and applies it.
Issue [95](https://github.com/LongTermSupport/lts-agentic-teamchat/issues/95) asks that
`teamchat-admin` create, approve and remove a team at runtime on an existing bus guest, bounded by a
policy, with several teams per bus. Declarations then keep only the bus and the policy.

The finding that shapes the plan: `team apply` (`teamApply` in `internal/admin/verbs.go`, `internal/host/apply.go`)
is already a runtime verb. It is root Go, idempotent, fail-fast and held under the team lock
(`internal/teamlock`). What ties creation to a declaration is where the input comes from, how it is
approved (`teamApprove`, `approve`, `declare.Approve`), the port, and the timers. The plan supplies
those, and does it as option O2: a policy-bounded request spool that a root oneshot judges.

Teardown signals come first, because every option needs them and they close the gap where a removed
team's seats can never be released (the logout cannot succeed against a server that is gone). They
are useful alone, for declared teams too, so Phase 1 is the smallest releasable slice. The
fedora-desktop design for this work was read as background only; each claim about code was checked
again here, and the text is not carried over.

## Goals

- `team remove` tells the linked members while the homeserver still runs, waits a bounded grace in
  seconds, then leaves a tombstone that outlives the team.
- A held seat whose bundle names a tombstoned CA is released without the logout, and a live team is
  never judged unknown.
- A request in the policy creates a team with no password; a request outside it parks for the owner.
- Several runtime teams run on one bus within a team cap, a port range and a memory floor.
- Every request is audited: document, requester uid, verdict, policy digest, CHANGED lines.
- A host with no policy file behaves exactly as today.

## Non-Goals

- Rebuilding the bus guest's provisioning, units, SELinux label or group: those stay in the host's declaration.
- A NOPASSWD sudoers verb, a daemon or a socket (options O1, O3 and O4 are not built).
- Carrying runtime teams across a guest rebuild (`team seal` and `export` remain the manual route).
- Releasing a seat on a pinned-CA TLS failure alone.
- Renaming a team id; only a display rename is offered.
- Team lifecycle verbs in the ccy-teams tool (lts-agentic-ccy#45): that side is outside this repository. This plan fixes the request and verdict file contract it will use.

## Decisions (owner may change)

Each takes the issue's recommended default. All are flagged: owner may change.

- **D1 Who may request**: the owner and coordinator agents, as members of a `teamchat-requesters` group. Reason: agents must start a team alone, and the spool's mode, not argv, is the boundary.
- **D2 Pre-approved by policy**: named networks only, and `humans`, `trust` and `url` empty or fixed. Anything wider parks pending. Reason: a human, a network or a trust setting is a security change.
- **D3 Limits**: `max_runtime_teams`, a port range at least as large, and a free-memory floor from `/proc/meminfo`, all values in the policy file; no built-in numbers. Reason: the owner draws the box.
- **D4 Remove default for a runtime team**: purge; the closing grace is a policy value in seconds (default 60). Reason: nothing declares a runtime team, so unpurged state is never returned to.
- **D5 Reprovision**: runtime teams are ephemeral, lost with the guest. Reason: state lives on the guest; carry is the explicit route.
- **D6 Adoption**: explicit only; a declared entry naming a running runtime team's id is refused until adopted. Reason: a play must never silently take a team over.
- **D7 Offline members**: a TLS failure alone releases nothing; `seats abandon` stays the manual route. Reason: a failed handshake cannot tell a re-created team from an attack or a network fault.
- **D8 Runtime ids**: a fixed prefix `rt-`, refused if any team, declared, runtime or tombstoned and not purged, holds the id. Reason: a declaration author can never pick one by accident.
- **D9 Timers**: health and backup timers are on wherever the policy allows runtime teams. Reason: a play run must never stop the health timer under a runtime team.
- **D10 Trust shape**: one `org` plus named `repos`; more than one `org` is refused (exit 64) on every route. Reason: the owner's earlier ruling for declared teams.

Parked for a human alone: the IaC side (group, spool directories, policy file, port range and label, unit enablement) and the ccy-teams verbs. This repository prints the unit text (`units print`) and documents the policy file; it cannot lay them down.

## Tasks

Each task: its test file first, seen failing, then the code. A detector for any new class of defect lands before its first fix (Defence Before Fix). Coverage stays at the floor in `qa/go-qa.toml`.

### Phase 1: teardown signals (also closes the seat-release gap for declared teams)

Ends with a merge to `main` that changes nothing for a team that is never removed.

- [ ] ⬜ **Task 1.1**: Name the class "a seat that cannot be released because its team is gone" and write its detector first: a test over `seat.Abandon` and the sweep that walks every combination of status record, listing in a session's desired state and tombstone, red until Task 1.5.
- [ ] ⬜ **Task 1.2**: The tombstone record: a `paths` function beside `StatusFile` in `paths/paths.go` for `removed.json`, and a small package for its encode and strict decode (team id, `server_name`, CA fingerprint, whether purged; no clock value on the wire beyond what the existing records use). Round trip, strict decode and old-reader fixture tests.
- [ ] ⬜ **Task 1.3**: The `team-closing` notice: a new kind rendered in `proto` in the membership notice's shape (as `OperatorSignal.Render` in `proto/opsignal.go` is), with its slot checks, corpus and frozen-fixture tests. A kit that does not know the kind ignores it and keeps working.
- [ ] ⬜ **Task 1.4**: `host.Remove` (`internal/host/remove.go`) posts the notice through the existing ctl child before `stopUnit`, waits at most the grace over the injected `teamlock.Clock` (a fake in tests), then proceeds whatever seats remain; replaces the status record with the tombstone at the `status` step; `--purge` removes the tombstone only when D4's purge says so. Tests: notice before stop, grace expiry, a failing post is a named failure, order proven by a fake.
- [ ] ⬜ **Task 1.5**: The member side: the link (`internal/member/link`) writes the notice's fields into the store's `tombstones/<team>.json`; the keeper (`internal/member/keeper/seats.go` `reconcile`) drops the team from desired state with reason `team-closing`; the sweep releases a held seat whose bundle CA fingerprint equals a tombstone's through `seat.Store.Abandon` (`seat/abandon.go`), logout skipped. A re-created team has a new CA, so its seat never matches. `knownBy` consults the tombstone first and answers "removed", reads a status record's presence not its age, and stays "known" for a live team.
- [ ] ⬜ **Task 1.6**: Wire into `team remove`: the grace flag, the output line for the tombstone, the help text; end-to-end test over the fake homeserver (`internal/matrix/fakehs`): remove with a linked seat releases it with its logout; remove with the member gone releases by tombstone.

### Phase 2: the policy and the request decode

Ends with a merge that adds only inert, tested packages and a read-only verb.

- [ ] ⬜ **Task 2.1**: The policy file (`/etc/teamchat/runtime-teams.json` by a `paths` constant): strict decode, digest, the D1 to D3 fields. A missing file means runtime teams off, exit 78 naming the file; a malformed one is refused, never defaulted.
- [ ] ⬜ **Task 2.2**: The request document: `create`, `remove` and `rename` kinds; the create body is the existing `declare.Input` decode. Size cap, strict decode, trust-shape check (D10), id check by `paths.ParseTeamID` plus the D8 prefix and uniqueness over declared, runtime and tombstoned ids.
- [ ] ⬜ **Task 2.3**: The judgement as one pure function (policy, request, current teams, free memory) answering approve, park or refuse with a named reason. A table test written first covers every refusal in the failure table below.
- [ ] ⬜ **Task 2.4**: The port allocator: lowest port in the range recorded by no `units.json` (`host.PortRecordedBy`) and not listening, under one host-wide allocation lock beside `internal/teamlock` (the team lock is per team, so two creates could pick one port). A test with two concurrent creates over fakes.
- [ ] ⬜ **Task 2.5**: `teamchat-admin team requests --check` (a read verb added to `rootRuns` in `internal/admin/verbs.go` with its class in `class.go`) prints the verdict a request file would get, and applies nothing.

### Phase 3: create, approve, apply

Ends with runtime creation working on a host that lays down the spool and the policy.

- [ ] ⬜ **Task 3.1**: The spool: `incoming/` opened `O_NOFOLLOW` and `fstat`ed, the file owner's uid taken as the requester, a file of an unexpected owner or type refused; `done/<id>.json` root-owned with the audit fields. Pruned by count, never by a verb, as the status events are.
- [ ] ⬜ **Task 3.2**: `teamchat-admin team requests` (root, applying): each request judged by Task 2.3; an approved one writes `approved.json` through `approve` with `approved_by: policy <digest>` and the requester's uid, then calls the same `host.Apply` path `teamApply` uses, so no second apply exists. A parked request waits for `team approve --request <id>`. Failure part way records the CHANGED lines and the named step in the verdict; a re-request converges.
- [ ] ⬜ **Task 3.3**: The status record and stamp gain an `origin` of `runtime` and the request id, written inside `team apply`'s final step under the team lock before the verdict says applied, so `knownBy` never sees a live team unknown.
- [ ] ⬜ **Task 3.4**: Units: `teamchat-requests.path` and `teamchat-requests.service` added to `internal/units` and printed by `units print`; the service runs the verb once per trigger and a failure is a failed unit, never a loop.
- [ ] ⬜ **Task 3.5**: Fault tests with `internal/failpoint` at each step of Task 3.2; a test that no policy means no request is ever applied.

### Phase 4: remove, rename, several teams

Ends with the full request lifecycle.

- [ ] ⬜ **Task 4.1**: The `remove` request kind (requester or group per policy) runs `host.Remove` with D4's default purge and the Phase 1 notice and tombstone; the port returns to the range when `units.json` goes with the purge.
- [ ] ⬜ **Task 4.2**: The `rename` kind re-applies the recorded `team.json` with a new display `name`: no new port, CA or seat.
- [ ] ⬜ **Task 4.3**: Limits: the cap, the memory floor and an exhausted range each refuse naming the holders and the figure; a test with eight fake teams proves isolation inputs (port, CA, uid, firewall record) are distinct per team.
- [ ] ⬜ **Task 4.4**: Coexistence: `team reapply --origin runtime` re-applies each runtime team from its own `team.json` after a base unit change; the declared-port-inside-the-range and declared-id-names-a-running-runtime-team checks join `declare` (D6); the health timer rule of D9 is a function with a table test.

### Phase 5: audit and review

- [ ] ⬜ **Task 5.1**: The board and `member list`-style views show runtime teams with who asked; `team adopt` support on this side is the recorded `team.json` printed for the external declaration writer, origin set to declared on next apply.
- [ ] ⬜ **Task 5.2**: Documentation: the policy file, the request and verdict contract (for lts-agentic-ccy#45), the IaC checklist. Plan review, journal, status set, issue 95 updated.

## Failure behaviour (each is a test in Phase 2 or 3)

No policy file: every request refused, exit 78, the file named. Malformed or oversized request: refused with the decode error, never skipped. Requester outside the group: the spool's mode refuses. Range exhausted or cap reached: refused naming the holders. Two creates at once: the allocation lock orders them, with a bounded wait then a refusal naming the holder. Remove while an LXC seat has not left: today's refusal (`lxcSeats` in `internal/host/remove.go`). Members not gone by the end of the grace: the remove proceeds and the tombstone releases them.

## Success Criteria

- [ ] A removed declared team's linked seats are released with their logout, and its absent ones by tombstone, in a test over the fake homeserver.
- [ ] A re-created team's new seat is never released by the old team's tombstone.
- [ ] A request inside the policy creates a team with no password; one outside it parks; one with no policy is refused with exit 78.
- [ ] Two simultaneous creates never share a port; the cap, the range and the memory floor each refuse by name.
- [ ] Every request leaves `done/<id>.json` with its audit fields.
- [ ] The Go gate (`go -C qa tool go-qa --root .. run`) is green on every phase's branch and CI passes before each merge.
- [ ] Nothing install-specific appears in code, docs, tests or commit messages.

## Risks

- The policy must be drawn tight enough that "inside it" is genuinely safe: Task 2.3's table test is the control, and the policy defaults to refusing.
- `team-closing` is a new wire kind: older kits must ignore it; the frozen fixtures in Task 1.3 guard that.
- A tombstone matched by fingerprint depends on the bundle carrying the CA: Task 1.5 proves it, and a seat without it is left to `seats abandon`.
- Two apply paths could drift: Task 3.2 calls the one `host.Apply`, and a detector for a second caller of the apply steps lands first.
- Sequencing with plan 00002, which edits frame texts under `proto/membership.go` and `internal/member/hooktext`: only one plan edits them at a time.
- The external declaration writer and ccy-teams must learn the request contract; this repository can only publish it.

## Delivery & Milestones

<!-- Milestones and delivery commit hashes only; the activity log is in JOURNAL/. -->

- Phase 1 delivered: (commit hash)
- Phase 2 delivered: (commit hash)
- Phase 3 delivered: (commit hash)
- Phase 4 delivered: (commit hash)
- Phase 5 delivered: (commit hash)
