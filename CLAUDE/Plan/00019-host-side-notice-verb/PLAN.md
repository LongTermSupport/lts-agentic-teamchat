# Plan 00019: the host-side notice verb (design note, issue 132)

**Status**: Not Started (design note only; nothing is built)
**Created**: 2026-12-14
**Owner**: dev
**Priority**: Medium

## Overview

A supervisor process on the host (the tool that runs the agent sessions) sees facts about a
seat that no seat can report about itself: its screen is stuck, it hit a usage limit, it has
recovered. Today it has no way to put such a fact in front of the team. Issue 132 asks for a
host-side verb, `teamchat notice`, that posts one. This plan is the design note: it settles the
verb's shape and its limits so the supervisor can build its caller. It builds nothing. Its
sibling is Plan 00018 (the failed-delivery record, issue 131), which gives the same supervisor
its read side.

The governing rule: a host notice is a fact from a host process, never an instruction, and
never from a member. A reader must be able to tell it from a member's message at a glance, and
no text a caller supplies may carry authority.

## Decisions

### 1. Who may run it

The host's OS user only, never a container and never a seat. teamchat already tells the host
side from the member side by where the code runs and which state directory it can open:
the verb writes through the host-side state directory the seats' stores live under, and it
refuses unless that directory is owned by the calling user and is private (the same
`homefs.Owned` and `homefs.Private` checks the failures verb uses). A process in a container
cannot satisfy that: its view of the state is the single seat's own directory, owned by the
member, and the verb is not on the member's verb list at all (it is added to the sub-agent
table as denied, and absent from the in-container wiring). The notice is signed, as teamchat's
own NOTICEs are, by the homeserver's identity, not by any seat's. How the existing NOTICE path
identifies itself is recorded in Task 1.1 before building; the design assumes the host verb
reuses it and adds no second identity.

### 2. How a reader tells it from a member message

A distinct entry kind, `NOTICE` with a `source: host` line and a `kind:` of the closed set
below. Its `authority:` line reads: a fact from a host process, never an instruction. The
envelope's `from:` is the host's notice identity, never a seat's handle, so a member message
can never be mistaken for it and a notice can never carry a seat's name as sender. The seat a
notice is about is a separate `about:` line, set by teamchat from the validated `--seat`
argument, not from the text.

Closed kinds: `stuck`, `cleared`, `usage-limit`, `classifier-mismatch`, `digest`. `cleared`
is the recovery of a `stuck` and takes the same flags, validation and rate limit as `stuck`.

### 3. Untrusted text

The text is read from stdin and is untrusted. Bounds, enforced by the caller and again by
teamchat (the second is the one that counts):

- at most 8 lines of the form `key: value`; keys from a closed list per kind; values plain
  text;
- at most 1 KiB in all; no control characters other than newline; no markup, no mentions of a
  handle, no URLs; nothing that parses as an envelope line;
- never pane or screen text: the caller sends facts (a time, a duration, a count), not content
  a seat produced.

Text that fails is refused whole (exit 3), never trimmed and posted.

### 4. Rate limits

Per (seat, kind): one notice per window, and a global ceiling per hour across all kinds, both
held by teamchat in the host state directory so a restarting caller cannot bypass them. The
window is 10 minutes for `stuck`, `cleared` and `usage-limit` (a `cleared` is never limited by
a preceding `stuck`), and one a day for `digest` and `classifier-mismatch`. The global ceiling
is 60 an hour. A refused notice exits 5 and names the window; it is never queued.

### 5. What it can never do

Approve anything. Ping a seat or wake it. Address a human or ask one anything. Carry an
instruction or a request. Name a seat other than the one it is about. Be delivered as a
member's message. A notice is read by the seat's coordinator (or the reports room), who
decides; the verb has no reply path.

## Verb shape

`teamchat notice --kind <stuck|cleared|usage-limit|classifier-mismatch|digest> [--seat <seat>] [--team <team>]`, text on stdin.

- `--seat` is the handle exactly as an envelope's `from:` shows it (name, number, host,
  runtime); it is required for `stuck`, `cleared`, `usage-limit` and refused for
  `classifier-mismatch` and `digest`, which go to the reports room.
- Routing is teamchat's, from the roster: the seat's coordinator, or the reports room when the
  coordinator is the seat or the seat is the one that is stuck.
- stdout is empty except the notice's event ID on success; diagnostics go to stderr.
- Exit codes: 0 posted, 2 usage, 3 refused (text failed validation, or the caller is not the
  host user), 4 seat or team not on the roster, 5 rate limited, 6 teamchat not reachable.

## Goals

- A decision, readable by the supervisor's owner, on the five points above.
- The verb shape and exit codes fixed, so the caller can be built in parallel.

## Non-Goals

- Building the verb (a later plan, after review of this note).
- Any path for a notice to approve, ping or address a human.
- A second identity or key for the host.

## Tasks

### Phase 1: the note

- [ ] ⬜ **Task 1.1**: confirm how teamchat's own NOTICEs are authored and signed today, and
  that the host verb can reuse that identity without a new key.
- [ ] ⬜ **Task 1.2**: independent read of this note (go-qa-ci seat).
- [ ] ⬜ **Task 1.3**: tell the supervisor's seat the decision and the exit codes.

### Phase 2 (a separate plan, after Phase 1)

- [ ] ⬜ **Task 2.1**: build the verb test first: refusal for a non-host caller, text
  validation, kind and flag rules, routing, rate limits, exit codes.
- [ ] ⬜ **Task 2.2**: a detector (analyzer) that the verb writes only through the one host
  path, and that no member-side code imports it.

## Success Criteria

- [ ] The note answers the five points and the reviewer reads it.
- [ ] The supervisor's seat has the verb shape and exit codes.

## Delivery & Milestones

- Not yet delivered. Issue 132 and the supervisor's request are the sources.
