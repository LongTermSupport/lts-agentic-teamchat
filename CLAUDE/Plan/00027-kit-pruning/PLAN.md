# Plan 00027: kit pruning

**Status**: In Progress
**Created**: 2026-12-23
**Owner**: dev
**Priority**: Medium

## Overview

Every kit a host places stays for good: a kit is a directory named by its binary's digest under a
kit root, `current` is a symlink to one of them, and placing a kit removes only its own staging
and its own digest directory (`internal/member/kit/place.go`). Nothing prunes the others (issue
192). They cannot simply be deleted: a running seat's hook and status-line commands, its link and
the keeper's re-exec are all the kit's absolute binary path, and the seat's PATH starts with the
kit's `bin`; removing the kit a live seat runs from breaks its hooks until it restarts.

This plan adds a verb that lists the kits of a kit root with a verdict for each (current, in use
by named processes, unused) and, only on an explicit apply, removes the unused ones that are not
`current`. The run record (`keeper.json`) holds no kit, so the process scan carries the whole
safety, and it must be serialised with launches. Whether pruning ever runs on a schedule is the
owner's decision; this plan builds the by-hand verb.

## Goals

- A verb lists every kit under a kit root, each as current, in use (by which processes) or unused.
- An explicit apply removes only the kits judged unused, never `current`, and reports each.
- A kit a live seat runs from always survives; a launch that starts during the removal keeps its
  kit; a verdict that could not be reached (a process unreadable, the root unreadable) is a
  failure that removes nothing, never a pass (Fail Fast).

## Non-Goals

- A scheduled or automatic prune (the owner decides that, after the verb exists).
- Changing how a kit is placed, named or selected.
- Anything on a host: this plan builds and releases the verb; it does not run it on any host.

## Tasks

### Phase 1: ground truth

- [x] ✅ **Task 1.1**: Read, with file and line, every place a running seat or process holds a
  kit: the kit environment variable (`paths.EnvKit`), the command lines of the link, keeper,
  hooks and status line, the link's own record files (only `keeper.json` is read so far), the
  launch lock a seat takes, and which kit roots exist (`paths.HostKitRoot`, the ccy kit directory,
  the per-seat LXC roots). Journal what each can prove about "this kit is in use".
- [x] ✅ **Task 1.2**: Decide, from 1.1, which root the verb prunes, as which user, and how it
  scans processes (reading `/proc/<pid>/environ` and `cmdline` needs the seat's own uid or root).
  Anything the owner must decide (a root-owned delete on a host, a schedule) goes to the owner as
  a question, not into code.

### Phase 2: the verb, test first

- [x] ✅ **Task 2.1**: The kit list and verdicts as a pure function over a fake root and a fake
  process table: current, in use, unused, and "could not tell" as an error. Red first.
- [x] ✅ **Task 2.2**: The removal: only unused and not `current`, one at a time, the launch lock
  held, the verdict re-taken under it; tests that a live seat's kit, `current`, and a kit named by
  a running link's command line survive, and that a launch during the removal keeps its kit.
- [x] ✅ **Task 2.3**: The verb in the CLI (list by default, `--apply` to remove), its help, exit
  codes and diagnostics to stderr; coverage at the floor.

### Phase 3: release

- [ ] ⬜ **Task 3.1**: Local gate green, signed landing merge, CI and Public safety green on the
  merge's own head, `main`, signed tag, Release run green; the coordinator and the ccy seat get the
  tag and the sha256 values.

## Success Criteria

- [ ] The verb lists and, on apply, prunes unused kits, and every safety test in Task 2.2 passes.
- [ ] No kit a live seat runs from is ever removed in any test.

## Delivery & Milestones

- Issue 192 filed; plan created. Phase 1 decided by the coordinator (one lock file in the kit root
  taken by place and prune; process scan over `/proc`; never remove `current`, a kit a process
  names, or the one step back; a by-hand root verb, list by default, `--apply` to remove, never
  scheduled). Phase 2 built on `ci/kit-prune-192`: `kit.Judge`, `kit.ScanUses`, `kit.LockRoot`,
  `Place` under the lock, `kit.Prune`, and the `kit prune` verb; local gate green on `66c9bcc3`.
  Every test file there was seen compile-red first, none seen red on behaviour. Phase 3 waits on
  the independent review of the root-run code and the coordinator's word.
- Known residual: a hand rollback that points current at a removable kit after the second look and during removal finds a path that dangles, not a half-removed kit (the kit was renamed away first).
