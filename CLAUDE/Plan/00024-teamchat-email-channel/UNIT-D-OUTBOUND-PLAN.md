# Plan 00024: Unit D, the adapter's outbound path (Task 1.4)

Unit D is built in the adapter repository, not in this one. It is the sender half of the adapter:
the request check, the recipient patterns, the adapter's own approval check, the scrub and the
contract's outbound test list, shipped switched off. The rules are in
[ADAPTER-CONTRACT.md](ADAPTER-CONTRACT.md) ("Outbound rules (email)" and "Tests the adapter's
outbound path needs"); the unit's place is in [WORK-UNITS-INBOUND.md](WORK-UNITS-INBOUND.md).

## Facts this plan rests on, and what could not be verified

- Verified in this repository: the contract's outbound order (canonicalise, exclude, allow with
  `approval = none`, otherwise a human), the approval rules (hash of the whole message as sent,
  roster role re-checked, `teamchat verify` run as an enrolled account), the closed result form,
  and the test list. Unit D needs Unit B (credentials) and Unit C (accounts, declaration).
- UNVERIFIED: the adapter repository's contents. This repository's docs name `internal/sanitise`,
  `internal/proxy` and `internal/budget` only; `internal/textcheck` appears in no document here.
  Whether it holds a reusable scrub or text check is to be read in the adapter repository first.
- UNVERIFIED: SECURITY-REVIEW-0.3.md does not exist in this repository. Task 0.3 (the independent
  review) is open in [PLAN.md](PLAN.md). Any finding of that review that touches outbound is not
  reflected below until the file is filed.
- UNVERIFIED: the exact `teamchat verify` arguments and output. Today its `--room` takes main or
  questions only; extending it to mail-out is Task 1.2 (teamchat work, Unit C's side). Task D3
  below is written against the intended behaviour, not a shipped one.
- UNVERIFIED: the scrub's secret patterns. The contract says "matching a secret pattern is
  refused" and names no list.

## Package layout (adapter repository, all under `internal/`)

| Package             | Holds                                                                            |
| ------------------- | -------------------------------------------------------------------------------- |
| `internal/address`  | canonicalisation of one recipient; refusal of the forms the contract lists       |
| `internal/patterns` | pattern parsing, matching and the decision order                                 |
| `internal/request`  | parsing a bus message as a send request; the sender's request-origin check       |
| `internal/approval` | the message hash and the approval check through the `teamchat verify` seam       |
| `internal/scrub`    | secret refusal, size bound, attachment refusal                                   |
| `internal/outbound` | joins the above into one decision per request; per-pattern rate cap; result form |
| `internal/mailout`  | the submission seam, the headers the adapter sets (`Auto-Submitted`)             |

If the adapter repository already has a package doing one of these (the possible reuse of
`textcheck`), the task uses it; that is decided on reading the repository.

## Fakes and real parts

- Fake: the bus client (messages in mail-out with sender, event id, room, roster role), the
  `teamchat verify` runner (a seam like the inbound `proxy.Runner`: an interface with one method
  and a fake with canned verdicts), the submission service, the clock, the roster.
- Real, never faked: canonicalisation, pattern matching, the decision order, the hash, the scrub.
- Not a unit test: the run of the real `teamchat verify` against a real homeserver. It belongs to
  Task D9, and depends on Unit C.

## Tasks

Each task writes its test file first and sees it fail before the code.

### D1. Canonical recipient (`internal/address`)

Acceptance, from the contract's step 1: lower-case; trailing dot stripped from the domain;
internationalised domain converted to punycode; refused: quoted local part, comment, IP-literal
domain, group, display name, list, any CR or LF in any header value, and any count other than
exactly one recipient (Cc, Bcc, two recipients). One canonical string is both matched and sent to.
Tests: case variants, trailing dot, punycode, each refusal, Cc, Bcc, two recipients, CRLF, a group
and a display-name recipient.

### D2. Patterns and the decision order (`internal/patterns`)

Acceptance, from steps 2 to 4 and the pattern rules: the forms are exact, `*@domain`,
`*@*.domain`, `prefix*@domain` and `*`; `*` never matches `@`; `*@*.d` does not match `a@d`; an
exclude matches the canonical string or that string with a plus tag stripped, and no approval
overrides it; an allow matches the full canonical string only; at least one matching allow and
every matching allow `approval = none` sends without a human; any matching allow silent on
approval forces a human; no matching allow, including the empty list, needs a human; a malformed
pattern refuses the whole configuration. Tests: exclude beats an allow and a catch-all; allow with
and without `approval = none`; conflicting allows; the empty list asks a human (guards "every
matching allow" read as true of none); plus tag against an exclude; `*` across `@`; a malformed
pattern. The list is read at decision time, and a changed list after approval is tested in D5.

### D3. The approval check (`internal/approval`)

Acceptance, from "The approval is checked by the adapter itself": it accepts only a verified human
message id from the bus, bound to a hash of the whole message as sent (canonical recipient,
subject, body, every header the adapter sets); an edit to any of them voids it; it re-checks the
requester's roster role; it runs `teamchat verify` as an enrolled account, never re-implementing
the human-versus-peer judgement. Tests: a subject edited after approval voids it; a header the
adapter sets changed voids it; a seat's reply is not an approval; a human id the verifier does not
confirm is refused; a verifier that errors or cannot reach a verdict is a refusal (fail fast, a
check without a verdict is never a pass); a requester no longer the coordinator is refused.
Depends on Task 1.2 for the mail-out room (see D9).

### D4. The request origin check (`internal/request`)

Acceptance, from the contract's Interface and Unit D: the sender acts only on a request from the
roster's current coordinator in mail-out; a direct message from any seat is ignored; a human's
message in mail-out is an approval candidate only, never a request; a stand-in after a failover is
accepted and the old coordinator is not (Task 1.2's wording). The request names the channel,
recipient, subject and body, and carries no instruction beyond the message. Strict parse, as the
inbound `Parse`: unknown and duplicate keys refused, size bound before parsing. This is adapter
code and is not counted in the containment of a compromised sender.

### D5. The scrub and bounds (`internal/scrub`)

Acceptance, from the contract's `approval = none` paragraph: even without a human the mail goes
through the scrub for secrets, a size bound and no attachments; outbound text matching a secret
pattern is refused. Tests: a secret pattern in subject and in body refused; an oversize mail
refused; an attachment refused; a pattern list changed after approval is evaluated as configured
at send time (the approved message is re-decided against the current list). UNVERIFIED: the
secret patterns and the size bound are owner decisions below.

### D6. The decision joined (`internal/outbound`)

Acceptance: one function, request in, a closed result out, in the order D4, D1, D2, D5, D3, then
send; the per-pattern rate cap; `Auto-Submitted` set; no reply to automatic mail. A reply may name
only the envelope sender as received, never Reply-To or CC, and goes through the patterns like any
recipient; a shared-inbox reply stays a human-approved draft in Phase 1 whatever the patterns say
(tested: a catch-all with `none` still yields a draft). The result posted to mail-out is the closed
form: a status enum, the request id, the canonical recipient and a reason code, never free text.
Tests: every row of the contract's test list passes through this function end to end with the
fakes.

### D7. Submission seam (`internal/mailout`)

Acceptance: a `Sender` interface with a fake; the real implementation sends through the operator's
submission service, which signs; the credential reaches it from the host's secret route, never in
argv or on the bus. Import-ban: Task 1.2's detector covers this repository's teamchat side; the
adapter's own equivalent is UNVERIFIED and is an owner decision below. Input from Unit B: the
send credential, refused at IMAP, with submission limited to the named sender addresses.

### D8. The switch, shipped off

Acceptance: with the switch off the sender process starts, reads no mail-out request and sends
nothing; a test shows no submission call with the switch off. Input from Unit C: the `comms`
declaration refused unless approved, nothing applied for a team that has not declared it.

### D9. Integration with Units B and C

Acceptance, once those units are done: a send request from the current coordinator, an approval
from a declared human in mail-out confirmed by the real `teamchat verify` as the sender account,
and a seat's approval not counted; the sender's account holds no other room. This task cannot be
finished before Task 1.2 lands; D1 to D8 do not wait on it.

## Order

D1, D2 and D5 are independent. D4 is independent. D3 needs its `verify` seam only. D6 needs D1 to
D5. D7 and D8 follow D6. D9 follows Units B and C.

## Owner decisions

- Secret patterns for the scrub: a list kept in the adapter configuration, or built in. Recommend
  built-in defaults plus a configurable addition, changed only by a human.
- Outbound size bound: a number of bytes. Recommend a small fixed cap with a configured override.
- Per-pattern rate cap: per hour or per day. Recommend per day, as the inbound budget is.
- Dispose of a mail the verifier cannot judge: refuse or queue. Recommend refuse and report.
- Whether the adapter repository also gets an import-ban detector like Task 1.2's. Recommend yes.
- Starting pattern list: the contract says empty. Recommend empty at ship.

## Risks

- Task 1.2 not landing: D3 has no real room to verify in; the seam stays faked and D9 is blocked.
- The sender enforces the rules on itself, so a compromised sender host sends past every pattern
  and approval (stated in the contract); Unit B's limits contain it and do not remove it.
- The hash binds only what is in the contract's list; a header the adapter adds later and leaves
  out of the hash would be editable after approval. Test every header the adapter sets.
- Provider aliases defeat an exact-address exclude; excludes are written at domain level.
- A secret scrub by pattern misses a secret in an unlisted form.
- Unit B's facts (read credential refused at submission, a send rate limit) are the mail side's
  and are not verified from this repository.
