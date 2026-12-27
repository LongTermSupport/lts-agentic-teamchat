# Plan 00037: lock held across a wait in tests

**Status**: In Progress
**Created**: 2026-12-27
**Owner**: dev
**Priority**: Medium

## Overview

A test that holds a mutex while it waits for the code under test can stall that code: if the
code's callback takes the same mutex, the callback never returns, the event the test waits for
never comes, and the package runs to its time limit. The class is a lock held across a wait.

The plan adds a detector for the class (`project_lock_across_wait`, in `qa/rules`), fixes the two
instances the detector finds in the tree, and records the earlier unforced hang as an open row.

## Goals

- A lock held across a wait is a failure of the QA gate, with the rule's report naming the line.
- Both instances the rule finds on the tree are fixed, each shown by the rule's report before
  and after.
- The one hang whose cause is not shown stays an open row with its record to look for.

## Non-Goals

- No allowlist and no per-site opt-out of the rule.
- No bound added to a wait to hide a stall: a bound names a hang, it does not explain it.
- The rule's pinned holes (Phase 1, Task 1.2) are not closed here; each is its own row.

## Tasks

### Phase 1: the rule

- [x] ✅ **Task 1.1**: The rule `project_lock_across_wait`. Fixtures first: the rule was red on
  its fixtures (five expected reports missing) before the code was written. It reports a lock
  held while the code waits: a channel receive, a `select`, a call that waits, or a call into a
  function whose body waits, through any depth of calls and across packages (an analysis fact
  carried between packages by the driver). The wait test is one test, shared by the in-package
  pass and the fact. A hold ends at the same lock's unlock, at a helper that only unlocks, or at
  a block ending in `return`; a deferred unlock keeps the hold to the end of the function.
  - A polling loop is a wait by its body: a `for` loop that yields the processor with
    `runtime.Gosched` and has no other exit than its condition. This is how the kit's `Poll`
    carries the fact, with no kit name on any list.
  - The standard library is not read. One list of standard waits, matched on the type-checked
    callee (package path, receiver type, method): `sync.WaitGroup.Wait`, `os/exec.Cmd.Wait`,
    `testing.T.Run`, `testing.B.Run`, `time.Sleep`.
  - The fixed point: classification runs until nothing changes, so a chain of helpers of any
    depth is found; a plant that makes the pass single shows red on a three-deep chain.
  - Shown by id: the fixtures red, then the rule's own tests green, then the tree swept: the
    rule reports exactly two lines on the tree (the two instances of Tasks 2.1 and 2.2), on
    both architectures. An empty fact set is red on six fixtures (a plant, then reverted).
- [ ] ⬜ **Task 1.2**: The holes the rule pins, each a row with its fixture first. A hole is a
  shape the rule does not see; each is pinned by a fixture in `lockblind` that records today's
  blindness, so that closing it turns that fixture red and forces the row's work.
  - (a) A wait that is a channel send.
  - (b) A wait reached by the back edge of a loop.
  - (c) A call through a function value.
  - (d) A call through an interface method.
  - (e) A call into a package the pass did not analyse.
  - (f) A block that ends in a panic: the hold is not ended by it today.

### Phase 2: the instances

The order is fixed: the two instances are fixed before the rule lands, so the gate is green on
the tree the rule arrives in.

- [ ] ⬜ **Task 2.1**: The engine's delivery test held its lock across a call that waits for the
  engine's goroutine, which in turn takes the same lock in a failpoint callback. The lock is now
  taken only around the check of the recorded phases, in a closure, and the waiting calls run
  outside it. Root problem: a lock spanning a wait. What stops it coming back: the rule's report
  on that line, red before and gone after, by run id.
- [ ] ⬜ **Task 2.2**: The mail-in room test whose power levels are broken held its lock across a
  wait for the log line the code writes after the callback returns, and the callback takes that
  lock. The callback now records into an atomic flag and holds no lock the test can hold; the
  order the old form stalled in is forced by a gate. Root problem: a lock spanning a wait. What
  stops it coming back: the rule's report on that line, and a forced order that is a named
  test failure rather than a hang.
  - Shown by run id for the forced order: the old locking form with the callback gated stalls
    to the five-minute watchdog on both architectures, with the dump showing the code's callback
    blocked on the mutex the test holds and the test waiting for the line written after the
    callback returns (run 52177468427). The same gated order with the fix body passes on both
    architectures (run 52179135809); the test file is byte-identical to the fix topic's.

### Phase 3: what stays open

- [ ] ⬜ **Task 3.1**: The earlier hang, the one met without the gate. Cause suspected, not
  shown: the forced order of Task 2.2 shows that this shape stalls, not that the earlier hang
  took it. There is no reproduction and no record of it: the record to look for is a CI log or
  a goroutine dump of that earlier run. The row closes when such a record shows the cause, or is
  dropped when the fixed test has run clean on a record of runs and the owner agrees.
- [ ] ⬜ **Task 3.2**: The count of lock-across-wait shapes outside tests, if any. The rule runs
  on test files only; a lock held across a wait in code under test is a different hazard, with
  its own reading before any rule.

## Success Criteria

- [ ] The rule is in the QA gate and the gate is green on the tree it lands with.
- [ ] Both instances are fixed; the rule reports nothing on the tree.
- [ ] Each hole of Task 1.2 is either closed by its own unit or still pinned by its fixture.

## Delivery & Milestones

- The rule and its fixtures: topic `ci/lockwait-analyzer-27`.
- The engine delivery test: topic `ci/lockwait-fix-deliver-27`.
- The mail-in room test: topic `ci/lockwait-fix-mailinjoin-27`.
- Landing: a merge of the three topics.
