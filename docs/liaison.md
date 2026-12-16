# The liaison

A liaison is a team member that carries the coordinator's questions to a human and the human's
answers back. It is read-only: it sends no agent verb. This page says how a team declares one, the
one-session rule, and the contract the tool that declares and launches seats must meet.

## Declaring a liaison

A team's `duties` map gives a member handle one of `coordinator`, `worker`, `host` or `liaison`.
The coordinator is named by the team's `coordinator` key, never in `duties`. Apply refuses:

- a liaison that is a host member (a host seat is never the liaison);
- a second liaison (a team has one);
- a liaison in a team that declares no coordinator (set `coordinator` first).

The liaison is on the wire as the roster role `liaison`. Its member entry must keep `human_text` on
(the default): the liaison exists to read and show text to a human.

## What the liaison may do

- It reads the questions room, with the coordinator, and shows the human what is in it.
- It posts in the questions room; a human's answer is confirmed there.
- What a human types into the liaison's own terminal is information only. A decision that needs
  authority is confirmed in the questions room, so authority stays on the HUMAN and PEER rules.
- It sends no agent verb, and a message from a liaison is dropped on receipt as an agent message.

The member kit teaches this in its `liaison` skill (`teamchat:liaison`).

## The one-session rule

One liaison per team, and one session per liaison seat. Two sessions on one liaison seat would give
the human two conflicting relays, so a launcher starts a liaison seat only when no session already
holds it.

## Contract for the declaration and launch tool

The tool that writes a team declaration and starts seats is outside this repository. To support a
liaison it must:

1. Write `liaison` as the duty of exactly one non-host member of a team that has a `coordinator`.
2. Leave that member's `human_text` on.
3. Start the liaison seat as a session a human can read and type into, and refuse a second session
   for the same seat.
4. Install a kit that carries the `liaison` skill. A kit older than the liaison role refuses a
   roster that holds one, so roll the kit out to every seat before any team declares a liaison.
5. Not give the liaison seat the coordinator's or a worker's skill.
6. Mount the seat's code checkout read-only, so a write fails, and place no forge or other write
   credential in the seat. The liaison's tool guard denies edits, git writes and anything that needs
   a credential, but a seat that holds one could still use it from outside the guard: the mount and
   the missing credential are the wall. Nothing in this repository mounts a checkout or places a
   forge credential, so this repository cannot prove it; the launcher does, and shows a write failing
   and no credential present.

The relay itself (the hand-off of a question, the timers, the wake rule) is Plan 00004 Phase 2 and is
not in this page's contract yet.
