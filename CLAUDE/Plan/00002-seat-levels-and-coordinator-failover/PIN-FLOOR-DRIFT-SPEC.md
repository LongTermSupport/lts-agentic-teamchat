# Pin-floor drift check: the rule, for the pin owners

Plan 00002, Task 2.3, reviewer note N2 of [WIRE-PROPOSAL-2-1-TO-2-3.md](WIRE-PROPOSAL-2-1-TO-2-3.md):
release N+1 of teamchat (the one that writes the `coordinator` ping-store key) is not tagged until
every pin of teamchat is at or above release N. This note is the exact rule; each pin owner builds
its own side of the check in its own repository, and teamchat writes no code for it.

## The floor

- Release N is **v0.1.72** (the first release whose store decoder reads the optional `coordinator`
  key and never writes it).
- The floor is a plain semantic version `vMAJOR.MINOR.PATCH`. A pin below it, missing, or not
  parseable as one is a failure, never a pass.

## Which files carry a teamchat pin

Stated from the public repositories; the owner of each confirms its list.

| Repository                          | File                                                                              | Key                    | Notes                                                                                                     |
| ----------------------------------- | --------------------------------------------------------------------------------- | ---------------------- | --------------------------------------------------------------------------------------------------------- |
| the desktop-provisioning repository | `files/usr/local/share/teamchat/teamchat-release.pin`                             | `teamchat_version`     | the host install's pin; its header says it must equal the teamchat the pinned ccy release's image carries |
| the ccy repository                  | the image's kit pin (the value `ccy-release.pin` reads as `ccy_teamchat_version`) | `ccy_teamchat_version` | the container seats' teamchat comes from the ccy release, not from the first file                         |

The two are already held equal by the existing ccy-release drift test; the floor check adds a
second comparison on the same values, so both sides can fail it independently.

## What the check fails on

1. Any listed pin value is below v0.1.72 (compare numerically per component, not as strings:
   `v0.1.9` is below `v0.1.72`).
2. A listed file or key is absent, empty or not a version (an unreadable pin is a failure).
3. The two sides disagree, which the existing drift test already reports; this check adds no
   rule there.

The check reads only the repository's own files and a floor constant kept beside the test, named
`teamchatFloor`, with one line saying where it comes from (this note). It makes no network call.

## Where it runs and who turns it on

- The desktop-provisioning repository: beside the ccy-release drift test in its Go QA tree, so it
  runs in that repository's gate.
- The ccy repository: in its own release gate, with the other pin checks.
- Each owner reports its side green to the teamchat seat with the commit that carries it.
  Release N+1 is tagged only after both reports; until then N+1 stays blocked.

## What the floor does not cover

A kit or binary that is not pinned in either file (a hand-placed binary, an older image already
running) is not seen by this check. The repair for a seat that still runs below N is the one the
wire proposal records: run N or later against its store.
