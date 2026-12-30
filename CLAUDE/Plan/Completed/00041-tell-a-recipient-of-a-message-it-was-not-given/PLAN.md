# Plan 00041: tell a recipient of a message it was not given

**Status**: Complete (866d0764)
**Created**: 2026-12-30
**Owner**: dev
**Priority**: Medium

## Overview

Issue 41: a session could not tell that a message addressed to it was never given to it. The
next delivery names each such message once, by id, sender and reason, and points at
`teamchat dropped`. Nothing of the message itself is shown.

## Goals

- A session learns of a message addressed to it that it was not given.

## Non-Goals

- Showing the message, or changing what is delivered.
- Naming messages refused before the team was taken up, or withdrawn by their sender.

## Tasks

### Phase 1: the line

- [x] ✅ **Task 1.1**: the `not given:` delivery line, with tests.
- [x] ✅ **Task 1.2**: say on the issue what is built.

## Success Criteria

- [x] A delivery names a refused message once.

## Delivery & Milestones

- 866d0764: the line, on `main`.
