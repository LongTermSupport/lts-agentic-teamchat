# Plan 00043: a send refused as a secret names the rule and line

**Status**: Complete (1b6e9aa2)
**Created**: 2026-12-31
**Owner**: dev
**Priority**: High

## Overview

Issue 66: a message about how a token is named, such as usage text or test code, can be refused as
holding a secret although it holds none, and the refusal does not say where to look.

## Goals

- The refusal names the rule and the line number, never the matched text.
- A value that is wholly a variable reference, a placeholder or a plain label is not taken for a
  secret where that cannot let a real one through.
- Every secret shape refused today that holds a real value is still refused.

## Non-Goals

- Any change to the shapes of provider keys, private keys or other self-identifying values.

## Tasks

### Phase 1: the refusal says where

- [x] ✅ **Task 1.1**: the refusal carries the rule name and line number, with a test that the
  matched text is not in it.

### Phase 2: the false match

- [x] ✅ **Task 2.1**: tests first, one for each value that must pass and each that must still be
  refused. A plain label is the hardest case, since a real value can look like one: where the two
  cannot be told apart, the value stays refused.
- [x] ✅ **Task 2.2**: narrow the rule until those tests pass.

## Success Criteria

- [x] CI is green with the tests.

## Delivery & Milestones

<!-- Curated milestones + delivery commit hashes only (git is the SSoT for
     "when" — do not add dates). The blow-by-blow activity log lives in
     JOURNAL/YYYY-MM-DD/<entry>.md — see CLAUDE/PlanJournalling.md. -->

- Issue 66 is the request. Delivered in 1b6e9aa2, released in v0.1.78.
