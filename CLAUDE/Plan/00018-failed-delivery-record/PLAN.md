# Plan 00018: failed delivery record

**Status**: Not Started (contract agreed with the consumer; nothing built)
**Created**: 2026-12-14
**Owner**: dev
**Priority**: High (the owner asked for the stuck-screen detector directly)

## Overview

Issue [131](https://github.com/LongTermSupport/lts-agentic-teamchat/issues/131) asks teamchat to
tell a local consumer when a delivery failed. The consumer is the ccy stuck-screen detector
(lts-agentic-ccy#188): on a failed delivery to a seat it reads that seat's screen at once instead
of waiting for its sample window. teamchat only reports the failure; what it means, and any
relaunch or failover, stays in ccy.

A member already knows: it tracks every send's receipts (`member/state/sent.go`: delivered,
bounced, held, recorded) and warns once when no receipt comes within the team's `receipt_warn_s`
(`internal/member/engine/receiptwarn.go`). This plan records those two outcomes as failure
records and exposes them through a verb. The consumer calls the verb and never reads teamchat's
files.

## The contract (agreed with the consumer)

`teamchat failures --since <ms> [--team <team>]` prints to stdout, one JSON object per line,
oldest first, only records with `at_ms` greater than `<ms>`. Diagnostics go to stderr. Exit 0 with
no output means none.

| Key      | Meaning                                                      |
| -------- | ------------------------------------------------------------ |
| `v`      | 1; an unknown future value is refused loudly by the consumer |
| `team`   | the team ID                                                  |
| `seat`   | the addressee's full seat ID (never a nickname)              |
| `reason` | `bounced` or `no-receipt`                                    |
| `at_ms`  | when teamchat decided it failed, ms since the epoch          |
| `item`   | the send's event ID, a dedupe key                            |

- No message text and no screen content. Keys are only ever added within `v` 1, never changed.
- One record per (`item`, `seat`), written once. A later receipt never rewrites or clears it.
  Only failures are recorded.
- The records sit in the member's own store, bounded to the newest 256. They are an internal
  detail: a consumer uses the verb, never the files.
- It must run from a plain host process, not inside a seat session: `--all-members` reads every
  member store of the host, or `--member <seat>` (repeatable) names some. If a store is not
  reachable from the host, the consumer runs the verb inside that seat; Task 1.1 settles which.
- Host-wide, as the consumer asked: the coordinator is usually the sender, and any member may
  have messaged the stuck seat. The verb returns the failures of every member store on the host
  that teamchat itself owns, merged and de-duplicated by (`item`, `seat`). How the verb finds
  those stores is Task 1.1.

## Goals

- A failed delivery yields one record naming the addressee seat, the reason and the time.
- The consumer reads records only through `teamchat failures`; no private file is a contract.
- A record carries no text a sender wrote, so nothing reaches an agent as an instruction.

## Non-Goals

- Any reaction to a failure: reading a screen, notices to a coordinator, relaunch, failover wait.
- A clear or recovery record; the consumer judges the screen itself.
- Recording failures for rooms other than the main room's sends.

## Tasks

### Phase 1: the record and the verb

- [ ] ⬜ **Task 1.1**: Settle how the verb enumerates the member stores of a host from teamchat's
  own layout (`paths.Layout`, `StateSeat`), and what it does for a store it cannot read: an
  unreadable store is named on stderr and the exit is non-zero, never skipped (Fail Fast).
- [ ] ⬜ **Task 1.2**: Tests first: a pure `failures` package with the record, its encoding, the
  bound of 256, once per (`item`, `seat`), `--since` filtering and the merge across stores.
- [ ] ⬜ **Task 1.3**: The member writes a record when a sent row reaches `bounced`, and when the
  receipt warning stamps a row (`WarnedMS`), once each. Fakes only, no network.
- [ ] ⬜ **Task 1.4**: The verb `teamchat failures` in `member/cli` (thin `cmd`, one `run`), its
  usage text and the kit documentation.
- [ ] ⬜ **Task 1.5**: A detector (Defence Before Fix) that fails any other package reading the
  failures store directly, so the verb stays the one interface.

## Success Criteria

- [ ] A bounced send and a send with no receipt each yield exactly one record, with the keys above
  and nothing else.
- [ ] A second receipt, a restart or a repeated warning yields no second record.
- [ ] `teamchat failures --since` returns only newer records, oldest first, from every member
  store of the host, and exits non-zero naming a store it could not read.
- [ ] Coverage at the floor and the Go gate green; an independent review has read the diff.

## Delivery & Milestones

- Contract agreed with the consumer's seat, 14 Dec 2026; the owner's direct request, so exempt
  from the usage throttle. Build order: this plan, an independent review, then release.
