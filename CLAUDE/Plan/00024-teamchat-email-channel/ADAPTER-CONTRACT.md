# Adapter contract (Plan 00024)

What a comms adapter is, what it may do, and the outbound rules the email adapter enforces.
The adapter is its own process and its own repository, run on a host that is not the bus host;
teamchat holds none of it ([PLAN.md](PLAN.md) says why). Email is the first adapter; the
contract is written so a second kind (chat of another system, a webhook) is the same shape.

## The two tiers

1. **The adapter (tier one): deterministic code, no model.** It holds the channel's credentials,
   fetches and sends, sanitises raw input, runs the pattern rules below, checks the reader's answer against a closed schema, and talks to the bus as two declared accounts, a reader and a sender. It is the only
   thing that touches attacker input directly.
2. **The reader (tier two): a model, in a seat that can do nothing but answer about one mail.**
   A normal seat with a locked-down configuration ([PLAN.md](PLAN.md), the reader bullet). It pulls
   one sanitised item from the adapter and hands back one closed-schema answer. It holds no team or
   channel credential and never talks to the bus or the channel.

Raw input goes to the reader and to no other model; the coordinator and every other seat see only
the checked answer.

## Interface

Inbound, per item: the adapter sanitises the item, gives it to the reader when the reader asks, checks the answer
with a strict parser (unknown keys refused, a size bound before parsing, since the credential
holder now parses model output) against the schema the use was given (enums, numbers, lengths, charset; a string field is
short and only the mail-room seat receives strings, the coordinator gets enums only), and posts
the result to the bus as an ordinary message from the reader account. The post carries a
fixed first line saying it is data from outside and unverified. Past a hard per-day budget,
kept per inbox as well as in total so one inbox's flood cannot starve the others, the adapter
queues or drops with a count and never stops the seats.

The adapter is two processes with two bus accounts and two mailbox credentials: the reader (the
read credential, the mail-in room, post only) and the sender (the send credential, the mail-out
room). The reader never sees a send request or an approval. A compromise of the adapter host is
a mailbox compromise (reads everything, and the sender can send past every pattern since it
enforces them on itself); the two processes and the mail side's own limits (submission limited
to named sender addresses, a rate limit) contain it and do not remove it.

Outbound: a coordinator's send request is a bus message naming the channel, the recipient, the
subject and the body; the sender acts only on one from the roster's current coordinator in mail-out
and ignores a direct message from any seat and a human's message as a request (a human's message
there is an approval candidate only). This check is adapter code, so it is not counted in the
containment of a compromised sender. The sender, as a bus client, applies the rules below,
checks any human approval, sends, and posts the result in a closed form (a status enum, the
request id, the canonical recipient and a reason code; never free text) that the skill text
treats as data.
Nothing on the bus carries a credential and the request carries no instruction for the adapter
beyond the message to send.

Configuration (the pattern list, the mailbox mapping to a team, the budget) is the adapter's own
file, changed only by a human; the bus cannot change it.

## Outbound rules (email)

Every recipient, a reply's too, goes through the team's recipient patterns, in this order. A
reply may name only the envelope sender as received (no sender is verified, and a forged one
makes a reply backscatter to a third party), never Reply-To or CC; that limits who may be named
and grants no approval.

1. Canonicalise: lower-case, strip a trailing dot from the domain, convert an internationalised
   domain to ASCII (punycode), and refuse a quoted local part, a comment, an IP-literal domain,
   a group, a display name, a list, any CR or LF in any header value, and any mail with other
   than exactly one recipient (no Cc, no Bcc). Also refused: more than one `@`, percent and bang
   routing forms, an empty label or a double trailing dot, whitespace or NUL, a non-ASCII local
   part (SMTPUTF8), a local part or domain over its length limit; the one IDNA converter and its
   mode are named in the adapter's build, since mappings differ. The one canonical string is both
   what is matched and what is sent to.
2. An exclude pattern that matches the canonical string, or that string with a plus tag
   stripped (an exclude on `a@x` also stops `a+t@x`), refuses the mail outright, and no
   approval overrides it. An allow matches the full canonical string only.
3. Otherwise, if at least one allow pattern matches and every matching allow says
   `approval = none`, it sends without a human. Any matching allow that says nothing forces
   step 4; with no matching allow, as on the empty list, this step does not apply.
4. Otherwise, including no match at all, a human approves the exact message first.

Patterns are an exact address, `*@domain`, `*@*.domain`, `prefix*@domain`, or `*` for every
address, each allow or exclude; `*` never matches `@`, and `*@*.d` does not match `a@d`. A
malformed pattern refuses the adapter's whole configuration, never skips the entry. The adapter
evaluates the list as configured at send time, not as a requester reports it. The list starts
empty (every mail needs a human) and the owner relaxes it by steps towards a catch-all with
excludes. A reply from a shared inbox stays a human-approved draft in Phase 1 whatever the
patterns say. An exact-address exclude cannot stop a provider's own aliases (dotted forms, other
plus-like delimiters), so an exclude is written at domain level where that matters.

`approval = none` still goes through the scrub for secrets, the size bound, a per-pattern rate
cap, a per-team daily volume cap and no attachments. The first `approval = none` allow a team
gets reopens an exfiltration path for a coordinator that holds private data, so setting it needs
its own independent security review. The adapter sets `Auto-Submitted`, never replies to
automatic mail (a null return path, an `Auto-Submitted` other than `no`, `Precedence` bulk or
list, a `List-Id`: each a test), and sends through the operator's submission service, which signs.

The approval is checked by the adapter itself, never taken on a requester's claim: it accepts
only a verified human message id from the bus, bound to a hash of the whole message as it will
be sent (the canonical recipient, the subject, the body and every header the adapter sets; an
edit to any after approval voids it; `Date` and `Message-Id` are fixed in the draft, never set at
send time), and re-checks the requester's roster role. An approval is single-use: it is bound to
the request id, consumed by the one send, and has an expiry; a second request of the identical
message needs a new approval. A human approves in a closed form, a fixed token naming the draft
id, never free text read as yes or no. It checks by
running the `teamchat verify` command as an enrolled account with member state, never by
re-implementing the human-versus-peer judgement on the homeserver, which would drift; verify
reads the event in a room, and today it reads only the main and questions rooms (its `--room`
choice), so extending it to the mail-out room is new teamchat work (Task 1.2). The adapter is
in the two rooms where requests and approvals happen and nowhere else: **mail-in** (the adapter posts its checked summaries; the mail-room seat
and humans read; the coordinator gets a count) and **mail-out** (the coordinator posts send
requests, the adapter posts drafts and results, humans approve; no summaries).

## The infrastructure side's answers (2026-12-19 21:11Z)

Taken as given, on its word, until its own plan records the checks:

- The adapter is a reader and a sender on the mail side; two bus accounts on one guest, each with
  its own state directory (0600) and one enrolment each; shipped switched off; the owner approves
  the enrolment at build.
- The repository's proposed name is `lts-agentic-mail-adapter`; it waits on the owner for creation,
  and until it exists the build is in an infrastructure plan folder.
- The mail server's spam headers, from its documentation and not checked against the pinned
  version: `X-Spam-Status` (Yes or No per recipient, added at delivery, no score) and
  `X-Spam-Score` (`spam` or `ham` and a score, added at DATA). They appear only once the filter is
  enabled at handoff. The adapter reads them as advisory marks only, never a gate.
- The split read and send credentials per mailbox, with both refusal tests and a tested send rate
  limit, are the infrastructure side's first phase; the check that the chat server has no route to
  the mail server is its own script with the result recorded. Task 1.1 closes on those records.

## Tests the adapter's outbound path needs

Each step of the order is a test: an exclude beating an allow and a catch-all; an allow with and
without `approval = none`; conflicting allows; the empty list asking a human (the guard against
reading "every matching allow" as true of none); a subject edited after approval voiding it;
case variants, a trailing dot and punycode; a plus tag against an exclude; Cc, Bcc or two
recipients; CRLF; a group or display-name recipient; a reply going through the patterns, and a
shared-inbox reply staying a draft under a catch-all with `none`; a malformed pattern refusing
the configuration; a pattern list changed after approval; `*` across `@`; an approval used a second time, an
expired one, and a free-text message that is not the closed token; each canonicalisation refusal
of step 1; a mail whose `Date` or `Message-Id` differs from the draft's; and the automatic-mail
refusals listed above.
