# Plan 00040: move a seat between teams

**Status**: In Progress
**Created**: 2026-12-30
**Owner**: dev
**Priority**: Medium

## Overview

A seat sometimes has to leave one team and join another. There is no verb for it: the membership
on the bus, the team declarations and the records a session keeps are each changed on their own,
by hand, and nothing says whether they agree afterwards. A move stopped part way leaves a seat
that belongs to both teams or to neither.

This plan gives the move one verb and one written process. The verb shows what it would change
before it changes anything, and a move it cannot finish is reported by name with what was and was
not done.

Team changes are to be quick and easy, and a seat may be temporary. Adding or removing a seat's
membership of one team is one command, with an optional end date or note.

## Goals

- One verb adds a seat to a team or removes it, with no declaration edited by hand, and takes an
  optional end date and an optional note that the team can read afterwards.
- One verb moves a seat from one team to another: the bus membership. It checks the declarations
  of both teams and says what the session side must then do.
- A dry run that changes nothing and lists every change, in order.
- A change that stops part way can be run again and finishes, or says what a person must do.
- The owner's page says who may run it and what approval it needs.

## Non-Goals

- Moving a seat to another machine.
- A seat in two teams: that is membership, which exists already.
- Moving a team's coordinator role (Plan 00009).

## Design: add and remove

Add and remove are built first; the move and the end date follow.

- `teamchat-admin seat add` and `seat remove` run the member verbs with the other values filled
  in, so they refuse, record, notify and answer as those do. The owner's page is
  [docs/seats.md](../../../docs/seats.md).
- Add: the next free seat, the kind of the prefix, a pool password, a seat that reads human text.
- Remove parks, which `member return` undoes; `--for-ever` retires. Both refuse the
  coordinator.
- An ordinary seat is in no declaration, so neither needs one edited or approved.
- A running session takes the change where its launcher writes it a desired file. The ccy
  launcher does for a session launched as a member of a team; a session launched as no member
  needs a relaunch.
- A temporary seat: `seat add --until <day> --note <text>`, shown by `member list`, which also
  says once the day is over. Nothing is removed by itself: a person or the coordinator decides,
  because a removal revokes the credential of a seat that may still be working.
- Not yet built: the dry run.

## Where a seat's team is named

Read from the code for Task 1.1.

| Where                                     | What it holds                                                              | Written by                                   |
| ----------------------------------------- | -------------------------------------------------------------------------- | -------------------------------------------- |
| the team's homeserver                     | the account, on that team's server name, and its rooms                     | the member verbs, `team apply`               |
| the team's `roster.json`                  | the member, its state and kind; the acting coordinator                     | the member verbs, `role apply`, `team apply` |
| the team's status record                  | a row per member                                                           | the health tick and the verbs                |
| the team's declaration                    | only a seat given a role, duty, model, nickname, mail part or an LXC entry | the owner, then approve and apply            |
| the seat's store on the session's machine | its bundle and credential, work ledger, roster cache, under the team       | `seat place-issued`, the session             |
| the session's desired file                | the seats the session holds, by team                                       | the launcher                                 |

An account belongs to one team's server, so a move is a new account on the other team, not the
same one carried across.

## Design: the move

A seat's account belongs to one team's server, so a move is: the seat leaves the source team and
a new seat joins the destination team. The verb is run by root on the homeserver host that serves
both teams. The teams' operators have decided two things: the seat leaves before
it joins, and only root runs the verb.

### Order of the steps

Before a new move changes anything, the verb checks that both teams are applied and have no
unfinished operation of any kind (member, team apply, role apply or coordinator switch), that the
seat is a member of the source team and is not its coordinator (declared, acting, or about to be
promoted), that the source declaration does not name it, and that the destination handle is free
and not named by the destination declaration. Any failure lists what is wrong and changes nothing.
The dry run stops here and prints the steps with the destination handle.

| Step | What happens                                          | If it fails                           | What is left                           |
| ---- | ----------------------------------------------------- | ------------------------------------- | -------------------------------------- |
| 1    | park the seat in the source team (revokes it there)   | run the move again, which finishes it | the seat is revoked in the source team |
| 2    | add the destination seat and print its credential     | run the move again, or go back        | a destination seat may be partly made  |
| 3    | a person places the credential where the session runs | go back, or issue a new one           | the destination seat exists, unused    |
| 4    | the session takes the new seat and releases the old   | relaunch the session                  | the launcher's records are behind      |

The verb does steps 1 and 2 and stops; steps 3 and 4 are on the session's machine, where the verb
can neither see nor finish them. The seat leaves before it joins, so the move never leaves it able to act in both teams. Bringing
the source seat back by hand while the destination seat exists would, and the owner's page warns
of it.

The move keeps a record on the host: both handles and the steps done. The destination handle is
written there before the add is asked for, so a partly made seat can be told apart. The handle
alone does not prove the seat is this move's (another add may have taken the number): the run
also compares when the seat was claimed with the record, and stops if that leaves it unclear. Each
run checks the record against both teams, not the record alone:

- It adds or finishes the destination seat only while the source seat is parked. If the record says
  the source was parked and it is live again, someone has gone back: the run closes the record,
  changes nothing else and says so. A new move needs a new dry run, and the closed record does not stand in its way.
- It never takes another number. Finishing an add that stopped part way issues its credential
  afresh, as none has been placed; a finished add is never given a new one (a person asks with
  `member reissue`), and a finished move is left unchanged.
- If the destination handle is taken or retired and the record does not show that this move asked
  for it, or either team has an unfinished operation that is not this move's, the run stops and
  says so.

To go back: `seat remove` on the destination first, which finishes a partly made seat and takes it
out (skip this if no destination seat was made), then `member return --credential password` on the
source, and place that credential (releasing the session's old hold first if it still has one).

The source seat is parked, not retired, so the move can be taken back. Its seat number stays taken.

### Who may run it, and approval

Root on the homeserver host, as for the member verbs. A seat that the source declaration does not
name needs no approval. A seat that it names in any way (coordinator, standby, duty, model,
nickname, mail part, receipt sender or LXC entry) is refused until that declaration no longer
names it, the change approved and applied. The owner requires that this change goes by the quick
route for a change of team rows, never through a full release run. Anything the destination declaration should
say about the new seat is added after the move, never before, so no apply can enrol it while the
source seat is still live. The verb edits no declaration and approves nothing.

### The work ledger

The ledger and the other per-seat state stay with the source team: the rows are that team's work.
Before the move the seat closes its open rows or hands them to another seat, and the owner's page
says so. The verb cannot read the ledger, which is on the session's machine, so it says this in the
dry run and copies nothing. Issue 178 (a ledger lost when the same team's seat is placed again) is
a separate fix.

### Open points

- Two teams served by different hosts: proposed, not supported by the first build, and refused by
  name.
- Whether the destination seat keeps the source seat's `human_text`, end date and note: proposed
  yes, each shown by the dry run.
- Step 4 is the launching tool's: whether a running session takes both changes without a relaunch
  has to be confirmed there.
- The session's machine may not be able to reach or accept the destination homeserver, which the
  host cannot check first; going back is then the way out.

## Tasks

### Phase 1: the design

- [x] ✅ **Task 1.1**: read and write down every place that names a seat's team, on the bus, in the
  declaration and in the session's records, each with the verb that writes it today.
- [x] ✅ **Task 1.2**: the order of the steps, so that the seat is never able to act in both teams,
  and what each step leaves behind if the next one fails.
- [x] ✅ **Task 1.3**: who may run it, and which approval of a changed declaration it needs.
- [x] ✅ **Task 1.4**: what of the seat's work ledger goes with it (issue 178).
- [x] ✅ **Task 1.5**: independent review of the design.
- [ ] ⬜ **Task 1.6**: the add and remove forms of the verb, and what an end date does when it
  arrives: who is told, and whether the membership ends by itself or waits for a person.

### Phase 2: the build, after the design is reviewed

- [ ] ⬜ **Task 2.1**: the dry run, test first.
- [ ] ⬜ **Task 2.2**: the move, test first, with a stop after each step proven to resume or report.
- [ ] ⬜ **Task 2.3**: the owner's page and the coordinator skill.
- [ ] ⬜ **Task 2.4**: add and remove, test first, with the dry run, the end date and the note.

## Success Criteria

- [ ] A temporary seat is added with one command and removed with one command.
- [ ] After a move the seat is a member of the destination team only, and once the session has
  taken it, its records name that team.
- [ ] The dry run changes nothing and lists what the move then does.
- [ ] A move stopped at any step is finished by a second run or reported by name.

## Delivery & Milestones

- The plan.
