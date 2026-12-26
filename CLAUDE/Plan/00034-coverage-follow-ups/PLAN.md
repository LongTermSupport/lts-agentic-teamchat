# Plan 00034: coverage follow ups

**Status**: In Progress (the ticked follow-ups are committed; two are on main, the rest land next)
**Created**: 2026-12-26
**Owner**: dev
**Priority**: Medium

## Overview

Several packages were brought above the coverage floor in test-only units. This plan keeps the
notes those units leave behind in one place: what each check keeps, and why it stays as it is.
Each follow-up here is a test-only commit; a note that asks for a change to source waits for the
next change to that source.

## Goals

- Every follow-up check holds the behaviour it names, shown by a test that fails without it.
- Each decision to keep a check as it is has its reason written here once.

## Non-Goals

- Changing source for a coverage reason alone.
- Lowering the coverage floor.

## Tasks

### Phase 1: the follow-up commits

- [x] ✅ **Task 1.1**: the note a cut text keeps at both ends, and one line per team (pinnote).
- [x] ✅ **Task 1.2**: a refused read names the file and why (testfiles).
- [x] ✅ **Task 1.3**: each failed soak command is named, and the container is destroyed unless it was
  not the soak's own (seatsoak).
- [x] ✅ **Task 1.4**: a link-back is placed as nothing (team).
- [x] ✅ **Task 1.5**: the empty-time row of the set-aside names is named for what it holds
  (failures), and the mapped form of an address that is not loopback is refused (ctl).

### Phase 2: notes that wait for the next change to their source

- [ ] ⬜ **Task 2.1**: seatsoak's package comment says the container is destroyed on every exit
  path; it holds once the refusal checks have passed. Fix the comment with the next source change
  there.
- [ ] ⬜ **Task 2.2**: team keeps the refusal case of its placement function as a defence. No test
  can tell it from the case after it while the decoder returns empty content with every refusal;
  the test holds that contract. Add a comment naming the defence and the test with the next source
  change there. Removing the case is the owner's decision (default: keep).

## Notes

- tlsverb: its checks stay behind the parser. The seam exists for the test, and the owner may
  choose to remove it later.
- The whole CI command list, as run before a commit is sent: fmt, record, suppression, summary,
  docs, ci, golangci, analyzers, deadcode, vuln, mod, build, test, coverage, rules-tests.

## Success Criteria

- [ ] Tasks 2.1 and 2.2 are done with the next change to their source, or the owner has decided
  against them.

## Delivery & Milestones

- Pinnote and testfiles landed in 27ccd8fb.
- The soak, team, failures and ctl follow-ups are committed; each gets its sha here when it
  lands.
