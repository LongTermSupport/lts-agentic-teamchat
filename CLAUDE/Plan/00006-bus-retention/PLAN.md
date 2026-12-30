# Plan 00006: bounded storage, a per-team retention for the bus

**Status**: Not Started
**Created**: 2026-12-08
**Owner**: dev
**Priority**: Medium

## Overview

Every team runs its own Tuwunel homeserver, and nothing deletes anything: room history, the RocksDB
WAL archive and the backups grow for ever. Issue
[94](https://github.com/LongTermSupport/lts-agentic-teamchat/issues/94) records the owner's decision:
storage is bounded, with **a retention of at most 14 days for every room**, configurable per team,
14 being the ceiling unless the owner raises it by a reviewed commit.

The measured facts (from the earlier design's RESEARCH.md, background only, re-proven here in Phase 0):
Tuwunel has no retention key and no `m.room.retention`; its Synapse-compatible admin route
`POST /_synapse/admin/v1/purge_history/{room_id}` does delete history before a cutoff, but skips
local senders unless `delete_local_events` is true (every sender on this bus is local) and skips state
events; and the WAL archive, the bulk of the disk, is never trimmed below 1 GiB because its limits are
hard-coded. So the work has three enforcers: a purge of each room, a trim of the WAL archive, and an
alert for the two limits that remain.

The earlier design is not carried over. Phase 0 re-checks each fact against the Tuwunel version this
repository pins, and the plan is built on this repository's code: `declare.Team` and `readValues`
(`declare/declare.go`), `proto.Limits` (`proto/limits.go`), `internal/health` (`Tick.disk`,
`Config.Space`), `internal/backup` (`Take`, `prune`, `TimerUnit`), `internal/rooms` (room purposes) and
the question index (`proto/questions_state.go`, `Highest`).

## Goals

- A team declares `retention_days` (1 to the ceiling, default 14); no room keeps an event older than it.
- A purge tool and a timer enforce it on each team's homeserver, safely and repeatably.
- Question numbers are never reused after a purge (issue
  [25](https://github.com/LongTermSupport/lts-agentic-teamchat/issues/25)).
- The WAL archive is bounded.
- The health record raises a problem when a team's directory passes 1 GiB or the filesystem is under 10% free.
- Backups are kept at 7.

## Non-Goals

- Forced compaction (RocksDB's own `ttl` compacts the purge's tombstones).
- Changing Tuwunel; a missing server feature is an upstream issue, not a patch here.
- Per-kind room lifetimes (Decision D1) and retention of media beyond what Phase 0 proves is stored.
- Recovering a question the purge dropped: under the interim D4 an open question is exempt and is not dropped; if the owner chooses the other D4, a question left open past the retention is lost.
- Declaration approval tooling and unit installation, which sit outside this repository.

## Decisions (owner may change)

Each is the issue's recommended default, taken because the owner is away.

The team's coordinator ruled on 2026-12-16, as engineering calls (not the owner's): D1, D2, D3, D6
and D7 are settled as written below, to be built. D4 and D5 are awaiting the owner; until the owner
answers they are built as D4 and D5 say below.

- **D1 Value per team, not per kind**: one `retention_days` for main, reports, questions (and meta). Reason: the issue recommends it and a per-kind override can be added later without a wire change.
- **D2 Ceiling a constant**: `MaxRetentionDays = 14` in the validator (`declare`), raised only by a reviewed commit; a value above it is an error, never clamped. Reason: the owner set 14 as the ceiling.
- **D3 WAL archive**: delete archived WAL files older than 86400 seconds, once per day, while the homeserver runs. Reason: the server has no key for it and the archive is not read by anything (Phase 0 re-proves this).
- **D4 Questions room (awaiting the owner)**: the interim, which loses nothing: an open question is exempt from the purge, and the number of exempt items is shown in status so growth is visible. The highest question number survives either way (numbers are never reused, #25). The first version of this decision was to purge up to the newest question's ask event and accept an open question past the retention as lost; the owner may choose that instead, and it is a small change to flip. Reason: storage stays bounded by the exemption count being visible, and nothing a human asked is dropped before the owner decides.
- **D5 Backups kept at 7 (awaiting the owner)**: built as it is today: the existing keep list stays and there is no forced compaction; the purge notes that old rows leave a backup only when it is itself pruned. The owner may want a shorter life for a purged message in a backup, which is the privacy side of this decision. Reason: no new knob, and the issue says no compaction.
- **D6 Alert thresholds**: team directory over 1 GiB, filesystem under 10% free. Reason: the issue's numbers; the filesystem rule exists in `Tick.disk` as `max(total/10, MinFree)` and stays as it is.
- **D7 Purge identity**: the purge calls the admin HTTP route as a homeserver admin the host already holds, from `teamchat-admin`; no secret in argv (stdin or a named environment variable).

## Tasks

Each task: the test file first, seen failing, then the code. Every phase ends mergeable.

### Phase 0: facts and the class

- [ ] ⬜ **Task 0.1**: Prove, in a test tagged for the real homeserver (the pattern of `internal/rooms/tuwunel_test.go`), that `purge_history` with `purge_up_to_ts` and `delete_local_events: true` removes old events, keeps state and leaves the room usable; and what a sync then returns to a member.
- [ ] ⬜ **Task 0.2**: Prove the WAL archive: its path under the team directory, that nothing reads it, and that deleting an archived file older than the cutoff while the server runs leaves the server and a restore sound (extend `internal/restore`'s drill if one exists, else a tagged test).
- [ ] ⬜ **Task 0.3**: Prove question numbering after a purge: rebuild the index from a purged questions room and from a saved `questions` state; record which source `Highest` comes from (`proto/questions_state.go`, `questions_fold.go`). This sets Task 2.2.
- [ ] ⬜ **Task 0.4**: Defence Before Fix. Class: "a per-team limit held as a literal in two places" or "a day count not bounded by the ceiling". Write the detector (a `qa/rules` analyzer or ast-grep rule) that fails on a retention value read outside `declare`, prove it red, make it blocking, then proceed.

### Phase 1: the declaration and the ceiling (smallest useful slice, releasable alone)

- [ ] ⬜ **Task 1.1**: `declare.Team.RetentionDays`: key `retention_days` beside `keyConnectionsPerSource`, a reader in `readValues`, default 14 for a present team, error outside 1 to `MaxRetentionDays`. Tests: absent, 1, 14, 15 (error naming the key), 0, a string, a float; an absent team declares none.
- [ ] ⬜ **Task 1.2**: The value reaches the host: `internal/host` team records (`records.go`, `apply.go`) carry it to a per-team file the purge reads; survives backup, carry and restore (`internal/carry`, `internal/backup` manifests tested with the field present and absent, an old record meaning 14).
- [ ] ⬜ **Task 1.3**: Show it: `teamchat-admin` team listing and the status record (`internal/health`'s `status.Record`) name the team's retention, so an owner sees it.
- [ ] ⬜ **Task 1.4**: Documentation for a team's owner: what the field does, the ceiling, that nothing is enforced until Phase 2 is installed.

Success: a declaration with `retention_days` validates, applies and shows; nothing is deleted yet.

### Phase 2: the purge tool

- [ ] ⬜ **Task 2.1**: A pure function `Cutoff(now, retentionDays)` and a pure `Plan(rooms, cutoff, questions)` returning, per room, the timestamp to purge to. Table test written first: the questions room's cutoff is the older of the cutoff and the newest ask event's timestamp (D4); a room with nothing old yields no work.
- [ ] ⬜ **Task 2.2**: `internal/retain`: `Purge(ctx, client, plan)` over a small `matrix` client interface (the admin route, with `delete_local_events: true`, status polled to completion); the fake homeserver (`internal/matrix/fakehs`) learns the route and a faked clock. Tests: partial failure stops the run and names the room (Fail Fast, no skip-and-continue), a status that never completes is an error, a repeated run is idempotent.
- [ ] ⬜ **Task 2.3**: Question numbers survive: per Task 0.3, test that after a purge the next `ask-human` number is `Highest+1`, across a member restart and a rebuilt index; if the index would be rebuilt from history, the purge leaves the newest ask event (D4) and the test proves it.
- [ ] ⬜ **Task 2.4**: Verb `teamchat-admin retain <team> [--dry-run]` in `internal/admin` (`verbs.go`, thin wiring, like `backupverbs.go`): takes the team lock without waiting (`internal/teamlock`), refuses during a restore (the restore guard `internal/health` honours), prints the plan on `--dry-run`, and the result on stdout; diagnostics on stderr.
- [ ] ⬜ **Task 2.5**: A guard that no room purpose escapes the plan: a test over `proto.PurposeMain`, `PurposeReports`, `PurposeQuestions`, `PurposeMeta` that fails when a purpose is added without a retention rule (call `internal/pkgexists.Named` first for any package path a guard names).
- [ ] ⬜ **Task 2.6**: Documentation: running the tool by hand, `--dry-run`, what a member sees after a purge.

Success: one command bounds a team's history; numbers are never reused.

### Phase 3: the timer

- [ ] ⬜ **Task 3.1**: `internal/retain` units: a `teamchat-retain.service` and `.timer` rendered like `internal/backup/units.go` (`TimerUnit`), once per day, run for every present team; one team's failure is reported by name and fails the run, but the others have run first only because they are independent (no team depends on another).
- [ ] ⬜ **Task 3.2**: The unit is installed by `team apply` (`internal/host/apply.go`, `internal/units`), removed with the team, and its last run is recorded in a file beside `last-run.json` (`paths.BackupLastRun` pattern).
- [ ] ⬜ **Task 3.3**: The health tick reads the last run; a run older than twice its period, or a failed last run, is a problem in the status record (`Tick.record`).

Success: a team bounds itself without an operator.

### Phase 4: the WAL archive

- [ ] ⬜ **Task 4.1**: `Trim(dir, now, maxAgeS)` in `internal/retain` over a file-system interface: deletes archived files with a modification time older than 86400 seconds, refuses a path that is a link or outside the team's archive directory, returns the names removed. Tests with a fake clock and fake file system, including a link and an unreadable entry (an error, never skipped).
- [ ] ⬜ **Task 4.2**: Run it from the same unit as the purge, after it; a purge failure stops the trim (dependent operations are not decoupled).
- [ ] ⬜ **Task 4.3**: A tagged test with a real homeserver: write, trim, restart, confirm the server starts and a backup then restore round-trips.
- [ ] ⬜ **Task 4.4**: If Task 0.2 shows the archive cannot be trimmed safely, file an upstream issue and park this phase with the reason; Phases 1 to 3 and 5 are unaffected.

### Phase 5: the alert

- [ ] ⬜ **Task 5.1**: A `Sizes` part in `health.Config` (like `Space`): the bytes of a team's directory, a fake in tests. `Tick.disk`'s sibling raises a problem over 1 GiB with its fix text; a size that cannot be read is a problem, never a pass.
- [ ] ⬜ **Task 5.2**: Keep the filesystem rule as is; add a test that 10% free raises the problem at the boundary on both sides (the rule is `max(total/10, MinFree)`).
- [ ] ⬜ **Task 5.3**: Backups at 7: confirm the keep count at its one definition (`internal/admin/backupverbs.go` and `internal/backup`), test the constant, document it.

## Success Criteria

- [ ] A team's `retention_days` above 14 fails validation by key name; 14 is the default.
- [ ] After a purge no event older than the cutoff remains in any room, and the room still works.
- [ ] A question number is never reused across a purge, a member restart or an index rebuild.
- [ ] The WAL archive holds no file older than 86400 seconds after a run.
- [ ] A team directory over 1 GiB, or a filesystem under 10% free, shows in the status record.
- [ ] The Go gate (`go -C qa tool go-qa --root .. run`) passes at every phase, coverage at the 90 percent floor.

## Risks

- **Purge skips local senders by default**: the request must set `delete_local_events: true`; Task 0.1 proves it on the real server, and the fake refuses a request without it.
- **A purge stops partway on an error**: the run is idempotent and reports the room; the next run continues.
- **Rows leave backups only when the backup is pruned**: disk shrinks after the seventh backup passes; documented, not forced.
- **WAL deletion under a running server**: Task 0.2 and 4.3 prove it first; Phase 4 may be parked.
- **The route's behaviour changes with the pinned Tuwunel version**: the tagged tests fail loudly on an upgrade.
- **An open question older than the retention**: under the interim D4 it is exempt from the purge and counted in status, so the room can grow past the bound by the open questions; if the owner chooses the other D4 it is lost, and the questions room topic and the owner documentation say so.
- **Admin credential reach**: the purge identity (D7) is a standing admin on each homeserver; it is held as the existing host files are, never in argv.

## Delivery & Milestones

- Phase 1 commit: pending
