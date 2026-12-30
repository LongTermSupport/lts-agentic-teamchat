# Plan 00042: a receipt posted before its send is recorded is read

**Status**: Complete (8433ac60)
**Created**: 2026-12-30
**Owner**: dev
**Priority**: High

## Overview

Issue 83: a send's status could stay without a receipt that had been posted, which also failed
a test now and then. The receipts are now read from a margin before the time asked for.

## Goals

- A receipt is read although it is stamped before the send's own record.

## Non-Goals

- Changing how a receipt is matched to its send, which is by the send's id.

## Defence

The class is a time the server stamped compared with a time the local clock stamped, used to
leave something out. Both are plain millisecond integers, so no detector here can express it.
The repository was read for comparisons of an event's time: the receipt reads were the one case
that left something out. A test posts a receipt stamped before the time asked from.

## Tasks

### Phase 1: the read

- [x] ✅ **Task 1.1**: read from a margin before, with a test seen to fail first.

## Success Criteria

- [x] CI is green with the test.

## Delivery & Milestones

- Landed on `main` at 8433ac60.
