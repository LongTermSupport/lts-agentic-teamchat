# Plan 00019: the host-side notice verb (design note, issue 132)

**Status**: In Progress (design note only; nothing is built)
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

The host's OS user only, never a container and never a seat. Be exact about what this proves.
The ownership and privacy checks on the host state directory (`homefs.Owned`, `homefs.Private`,
as the failures verb uses) prove only that the caller can open that directory. They do not prove
the caller is "the host": a process of the host user, or a container with the host state
directory mounted, would pass. The real boundary is therefore **which processes can reach two
things**: the host state directory, and the credential used to post. Both must be unreachable
from every seat directory (seat directories are mounted read-write into containers and hold a
password file), so the verb's rate-limit state and its posting credential live outside any seat
directory, and no seat directory is ever the place a limit is counted. The verb is also absent
from the member's verb list (denied in the sub-agent table, absent from the in-container
wiring). `cmd/teamchat` is the member binary, whose verb list must not carry it, and
`cmd/teamchat-admin` is the host program; which of the two hosts the verb is for Task 1.1 to settle. A seat's own tool running on the host as the host user can run the verb: that is the
accepted trust boundary, and the supervisor is the only intended caller. The notice is posted as
the team's machine-alert account (Decision 6), never as a seat and never as the admin. The host
user holds no token for it: the verb asks the admin's serve path, which holds the alert token in
the admin state and posts it, with that path's caller class (root) as the gate. The rate-limit state
is in the admin state too, under no seat directory, or a member could reset its own limits.

### 2. How a reader tells it from a member message

A distinct entry kind, `ALERT` (its own name, never `NOTICE`, which means the admin's or a
member's fact about itself and which the judge's admin and member-notice checks key on), with a
`kind:` of the closed set below. Its `authority:` line reads: a fact from a host process, never
an instruction. The envelope's `from:` is the team's machine-alert account (Decision 6), never a
seat's handle, so a member message can never be mistaken for it and an alert can never carry a
seat's name as sender. The seat a
notice is about is a separate `about:` line, set by teamchat from the validated `--seat`
argument, not from the text. The `about:` value is only ever rendered from the roster entry the
argument matched, never echoed from the argument, so no control character or lookalike handle
can reach it.

Closed kinds: `stuck`, `cleared`, `usage-limit`, `classifier-mismatch`, `digest`,
`detector-down`. `cleared` is the recovery of a `stuck` and takes the same flags, validation and
rate limit as `stuck`. `detector-down` says the supervisor's detector cannot start, so no seat is
being watched: it names no seat (`--seat` refused), goes to the team's coordinator, is limited
per (team, kind) with a 10 minute window, and carries one key, `why`, taken from a closed set of
codes the verb's usage text lists (never a free sentence; the reader's wording is fixed by
teamchat from the code).

### 3. Untrusted text

The text is read from stdin and is untrusted. Bounds, enforced by the caller and again by
teamchat (the second is the one that counts):

- lines of the form `key: value`, at most 8 for every kind except `digest` (below); the keys
  are a closed list per kind, and each key has a grammar, never "plain text";
- at most 1 KiB in all; no control characters other than newline; no markup, no mentions of a
  handle (the digest's seat lines are the one checked exception), no URLs; nothing that parses
  as an envelope line;
- never pane or screen text: the caller sends facts (a time, a duration, a count), not content
  a seat produced. A value that originated on a screen is accepted only in its grammar's shape.

Key table (the one both sides build to):

| key          | grammar                                                                                                                                              | kinds                                            |
| ------------ | ---------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------ |
| `cause`      | closed set, fixed by the verb's usage text                                                                                                           | stuck, cleared                                   |
| `class`      | closed set, fixed by the verb's usage text                                                                                                           | stuck, cleared, usage-limit, classifier-mismatch |
| `since`      | a duration (digits and one of s, m, h)                                                                                                               | stuck, cleared, usage-limit                      |
| `now`, `was` | a closed set (the screen classes, and `ended` for a session that ended rather than recovered)                                                        | cleared                                          |
| `reset`      | a closed regexp shared by both sides: a clock time (`3pm (UTC)`, `Mon 9:00am`) or a span (`2 hours`, `1 hour 30 minutes`); never converted to a date | usage-limit                                      |
| `version`    | digits and dots, at most 20                                                                                                                          | classifier-mismatch                              |
| `count`      | digits, at most 4                                                                                                                                    | classifier-mismatch, digest                      |
| `at`         | an RFC 3339 time no more than 24 hours old and no more than 60 seconds ahead (the moment the fact was true)                                          | any                                              |
| `seat`       | one roster handle, checked by teamchat against the roster                                                                                            | digest only                                      |

A `digest` is a `count:` line plus at most 40 `seat:` lines, each a handle teamchat checks
against the roster (an unknown handle refuses the whole notice). A handle is about 50 bytes, so
the byte bound for a `digest` is 4 KiB (every other kind keeps 1 KiB): a caller with more than
40 seats sends the first 40 and the true count. No excerpt of any screen is carried by any kind; a caller that holds one drops it.

The closed sets and the keys per kind (the usage text of the verb lists exactly these):

- `cause`: `unreadable`, `prompt`, `usage-limit`, `abnormal`, `stalled` (why the seat counts as
  stuck).
- `class`, `now`, `was`: the screen classes `normal`, `abnormal`, `usage-limit`, `ended`,
  `launcher-prompt`, `unreadable` (`class` is the class the seat is on; `now` and `was` are the
  classes after and before a recovery, and `ended` there means the session ended).
- `since`: a duration of digits and one of `s`, `m`, `h` (`30s`, `12m`, `2h`), never a date.
- keys per kind: `stuck`: `cause`, `class`, `since`, `at`. `usage-limit`: `class`, `since`,
  `reset`, `at`. `cleared`: `cause`, `now`, `was`, `since`, `at`. `classifier-mismatch`:
  `class` (required), `version` (optional) and `count` (optional, the number of seats that
  flipped). `digest`: `count` and up to 40 `seat` lines. `detector-down`:
  `why`. Any other key refuses the whole notice. `at` is optional and defaults to the moment the
  verb runs.
- A stuck reminder has no key of its own: it is another `stuck` and obeys the window, so a
  caller that reminds every 15 minutes posts every time (the window is 10 minutes) and one that
  reminds more often is refused with exit 5.
- `--id` is one token per episode (the seat and the episode's start), at most 80 characters of
  letters, digits, dot, underscore and hyphen.

The `reset` shape, one closed Go RE2 pattern, case-insensitive, matched against the whole value
of at most 40 characters. Weekdays and zones are closed lists. teamchat's copy of this text is
the authority and a teamchat test pins it exactly; the supervisor's copy is tested to match it.
The pattern's `\s` also matches a line break, so the verb refuses any control character
(carriage return, line feed or any other) inside a value before it applies any pattern, for every
key; the newline the text allows is only the one between lines. The test corpus must refuse a
weekday-prefixed long token (`monxyz...`), `(pass)`, and thirty
letters after a weekday. A zone outside the list is reported to this plan's owner, and the list
grows here first:

```
(?i)^(?:(?:monday|mon|tuesday|tues|tue|wednesday|wed|thursday|thurs|thu|friday|fri|saturday|sat|sunday|sun)\s+)?\d{1,2}(?::\d{2})?\s*(?:am|pm)(?:\s*\((?:utc|gmt|bst|cet|cest|est|edt|cst|cdt|mst|mdt|pst|pdt)\))?$|^\d{1,3}\s*(?:hours?|hrs?|minutes?|mins?|days?)(?:\s+\d{1,2}\s*(?:minutes?|mins?))?$
```

It accepts `3pm`, `3pm (UTC)`, `Mon 9:00am`, `Monday 9am (BST)`, `2 hours`, `90 minutes`,
`1 hour 30 minutes` and `3 days`, and refuses anything with a date, a month name, a year or
other words around the time. The `why` codes for `detector-down` are a closed set: today only
`state-unusable` (the state file is there and is not one this version can use); a new code is
added to this note first.

Text that fails is refused whole (exit 3), never trimmed and posted.

### 4. Rate limits

Per (seat, kind) for the seat kinds and per (team, kind) for `digest` and `classifier-mismatch`
(they name no seat): one notice per window; a per-seat ceiling of 12 an hour across kinds, so
one flapping seat cannot starve the rest; and a global ceiling per hour across all kinds. All are
held by the admin side in the admin state (one home for them, outside any seat directory) so a
restarting caller cannot bypass them. The admin side's refusal is the one that counts for the
rate: the judge, which reads event timestamps per reader and so can differ between readers,
drops only a grammar break or an obvious ceiling, never a window edge. The windows match the supervisor's own cadence, which is the consumer to
build against: 10 minutes for `stuck`, `cleared` and `usage-limit`, 10 minutes for `digest`, and
one hour for `classifier-mismatch`. The global ceiling is 60 an hour. A refused notice exits 5
and names what refused it: `window <kind>` for a per-kind window, `ceiling` for the global
ceiling. The verb never queues; the caller decides what to retry.

Flapping: a `stuck` that follows a `cleared` for the same seat is always allowed, whatever the
window (and the reverse), so stuck, cleared, stuck inside ten minutes posts all three. The
window only limits repeats of the same kind. Otherwise the coordinator would believe a seat
fine that is stuck again.

Delivery is at least once. A notice can post and the caller still see exit 6 (the reply lost),
and the caller retries on its next cycle, so duplicates are possible; the verb accepts an
optional `--id <token>` (the caller's stable id for the episode, bounded and plain), and a
repeat of the same id posts nothing and exits 0 with the first notice's event ID: the first
text wins and a later text under the same id is ignored, and an id is remembered for the kind's
window. A notice that is rate limited and retried late carries `at:` (the time it was meant for,
validated), so a reader sees a stale `stuck` as stale.

### 5. What it can never do

Approve anything. Ping a seat or wake it. Address a human or ask one anything. Carry an
instruction or a request. Name a seat other than the one it is about. Be delivered as a
member's message. A notice is read by the seat's coordinator (or the reports room), who
decides; the verb has no reply path.

### 6. A dedicated machine-alert identity (the owner's ruling, Q160)

The notice verb posts as a dedicated per-team machine-alert account, not as the admin. The owner
asked for a new, specific identity for "deterministic, machine-level info and alert messages",
so provenance and handling are explicit from the start rather than blurred into the admin's.
This is the one home of the account; Decisions 1 to 5 refer to it. Each point is settled by
Task 1.4 before any build:

- **The account.** Each team's roster gains a machine-alert account, declared the way an old
  reader tolerates: an ordinary worker in the members list (a new member role would make an old
  reader refuse the whole roster) with the alert class in a separate roster key an old reader
  ignores. It is never a seat and never the admin.
- **Text-shaped, so an old reader sees a plain worker.** The alert is sent as text carrying the
  closed key lines, not as a notice-shaped content: an old judge drops a notice-shaped content
  from a worker (a notice needs the admin or a member's own subject), so the closed kinds would
  vanish on old readers. A new judge reads the lines as an `ALERT` only for a sender found in the
  alert key; an old reader renders a plain worker's text, authority none, harmless.
- **What decides the kind.** Nothing in the content: the kind comes only from the Matrix sender
  id looked up in the roster's alert key, so a seat needs the alert token to be rendered as one.
  A judge test: a seat's text with identical lines renders as a peer, never as an alert.
- **What it may post and to whom.** Only the closed kinds and key grammars above (and, for the
  second caller on this issue, a host fact such as a disk threshold with a closed key set). An
  alert-class sender may address only the coordinator or the reports room, never a seat or a
  human (a judge rule: today any worker may address any agent). The account is excluded from
  failover candidates, the digest's seat list, `HumanText` and seat enrolment, with tests, and is
  not addressable by a seat (a seat's `say` or ping to it is refused).
- **The token cannot be scoped.** A Matrix token is not limited to one verb, so a token in the
  host state directory would let any host-user process post anything as the alert, past the
  verb's checks. So the host user holds no token: the verb asks the admin's serve path, which
  holds the alert token in the admin state and posts it (this also answers the open question of
  where the verb's credential is read from). The gate is the admin's caller class, which today is
  the OS user: `member serve` is a root-class verb (`internal/admin/run.go`), so only root
  reaches it, and its operations carry fixed field sets with none for an alert. The alert
  operation is therefore a new fixed-field operation on that path, run by the verb as root; a
  caller that is not root (a host user, `ClassOther`) is refused, and giving such a caller a
  narrower class is a new design decision that goes to review and the owner before any code. The
  serve path takes the closed fields only (the kind, the seat, the keyed values), never free
  text, and validates the key table and the rate windows itself; the verb is only a client of it,
  so a host-user process that reaches the serve path cannot post arbitrary text as the alert. And
  the grammar and the key table are enforced again on the receiving side, in the judge, for
  alert-class senders: a post that breaks the grammar or an obvious ceiling is dropped. The
  judge's rate check is coarse (it runs per reader from event timestamps); the admin side's
  windows win, and a judge test covers stuck, cleared, stuck inside ten minutes.
- **The room limit.** The account sits in the roster's reports room and in the main room (where a
  coordinator reads) and in no other (not questions, not meta). The
  roster has no per-member room limit today; the converge rule that gives an account only its
  rooms is the same new work as the mail accounts of Plan 00024, built once for both.
- **How apply creates it.** Apply creates the account and its roster record as it does the
  seats', for each team that declares the alert key; the creation is an approved field (a human
  gate), never the verb's.
- **What stays.** The verb's flags, key grammars, rate limits, exit codes and the "never" list
  are unchanged; only who posts, and the receiving-side check, change.

## Verb shape

`teamchat notice --kind <stuck|cleared|usage-limit|classifier-mismatch|digest> [--seat <seat>] [--team <team>] [--id <token>]`, text on stdin.

- `--seat` is the handle exactly as an envelope's `from:` shows it (name, number, host,
  runtime); it is required for `stuck`, `cleared`, `usage-limit` and refused for
  `classifier-mismatch` and `digest`, which go to the reports room.
- Routing is teamchat's, from the roster: the seat's coordinator, or the reports room when the
  coordinator is the seat or the seat is the one that is stuck.
- stdout is empty except the notice's event ID on success; diagnostics go to stderr.
- Exit codes: 0 posted, 2 usage, 3 refused (text failed validation, or the caller is not the
  host user), 4 seat or team not on the roster, 5 rate limited, 6 teamchat not reachable.

## Goals

- A decision, readable by the supervisor's owner, on the six points above.
- The verb shape and exit codes fixed, so the caller can be built in parallel.

## Non-Goals

- Building the verb (a later plan, after review of this note).
- Any path for a notice to approve, ping or address a human.
- A second identity for the host beyond the one machine-alert account of Decision 6 (the owner's
  ruling replaced the earlier non-goal of any second identity): the host never posts as a seat or
  the admin.

## Tasks

### Phase 1: the note

- [x] ✅ **Task 1.1**: how NOTICEs are authored today, read from the code (`proto/content.go`
  `MemberNotice`, `proto/envelope.go`, `paths/paths.go`). A NOTICE is either a member's fact about
  itself (events a member posts with its own seat credential, subject equal to sender) or the
  admin's (every other event, posted by the admin, whose token lives in the team's admin state
  `CtlState`, owned by the admin user and outside every seat directory). The host verb is neither:
  it posts as the machine-alert account of Decision 6 under its own `ALERT` kind, so a host alert
  can never be mistaken for the admin's notice or a member's fact about itself. The alert token
  lives in the admin state beside the admin's, under no seat directory, and the rate-limit state
  goes there too (a new file, never in a seat directory). The verb runs as the host's OS user and
  the admin state is owned by the admin user, so the verb cannot read a token: it reaches the
  admin through the path the admin already serves (the `internal/admin` serve path), whose caller
  class is the real "who may run it" gate: today root only (Decision 6). The build must confirm
  the supervisor's host side runs the verb as root, and if it cannot, stop and say so before any
  code, because a narrower caller class is a design decision for review and the owner.
- [ ] ⬜ **Task 1.2**: first independent read (go-qa-ci seat) done; its two MUSTs (rate windows
  matching the consumer, the digest body) and its SHOULDs and NITs are addressed in this
  revision. A second read of the revision is the remaining step, and the task stays open until
  it is done.
- [ ] ⬜ **Task 1.3**: tell the supervisor's seat the decision and the exit codes.
- [ ] ⬜ **Task 1.4**: Decision 6, the machine-alert account: settle the roster shape (members
  list plus a side key), the delivery kind and its authority line, the account's token home, how
  apply creates it, and the room limit, then an independent review before any build. Reads the
  code first: how `validMembers` and the roster treat an unknown key today, and how apply
  enrols a member.

### Phase 2 (a separate plan, after Phase 1)

- [ ] ⬜ **Task 2.1**: build the verb test first: refusal for a non-host caller, text
  validation, kind and flag rules, routing, rate limits, exit codes.
- [ ] ⬜ **Task 2.2**: a detector (analyzer) that the verb writes only through the one host
  path, and that no member-side code imports it.

## Success Criteria

- [ ] The note answers the six points and the reviewer reads it.
- [ ] The supervisor's seat has the verb shape and exit codes.

## Delivery & Milestones

- Not yet delivered. Issue 132 and the supervisor's request are the sources.
