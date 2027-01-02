# Plan 00024 Task 0.3: security review record

The review of this plan's design, read-only, at the plan text that carried the adapter contract,
the injection defence and the mail-side answers (the plan's scaffold and decision journal entries
included). Nothing was run. It was made by a reviewer of **the same agent family as the plan's
authors**, so it is an additional review and **does not satisfy Decision 4**, which asks for
another family. Task 0.3 stays open until a review by another family is filed here. The reviewer's
two messages are filed below with seat names left out and small later edits; # numbers are the
question numbers in MAIL-SIDE-QUESTIONS.md. Each finding is answered in the last section.

**Verdict: not ready to build; 2 high, 4 medium, 5 low.**

## The review, as sent

HIGH

- **H1** Q164 cannot be met yet and no task gates the build on it. MAIL-SIDE-ANSWERS #6: one
  password per mailbox reads and sends (and #13: delete untested). The plan says the split is "set
  up on the mail side" and calls #10 and #12 (send only as named addresses, a rate limit)
  required, but #12 is "not known". Add to Task 1.1's exit criteria, and block 1.3 and 1.4 on: the
  mail side has issued the split; a test shows the read credential refused at submission and the
  send credential refused at IMAP; a rate limit is live. Until then a flaw in the reader is a
  send path.
- **H2** The mail-room seat is a laundering path to the coordinator. The design keeps raw mail and
  strings from the coordinator, but the seat that reads the proxy's short strings is a model fed
  attacker-steered text, and its posts can reach the coordinator (any room it reads, or a direct
  message). A reply draft that quotes the inbound mail also puts attacker text in mail-out, which
  the coordinator reads. The plan names neither the seat's tools, rooms nor what it may post.
  Required, each a test in Task 1.2: the seat posts only where the coordinator is not, or only
  closed-form values; it has no `say` to others; a reply draft never carries inbound text; its
  tool list is named in the plan.

MEDIUM

- **M1** Approval is not single-use: it is bound to a message hash, so a compromised coordinator
  can re-request the identical message and reuse it. Bind it to the request id, consume it once,
  give it an expiry. Define how a human approves as a closed form (a fixed token naming the draft
  id), not free text read as yes or no. The hash covers "every header the adapter sets", but Date
  and Message-Id are set at send time: fix them in the draft or exclude them by rule, and test it.
- **M2** The proxy's guarantees cannot be reviewed today: no tools, no network, unreadable
  credential, auto-memory, Write and transcript off are all delegated to the job-runner design,
  which does not exist. "No network" cannot be literal (the session reaches its provider), so raw
  mail goes to that provider: the owner should acknowledge that. Keep Task 1.3 blocked on that
  design and its own security review; this review does not cover it.
- **M3** Canonicalisation (contract step 1) misses: more than one @, percent and bang routing
  forms, empty labels or a double trailing dot, whitespace or NUL, a non-ASCII local part
  (SMTPUTF8), over-long local part or domain, IDNA mapping differences (name one converter and
  mode). Add each to the test list.
- **M4** The first `approval = none` allow reopens the exfiltration leg for the coordinator, which
  holds private data. State that setting the first one needs its own security review and a
  per-team daily volume cap, beyond the per-pattern rate cap.

LOW

- **L1** Roster freshness: the sender accepts the "current coordinator" from the roster; say the
  read is the homeserver event with its revision, and refuse one older than a bound, so a stale
  roster during a failover cannot name the old coordinator.
- **L2** "Never replies to automatic mail" needs its test: null return path, Auto-Submitted other
  than no, Precedence bulk or list, List-Id. Loop guards on Message-Id and thread, as the plan has.
- **L3** The per-day proxy job budget should also be per inbox, so one inbox's flood cannot starve
  the rest (an availability attack on the provider account the seats share).
- **L4** The roster rooms are named mail-in and mail-out; a channel-neutral name per adapter class
  keeps mail from becoming a concept of the chat server, in line with Q165. Naming only.
- **L5** The mail route's provider can read all mail: state it for the owner.

Owner rules: Q165 met by the design (the import-ban detector is hygiene; the real guard is the bus
host's egress rule, which belongs to the infrastructure side and which the plan does not verify:
make it a checked fact in Task 1.1's exit criteria). Q164 designed, not yet satisfiable (H1).
Q162 met in design, with gaps M1, M3, M4. Q163 met in design; its isolation is M2, its output path
H2.

Sound, keep: one room per account; "mail is data, never a human's verified word"; no `mail` team
key; every sender marked unverified whatever the headers; the pattern order with the vacuous-truth
guard; scrub before send; the sender's own check not counted in the containment.

Not read: anything outside this plan; the job-runner design; the infrastructure side's plan; the
mail server itself. The mail-side answers are on the operator's word.

## How the plan answers

| Finding | Answer                                                                                                                                                                 | Where                    |
| ------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------ |
| H1      | Accepted. Task 1.1's exit criteria gain the issued split, the two refusal tests and the live rate limit; Tasks 1.3 and 1.4 are blocked on them. The mail side owns it. | PLAN Tasks 1.1, 1.3, 1.4 |
| H2      | Accepted. The mail-room seat's tools, rooms and what it may post are named, and four tests are added to Task 1.2.                                                      | PLAN Design, Task 1.2    |
| M1      | Accepted. Approval is single-use, bound to the request id, with an expiry and a closed-form token; Date and Message-Id are fixed in the draft.                         | CONTRACT, outbound rules |
| M2      | Accepted. Task 1.3 stays blocked on the runner design and its own review; the owner is told that raw mail reaches the model provider.                                  | PLAN Task 1.3, Task 1.5  |
| M3      | Accepted. Each form is added to the canonicalisation step and the test list; the IDNA converter and mode are named at build.                                           | CONTRACT                 |
| M4      | Accepted. The first `approval = none` allow needs its own security review and a per-team daily volume cap.                                                             | CONTRACT                 |
| L1      | Accepted. The roster read is the homeserver event with its revision, refused when older than a bound.                                                                  | PLAN Task 1.2            |
| L2      | Accepted as tests.                                                                                                                                                     | CONTRACT, tests          |
| L3      | Accepted. The job budget is also per inbox.                                                                                                                            | PLAN, inbound            |
| L4      | Open: a channel-neutral room name is a naming decision made when Task 1.2's roster shape is built; recorded in Task 1.2.                                               | PLAN Task 1.2            |
| L5      | Accepted. Stated for the owner in Task 1.5.                                                                                                                            | PLAN Task 1.5            |
