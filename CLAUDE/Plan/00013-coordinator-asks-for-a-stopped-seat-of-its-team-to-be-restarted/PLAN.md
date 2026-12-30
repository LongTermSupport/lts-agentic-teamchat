# Plan 00013: coordinator asks for a stopped seat of its team to be restarted

**Status**: In Progress
**Created**: 2026-12-09
**Owner**: dev
**Priority**: Medium

## Overview

A team's human owner asked that coordinators be able to restart seats that are on the team but not
running. No verb does this today: starting a seat is host-side, and a coordinator is a seat with no
host authority. [Issue 113](https://github.com/LongTermSupport/lts-agentic-teamchat/issues/113)
holds the design and the host administrators' answers.

The design keeps host power out of the seat. The coordinator sends a closed typed request in the
team's meta room naming one seat of its own team; nothing in it is run. The host's unit reads the
meta room by sync with a read-and-receipt identity, judges the request against its own records (the
sender is the verified coordinator, the target is a seat the host declares as allowing restarts,
the target is not the sender, the target is not running), starts the seat through the existing
one-seat start, and posts a receipt. The host half is built by the host's administrators in their
own plan. This plan is the teamchat half: the verb, the typed events, the check the host runs on
them, and one change on the LXC start path.

## Goals

- A coordinator sends one restart request for one seat of its own team, and gets a receipt or an
  unanswered report.
- A function in the published API turns a meta-room event and the team's verified roster into a
  request or a named refusal, so the host judges the sender and target by the same code the team
  uses.
- A sub-agent cannot send the verb; a worker cannot send it; a coordinator cannot name itself.
- An LXC seat started with `--resume-recorded` and no recorded conversation is refused, unless the
  seat is marked for a fresh start (the ccy behaviour).

## Non-Goals

- The host half: the declaration marking which seats allow a restart, the read-only sync identity,
  the start itself, the "done" check. Those belong to the host's administrators.
- Restarting a coordinator, a seat on the owner's laptop, or a seat of another team.
- Coordinator failover (Plan 00002).

## Decisions

- **D1. The request is data.** It names a seat handle and nothing else; no command, path or
  environment. Defaults here; the owner may change.
- **D2. Judged twice.** The verb refuses on send (sender is a non-parked coordinator, target is a
  member of the roster that is not the sender); the host judges again from the same function on its
  own records. Neither trusts the other.
- **D3. The meta room carries it,** as a typed event with a receipt event type, so the existing
  meta-room reader sees both.
- **D4. A fresh start is explicit.** `--resume-recorded` on an LXC seat with nothing recorded is a
  named refusal unless the seat is declared `fresh_if_no_conversation` (the existing optional
  boolean, false when absent; ccy seats already declare it). The host administrators' answer on
  issue 113: it is never cleared; it stays declared, and the guest allows a fresh start only
  when resuming finds nothing, so the host tracks nothing. It is set only by the declaration,
  never by a request.
- **D5. The receipt's sender is declared per host.** The host administrators' answer on issue 113:
  not the admin account; each host's declaration names its own receipt sender (bus credentials
  stay off the coordinator's machine), and no host unit talks to the bus yet. The judge and the
  coordinator's view read a receipt only from the sender the team record names for that host.

## Tasks

### Phase 1: the request and the check

- [x] ✅ **Task 1.1**: Pin the meta room today (its event types, who may post, what a reader
  decodes) with tests, so the request adds to it and changes nothing else. (Done:
  `TestVerdictMetaPinned`, `TestMetaKeysAreMetasOwn` in `proto/meta_test.go`, plus a routing corpus
  file; they pass on the unchanged code.)
- [x] ✅ **Task 1.2**: The typed request and receipt events in `proto` (`RestartRequest`,
  `RestartReceipt`), encode and decode with frozen fixtures; an unknown field or a second seat is
  a refusal. (Done: `proto/restart.go`, keys `teamchat.restart` and `teamchat.restart_receipt`
  added to the meta keys; fixtures in `proto/testdata/restart/`. The meta judge drops a request
  from anyone but the coordinator, and a receipt from every roster sender, since the host is no
  roster member.)
- [x] ✅ **Task 1.3**: `proto.JudgeRestart(roster, event)`: the sender is the verified non-parked
  coordinator, the target is a roster member that is not the sender and not a coordinator, the
  event is well formed; every refusal named. Table test, one row per refusal and a control row.
  (Done as `JudgeRestart(roster, sender, req) (reason, ok)` in `proto/restart.go`; a parked
  target is refused too.)

### Phase 2: the verb

- [x] ✅ **Task 2.1**: The `restart` verb (`member/cli`, `internal/member/wire`,
  `internal/member/engine`): coordinator only, posts the event in the meta room, prints the
  request id; refused on send by the same check. Verb tests first. (Done: `Composer.Restart` in
  `proto`, the `restart` send kind to the meta room in `member/state`, `wire.OpRestart`, the
  engine's `restart.go`; a queued request is judged again at its post.)
- [x] ✅ **Task 2.2**: The sub-agent table row (`internal/member/subagent/classify.go`) as denied;
  the existing test that fails on an unclassified verb proves it. (Done in its own commit; the
  table's reverse check passes once the verb of 2.1 exists.)
- [x] ✅ **Task 2.3**: The coordinator sees the receipt, or after a bound an unanswered note, in
  `teamchat status` and the delivery; the bound is a roster limit with a default. A receipt counts
  only from the sender the team record names for that host (D5). (Built: the request is a row of
  the sent list for its seat, so `status '<id>'`, the delivery's STATUS section and the
  `no receipt:` fact carry it; the bound is the roster limit `restart_receipt_s`, default 300,
  60 to 3600; the team record gains the optional member field `receipt_sender`, and the receipt is
  read from the meta room only from that sender, per request against its seat. The declaration
  side writing `receipt_sender` into a team record is Task 4.3.)

### Phase 3: the LXC start path

- [x] ✅ **Task 3.1**: `teamchat run --resume-recorded` with no recorded conversation on an LXC
  seat is refused by name unless the session environment names a fresh start
  (`TEAMCHAT_FRESH_START=1`, see Task 3.2); ccy behaviour unchanged (today it starts fresh with a
  note, `internal/member/agent/agent.go`). The seat's unit text is frozen and runs inside the
  container, which cannot read the host's root-only record, so the host hands the fact to the
  guest through the session environment file the unit already names (`EnvironmentFile=`), which
  the host's start path writes on every start (`internal/host/lxc/restart.go`). Test first.
- [x] ✅ **Task 3.2**: The declaration key `fresh_if_no_conversation` on an LXC member is read
  and carried in the team's input (`declare`), `lxc apply` records it
  in the seat's entry of the host's record (`host/lxc/lxcstate` `Entry`, written only when true,
  so an old record reads as not set and keeps its bytes), and the host's start path writes
  `TEAMCHAT_FRESH_START=1` into the seat's session environment file from that entry. The file
  itself cannot hold the fact: it lives under `/run`, which is emptied at every boot, and every
  start rewrites it, so the record is the one place that survives. Test first, with a frozen
  fixture of the entry and of the file; nothing is read from a request.

### Phase 4: documentation and review

- [x] ✅ **Task 4.1**: A page for a team owner and for the host's administrators: the event shapes,
  what the host must check, what a refusal says: [docs/restart-requests.md](../../../docs/restart-requests.md).
- [x] ✅ **Task 4.2**: An independent review of the whole diff; every blocking finding resolved.
  Done by a reader who had not written it: no blocking defect in the code. Its three notes: the
  page described the host half as if built here (corrected: it is the host administrators' and
  outside this repository); the fresh-start fact is read from the keeper's own environment, so a
  seat that runs its own start line could grant itself the leave, which only starts it fresh
  (accepted: nothing a request or the roster carries can reach it); and a parked coordinator
  passes the member-side judge, since the host's `JudgeRestart` is the one check for it, so it
  holds only once the host half lands.
- [x] ✅ **Task 4.3**: The declaration and record side of Decision D5: the team key
  `receipt_senders` (member handle to an account localpart; `declare/receiptsenders.go`, carried in
  `team.json`, written only when declared) and `apply.DeriveRoster` writing the roster member's
  `receipt_sender` from it. Purely additive: no existing fixture changed; the roster fixture
  `proto/testdata/roster-receipt-sender.json` already froze the member field.

## Success Criteria

- [x] A coordinator's request for a declared seat of its team reaches the meta room and the host
  function judges it; a worker, a sub-agent, a self-target and another team's seat are each refused
  by name.
- [x] An LXC seat with no recorded conversation is not started fresh unless marked.
- [ ] Every new test was seen red before its code; the go-qa gate is green. (The gate is green on
  `main`. A red run is recorded in the journal for Tasks 3.2 and 4.3 only, and cannot be shown
  after the fact for the others: closing the plan needs the owner to accept that.)

## Delivery & Milestones

- Issue 113 and the host administrators' agreement to build the host half (on the issue).

## Owner decisions

- **Task 4.3, the `receipt_sender` writer:** the writer unit is the admin and `declare` side that writes the optional member field `receipt_sender` into a team record (frozen fixture), the one thing that makes a receipt count (Task 2.3); it needs no owner decision to start, because D5 is settled by the host administrators' answer on issue 113, so it waits only on the host half. Decision for the owner: when to build it. Options: (a) now, ahead of the host half, so the host administrators have a field to name; (b) with the host half. Recommended: (a).
