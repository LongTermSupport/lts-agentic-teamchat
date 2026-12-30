# Add or remove a seat

Both commands are run by root on the homeserver host. An ordinary seat is not named in the team's
declaration, so neither needs a declaration edited, approved or applied.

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

## Remove

```
teamchat-admin seat remove --team <team> --handle <handle>
```

The seat leaves the team and its credential is revoked. `teamchat-admin member return` brings it
back. With `--for-ever` it is retired and can never return.

For the coordinator, change the declaration and run `team apply` first: a plain remove takes the
coordinator out with the role still recorded, and `--for-ever` is refused.

## A running session

A session whose launcher writes it a desired file takes a seat added or removed while it runs.
A session launched as no member of any team takes it at its next launch.
