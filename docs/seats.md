# Add or remove a seat

The commands here are run by root on the homeserver host. An ordinary seat is not named in the
team's declaration, so adding or removing one needs no declaration edited, approved or applied.

## Add

```
teamchat-admin seat add --team <team> --prefix <repo>+<site>.<type>
```

It takes the next free seat of the prefix, issues a pool password and makes a seat that reads
human text. `--seat N` names a number, `--human-text false` changes what it reads and
`--avoid` passes over seat numbers, as for `member add`.

The answer holds the credential. Pipe it to where the session runs:

```
teamchat-admin seat add ... | teamchat seat place-issued --checkout <checkout>
```

with whatever carries the pipe between the two, when they are two machines or containers. On a
terminal the answer is shown once and cleared.

Running `seat add` again takes the next number. If the credential did not reach the session,
keep the seat and issue a new one with `teamchat-admin member reissue --team <team> --handle <handle>
--credential password`.

## A temporary seat

`--until 2026-01-31` records the last day the seat is wanted and `--note "<one line>"` what it is
for. `teamchat-admin member list --team <team> --prefix <repo>+<site>.<type>` shows both, and
`"past":true` once that day is over (UTC). Nothing is removed by itself: a person, or the team's
coordinator asking one, runs `seat remove`. A team's record holding either cannot be read by an
earlier release, so do not go back to one while such a seat is recorded.

## Remove

```
teamchat-admin seat remove --team <team> --handle <handle>
```

The seat leaves the team and its credential is revoked. `teamchat-admin member return` brings it
back. With `--for-ever` it is retired and can never return.

The coordinator is refused: change the declaration and run `team apply` first.

A seat the declaration names is changed there: a parked LXC seat comes back at the next
`lxc apply`.

## Preview

`--dry-run` on `seat add` or `seat remove` says what the command would do, and changes nothing.
It reads the host's own records and asks no server, so the command itself can still refuse.

## Move a seat to another team

```
teamchat-admin seat move --from <team> --to <team> --handle <handle> [--dry-run]
```

With `--dry-run` it lists the steps of the move and the handle the seat would take, or why the move
cannot start, and changes nothing. Without it, the seat leaves the first team (parked, so the move
can be taken back) and then joins the second under the next free handle, keeping its `human_text`,
end date and note. The answer holds the new credential; `teamchat seat place-issued` places it
where the session runs. The work ledger stays with the first team.

Both teams must be served by this host. A move is refused while either team has an unfinished
operation, while the seat is the coordinator, and while the first team's declaration names it.

A move stopped part way is gone on with by running it again, which finishes it or says why it
cannot. Where it says the seat is not as the move recorded it, it has closed the move: to move the
seat after all, run the move again, first bringing it back with `member return` if it is parked and
nobody else parked it. To go back instead, run it with
`--dry-run`: it says which seat of the second team, if any, the move made. `seat remove` that one
and no other, then `member return --credential password` the old seat in the first team and place
that credential. A seat number alone does not show that a seat is the move's: another add may have
taken it.

## A running session

A session whose launcher writes it a desired file takes a seat added or removed while it runs.
A session launched as no member of any team takes it at its next launch.
