# Plan 00038: ctl peer check without the host

**Status**: Complete (delivered up to 0083b114; released in v0.1.73)
**Created**: 2026-12-28
**Owner**: dev
**Priority**: Medium

## Overview

The test that the default peer check refuses a server outside the team's unit reads the real
connection table of the machine it runs on. The check caps that read, so on a machine whose table
is larger the test fails with the cap's message instead of the unit's. It failed on one
architecture in runs 52240820385 and 52243427293, on both in the first attempt of run
52237075849, and passed in others.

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

- The cap is not raised and not removed; the production refusal is not changed.

## Tasks

### Phase 1: the cap path and the repaired test

- [x] ✅ **Task 1.1**: a test that a table one byte over the cap is refused naming the table and
  the cap, with nothing sent to the server (`internal/ctl/peer_cap_test.go:19`). It passes on the
  present code, so it is held by a plant: the cap removed, the whole file read, red on both
  architectures; revert equal in tree.
  The assertion that nothing was sent is the arrival of the registration request at the
  homeserver, which a gate with permits loaded ahead records without holding; it is held by its
  own plant: the check accepts when the table cannot be read, and the test must report the
  arrival, the open that succeeded and a stored token; red on both architectures; revert equal
  in tree.
- [x] ✅ **Task 1.2**: the configuration names the root of the process table, default the host's,
  with a test of the default. The default-check test runs the real check on a table the test
  writes for the accepted connection, owned by a process that is not the unit's, and requires the
  unit named. Red before the field exists. Built at `internal/ctl/ctl.go:79`, `:83`, `:86` and
  `:116`; the default test is `internal/ctl/peer_procroot_test.go:7`; the repaired test is
  `internal/ctl/peer_test.go:228`.
- [x] ✅ **Task 1.3** (`internal/ctl/peer_test.go:228`): two plants of the repaired test, each red
  on both architectures by its own message: the owner check forced true, and the table lookup
  skipped so any connection is accepted. Each revert equal in tree. The default of the root has a
  plant of its own, red on both architectures by `peer_procroot_test.go:9`, its revert equal in
  tree.

## Success Criteria

- [x] The repaired test and the cap test ran with both go-qa jobs green on both architectures in
  run 52253713811, with no read of the host's table by any test in the gate.
- [x] Each plant is red on both architectures by its own test (runs 52247238151, 52249185668,
  52249983569, 52251862197, 52253330951); each revert is equal in tree.

## Delivery & Milestones

- Built on the topic branch; it lands as a merge commit once its checks on the merge are green.
