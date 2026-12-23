# Plan 00017: per seat token board

**Status**: In Progress
**Created**: 2026-12-11
**Owner**: dev
**Priority**: Medium
**Issue**: [#120](https://github.com/LongTermSupport/lts-agentic-teamchat/issues/120)

## Overview

The owner needs one view of which Claude token every seat runs on and how much of that token's
usage is spent. Today it is assembled by hand, seat by seat. This plan adds a coordinator command
(working name `teamchat tokens`) that gathers, for every seat of every team the coordinator
belongs to, the seat's token NAME and that token's usage windows, and prints one row per seat and
one total per token.

The hazard is the point of the design. A token value is a credential. The board carries a name (a
label such as `token-A`) and numbers, nothing else, and a seat that cannot read its name says so.
Leak prevention is built first as a detector (Phase 1) and the feature is built under it.

Ownership follows the issue: teamchat owns the report, the gathering and the command; the token
name and the usage numbers come from ccy. Nothing in this repository can build the ccy side, so
what is needed there is listed under Dependencies and filed as ccy issues, not assumed.

## Goals

- One command gives the coordinator every present seat's token name and usage windows (5-hour and
  weekly: percent used, reset time) across all its teams, with totals per token.
- An absent seat is listed as absent; a seat that cannot read its token says so by name; nothing is
  guessed and nothing is dropped.
- No token value, secret path or credential appears in the output, the bus traffic or the logs,
  and a test and a detector prove it.
- The report's fields are a closed set with limits; anything outside is refused by name.

## Non-Goals

- Choosing, switching or rotating a seat's token, or acting on a usage figure (pausing a seat,
  moving a seat to another token). The board only reports.
- Reading usage from Anthropic directly or holding any token in teamchat. Usage comes from ccy.
- Building the ccy flags (a request to file there) or any history or graphing of usage.
- Reporting for a team the coordinator is not a member of.

## Decisions

Each is a default the owner may change. Options are lettered; the default is marked.

- **D1. How a seat reports.** Checked in the tree: a verb is a `teamchat.ping`
  (`proto.Ping` is Verb, To, Ref, Branch; `proto/content.go`) with a row in the `Verbs` table
  (`proto/verbs.go`: ref, forms, relation, senders, expects-answer), so a verb carries no
  payload and cannot hold the report. A status report (`proto.KeyReport`, built in
  `proto/send.go`) is a notice whose `teamchat.report` object holds only `v`; its content is the
  free-text body. The keeper's `report.json` (`member/state/report.go`) is a host file, not bus
  traffic. A `teamchat.text` carries free text. So the report needs one of: (a) DEFAULT: the
  request is a new closed verb `tokens` (a ping, coordinator-only, expects an answer) and the
  answer is a new typed event `teamchat.tokens` with its own strict object schema (D7), added
  beside the existing typed keys. Reason: only a typed object can be decoded strictly and
  refused by field name; the verb gives the gather its own request. (b) The answer as JSON in
  the text of a `teamchat.text` or report body: no new event type, but the body is free-form,
  so no strict schema holds at the bus and every receiver would parse text. (c) A seat posts
  unprompted on a schedule: noisy, and a stale post looks current. The sender rule of the
  request is the verb row's senders column; the answer's sender rule is new code (Task 2.3).
- **D2. How a seat learns its token name.** The name is in ccy's session record; a seat must
  never read a credential file to find it. (a) DEFAULT: a read-only ccy flag (working name
  `ccy --session-token-name`) that prints the name only, filed on the ccy side (Dependencies);
  until it exists the seat reports `name: unknown` with reason `no-source`. (b) Parse the session
  record in teamchat: refused, it couples teamchat to a ccy file layout that may sit beside
  credentials. (c) An environment variable the launcher sets to the name (never the value): an
  acceptable second source if ccy prefers it, tested the same way. The name is validated against
  a closed shape (a short label, no path separators, no credential shape) before it is used.
- **D3. How usage windows are carried.** (a) DEFAULT: the seat runs ccy's usage report
  (`ccy --token-usage --json`) and copies only an allow-listed projection into the answer: per
  window a name (`5h`, `weekly`), percent used (0 to 100), reset time (UTC instant). Everything
  else in ccy's JSON is dropped by an allow-list, never by a deny-list. (b) Carry the raw ccy JSON:
  refused, it is an open set and could carry a value or path one day. Usage is a property of the
  token, so seats on one token report equal windows; the totals step reads one figure per token
  (the freshest) and notes a disagreement instead of summing it.
- **D4. How the coordinator gathers across teams.** (a) DEFAULT: the coordinator sends the
  request into each team's room it belongs to, collects answers until a bounded wait ends, and
  merges. The wait is an injected duration (tests use a fake clock). (b) A host-side collector
  that reads every team's seats directly: it needs authority across teams this repository does
  not give a coordinator. A team whose room cannot be reached is a row group marked `team unreachable`, never silence.
- **D5. Absent and silent seats.** The roster, not the answers, decides the rows. Each rostered
  seat of each team gets a row: `reported`, `absent` (not running), `no-answer` (present but silent when the wait ended), or `unreadable` (it answered that
  it cannot read its token, with a reason from a closed set). A seat that answers but is not on
  the roster is shown `unexpected`, not merged in silently. The roster (`proto.Roster`) has a
  seat's `parked` flag but no running state, and the sync filter's presence is not a model of
  it. Running state comes from the host's view of the seat: the keeper's `report.json` (link,
  down, last sync; `member/state/report.go`) or what `teamchat status` prints
  (`member/cli/verbs.go`: teams, members, delivery state). Task 1.1 pins which of the two a
  coordinator can read for another seat; if neither is readable cross-seat, `absent` is
  dropped and the board says `no-answer` only, as a decision for the owner.
- **D6. Staleness.** Each answer carries the instant the seat read ccy. The board shows the age
  and marks an answer older than a threshold (default 15 minutes, configurable within a closed
  range) as `stale`; stale rows stay visible and are excluded from totals, with the exclusion
  stated. A reset time already past is shown as `window reset`, not as the old percentage.
- **D7. Limits and the closed field sets.** The answer is a closed JSON object (strict decoding,
  unknown field refused by name): `name` (label, bounded length, closed shape), `reason`
  (closed enum, only when the name is absent), `windows` (at most the two named windows, no
  repeats), `read_at`. A whole answer has a byte cap well under a bus message limit. Output
  columns: seat, team, machine, token, 5h percent and reset, weekly percent and reset, age, state.
  The roster holds no machine label (`proto.Roster` members carry role, human text, parked,
  receipt sender), so the machine column is a new fact. DEFAULT source: the `site` part of the
  seat's handle (`proto.Handle`, `<repo>.<seat>+<site>.<type>`, `proto/ids.go`), which needs no
  new field; Task 1.1 confirms a site names a machine. Otherwise the column is dropped and the
  owner decides.
- **D8. Output form.** Human table by default, `--json` for the same rows, both from one
  builder so they cannot differ. Diagnostics to stderr, payload to stdout. Exit non-zero when any
  rostered seat has state other than `reported`, so a caller cannot read an incomplete board as
  complete (fail fast, a check that reached no verdict is not a pass).

## Tasks

### Phase 1: the leak detector first (Defence Before Fix)

The defect class: a credential reaching teamchat output, bus traffic or logs through a new field
that copies more than it should. Its hazard is exposure of a live token to every reader of the
room and the logs. The detectors below exist, and are seen red on a planted leak, before the
feature is written.

- [x] ✅ **Task 1.1** (journal 2026-12-23, finding 1b3d69; the owner decision on the machine column,
  D7, is open: a site is an owner label, not a machine, so the column stays dropped until decided):
  Ground truth, no code. Pin from the tree: how a verb is added (the verb
  table and its rules in `proto`), how roster and presence give a seat's team and machine, what
  `proto`'s existing secret shapes cover (and what a token value looks like to them), how a
  coordinator posts a request and collects answers, and what log sites a new verb would touch.
  Acceptance: each fact is recorded in the plan journal with the file it came from; any fact that
  contradicts a Decision is raised to the owner before Phase 2.
- [x] ✅ **Task 1.2**: A shared credential-shape check (`internal/tokenboard/leakcheck`, or the
  existing secret shapes reused if Task 1.1 finds them fit) that refuses a string shaped like a
  token value, an API key, a bearer header or a secret-file path (the credential directory
  names ccy and Claude Code use, as patterns, no machine-specific path). Test first, red: a table
  of planted credential-shaped strings is refused, a table of real labels (`token-A`) passes.
  Acceptance: the table includes near misses so the check is neither silent nor trigger-happy.
- [x] ✅ **Task 1.3**: A repository-wide detector that makes the class blocking: a
  `go/analysis` analyzer in `qa/rules` that refuses, in the token-board packages, a raw read
  (a file, a process's output), an environment read of a credential variable, or a named
  credential store. Built, with its fixtures and the pinned lists shared with Task 1.2.
  Acceptance: proven red on a planted violation in a fixture, then run over the whole repository
  (every existing instance fixed, as the Defence Before Fix rule requires), then blocking in the
  QA gate. Not expressible as a detector, so not built here: a field or string conversion that
  copies a raw ccy output into the report (any read value is a string); Task 3.3's leak test
  carries it, with the credential-shape check over everything the board emits. The one file the
  raw-read rule exempts, the ccy seam, is added with the seam in Task 2.2.

### Phase 2: the report and its schema

- [x] ✅ **Task 2.1** (693b4f8): The `tokens` request verb (a `Verbs` row) and the `teamchat.tokens`
  answer event with its schema in `proto` (D1, D7): the typed key and its parse, strict decode,
  bounds, the closed `reason` enum, the name's closed shape. Test first: unknown field, over-long name, a third window, a repeated
  window, percent out of range, a credential-shaped name (Task 1.2's check) are each refused by
  name; the verb-table agreement tests stay green.
- [x] ✅ **Task 2.2** (7fb2ee9): The seat side (`internal/tokenboard/report`): obtain the name through an
  interface (the ccy flag or the environment source, D2), run the usage report through an
  interface (D3), build the answer from the allow-list projection. All through fakes. Tests
  first: a fake ccy that returns extra fields including a credential-shaped value yields an
  answer with none of them; a fake that fails yields `unreadable` with a closed reason, never a
  guess; a fake name failing the shape check is `unreadable`, not sent. The ccy seam is the one
  file that reads raw output: add its exemption to `project_token_board_leak` (`qa/rules`) with
  the seam and its fixture, and declare the seam path in the scope test.
- [x] ✅ **Task 2.3** (db24de9): The seat answers a `tokens` request from the coordinator only; a request
  from another sender is refused by name: the request through the verb row's senders
  (coordinator-only, `SentBy`), which exists. The answer event has no sender check today
  (the verb table covers pings only), so the coordinator accepts a `teamchat.tokens` only from a
  rostered seat's own handle and refuses another by name; that check is new. Test first.

### Phase 3: the gather and the command

- [x] ✅ **Task 3.1** (c5f6bd8): The gather (`internal/tokenboard/gather`): post the request per team,
  collect with an injected clock, apply D5 and D6 to produce rows; totals per token with the stale
  and disagreement rules of D3 and D6. Tests first: absent seat listed, silent seat `no-answer`,
  unexpected sender `unexpected`, unreachable team marked, two seats on one token with equal
  windows counted once, stale excluded and said so.
- [ ] ⬜ **Task 3.2 (PARKED by the coordinator's right-sizing ruling)**: `teamchat tokens` (thin
  `cmd`, logic in a package): table and `--json` from one builder, stderr and stdout split, exit
  rule of D8, only the coordinator may run it. Parked, with Task 3.5 (the bus adapter, the seat
  auto-answer and the verb row: about eight layers), because a host-side report
  (`ccy-sessions token-report --json`, ccy#195) already gives per-token usage, sessions per token
  and flags on each host, and the owner's daily check reads it; the same accounts showed matching
  figures on every host, so one host's report covers today's need. What the bus board would add
  is one view across hosts without reaching each host, and a real row needs ccy#182's seat file,
  which is unbuilt, so every seat would answer `no-source`. Revisit trigger: ccy#182 built AND a
  need to see seats across hosts in one view; then write a short design note (which layer records
  the decoded answer, and how the ping's answer tracking counts it) before building. Open: the
  logic is built (`internal/tokenboard/command`, 99f656d: one builder, table and
  `--json`, exits 0, partial 5, unreachable 20, role 11); the `tokens` row in the cli verb table,
  its sub-agent classification (denied: it posts) and the `docs/subagents.md` line wait for the
  verb's real run function, which needs the bus adapter (see Phase 3 state).
- [x] ✅ **Task 3.3** (638503f): The proof the issue asks for: an end-to-end test over fakes plants a
  credential-shaped value in the fake ccy output, the environment, the session record and a file
  the fake home holds, runs the seat report, the gather and the command, and asserts the planted
  strings appear nowhere in stdout, stderr, the posted bus events or captured logs. The same test
  runs the credential-shape check over everything captured. Seen red first by letting the
  projection copy a field.
- [x] ✅ **Task 3.4** (5736ea1): Logging audit: every log line the new packages write names only
  the seat, team, event and a reason code or fixed sentence; a test over the captured log asserts
  each line against a closed set of shapes.

### Phase 4: integration, documentation, review

- [ ] ⬜ **Task 4.1**: Teach the coordinator skill the command (one line of when to run it and
  how to read `unreadable`, `stale`, `absent`). Skill text lives where Plan 00014 puts it; if that
  move has landed, the change goes there, not here.
- [ ] ⬜ **Task 4.2**: A short page for host administrators: what the board shows, what it never
  shows, the staleness threshold, and what `no-source` means (the ccy flag is absent).
- [ ] ⬜ **Task 4.3**: A real run on a live team, by the owner or with the owner's say-so, to
  compare the board against the by-hand view; findings go to the journal.
- [ ] ⬜ **Task 4.4**: An independent review of the whole diff; every blocking finding resolved.

## Dependencies and blockers

- **ccy (not buildable here; unverifiable here, already filed as requests):** three items live
  only in ccy and were not checked against it: the name flag and the session record that names
  the token (D2), `--token-usage --json` and its JSON shape (D3), and that a seat may call it
  without a credential. File an issue on the ccy side for a read-only flag that prints
  the running session's token NAME only, exit non-zero and a closed message when it cannot tell,
  never a value, path or credential; and confirm that `--token-usage --json` is callable from
  inside a seat without reading a credential the seat should not hold, and that its JSON is
  stable enough to project (named fields for the two windows, percent and reset). Blocks the
  `known` path of Task 2.2 in a real run; everything up to Task 3.4 is built against fakes, and
  until ccy ships a seat reports `unreadable: no-source`, which is itself a correct board.
- **Decided** by the coordinator, which the owner can reverse: D1 (a), the typed `tokens` verb and
  event; D2 (a) with (c) as fallback; D3 (a), the allow-list; D6 15 minutes. The two ccy requests
  are filed: lts-agentic-ccy issues 181 (`--session-token-name`) and 182 (`--token-usage --json`
  in a seat, stable fields).
- **Decided (coordinator, message `$dpouies-bl9Q49Nu8O4h9Is2qtPX-LbESLfxPXR-WzU`, 2026-12-11; the
  owner can reverse):** ccy#182 is decided: a seat reads its OWN row from inside the seat from a
  read-only per-seat snapshot ccy places in the container; the seat does not run
  `ccy --token-usage --json` and a host-side member does not answer for seats. D1 (a), D3 (a)
  and D6 (15 minutes) stand. Task 2.2's seam therefore reads a snapshot file through an
  interface; the path comes from an environment variable (a name with no credential word) or
  the plugin's config, never a machine path. Assumption until ccy confirms the file: the
  projection is windows `5h` and `weekly`, each percent used 0..100 and a reset UTC instant, plus
  a captured-at instant; strict allow-list decode, an unknown field refused by name, stale by
  captured-at age against D6.
- **Owner (held, do not invent):** how the token NAME appears on the bus. The wire schema of
  Task 2.1 is built with no name field (windows, read time, reason enum only); Task 1.2's
  leakcheck stays ready and unused on the wire, and a closed name-shape function waits with it.
  Also the go-ahead for Task 4.3.
- **Phase 2 state: built (Tasks 2.1 to 2.3), checked with targeted tests only; the full go-qa
  gate has not been run on it.** `proto/tokens.go`: `KeyTokens`, the `tokens` verb row
  (coordinator-only ping, expects an answer), `TokensKeys`, `TokensAnswer{Windows, ReadMs, Reason}`
  (reasons `no-source`, `unreadable`, `invalid`, `stale`), `TokensObjectProblem` naming each
  refusal (a credential-shaped field name is withheld, never echoed), `JudgeTokensAnswer` and
  `Composer.TokensAnswer` (the thread answer form, to the coordinator); `leakcheck.ValueLeak` runs
  the credential-shape check over a whole object. `internal/tokenboard/report`: the snapshot seam
  (`snapshot.go`, the one raw-read file, exempt from that clause only, with its fixture and a
  `scopeFile` row), the allow-list projection with the 15 minute D6 staleness by an injected clock,
  and `Responder`, which answers the coordinator's request only. The plugin-config path source is
  not built. The snapshot contract with ccy is recorded below ("Snapshot contract").
  A pre-existing failure, `TestUnicodeVersionIsPinned` in `proto` (the toolchain here has
  Unicode 17, the test pins 15), is not from this work.
- **Snapshot contract (agreed with the ccy side).** The file the seat reads, its path in
  `TEAMCHAT_USAGE_SNAPSHOT`, is exactly `{captured_at, windows:[{window, percent, reset}]}` and
  optionally `status` and `reason`. `captured_at` is an RFC 3339 UTC instant. `window` is `5h` or
  `7d`, each at most once. `percent` is a JSON number from 0 to 100 with at most two decimals, or
  null; `reset` is an RFC 3339 UTC instant or null; a null percent or reset leaves that window
  unread. `status` is the closed word `ok` or `unavailable`; `reason` is a plain string of at most
  80 characters, checked with the credential-shape check and never forwarded anywhere: a gap goes
  on the bus as the closed reason `unreadable`. An unknown field, a repeated key, a status outside
  the pair, a reason over the bound or credential-shaped, and a duplicate or unknown window each
  refuse the whole file by name (bus reason `invalid`). A missing file is `no-source`; a
  `captured_at` older than 15 minutes on the injected clock is `stale`. The file's `7d` is the
  bus's `weekly`. The Matrix bus carries integers only (A 2.1; the strict decoder refuses a decimal
  number repo-wide), so the figure travels on the bus as `percent_hundredths`, an integer from 0 to
  10000 (25.5 is 2550), and is shown again with at most two decimals by `teamchat tokens` (table
  and `--json`).
- **Phase 3 state: Tasks 3.1, 3.3 and 3.4 built, 3.2's logic built; checked with targeted tests
  only, the full go-qa gate not run.** Closed from Phase 2: `teamchat.tokens` is in `MainKeys`
  (b0e29b0) and the judge (`Judge.tokensAnswer`) takes it only from a roster seat (via
  `JudgeTokensAnswer`) and only as the answer to this member's own `tokens` ping to that sender,
  records it (never shown to the session) and tracks it as that ping's answer, so the request is
  not timed out; the decoded answer is kept in the verdict's `Content.Tokens`. The gather
  (`internal/tokenboard/gather`) and the command logic (`internal/tokenboard/command`) are built
  over interfaces (`Bus`, `Presence`, `Clock`). Decisions the build had to take: the answer
  carries no token name (held for the owner), so totals are grouped by an injected opaque
  `Group` function and, with none, every figure is counted as ungrouped and the board says so;
  Task 1.1 is still open, so `Presence` is optional and without it a silent seat is `no-answer`,
  never `absent`. Not built, needing an engine change this plan has not scoped: (1) the bus
  adapter, a coordinator-side engine operation that posts the `tokens` ping per team through the
  link and returns each answer's decoded object (a recorded answer today keeps only its verb,
  sender and time in the team batch, not the object); (2) the seat-side auto-answer, a link or
  team-sync step that, on a delivered `tokens` ping addressed to the seat, calls
  `report.Responder.Outgoing` and sends the answer (the `Responder` is built and tested, and
  nothing in a member binary calls it); (3) the `tokens` cli verb row, its classification and
  documentation, which the wiring test would require to have a real run function. Until (1) and
  (2) land no live board can be gathered.
- **Plan 00014:** only the placement of Task 4.1's skill text. Plan 00014 is in progress and
  has not settled the skill text's final home (today `internal/member/kit/*.txt`, mirrored in
  `plugin/plugin/teamchat/skills/`); Task 4.1 re-checks it when reached.

### Review follow-ups (the Phase 2-3 read, with the gather SHOULDs 1 to 3 fixed)

An independent read of Phases 2 and 3 found no credential path to the bus, stdout, stderr or a
log. Its three cheap SHOULDs are fixed with tests first: a seat-side stale answer is named in
`Excluded`; the disagreement flag fires on a different window set, a different reset, or an older
reading above the newer one, not on usage that ticked up between two reads; and the host is asked
once per seat, so a later presence error cannot turn an absent seat into no-answer. The rest are
parked with the feature, to be done when the bus wiring is built:

- `command` prints `Group` and a gatherer or teams error text unfiltered; put both through the
  plain-ID and credential-shape filter that `seatText` uses, before the group carries a token name.
- `Responder` logging panics when stderr cannot be written; return the error and let the caller
  decide.
- `FileSource.Read` opens the path the variable names, which blocks on a FIFO; stat first and
  require a regular file. `leakcheck.ValueLeak` documents a call before send or accept that no
  production code makes; call it or correct the comment.
- Say in a comment on `Judge.tokensAnswer` why it skips the forge, staleness and probe checks.
- State whether a team with no rostered seats is a pass (today `Complete()` is true, exit 0).
- Drop the echo of up to 24 sender-chosen characters in `proto/tokens.go` `named()`.
- Confirm the parked request composer names every seat in `To`, or every answer is ignored as
  not addressed.

## Risks

- A seat can read ccy output that holds more than the allow-list; mitigated by projection by
  allow-list, the detector and Task 3.3, never by trust in ccy's format.
- A token name can itself identify an install; the name shape is closed and the board is shown
  to the coordinator's human only, but the owner should confirm names are acceptable to carry on
  the bus (a name is a label by design).
- Presence and roster disagree about a seat; D5 shows the disagreement rather than choosing.
- Usage windows are token-wide, so a busy seat's figure also shows on its neighbours; the board
  states usage per token, and does not attribute spend to a seat.

## Success Criteria

- [ ] The coordinator runs one command and gets every rostered seat's row for every team it
  belongs to, with token totals.
- [ ] Absent, silent, unreadable, unexpected and stale seats are each shown by name.
- [ ] The leak test and the blocking detector are green and were seen red first.
- [ ] The go-qa gate is green; coverage at or above the floor.

## Delivery & Milestones

- Not started.

## Owner decisions

- **D7, the machine column:** a site (the `site` part of a seat handle) is an owner label and not a machine, so it cannot fill a column named machine. Options: (a) keep the column, named `site`, from the handle, claiming no machine; (b) drop the column; (c) add a machine fact to the roster (a wire change). Recommended: (a).
- **Token name on the bus and Task 4.3:** held for the owner, see Dependencies and blockers.
