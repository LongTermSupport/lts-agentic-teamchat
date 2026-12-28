# Plan 00038: ctl peer check without the host

**Status**: Not Started
**Created**: 2026-12-28
**Owner**: dev
**Priority**: Medium

## Overview

The test that the default peer check refuses a server outside the team's unit reads the real
connection table of the machine it runs on. The check caps that read at 1 MiB and refuses by the
cap, sending nothing, so on a machine whose table is larger the test fails with the cap's message
instead of the unit's: it failed on the arm64 job of three runs of one branch and passed on
others (runs 52237075849 first attempt, 52240820385, 52243427293; passed in the second attempt of
52237075849 and on the amd64 jobs of the other two). Why that table is large is not shown.

Root problem: a test of a production refusal depends on the host's state. What stops it coming
back: the test supplies its own table, and a test guards the cap path by name.

## Goals

- The default check's refusal of a listener outside the unit is tested on a table the test
  writes, through the real check, with no read of the host's table in the gate.
- The cap path has a test by name: a table one byte over the cap is refused, naming the table
  and the cap, and nothing reaches the server.
- The root of the process table is a field of the configuration whose default is the host's; no
  flag, environment variable or file sets it, only a test builds it, and a test holds the
  default.

## Non-Goals

- The cap is not raised and not removed; the production refusal is not changed. A host whose
  table is over the cap cannot register the admin account (the check refuses by size and sends
  nothing); that behaviour is as built, and a change to it is the owner's.
- The cause of the arm64 table's size is not read in this plan.

## Tasks

### Phase 1: the cap path and the repaired test

- [ ] ⬜ **Task 1.1**: a test that a table one byte over the cap is refused naming the table and
  the cap, with nothing sent to the server. It passes on the present code, so it is held by a
  plant: the cap removed, the whole file read, red on both architectures; revert equal in tree.
- [ ] ⬜ **Task 1.2**: the configuration names the root of the process table, default the host's,
  with a test of the default. The default-check test runs the real check on a table the test
  writes for the accepted connection, owned by a process that is not the unit's, and requires the
  unit named. Red before the field exists.
- [ ] ⬜ **Task 1.3**: two plants of the repaired test, each red on both architectures by its own
  message: the owner check forced true, and the table lookup skipped so any connection is
  accepted. Each revert equal in tree.

## Success Criteria

- [ ] The repaired test and the cap test pass on both architectures by run id, with no read of
  the host's table by any test in the gate.
- [ ] Each plant is red on both architectures by its own test; each revert is equal in tree.

## Delivery & Milestones

- Not started.
