# Plan 00018: failed delivery record

**Status**: In Progress (Tasks 1.1 to 1.5 are built and on main, the independent review is done and the success criteria are ticked; release remains)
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
no output means at least one store was reached and none held a newer failure; a host that reaches
no store at all exits 3 and says so, for that is no none.

| Key      | Meaning                                                      |
| -------- | ------------------------------------------------------------ |
| `v`      | 1; an unknown future value is refused loudly by the consumer |
| `team`   | the team ID                                                  |
| `seat`   | the addressee's full seat ID (never a nickname)              |
| `reason` | `bounced` or `no-receipt`                                    |
| `at_ms`  | when teamchat decided it failed, ms since the epoch          |
| `item`   | the send's event ID, a dedupe key                            |

- No message text and no screen content. Keys are only ever added within `v` 1, never changed.
- One record per (`item`, `seat`), written once within the 256 bound. A later receipt never rewrites or clears it.
  Only failures are recorded.
- The records sit in their own file in the member's seat state directory (`failures.jsonl`, one
  JSON record per line, beside `store.json`, never inside it), bounded to the newest 256, replaced
  whole by temp file and rename. They are an internal detail: a consumer uses the verb, never the
  files. The running member writes its sent rows to `store.json` (`paths.Seat.Store`, written by
  `state.StoreWriter.Write` from the engine's `changeLocked`); the failure record is written first
  in that same change, so a failed write of either is retried and the dedupe keeps one record.
- The record is an add-on and never stops the store. The member's writer reads its own file as
  the reader does; when it does not read cleanly (a line dropped, a file over the cap or one the
  reader refuses) the writer moves it whole to `failures.jsonl.aside-<ms>`, starts a fresh file
  with the new record and says so once in the engine's log. A name taken in the same millisecond
  gets a counter, never replaced; the newest 5 set-aside files are kept. A file that cannot be
  moved aside is left as it is: that record is skipped, the store write goes on, and the skip is
  named in the log. The file is set aside only when its content or ownership is at fault (a dropped line, a
  read refused for owner or type); any other read error (I/O, no descriptor) skips the record and
  leaves the file in place, so a consumer's dedupe history survives. A failure to write the record
  is a skip too. The only errors of the record that stay
  fatal are the caller's own faults: a seat lock no longer held, a team that does not parse, an
  invalid record. The reader verb stays fail-fast. A skipped record is lost; the count of them
  lives only in the member process's memory, so `teamchat failures` cannot show it and no file is
  invented for it: each skip's log line carries the running count since the process began. No reader opens a `.aside-` file. The
  reader stays fail-fast: a bad line is dropped and named, an unreadable store is a problem and
  exit 3. The prior for a change is the store held in memory, which is the one loaded from disk at
  the start, so a row already failed before a restart is never recorded again.
- Ownership: the reader requires each seat directory (mode 0700) and file (regular) to be owned
  by the calling user. On the development laptop a live container session's seat directory and
  files are owned by the host user's uid (directory 700, files 600, no mapped sub-uid), so the
  check holds; the read-only `stat` of the directory and its files, with `id -u`, re-checks it
  elsewhere.
- `at_ms` is the WRITE time of the record, never earlier than the record before it in the same
  store. A consumer re-reads with a 60 s overlap and dedupes by (`item`, `seat`).
- A session seat directory is mounted read-write into a container, so a record is untrusted
  input. The reader validates each: `v` 1, the team the directory's, the seat a handle
  (`proto.ParseHandle`), the reason `bounced` or `no-receipt`, `at_ms` positive, the item an event ID, the line at most 1 KiB. A record that fails is dropped and named
  on stderr; the cap of 256 is enforced at read, per store, keeping the newest.
- A record dated ahead of the clock (the clock stepped back) is kept, never dropped: it is read
  with `at_ms` set to now, so a consumer's high-water mark never passes now, and a note on stderr
  counts those more than two minutes ahead; the exit does not change, for the data is whole. The
  writer reads by the same rule, so such a line does not set the file aside. The next write
  persists the clamped time over the original, so "never rewritten" holds for a record's
  existence, not for its `at_ms`; a clamped record reads at now on every poll while the clock is
  behind it, and the consumer's dedupe by (`item`, `seat`) covers that repeat.
- It must run from a plain host process, not inside a seat session: `--all-members` reads every
  member store of the host, or `--member <seat>` (repeatable, a full seat ID) names some, so a
  named seat with no store found is an error. Stores are found by grammar through the `paths`
  constructors and parsers: the host member's seat state root (`Layout.State`, a team directory
  each), and the owner's seat store `SeatStore(XDG state home)`, whose session seats are
  `sessions/<session>/<team>` and pool seats `pool/<checkout>/<team>/<seat>`; never `released/`,
  never an `*.aside-*` or `*.new-*` entry. `--state <dir>` (repeatable here; `seat set-aside --state` takes one) names a seat state root of team directories instead. A directory name that does not
  parse is named on stderr and not read. A directory that vanishes between listing and opening is
  a race and skipped quietly; any other failure (permission, wrong owner or mode, a bad file, a
  wrong team) is named on stderr. The verb prints the records of every readable store, names each
  unreadable one and exits 3, so "output and exit 3" is partial data. It prints `reached N stores` on stderr. Stores of another OS user, of an LXC guest and a container's own state are
  not reachable from a plain host process and are never reported as none; the usage text says so.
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

- [x] ✅ **Task 1.1** (settled as the contract above; evidence `paths/paths.go` `HomeLayout`,
  `Layout.Seat`, `Store.Session`, `Store.PoolSeat`, `paths/member.go` `StateSeat`, and
  `member/state/writer.go` `StoreWriter`): Settle how the verb enumerates the member stores of a host from teamchat's
  own layout (`paths.Layout`, `StateSeat`), and what it does for a store it cannot read: an
  unreadable store is named on stderr and the exit is non-zero, never skipped (Fail Fast).
- [x] ✅ **Task 1.2** (`internal/failures`, built with the host collector): Tests first: a pure `failures` package with the record, its encoding, the
  bound of 256, once per (`item`, `seat`), `--since` filtering and the merge across stores.
- [x] ✅ **Task 1.3** (`internal/member/engine/failrecord.go`, the diff taken in `changeLocked`, the
  record written first through `state.StoreWriter.AddFailures`): The member writes a record when a sent row reaches `bounced`, and when the
  receipt warning stamps a row (`WarnedMS`), once each. Fakes only, no network.
- [x] ✅ **Task 1.4** (`member/cli/failures.go`, exit 3 for partial data; the kit skills are for
  agents and a host verb is documented by `teamchat help failures` alone): The verb `teamchat failures` in `member/cli` (thin `cmd`, one `run`), its
  usage text and the kit documentation.
- [x] ✅ **Task 1.5** (`qa/rules/failuresfile.go`, analyzer `project_failures_file`, proven on a
  fixture, the repository swept clean; it is run by go-qa through the driver, which this build
  did not run): A detector (Defence Before Fix) that fails any other package reading the
  failures store directly, so the verb stays the one interface.

## Success Criteria

An independent reviewer read what the tests assert, not their names, and ran nothing.

- [x] A bounced send and a send with no receipt each yield exactly one record, with the keys above
  and nothing else. (`TestFailureRecordedOnceForANoReceiptWarning`, `TestFailureRecordedOnceForABounce`,
  and for the keys and nothing else on the line `TestEncodeIsOneLinePerRecordWithTheContractKeys`)
- [x] A second receipt, a restart or a repeated warning yields no second record.
  (`TestFailureRecordedOnceForABounce`, `TestNoFailureRecordedForRowsAlreadyFailedWhenTheMemberStarts`,
  `TestAddIsOncePerItemAndSeat`, `TestABounceAfterANoReceiptWarningKeepsTheOneFirstRecord`)
- [x] `teamchat failures --since` returns only newer records, oldest first, from every member
  store of the host, and exits non-zero naming a store it could not read.
  (`TestFailuresPrintsRecordsOldestFirstFromAPlainHostProcess`,
  `TestFailuresNamesAnUnreadableStoreAndExitsThree`, and for a host that reaches none
  `TestFailuresReachingNoStoreIsExitThreeAndNamed` with its healthy counterpart
  `TestFailuresASeatDirectoryWithNoFailuresFileIsExitZeroWithNoOutput`)
- [x] Coverage at the floor and the Go gate green; an independent review has read the diff. (The
  full-suite run on `main`, which includes the coverage stage, passed at the merge that holds the
  last test; the reviewer read the diff. One earlier full-suite run of `main` failed on an
  end-to-end test of an absent session, a 30 second timeout in code this plan did not touch; it
  is tracked in issues 2 and 143.)

## Delivery & Milestones

- Contract agreed with the consumer's seat, 14 Dec 2026; the owner's direct request, so exempt
  from the usage throttle. Build order: this plan, an independent review, then release.
