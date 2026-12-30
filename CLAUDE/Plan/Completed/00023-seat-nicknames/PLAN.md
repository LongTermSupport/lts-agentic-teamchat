# Plan 00023: seat nicknames

**Status**: Complete (delivered in c5101f9d and d9726221)
**Created**: 2026-12-19
**Owner**: dev
**Priority**: Medium
**Issue**: [#160](https://github.com/LongTermSupport/lts-agentic-teamchat/issues/160)

## Overview

A seat is named by its handle, which ends in a number, so a person reading chat or `teamchat status`
cannot tell seats apart without a table. A team may declare a short label for a seat, a nickname,
shown wherever a human sees the seat. The handle stays the identity: the nickname is a label, never
an address, and decides no authority or routing. The design is settled on the issue (limits, chat
display name, output form); the declaring launcher's side is its own issue.

The declaration keeps per-seat settings as a map by handle in the team's entry, as `duties` and
`models` are; `nicknames` is one more. apply writes each nickname onto the served roster's member,
so a reader of a roster needs no second source.

## Goals

- A declared nickname shows in chat display names and in teamchat's own human output.
- A team that declares none behaves as before.
- The limits hold: 1 to 24 code points; letters, digits, space, hyphen, underscore; no leading or
  trailing space, none doubled; never a handle's shape; unique in the team without case.

## Non-Goals

- The launcher's own output and session titles (its repository's issue).
- Any use of a nickname for routing, addressing, roles or a refusal.

## Tasks

### Phase 1: the declaration

- [x] ✅ **Task 1.1**: `nicknames` in the team entry: read, limits and uniqueness checked, carried on
  the declared team and in `team.json`. Tests first. Not gated as `duties` is: a label decides no
  authority and no routing.

### Phase 2: the roster and the chat

- [x] ✅ **Task 2.1**: An optional `nickname` on a roster member, written by apply from the
  declaration alone and decoded by the roster reader, which refuses a breach of the limits and
  two seats alike apart from case. Tests first. The golden corpus did not change: a roster with
  none writes no key, and a v0.1.24 reader ignores the unknown member key.
- [x] ✅ **Task 2.2**: apply sets the seat account's display name to the nickname at account
  creation and in a `nicknames` step of every team apply, and leaves a seat with none as it is. A
  removed nickname is not undone: the account keeps its last label (a limit, below). Proven against
  the fake homeserver, which models the admin API's display name; the pinned homeserver's own
  `enable_set_displayname = false` is not exercised here and is checked on a real server before
  the release that carries this.
- [x] ✅ **Task 2.3**: That real-server check as a test under `-tags tuwunel` (the repo's real
  Tuwunel harness, `FAKEHS_TUWUNEL_BIN`), run with the pinned config key: the admin API's display
  name write reads back, and a rename does. Passed 2026-12-23 on Tuwunel 1.9.4 (aarch64):
  `TestTuwunelAdminSetsADisplayNameWhileUsersMayNot`, 4.35 s (see the journal).

### Phase 3: the output

- [x] ✅ **Task 3.1**: `teamchat status` has no human-formatted seat list (its records are the
  output), so the seat's member record gains `nickname` beside the handle, absent for none; every
  other record and message keeps the handle. Test first.
- [x] ✅ **Task 3.2**: A page for team owners
  ([docs/seat-nicknames.md](../../../../docs/seat-nicknames.md)), and an independent review of the
  whole diff: no blocking finding; a bad label no longer fails a roster, and one case fold serves
  the declaration and the roster. Left, minor: look-alike letters (only the declaration's author
  writes a label), a removed label staying on the account, an adopted account's label waiting for
  the next apply.

## Success Criteria

- [x] A declared nickname shows in chat display names and in `teamchat status`.
- [x] A team that declares none is byte-identical in its roster and output.
- [x] Every new test was seen red before its code; the go-qa gate is green.

## Delivery & Milestones

- Design settled on the issue and corrected once (a map by handle, not a member key).
- Phases 1 to 3 landed in c5101f9d; the real-server check of the display-name write (Task 2.3) in
  d9726221.
