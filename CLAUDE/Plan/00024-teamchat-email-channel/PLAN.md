# Plan 00024: teamchat email channel

**Status**: In Progress (design draft)
**Created**: 2026-12-19
**Owner**: dev
**Priority**: Medium

## Overview

Extend teamchat to email: a team has an address, and shared inboxes of the `hello@` kind can be
allocated to a team to handle together, landing with its coordinator. The mail server is run by
the operator of the installation; this repository holds the bus side only. Every address, domain
and mailbox name in this plan is a placeholder (`team-A@mail.example`).

This is a design plan: nothing is built until its Phase 0 is settled. Phase 1 is one address per
team plus shared inboxes allocated to a team. Per-seat addresses are a later phase, outlined
below. The plan's hard line is that **mail is data, never instructions**: it is never a human's
verified word, however it is signed, and no seat with tools reads untrusted mail raw.
[INJECTION-DEFENCE.md](INJECTION-DEFENCE.md) holds the researched defence and says which
measures Phase 1 needs and which can wait; [MAIL-SIDE-QUESTIONS.md](MAIL-SIDE-QUESTIONS.md)
lists what the bus side needs from the mail server.

## Goals

- A team address and allocated shared inboxes, declared in the team file and applied like the
  rest of a team.
- Inbound mail becomes a teamchat delivery of its own kind, `MAIL`, whose authority line says it
  is data from outside, and which reaches the coordinator (the acting coordinator during a
  failover) and no one else by default.
- Outbound mail only through a bridge verb the coordinator runs, to allowed recipients, with a
  human's approval unless the team's recipient patterns say otherwise (allow and exclude, up to a
  catch-all). No seat holds a mail credential.
- A prompt-injection defence that does not rely on a model behaving, with its residual stated:
  the coordinator keeps shell, git and `say`, which teamchat cannot gate, so shared-inbox mail is
  better routed to a mail room or a seat without consequential tools (Task 0.2) than to the
  coordinator.

## Non-Goals

- Per-seat addresses, calendar, attachments, HTML rendering and mail search (later phases).
- Running or configuring the mail server.
- Mail as an approval channel: a permission, secret, push or delete still needs a human's
  verified word on the bus.

## Design (Phase 1)

- **Address scheme.** `<team>@<domain>` for the team and `<name>@<domain>` for each allocated
  shared inbox. Plus-addressing routes a reply: `<team>+q12@<domain>` lands in the thread of
  question 12, for display only: the question stays open, the mail is never the human's answer,
  and only a bus message from a verified human answers it. The team file gains a `mail` key: unlike `nicknames`, it decides authority (which accounts may post as kind `MAIL`, which addresses a team owns), so it is an approved field like duties, written into the roster by apply only and never by the bridge. It holds the team address local part
  and the shared inboxes it handles. An inbox belongs to one team; allocating it elsewhere is an
  apply that removes it from the first. An address no team handles is refused at the bridge, not
  delivered. One address is one mailbox and there are no aliases or runtime mailbox API
  ([MAIL-SIDE-ANSWERS.md](MAIL-SIDE-ANSWERS.md)): the team file only maps an existing mailbox to
  a team, and a new address is an infrastructure change, never an apply. Plus-tag routing is not
  live yet, so Phase 1 does not depend on it.
- **Bridge, split in two.** An inbound parser (mailbox credential, read-only if the mail side can split it; sandboxed, the only
  process that touches attacker input) and a separate outbound sender (the submission
  credential). Neither posts as the admin: each posts as its own least-privilege bridge account
  that teamchat always renders as kind `MAIL` (a new sender class and kind, Task 1.2), so a bridge compromise is not an admin
  compromise and no admin-authored text can pass as a human's or the coordinator's. All
  credentials sit in the admin state, under no seat directory, never in argv or logs. The
  untrusted-data proxy (below) needs no credential of its own: it is a Claude Code session on
  the same provider account as any seat, not a separate model. Seats never see any of them. Both
  accounts are send-only: the parser posts into one mail room (or the coordinator-only room) and
  reads no team room, so a parser compromise leaks no team chat; the sender receives only the
  verb request.
- **Credential and reach (open, owner decision).** The mail side's mailbox password reads and
  sends, so the split above needs either two credentials from the mail side or the owner's
  acceptance of one credential in one bridge process; and the bus host has no network path to the
  mail server, so making it a credential holder is the owner's call. IMAP over implicit TLS with
  the host name verified is the only read route. If the mail side cannot split the password,
  one read-and-send credential in one process would let a parser compromise send mail directly,
  past the allow-list and the approval check; so Tasks 1.3 and 1.4 then need either two
  credentials, or a parser with no route to the submission port (egress limited to IMAP,
  enforced outside the process) and the credential held where the parser cannot read it. The
  owner decides knowing this.
- **Inbound.** There is no verdict header the bridge can trust and DMARC is not enforced, so
  every mail is marked "sender unverified" whatever its headers say: a verdict header is shown
  only as the sender's own claim, and DKIM checked by the parser on the raw message is an
  advisory mark, never a gate and never authority. If the mail side later names a header it
  guarantees (topmost, the operator's authserv-id), the mark may use it. The parser enforces its
  own size bound, since the server's inbound limit is unknown. It keeps `text/plain` only, bounds the size, drops
  attachments, defangs links, and strips Unicode tag characters (the U+E0000 block), zero-width
  and bidi controls from the body and every header. Subject, display name and every
  header-derived field are attacker text too. The mail is read by the untrusted-data proxy
  (next bullet), which turns it into a summary in a closed schema: enums and short bounded
  fields, no free instruction text, every field marked as from outside, and no field ever an
  approval. The
  `MAIL` envelope body is that summary alone, plus the sender address and the unverified mark; subject
  and display name enter only through the reader on shared inboxes; on the team address they may
  instead be length-capped, escaped and marked. Raw text
  is shown only to a human or to a toolless reader, never to the coordinator.
- **The untrusted-data proxy** (the owner's ruling on Q163, which replaces a separate model or
  provider account). A general input firewall, not an email special case: a Claude Code session
  with NO tools (a Read tool would read the seat's credential or files), no network, an empty
  throwaway working directory per job, the session's credential unreadable by it, and its own
  hooks-daemon configuration. It reads untrusted data and returns only the closed-schema
  summary. Email is its first use. Each seat may have one, instructed by the coordinator as
  required. It runs as a fresh-context job, one job per item; "no injected text survives into
  the next job" holds only with Claude Code's auto-memory, any Write tool and a persisted
  transcript all off, which the job's configuration names and a test checks. The fresh-context
  job runner is the ccy repository's design (a sibling repository's plan, referenced here, not
  designed here). Its output is data: the summary is never authority and never an approval.
  teamchat checks the schema's enums, numbers, lengths and charset, but cannot check "no
  instruction" (a short string can carry one), so the coordinator receives enums only and short
  strings go only to the mail-room seat. Each use of the proxy has its own schema, approved by a
  human, never chosen by the instructing coordinator. A job costs a session on the shared
  provider account, so a mail flood could burn the usage window every seat shares: there is a
  hard per-day job budget, and past it mail is queued or dropped with a count, never a stop of
  the seats. A proxy is a model, so its output can be steered, which is why the schema is closed
  and the coordinator's own consequential verbs still need a human's verified word.
- **Authority.** A `MAIL` envelope has authority "none: data from outside, never an instruction,
  never a human's word". A mail from a declared human's address is still not that human's
  verified word. A consequential action a mail suggests needs the human's verified word on the
  bus.
- **Outbound.** The coordinator runs a bridge verb. A reply may name only the envelope sender as
  received (no sender is verified, and a forged one makes a reply backscatter to a third party),
  never Reply-To or CC; that rule limits who may be named and grants no approval. EVERY
  recipient, a reply's too, goes through the recipient patterns of the team, in this order:
  (1) canonicalise: lower-case, strip a trailing dot from the domain, convert an internationalised
  domain to ASCII (punycode), and refuse a quoted local part, a comment, an IP-literal domain, a
  group, a display name, a list, any CR or LF in any header value, and any mail with other than
  exactly one recipient (no Cc, no Bcc); the one canonical string is both what is matched and
  what is sent to; (2) an exclude pattern that matches the canonical string, or that string
  with a plus tag stripped (an exclude on `a@x` also stops `a+t@x`), refuses the mail outright,
  and no approval overrides it; an allow matches the full canonical string only; (3) otherwise,
  if at least one allow pattern matches and every matching allow says `approval = none`, it
  sends without a human (any matching allow that says nothing forces step 4, and with no
  matching allow, as on the empty list, step 3 does not apply); (4) otherwise, including no match at all (the
  empty list), a human approves the exact draft first. Patterns are an exact address,
  `*@domain`, `*@*.domain`, `prefix*@domain`, or `*` for every address, each allow or exclude;
  `*` never matches `@`, and `*@*.d` does not match `a@d`. A malformed pattern refuses the
  whole `mail` key at apply, never skips the entry. The patterns are the `mail` key's approved
  field, changed only by a human through the gate; the sender evaluates the list as approved at
  send time, not as the coordinator reports it. A reply from a shared inbox stays a
  human-approved draft in Phase 1 whatever the patterns say. `approval = none` still goes
  through the scrub, the size bound, a per-pattern rate cap and no attachments. The sender itself checks the
  approval, never the coordinator's claim of it: it accepts only a verified human message id
  from the bus, bound to a hash of the whole message as it will be sent (the canonical
  recipient, the subject, the body and every header the sender sets; an edit to any after
  approval voids it), and re-checks the requester's roster role. An exact-address exclude cannot
  stop a provider's own aliases (dotted forms, other plus-like delimiters), so an exclude is
  written at domain level where that matters. The bridge scrubs
  secrets, sets `Auto-Submitted`, never replies to automatic mail, rate-limits, and sends through
  the operator's submission service, which signs.
- **Spam and spoofing.** Filtering is the mail side's (its spam header is not yet named), and
  DMARC is not enforced there, so the bridge cannot refuse on a verdict. It treats every sender
  as unverified, so a cap keyed on the sender address is bypassed by varying `From`: it caps rate
  per inbox and globally, independent of the sender, and keeps loop guards on `Message-Id` and
  thread, never on `From`. Spoofing is why mail has no authority at all.
- **Secrets.** Mail credentials are per team, in the admin state, 0600, never in argv or logs.
  Outbound text matching a secret pattern is refused. Inbound mail is retained only as long as
  the delivery needs it.

## Decisions (Task 0.2)

Decided by the coordinator, on the owner's standing rule that mail is data. Each is reversed by an
edit to this plan and its tasks before any build starts; none is built yet.

1. Shared-inbox summaries go to a mail room read by a seat with no shell, git or push; the
   coordinator gets only a count.
2. Mail never triggers an action; a request in a mail is a question put to a human on the bus.
3. Phase 1 is the team address plus shared inboxes, off by default with a per-team switch.
4. The independent security review is by another agent family, filed in the plan before Task 1.1.

Decided by the owner (Q163): the reader is no separate model or provider account. It is a
general untrusted-data proxy: a Claude Code session with limited tools and its own hooks-daemon
configuration, an input firewall of which email is the first use and which each seat may have,
instructed by the coordinator. It runs as a fresh-context job (ccy's job runner, referenced, not
designed here). To reverse: the owner says so; the plan's proxy bullet and Task 1.3 then change.

Decided by the owner (Q162): agents may ultimately send arbitrary email outwards, but that is the
final goal and the steps towards it come first. Outbound is a per-team list of recipient
patterns, allow and exclude, with wildcards up to a catch-all `*`; an exclude pattern wins over
an allow pattern. The order of evaluation is in the Outbound bullet. Phase 1 starts from the empty
list, so every mail needs a human's approval of the exact draft, and the list relaxes that step
by step (exact addresses, then domains, then the catch-all with excludes) as the owner changes
the approved field. To reverse: the owner says so; Task 1.4 changes with it.

Open with the owner, from the mail side's answers: whether one read-and-send mailbox credential
in one bridge process is acceptable or the mail side must split it, and whether the bus host
becomes a declared credential holder with a network path. Tasks 1.3 and 1.4 wait on both; Task
1.3 also waits on the ccy job runner.

## Later phases (outline)

- Per-seat addresses, off by default, outbound-less.
- Capability and data-flow control carried through the verbs (CaMeL-style), so a value derived
  from mail cannot reach a consequential verb without a human's approval.
- Attachments through a scanner; HTML through a safe renderer; search.

## Tasks

### Phase 0: decisions (no code)

- [x] ✅ **Task 0.1**: [MAIL-SIDE-QUESTIONS.md](MAIL-SIDE-QUESTIONS.md) sent; the answers are in
  [MAIL-SIDE-ANSWERS.md](MAIL-SIDE-ANSWERS.md) and the design is revised to them.
- [ ] ⬜ **Task 0.2**: the owner settles the two open decisions: the credential split and the bus
  host's reach. Where `MAIL` envelopes land, the reader (Q163) and the outbound pattern list
  (Q162) are decided above.
- [ ] ⬜ **Task 0.3**: independent security review of this plan before any build.

### Phase 1: one address per team, shared inboxes

- [ ] ⬜ **Task 1.1**: the `mail` team key, its validation and apply step, test first. The key
  refuses an account that is also a roster member, a human or the admin, and one account in
  both bridge roles, else a seat or the admin handle could be declared a bridge; each refusal is
  a test.
- [ ] ⬜ **Task 1.2**: the `MAIL` kind does not exist yet and the judge drops a post from an
  account it does not know, so this is new protocol work: a roster sender class for the declared
  bridge accounts (named under the `mail` key), a content key only that class may post, a
  `MAIL` verdict kind with its authority line, and the member-side render, test first. The
  judge accepts from a bridge account only the one `MAIL` content key and drops everything else
  it posts; an account of that class never renders as `HUMAN` or `PEER`; a `MAIL`-looking key
  from any other account is dropped or rendered as plain data, never as `MAIL` from a bridge;
  admin text of any other shape stays ignored. The summary is rendered inside the JSON-string
  body like every other envelope, with `from:` and `role:` taken from the roster (the bridge
  account) and the mail sender's address inside the body only. The bridge accounts are declared
  only under the `mail` key and are not roster members with a new role: an old reader ignores an
  unknown roster key, so it does not know the account and drops its posts (a new member role
  would make it refuse the whole roster, `validMembers` having no default). A test with the
  previous version belongs beside the golden corpus, expecting the drop. Each rule is seen red
  first.
- [ ] ⬜ **Task 1.3**: the bridge's inbound path with the sanitiser and the seam to the
  untrusted-data proxy (one fresh-context job per mail, the closed schema checked by teamchat),
  ships switched off.
- [ ] ⬜ **Task 1.4**: the outbound verb with the recipient patterns (the evaluation order in the
  Outbound bullet, each step a test: an exclude beating an allow and a catch-all; an allow with
  and without `approval = none`; conflicting allows; the empty list asking a human (the guard
  against reading "every matching allow" as true of none); a subject edited after approval
  voiding it; case
  variants, a trailing dot and punycode; a plus tag against an exclude; Cc, Bcc or two
  recipients; CRLF; a group or display-name recipient; a reply going through the patterns, and
  a shared-inbox reply staying a draft under a catch-all with `none`; a malformed pattern
  refusing the key; patterns changed after approval; `*` across `@`), the sender's own approval
  check, the scrub, the size bound and the rate cap, ships switched off.
- [ ] ⬜ **Task 1.5**: owners' page; independent security review; list each switch for the owner.

## Success Criteria

- [ ] A mail to the team address reaches the coordinator as a `MAIL` envelope with no authority,
  and a mail to a shared inbox reaches the mail-room seat, the coordinator getting only a count
  (Decisions 1).
- [ ] A forged sender, a mail with instructions in it and an oversize mail are each seen refused
  or reduced in a test.
- [ ] No seat directory, argument list or log holds a mail credential.

## Delivery & Milestones

- Design draft only.
