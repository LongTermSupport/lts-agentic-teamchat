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
- One verb moves a seat from one team to another: the bus membership, the declarations of both
  teams and the seat's session records.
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

## Tasks

### Phase 1: the design

- [x] ✅ **Task 1.1**: read and write down every place that names a seat's team, on the bus, in the
  declaration and in the session's records, each with the verb that writes it today.
- [ ] ⬜ **Task 1.2**: the order of the steps, so that the seat is never able to act in both teams,
  and what each step leaves behind if the next one fails.
- [ ] ⬜ **Task 1.3**: who may run it, and which approval of a changed declaration it needs.
- [ ] ⬜ **Task 1.4**: what of the seat's work ledger goes with it (issue 178).
- [ ] ⬜ **Task 1.5**: independent review of the design.
- [ ] ⬜ **Task 1.6**: the add and remove forms of the verb, and what an end date does when it
  arrives: who is told, and whether the membership ends by itself or waits for a person.

### Phase 2: the build, after the design is reviewed

- [ ] ⬜ **Task 2.1**: the dry run, test first.
- [ ] ⬜ **Task 2.2**: the move, test first, with a stop after each step proven to resume or report.
- [ ] ⬜ **Task 2.3**: the owner's page and the coordinator skill.
- [ ] ⬜ **Task 2.4**: add and remove, test first, with the dry run, the end date and the note.

## Success Criteria

- [ ] A temporary seat is added with one command and removed with one command.
- [ ] After a move the bus, both declarations and the session's records name the same team.
- [ ] The dry run changes nothing and lists what the move then does.
- [ ] A move stopped at any step is finished by a second run or reported by name.

## Delivery & Milestones

- The plan.
