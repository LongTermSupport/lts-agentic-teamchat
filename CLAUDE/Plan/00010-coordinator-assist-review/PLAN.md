# Plan 00010: coordinator assist review

**Status**: In Progress (the review is done except Task 1.2, which waits on Plan 00008's counters; Task 3.1, the report, follows)
**Created**: 2026-12-08
**Owner**: dev
**Priority**: Medium

## Overview

[Issue 103](https://github.com/LongTermSupport/lts-agentic-teamchat/issues/103) records the owner's words:
teamchat can be much improved to assist the coordinator role, and the owner asked to "introspect and suggest
improvements". The work of the issue is a review, then a set of proposals, each of which becomes its own issue
linked from 103. This plan is the method and the deliverable; it builds no feature itself.

A coordinator today does by hand: dispatch work to seats, track what each seat has and has not done, chase
receipts, keep the questions room, write digests for a human, and carry its goals from one session to the next.
Issues already filed that fall inside the review: [96](https://github.com/LongTermSupport/lts-agentic-teamchat/issues/96)
(seat check-in), [74](https://github.com/LongTermSupport/lts-agentic-teamchat/issues/74) (work ledger),
[67](https://github.com/LongTermSupport/lts-agentic-teamchat/issues/67) (coordinator goals),
[47](https://github.com/LongTermSupport/lts-agentic-teamchat/issues/47) (coordinator skill),
[53](https://github.com/LongTermSupport/lts-agentic-teamchat/issues/53) (digest link builder) and
[92](https://github.com/LongTermSupport/lts-agentic-teamchat/issues/92) (liaison, Plan 00004). The review also
takes in [issue 102](https://github.com/LongTermSupport/lts-agentic-teamchat/issues/102) (Plan 00009).

## Goals

- A list of what a coordinator does by hand, taken from evidence, not memory: the coordinator skill's own
  procedure, the delivery logs of a real team, and the issues above.
- For each item: how often it is done, what it costs in turns, whether teamchat could do it, or make it checkable.
- Each worthwhile proposal filed as its own issue, found by searching open and closed issues first, linked here.
- The result ranked so the owner can choose what to build.

## Non-Goals

- Building any proposal here: each gets its own plan when the owner picks it.
- Changing the coordinator's authority: it directs the work and approves nothing.

## Tasks

### Phase 1: gather

- [x] ✅ **Task 1.1**: the steps of the coordinator skill (`internal/member/kit/coordinator.txt`) as a table of
  what the coordinator does and what teamchat does for it today: [ANALYSIS.md](ANALYSIS.md).
- [ ] ⬜ **Task 1.2**: after Plan 00008's turn counters exist, measure which coordinator actions take the most
  turns in a recorded log.
- [x] ✅ **Task 1.3**: all open and closed issues were read by title and the nearest by body; what each already
  proposes is in the table's last column of [ANALYSIS.md](ANALYSIS.md).

### Phase 2: propose

- [x] ✅ **Task 2.1**: the two gaps with no issue are filed after searching open and closed issues:
  [105](https://github.com/LongTermSupport/lts-agentic-teamchat/issues/105) (launch brief) and
  [106](https://github.com/LongTermSupport/lts-agentic-teamchat/issues/106) (seat request item); a comment on issue 103 links both.
- [x] ✅ **Task 2.2**: the ranked list is in [ANALYSIS.md](ANALYSIS.md).

### Phase 3: report

- [ ] ⬜ **Task 3.1**: report the ranked list to the coordinator for the owner, and close issue 103 only on the
  owner's word.

## Success Criteria

- [ ] Every proposal is an issue, linked from issue 103, with no duplicate of an existing one.
- [ ] The owner has one ranked list to choose from.

## Delivery & Milestones

- The review is done except Task 1.2, which waits on Plan 00008's counters, and Task 3.1, the report to the
  coordinator for the owner.

## Owner decisions

- **Task 3.1, the ranked list and issue 103:** decide which proposals of the ranked list in [ANALYSIS.md](ANALYSIS.md) are built, and whether issue 103 closes. Options: (a) the owner picks from the list and issue 103 closes on the owner's word once the picks are filed; (b) close it now with the list as delivered. Recommended: (a).
