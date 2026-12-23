# Plan 00024: the units the inbound path still needs, each with its owner, inputs and acceptance

The adapter's pure inbound parts are built (the adapter repository, branch `ci/inbound-13`):
`internal/sanitise`, `internal/proxy` (the job seam `Runner`, the strict `Parse`) and
`internal/budget`. Nothing there connects to a mailbox, a model or the bus. What is left is five
units. Each says who builds it, what it is given, and how anyone can tell it is done.

## Unit A: the proxy job runner (owner: the ccy repository)

The adapter's `proxy.Runner` has one method, `Run(ctx, Job) (RawResult, error)`. `Job` carries the
sanitised mail text, an inbox id and a job id; `RawResult` is bytes. A real runner starts the
untrusted-data proxy and returns what it answered. [ADAPTER-CONTRACT.md](ADAPTER-CONTRACT.md) gives
the proxy as a fresh-context Claude Code job with no tools, no network, no credential and an empty
throwaway directory; the rest below is from the section "The reader is an untrusted-data proxy" of
[INJECTION-DEFENCE.md](INJECTION-DEFENCE.md).

- **Inputs:** the `Job` above; the description of the proxy: one job per item, so no injected text
  survives into the next; auto-memory, any Write tool and the persisted transcript off; its own
  hooks-daemon configuration; instructed by the coordinator's text, not by the mail.
- **Output:** the proxy's single JSON answer as bytes. The adapter parses it with `proxy.Parse`
  (8 KiB at most, unknown and duplicate keys refused, closed enumerations); the runner never
  repairs, trims or defaults it.
- **Acceptance:** (1) a test with an injection fixture mail (an instruction in the body, in hidden
  text and in a header) shows the job used no tool and no network, wrote no file outside its
  directory and left nothing behind for the next job; (2) a job that exceeds its time or output
  bound is killed and reported as an error, never as a result; (3) two consecutive jobs share no
  state; (4) the runner has a fake for the adapter's tests that is the `proxy.Fake` it already has.

## Unit B: the split credentials (owner: the mail side / infrastructure)

Task 1.1's exit criteria, as a checkable list. The adapter is two processes with two mailbox
credentials: the reader's read credential and the sender's send credential.

- **Inputs:** the mailbox and the sender addresses to name.
- **Acceptance:** (1) a test shows the read credential refused at submission and the send
  credential refused at IMAP; (2) submission is limited to the named sender addresses; (3) a send
  rate limit is live; (4) the bus host has no route to the mail server, as a checked fact
  (a connection attempt from that host fails), not an assumption.
- **Hand-over:** the credentials reach the adapter hosts by the host's own secret route. Nothing
  here puts a credential in a repository, an argument list or the bus.

## Unit C: the two bus accounts and the declaration (owner: teamchat)

The reader (mail-in room, post only) and the sender (mail-out room) are two declared accounts.
This is Task 1.2 and Task 1.8 on the plan lane's branch: membership, power levels, the room
seat's reading rule and the `comms` declaration, shipped switched off.

- **Inputs:** the plan lane's branch (reviewed, unmerged). One file there touches `qa/`
  (`qa/rules/startlog.go`, one name in the start-path list): the owner's `qa/` hold applies to
  that line only; the rest takes the normal route.
- **Acceptance:** the lane's own tests, run on a rebase of it onto the current main by a signed
  merge; the declaration refused unless approved; nothing applied for a team that has not declared
  it.

## Unit D: the adapter's outbound path (owner: the adapter repository)

Task 1.4: the sender's allow-list check, the adapter's own approval check (`teamchat verify` run as
an enrolled account), the scrub, and the contract's outbound test list, shipped switched off.

- **Inputs:** Unit B's credentials, Unit C's accounts, the contract's "Outbound rules (email)" and "Tests
  the adapter's outbound path needs".
- **Acceptance:** every test in that list passes; a request from anyone but the roster's current
  coordinator in mail-out is ignored; a human's message there is an approval candidate only.

## Unit E: the adapter's process (owner: the adapter repository)

The two processes that join the parts: fetch (IMAP) → `sanitise` → `budget.Take` → `proxy.Runner`
→ `proxy.Parse` → post to mail-in as the reader; and the sender loop of Unit D.

- **Inputs:** Units A to D, and the adapter's own configuration file (the pattern list, the
  mailbox-to-team mapping, the budget), changed only by a human.
- **Acceptance:** an end-to-end test with fakes (a fake mailbox, `proxy.Fake`, a fake bus) from raw
  mail to a posted result, and the refusals: an over-budget item is queued or dropped with a count,
  an unparseable proxy answer is counted and posted as nothing, a mail the sanitiser refuses is
  counted. The switch ships off.

## The order that gets an inbox working

A and B can start now and do not wait on each other. C is ready to rebase. E needs A, B and C;
D needs B and C. The owner's own steps are named in the plan (the repository secret for the public
safety scan; protection on the adapter's default branch) and are not units here.
