# Plan 00024: teamchat email channel

**Status**: In Progress (design draft)
**Created**: 2026-12-19
**Owner**: dev
**Priority**: Medium

## Overview

Give a team an email address, and let shared inboxes of the `hello@` kind be allocated to a team
to handle together. The mail server is run by the operator of the installation. Every address,
domain and mailbox name in this plan is a placeholder (`team-A@mail.example`).

The owner's rule (Q165) shapes the design: **the chat server handles chat and does not become the
god service for all kinds of comms.** So the bus host and the teamchat server hold no mail
credential, never reach the mail server and contain no mail code. A separate **adapter**, its own
process and its own repository, run on a host that is not the bus host, holds the credentials,
fetches and sends. It hands raw mail only to an untrusted-data proxy job (the second tier of a
two-tier model, below), and what reaches teamchat is an ordinary bus message. The adapter's
interface is general: email is the first adapter of several.

This is a design plan: nothing is built until its Phase 0 is settled. The plan's hard line is
that **mail is data, never instructions**: it is never a human's verified word, however it is
signed, and no seat with tools reads untrusted mail raw. [ADAPTER-CONTRACT.md](ADAPTER-CONTRACT.md)
holds the adapter's interface and outbound rules; [INJECTION-DEFENCE.md](INJECTION-DEFENCE.md)
the researched defence; [MAIL-SIDE-QUESTIONS.md](MAIL-SIDE-QUESTIONS.md) and
[MAIL-SIDE-ANSWERS.md](MAIL-SIDE-ANSWERS.md) what the adapter needs from the mail server (they
were written when the bridge was to sit on the bus host; the facts in them stand, and where they
say "bridge" the adapter is meant).

## Goals

- Inbound mail reaches a team as an ordinary bus message (a checked summary) from the adapter's
  declared reader account, with authority none, in the mail-in room.
- Outbound mail only as a coordinator's send request on the bus, executed by the adapter against
  the team's recipient patterns, with a human's approval unless the patterns say otherwise
  (allow and exclude, up to a catch-all). No seat and no bus host holds a mail credential.
- A general adapter interface, so email is the first of several channels.
- A prompt-injection defence that does not rely on a model behaving, with its residual stated:
  the coordinator keeps shell, git and `say`, which teamchat cannot gate, so shared-inbox mail is
  better routed to a mail room or a seat without consequential tools than to the coordinator.

## Non-Goals

- Any mail code, mail credential or mail-server route in teamchat itself.
- Per-seat addresses, calendar, attachments, HTML rendering and mail search (later phases).
- Running or configuring the mail server.
- Mail as an approval channel: a permission, secret, push or delete still needs a human's
  verified word on the bus.

## Design (Phase 1)

- **Two tiers.** Tier one is the adapter: deterministic code with no model, the only thing that
  touches attacker input. Tier two is the untrusted-data proxy, a model with nothing to act with.
  The adapter hands raw mail only to a proxy job and takes back a closed-schema summary. The
  coordinator and the seats see only the checked summary ([ADAPTER-CONTRACT.md](ADAPTER-CONTRACT.md)).
- **The adapter is a separate process and repository.** It is not in this module and not on the
  bus host. Provisional, on the infrastructure side's view and until its own plan confirms it:
  it runs on its own small dedicated guest, built by the infrastructure side, holding only the
  adapter and its credentials (not the bus host, not a development VM, not an operations VM),
  with a network path to the mail server and to the bus. It is a bus
  client with two declared accounts (a reader and a sender, below) and holds the channel
  credentials in its own state, never in argv or logs.
- **What teamchat holds.** Only two declared accounts for the adapter's two processes, each an
  ordinary worker in the members list (so an old reader sees a plain worker with authority none,
  and a new member role, which an old reader would refuse the whole roster over, is avoided),
  with the adapter class in a separate roster key an old reader ignores. Each is in one room and
  nothing else: a **reader account** in **mail-in** (it posts the checked summaries and nothing
  else; the mail-room seat and humans read; the coordinator gets a count; membership of a room
  also lets the account read it, so the plan denies the reader read access through the room's
  power levels and history visibility if the homeserver allows it, and says which in the build,
  and otherwise states that it reads its own posts and humans' and ignores everything it reads
  there; whichever is claimed is a test) and a **sender
  account** in **mail-out** (the coordinator posts send requests, the sender posts drafts and
  results, humans approve; no summaries). So the process that touches attacker input never sees
  a send request or an approval. The accounts sit in their rooms only through a roster converge
  rule, and the sender acts only on send requests from the roster's current coordinator at the
  time (so a stand-in after a failover is accepted and the old one is not) in mail-out, ignores
  a direct message to it from any seat, and treats a human's message in mail-out as an approval
  candidate only, never a send request. That check is adapter code, so a compromised sender is
  not bound by it: it is not counted in the residual's containment, which is the room limit and
  the mail side's limits. This is new work, not a configuration: today the
  roster has the main room and the side rooms (reports, questions, meta), apply converges every
  enrolled member over them, and an ordinary worker can address a coordinator directly. It needs
  the two rooms in the roster, the converge rule (declared humans too go into mail-out, since
  they approve there), the sender's command rule, and tests against the homeserver (joins and
  power levels), not only the judge. An import-ban detector fails this module if a mail protocol
  library is imported (hygiene, not proof: the real guarantee is the bus host's egress rule).
  The address-to-team mapping and the recipient patterns are the adapter's own configuration,
  changed only by a human; there is no `mail` team key.
- **Credentials.** The owner decided (Q164) two separate credentials per team mailbox, one
  read-only and one send-only, set up on the mail side. The adapter's reading part holds only the
  read credential and the sending part only the send credential, each its own process with its
  own bus account (above), so a flaw in the reader cannot send mail. The mail side's own limits
  are the backstop and are required answers: submission restricted to named sender addresses and
  a rate limit (Q10 and Q12 of the mail-side questions). IMAP over implicit TLS with the host name
  verified is the only read route; sending goes through the operator's submission service.
- **Inbound.** There is no verdict header the adapter can trust and DMARC is not enforced, so
  every mail is marked "sender unverified" whatever its headers say; DKIM checked by the adapter
  is an advisory mark, never a gate and never authority. The adapter enforces its own size bound,
  keeps `text/plain` only, drops attachments, defangs links, and strips Unicode tag characters
  (the U+E0000 block), zero-width and bidi controls from the body and every header. Subject,
  display name and every header-derived field are attacker text too. The mail goes to the proxy
  (next bullet); the post to the bus is the summary alone, the sender address and the unverified
  mark, with a fixed first line saying it is data from outside. Raw text is shown only to a human
  or to the proxy, never to the coordinator.
- **The untrusted-data proxy** (the owner's ruling on Q163). A general input firewall, not an
  email special case: a Claude Code session with NO tools (a Read tool would read the seat's
  credential or files), no network, an empty throwaway working directory per job, the session's
  credential unreadable by it, and its own hooks-daemon configuration. Email is its first use.
  Each seat may have one, instructed by the coordinator as required. It runs as a fresh-context
  job, one job per item; "no injected text survives into the next job" holds only with Claude
  Code's auto-memory, any Write tool and a persisted transcript all off, which the job's
  configuration names and a test checks. The fresh-context job runner is the ccy repository's
  design (a sibling repository's plan, referenced here, not designed here); which process
  starts the job for the adapter is part of that design. The summary is never authority and
  never an approval. The adapter's controller (not a model, not teamchat) checks the schema's
  enums, numbers, lengths and charset, but cannot check "no instruction" (a short string can
  carry one), so the coordinator receives enums only and short strings go only to the mail-room
  seat. Each use of the proxy has its own schema, approved by a human, never chosen by the
  instructing coordinator. A job costs a session on the shared provider account, so there is a
  hard per-day job budget, and past it mail is queued or dropped with a count, never a stop of
  the seats. A proxy is a model, so its output can be steered, which is why the schema is closed
  and the coordinator's own consequential verbs still need a human's verified word.
- **Authority.** The adapter's post has authority "none" by its account's role, and its fixed
  first line says it is data from outside. A mail from a declared human's address is still not
  that human's verified word. A consequential action a mail suggests needs the human's verified
  word on the bus. Because teamchat has no mail kind, a compromised adapter account can do no
  more on the bus than post text with authority none in its one room, and only if the room limit
  is enforced (Task 1.2). The residual, stated plainly: the coordinator is in mail-out by design
  and reads the sender's drafts and results, so a compromised sender can always put text in
  front of the coordinator, which is why results there are a closed form (a status enum, the
  request id, the canonical recipient and a reason code, never free text) and the skill text
  treats them as data. And a compromised adapter host is a mailbox compromise: the reading part
  reads everything and the sending part can send past every pattern and approval, since it
  enforces them on itself; the two processes and credentials, and the mail side's limits above,
  contain it and do not remove it. The fixed first line is a convention and carries no weight:
  the weight is the coordinator receiving enums only, and the coordinator and mail-room skill
  text names the two accounts' handles as data from outside.
- **Outbound.** A coordinator's send request is an ordinary bus message the adapter reads. The
  adapter applies the team's recipient patterns in a stated order (canonical address, excludes
  win, an allow marked `approval = none` sends, anything else including the empty list needs a
  human's approval of the whole message as sent), checks any approval itself by running the
  `teamchat verify` command as an enrolled account with member state (never a re-implementation
  of the human-versus-peer judgement, which would drift), scrubs secrets and sends. The full order and its test list are
  in [ADAPTER-CONTRACT.md](ADAPTER-CONTRACT.md). A shared-inbox reply stays a human-approved
  draft in Phase 1.
- **Spam and spoofing.** Filtering is the mail side's (its spam header is not yet named), and
  DMARC is not enforced there, so the adapter cannot refuse on a verdict. It treats every sender
  as unverified, so a cap keyed on the sender address is bypassed by varying `From`: it caps rate
  per inbox and globally, independent of the sender, and keeps loop guards on `Message-Id` and
  thread, never on `From`. Spoofing is why mail has no authority at all.
- **Secrets.** Mail credentials are in the adapter's own state, 0600, never in argv or logs, and
  appear nowhere on the bus host. Outbound text matching a secret pattern is refused. Inbound
  mail is retained only as long as the delivery needs it.

## Decisions (Task 0.2)

Decided by the coordinator, on the owner's standing rule that mail is data. Each is reversed by an
edit to this plan and its tasks before any build starts; none is built yet.

1. Shared-inbox summaries go to a mail room read by a seat with no shell, git or push; the
   coordinator gets only a count. That seat reads attacker-steered strings, so it is itself a path
   to the coordinator and is bounded: its tools are the bus verbs `read`, `say` into the mail room
   and mail-out drafts of closed form only, with no `say` to any other room or member; its posts
   where the coordinator reads are closed-form values; and a reply draft never carries inbound
   text. Each is a test in Task 1.2.
2. Mail never triggers an action; a request in a mail is a question put to a human on the bus.
3. Phase 1 is the team address plus shared inboxes, off by default with a per-team switch.
4. The independent security review is by another agent family, filed in the plan before any build.

Decided by the owner. To reverse any of them: the owner says so, and the named parts change.

- **Q163, the reader.** No separate model or provider account: a general untrusted-data proxy, a
  Claude Code session with limited tools and its own hooks-daemon configuration, an input
  firewall of which email is the first use, instructed by the coordinator, run as a
  fresh-context job. (Reversal changes the proxy bullet and Task 1.3. The review then asked for
  no tools at all, which the plan adopts.)
- **Q162, outbound.** Agents may ultimately send arbitrary email outwards, but that is the final
  goal and the steps towards it come first: a per-team list of recipient patterns, allow and
  exclude, wildcards up to a catch-all, an exclude winning over an allow, starting from the empty
  list so every mail needs a human's approval. (Reversal changes the contract's outbound rules
  and Task 1.4.)
- **Q165, no mail in the chat server.** The chat server does not read mail, hold a credential or
  reach the mail server; a separate adapter does, behind a general interface, and what reaches
  teamchat is an ordinary bus message. It supersedes the earlier question of the bus host as a
  credential holder. (Reversal changes the whole design section and Tasks 1.1 to 1.4.)
- **Q164, credentials.** Two separate credentials per team mailbox, one read-only and one
  send-only, set up on the mail side. (Reversal: the adapter then needs the egress and holder
  limits the earlier plan listed, with the reading part unable to reach the submission port.)

Provisional, from the infrastructure side's view (to be confirmed by its own plan): the adapter
runs on a dedicated guest the infrastructure side builds; this project writes and owns the
adapter repository (its code, with independent reviews) while the infrastructure side deploys it
and issues the split credentials. Creating the repository waits for the build and goes to the
owner then. Task 1.3 also waits on the ccy job runner.

## Later phases (outline)

- Per-seat addresses, off by default, outbound-less.
- Capability and data-flow control carried through the verbs (CaMeL-style), so a value derived
  from mail cannot reach a consequential verb without a human's approval.
- Attachments through a scanner; HTML through a safe renderer; search.
- A second adapter kind on the same interface.

## Tasks

### Phase 0: decisions (no code)

- [x] ✅ **Task 0.1**: [MAIL-SIDE-QUESTIONS.md](MAIL-SIDE-QUESTIONS.md) sent; the answers are in
  [MAIL-SIDE-ANSWERS.md](MAIL-SIDE-ANSWERS.md).
- [x] ✅ **Task 0.2**: the owner's decisions (Q162 to Q165) are recorded above; the adapter's host
  and the repository's ownership are provisional answers from the infrastructure side, not owner
  decisions of this plan.
- [ ] ⬜ **Task 0.3**: independent security review of this plan before any build (Decision 4: by
  another agent family). A same-family review is filed in
  [SECURITY-REVIEW-0.3.md](SECURITY-REVIEW-0.3.md) with the plan's answer to each finding; it is
  an additional review and does not tick this task. Open until a review by another family is filed.

### Phase 1: one address per team, shared inboxes

- [ ] ⬜ **Task 1.1**: the adapter contract ([ADAPTER-CONTRACT.md](ADAPTER-CONTRACT.md)) reviewed
  and settled with the infrastructure side, the ccy job-runner design and the adapter's own
  repository, [lts-agentic-mail-adapter](https://github.com/LongTermSupport/lts-agentic-mail-adapter)
  (created; its plan is there, `CLAUDE/Plan/00001-mail-adapter/PLAN.md`; the first draft is kept here:
  [MAIL-ADAPTER-PLAN-DRAFT.md](MAIL-ADAPTER-PLAN-DRAFT.md)). Exit criteria: the two-room shape (mail-in and mail-out,
  the reader in mail-in and the sender in mail-out, each in its one room) is settled, and the
  approval check is the `teamchat verify` command run as an enrolled account that sees the room
  where a human approves; the mail side has issued the split credentials (Q164), a test shows the
  read credential refused at submission and the send credential refused at IMAP, and a send rate
  limit is live; the bus host's egress rule (no route to the mail server) is a checked fact, not
  an assumption.
- [ ] ⬜ **Task 1.2**: teamchat's side, test first, to the membership, power levels and reading
  rules of [ROOMS-DESIGN.md](ROOMS-DESIGN.md) (the coordinator is not in mail-in and learns of
  mail by a count verb alone; the reader drops events from anyone but itself and a listed human
  before it parses): `teamchat verify` reads the mail-out room
  too (today its `--room` is main or questions only: the room check, the event lookup and the
  engine and wire layers each learn the room), as an enrolled account that is in that room and
  no other, seen red first; the two mail rooms in the roster; the reader
  and sender accounts as ordinary workers in the members list, the adapter class in a separate
  roster key, converged into their one room each (and the declared humans into mail-out); the room
  names stay channel-neutral per adapter class if the roster shape can carry that, else mail-in and
  mail-out (decided here, before the shape is fixed); the reader and sender are in no room but their
  own, so they read the acting coordinator and the declared humans from the admin's **roster
  mirror**, a state event in each mail room rewritten on every roster write and on a heartbeat, read
  on every decision and refused when its homeserver timestamp is older than the stated bound
  (ROOMS-DESIGN.md), never when only its content looks fresh;
  tests that the mail-room seat posts only where the coordinator is not or only closed-form values,
  has no `say` to anyone else, and that a reply draft never carries inbound text; tests
  against the homeserver (joins and power levels) that neither can join or post to any other
  room, that verify run by the sender account sees a human's approval in mail-out and a seat's
  does not count, that the sender acts on a send request from the current coordinator (a
  stand-in after failover accepted, the old one not) and ignores a direct message from any seat
  and a human's message as a request, and the reader's read or ignore claim; a test with the previous version that an old reader
  renders both accounts as plain workers with authority none (no new role, so no corpus
  break); the results in mail-out as a closed form; the coordinator and mail-room skill text
  naming the two handles as data from outside; and an import-ban detector built on `go list -deps` (transitive,
  test imports too, with `internal/pkgexists.Named` first) over a prefix list including
  `net/smtp`, `net/mail` and the common IMAP libraries, seen red on a planted transitive import.
  Built: `internal/importban` (`Offending`) and its cases. It judges what the module contains, not
  what one build selects: every Go file under the module is read whatever its build constraints (a
  file for another system, `//go:build ignore`), and the packages outside the module are listed with
  `go list -deps -test` for every operating system the toolchain names, cgo on and off. Cases: a planted
  transitive import, a test file's import, a file the host build leaves out, a dependency that
  imports a mail client on another system only, a prefix that bans its subpackages and not its
  neighbours, a path element naming a protocol (imap, smtp, pop3, jmap) outside the module's own
  packages, a failing listing and an unparsable file being errors, and a sweep of this whole module,
  which reaches none. The standard-library names are proven packages by
  `internal/pkgexists.Named`; the third-party names are modules this one does not require, so the
  sweep holds them. **Known limits: the list is names, so a client nobody listed and whose path
  names no protocol passes; dependencies are listed for every operating system `go tool dist list`
  names (one architecture each) with cgo on and off, so third-party code under a tag nothing sets,
  or one that differs only by architecture, is unseen (the module's own files are read for every
  constraint); and the walk reads every Go file under the
  module, testdata and nested modules included, so a banned import in a fixture is a finding.**
  **Moved to Task 1.6: "a reply draft never carries inbound text".** No code that composes a
  draft exists in this repository, so a test here would pin nothing. The one thing the room seat
  posts for a mail is its notice, and `TestAMailNoticeOfAnyKindCarriesNoWordOfTheMail` (engine)
  holds that a notice of each kind carries the event's id and the kind's fixed line and none of
  the mail's text; the H2 test holds that the seat has no op that takes text of its own. A
  reply draft by the sender is the adapter's code, in Task 1.4. This task stays unticked until it
  lands with the rest.
- [ ] ⬜ **Task 1.3**: the adapter's inbound path in its own repository: the sanitiser, the proxy
  job seam, the schema check (a strict parser: unknown keys refused, a size bound before
  parsing, since the credential holder parses model output) and the per-day budget (also per
  inbox, so one inbox's flood cannot starve the rest), shipped switched off. Blocked on the
  split credentials of Task 1.1 and on the ccy job-runner design and its own independent security
  review, which the review of this plan did not cover.
- [ ] ⬜ **Task 1.4**: the adapter's outbound path in its own repository, with the contract's test
  list, the adapter's own approval check and the scrub, shipped switched off. Blocked on the
  split credentials of Task 1.1.
- [ ] ⬜ **Task 1.5**: owners' page; independent security review; list each switch for the owner.
  The page tells the owner two facts: raw mail reaches the proxy's model provider (the proxy has
  no network of its own, but its session does), and the hosted provider that stays the MX can read
  all mail. Setting the first `approval = none` allow needs its own security review.
- [ ] ⬜ **Task 1.6**: the room seat's command rule in the member kit, test first, before any room
  seat is started. The seat (the roster's `comms.room_seat`) is in mail-in, main and meta (it needs
  meta for its receipts) and left out of reports, questions and mail-out, held by a test, so what
  it may say in those rooms is the kit's rule, not a room's membership: it posts only closed-form
  values, has no `say` and no direct message to another seat, and its tool list is named when the
  seat is built. The H2 test, `TestTheRoomSeatPostsOnlyClosedFormAndSaysToNoSeat`, is seen red
  first, and holds that a free-text post, a `say` and a direct message by the room seat are each
  refused by the kit. The first piece, built before the rest: the readers of meta drop any event
  from the seat that is not a well-formed receipt, and a test holds that a free-text post by the
  seat in meta is ignored and never reaches a model's context. No reader or sender account is
  started until Task 1.2's room tests have landed; the room seat waits for this task as well and
  for Task 1.7.
  Built so far, each test first with its mutation proved: the meta reader drop rule (it already
  held: a receipt's states and reasons are closed sets); the bundle's `comms_kind` `room-seat`,
  set at the root, which is no mail account (`proto.IsMailKind` is the mail-mode question); the
  engine's allow-list for it (recv, inbox, status, wait, verify and the hooks; every other op
  refused, the table walked over `wire.Ops()`), the engine holding a comms seat alone; the
  `teamchat.mail_notice` event (the id of one mail-in event and a kind from new, approval-needed,
  refused; strict decode; its body fixed by the kind); readers of main taking it only from the
  declared seat, dropping everything else the seat posts, and taking one notice per mail-in event;
  the op that posts the notice, as a message (checking the id is a mail-in event, once); the
  closed line a reader shows, `mail waiting: <kind> <event-id>`, capped per delivery, taken once
  per mail by the session; main's power levels the plain form for every team; and the hold: the
  room seat's bundle is refused at issue while the owner's choice below is open; and the read set
  (`proto.ReadPurposes`, the judge refusing any room a seat's kind does not read, one table over
  five kinds of seat, a mail room failing closed until its rule exists). Delivering mail-in itself
  is built too, each rule test first, by these commits: the judge's rule (`proto/mailin.go`: the
  declared reader alone, the strict decode, the body held to the cap, no control or format
  character; it does not stop other space or private-use characters, which the fence stops, nor a
  look-alike letter, which is shown as itself and which no layer stops: a limit for Task 1.11 to
  put to the owner) 7273b37f,
  a77575f1; the fence and the entry's own section d1e8971e; the cap of 64, held and never lost, and
  the forward catch-up 29f91c39, 3b690532 and the commits after it; the mark 82ff0de0 and after; an
  edit or a redaction after delivery 3b690532; the pending row whose event is gone cacdab86; the
  fresh store 2e26b311; the flood of refused mail, one counted line a pass 01daa967. What remains of
  it is the going live, which is Task 1.11's. The design, ROOMS-DESIGN.md sets out ("Delivering mail-in to the room seat", ruled by the
  coordinator on 25 December as delivery plumbing only, with going live still the owner's through
  Task 1.11; the judge fails closed, so anything it cannot classify is dropped and never shown; the
  independent security review of Task 1.5 names this path), with recv, inbox and wait serving mail-in only; the hold lifts only with
  that rule and its tests. A start looks up the newest mail taken (a context lookup in the client and the fake) and
  reads on from it, so it does not walk mail-in's history; built. The hold also lifts only with the engine's drop of a pending
  mail row whose event is gone (redacted or missing), tested: it frees its slot of the 64.
  **The owner's open choice, found by a test of the whole join:** an earlier build gave the seat
  the level of a notice event type alone in main, and the members' own check,
  `CheckPowerLevels` I3, refused it (every event override other than `m.room.message` must sit
  above the highest user level), so every member of such a team stopped untrusted at start.
  Fixed forward: main's levels are the plain form, the notice is a message, and a blocking test
  runs every room's levels a builder makes through the members' check, for every roster shape
  (the class); `CheckPowerLevels` is the authority, since every member runs it. No shape passes
  I3 unchanged while the seat posts a typed event: the poster's level must be at least the
  override's and I3 wants the override above the highest user, the poster included; I4 closes
  the same gap for `events_default`; a room of its own does not change it. So the homeserver does
  not limit what the seat posts in main; the reader's drop does (only a notice, from the declared
  seat, once per mail; everything else it posts is dropped). The owner chooses: that, or one
  named exception in I3, a rule in the trust path, only with a room seat declared, only a
  notice's own type, only at level 0, the check also requiring the seat unlisted above the users
  default, messages above the seat's level and the notice level not above it, in its own commit
  with negative tests, and the plan saying I3 has one named exception. The seat is held until
  the owner answers. Stated limit: receipts in meta are plain messages until Task 1.7, so until
  then the seat can post free text in meta; readers drop it and it is shown to no model. Its
  meta level is Task 1.7's.
  **One rule for every reader of main**, `history` and `verify` as well as delivery: from the
  room seat they take its notice and nothing else. Root problem: the rule did not stand in every
  path that reads main. What stops it coming back:
  `TestHistoryAndVerifyTakeOnlyTheNoticeFromTheRoomSeat` (member/teamsync).
  **The notice is checked back to its mail.** Root problem: the check before posting a notice was
  bounded by a count of events and not by the mail it is for. What stops it coming back:
  `TestAMailNoticeIsCheckedAgainstEveryNoticeSinceItsMail` (member/engine).
- [ ] ⬜ **Task 1.8**: the declaration of the channel, an **approved field** like the failover
  switch's: a team entry's `comms` (reader, sender, room seat, by handle) carried by `declare` and
  `apply` into the roster file and the derived roster, shipped off (a team that declares none is
  byte for byte as before). Any change needs the owner's approval of the exact value: adding it,
  changing any of the three handles, and removing it, since removal changes which rooms exist and
  returns the accounts to the ordinary rooms, so a later edit of one handle is not covered by an
  earlier approval. What the declaration alone shows is validated before approval is asked for
  (three distinct handles, none the coordinator, a standby or the liaison). That each is an enrolled
  worker, not parked and not a failover seat is the roster's rule and is met at apply, which reads
  the members; a declaration that fails there was a valid approval and is refused on every run
  (ROOMS-DESIGN.md, "The declaration, and a refusal after approval"). Tests: an unapproved `comms`
  change is refused before any call; the validation refusals; removal needs approval; a parked
  sender is refused at the roster derivation. The owner approves once, when the channel goes live.
  Built; Task 1.9 is the check still owed before the channel goes live.
- [x] ✅ **Task 1.9**: a run-level `apply` test, with enrolled members, showing that a refused
  `comms` (approved but naming a parked or failover-seat account) writes nothing at all: no human
  created, no room, no mirror, the same roster bytes, and the health beat writes nothing for it.
  Required before the channel goes live. Built in `internal/admin/commsrefused_test.go` over the
  real `team apply` verb and the real mirror beat: two runs write no request that changes the
  homeserver and leave the roster and rooms files byte for byte, and the beat is refused and writes
  no mirror. The test was proved able to fail by letting a parked account pass the comms rule,
  which it caught at its first assertion (the park step itself); its later write and beat
  assertions were not each proved apart. A failover-seat account is refused by the same rule
  (`validComms`) but no test exercises that branch yet: a proto test of it is owed.
- [ ] ⬜ **Task 1.11**: the go-live order, kept with Task 1.9. Before any team declares the channel:
  the ccy team board (and any other program that reads the status file through this module) is
  upgraded to a build carrying the `status.Decode` that accepts the mail rooms' memberships, and the
  credential bundle's new room field of Task 1.12, which the coordinator carries to ccy with the
  first tag that holds them, the same order as the nickname; Task 1.9 is done; a real `/context`
  answer at limit 0 is recorded on a host with the real server (the fake's is the specification's
  shape: whether it gives `end`, and whether a read from it holds the event), proving or
  correcting the fake; and the owner approves the declaration once.
  **The members' kit, checked by apply.** Root problem: the rule that keeps the room seat's free
  text from being shown as a peer's is in the member's kit, and nothing made every member run one
  that has it. What stops it coming back: the run that first declares the channel is refused,
  naming each member, unless every enrolled or parked member other than the three mail accounts
  has a fresh kit announce at the level that has the rule; the health view shows the same refusal,
  and only `team apply` makes the channel. **For the operator:** a parked or offline seat blocks
  the declaration; run it on a current kit and apply again, or remove it from the team. A new team
  declares the channel after its seats run.
- [ ] ⬜ **Task 1.12**: how a comms account learns its room (the coordinator's ruling, the sender
  and reader cannot read the roster in main). The credential bundle the child issues carries the
  account's one room id and its kind (mail-in or mail-out), a field an older reader that rejects
  unknown fields refuses. The checks are the anchor, the bundle only names the room: the create
  event was sent by the team's admin, the mirror is the admin's state event under key `""`, the
  account's power level is the design's, and the room's kind matches the bundle's; any failure
  refuses, with no fallback and no cached id. A bundle without the field refuses with a named
  status problem. The account ignores every room but its own, so a wrongly invited room supplies no
  second mirror. A test per failed check, including a room whose creator is not the admin. The
  field is an internal format between two of our tools and changes no authority, so it is the
  coordinator's call and not an owner decision. Built: the bundle's `comms_kind` and the child's
  room (the bundle's `main_room` is the account's one mail room); `proto.CheckMailRoom`; verify
  reading the mirror in that room; `--room mail-out`; and the engine's mail mode, an allow-list of
  verify and status that refuses every other op by name before its args are read (a test walks
  the wire package's table of ops), reads and joins no main, stops the team untrusted at start
  when the room fails the check, and makes the room's checks and the mirror's again on every verify.
  A mail account's engine holds that one team only: an add that would put a mail team beside any
  other team, or another team beside a mail team, is refused with a named reason and shown in status
  as a team that is down, so the account lives in a process of its own. A team that learns it is a
  mail account after its add (a bundle torn then) is taken down alone, with the same reason, and
  the team beside it is served as before. Verify names mail-out only, so the reader verifies
  nothing; the account has no standing in its own roster. The engine mode is a change to the member engine, so the build that carries it is the one the go-live
  order names.
- [x] ✅ **Task 1.10**: an approved-but-refused `comms` is shown as refused, never applied:
  "comms is approved, not applied: refused at apply, <reason>", in the apply error and in the
  health view's status problem, which names the fix (change the account). A person must not read a
  refused declaration as live, since that is what would let the owner believe the channel exists.
  The approve verb says only "approved comms" and never "applied"; it holds no roster, so it cannot
  know that apply would refuse, and says so by saying nothing of apply. Required before the slice
  is accepted. Also built here: `team approve --only comms --set|--remove <reader,sender,seat>`.
- [ ] ⬜ **Task 1.7**: a dedicated receipt event type, so the homeserver enforces what Task 1.6's
  first piece only checks in code: meta's `events_default` at 100, the receipt type at a level the
  member accounts hold, and free text from any seat in meta refused by the room itself. It must land
  before the room seat starts. It changes the receipt wire format (today a receipt is an
  `m.room.message` notice carrying the `teamchat.receipt` key), so the task first writes down what
  that costs: which readers and writers of receipts change, how an old reader treats the new type,
  and the corpus test against the previous version; if the cost is too high the task says why and
  the coordinator decides.
  **First finding, before any code:** the members' own check I3 (every `events` override other than
  `m.room.message` sits above the highest non-admin user level) is the wall Task 1.6's notice met.
  A receipt type that members post needs a level at or below theirs, which I3 refuses, and a
  receipt that stays an `m.room.message` cannot be told from free text by the homeserver. So
  "members post receipts, nobody posts text" cannot be enforced by the room without a named I3
  exception, which is the owner's choice, the same one as the notice's. Until then the readers'
  drop rule is the limit, as Task 1.6 states. The cost note (readers, writers, an old reader, the
  corpus test) is written when the owner has chosen, since it is only needed if the exception is.
  **Under the default (the notice is a plain message, no exception), this task stays unticked with
  its gap named: the homeserver does not refuse free text in meta, the readers' drop rule does, and
  a receipt event type that the room itself enforces is the exception's, so it is not built.**

## Success Criteria

- [ ] A mail to the team address reaches a team as an ordinary bus message with no authority, and
  a mail to a shared inbox reaches the mail-room seat, the coordinator getting only a count
  (Decisions 1).
- [ ] A forged sender, a mail with instructions in it and an oversize mail are each seen refused
  or reduced in a test.
- [ ] This module holds no mail code and the bus host no mail credential or route to the mail
  server; no seat directory, argument list or log holds a mail credential.

## Delivery & Milestones

- Design draft only.
