# Mail adapter plan: a draft for the new repository once the owner says go

Status: **draft**, kept here so it is not local only. It is the first content of the adapter's own
repository, as that repository's `CLAUDE/Plan/00001-mail-adapter/PLAN.md`, and moves there once the
owner's go for creating the repository is a verified human entry. Nothing in it is built, and the
repository does not exist yet.

## Scope

The adapter is a deterministic program with no model in it. It reads the team's mail account, checks
and strips each message to the short closed string the reader account posts in the team's mail-in room,
and later sends the team's outbound mail through a recipient allow-list. It is its own process and its
own repository, run on a host that is not the bus host. The chat server never reads mail itself (owner's
ruling Q165); the adapter is the only thing that touches attacker input.

Its contract, as [ADAPTER-CONTRACT.md](ADAPTER-CONTRACT.md) and [INJECTION-DEFENCE.md](INJECTION-DEFENCE.md)
record it, moves there as the first design documents and is kept in step: the two tiers, the reader and
sender accounts, the closed inbound schema, the outbound rules. This plan's folder keeps teamchat's
side (the rooms, the room seat, the delivery) and links to the new repository.

## Rules fixed by the owner

- **Untrusted input** goes through the general input-firewall pattern (Q163): sanitise, one closed
  schema checked by a strict parser (unknown keys refused, a size bound before parsing), a short closed
  string out. Raw input reaches no model but the untrusted-data proxy, which has no tool, no network and
  no credential.
- **Outbound allow-list** is wildcard-capable and supports negative patterns (Q162): an exclude that
  matches the canonical recipient, or that recipient with a plus tag stripped, refuses outright; an
  include is needed to send; the pattern file is a human's alone to change.
- **No credential in the repository**, in any commit or log; every secret is supplied at deploy time
  only, as a named environment variable or on stdin, never on a command line.
- **Do it right first time:** test first, a failing test seen before the code, no suppression
  directive, no discarded error, fail fast.

## Setup (the first slice, before any adapter code)

The repository is set up as this one is: the hooks daemon at its current release, the go-qa-ci gate
pinned by sha, the public-safety jobs (secret scan, the private-names denylist), hosted runners, signed
commits, `main` protected with the same required checks and signed merge commits. Only configuration
that holds no private names is copied; anything naming an install, a host, a team or another private
project is written fresh with placeholders. The repository's creation, its denylist secret and the
protection of `main` are the owner's to approve.

## Slices (each test first, go-qa-ci reviewing each)

1. Repository setup as above, with a one-package Go module that builds and passes the gate.
2. The configuration and the closed-schema types: the strict parser, the size bound, the canonical form
   of an address (the rules of the contract's outbound section), all unit tested with hostile fixtures.
3. The inbound reader: fetch, sanitise, hand to the proxy interface (a fake first), check the answer,
   post to mail-in as the reader account; the per-inbox and total daily budgets; a refusal counted and
   logged once.
4. The outbound sender: act only on the roster's current coordinator's request in mail-out, apply the
   recipient patterns, check a human approval, send, post the closed result.
5. Deployment: the two processes, their credentials from the environment, a run on a host that is not
   the bus host, then the go-live order of this plan (Task 1.11).

## Not here

The room seat, the mail rooms and the delivery to seats live in this repository. The owner's open items
(the repository's creation, the security review of the contract, the go-live approval) stay the owner's.
