# Team policy

A team's `policy` is an optional key of its declaration. It sets the least model each role may
run, how many deployers the team allows, who may authorise a deploy, and which extra channels are
open. A team that declares none behaves as it did before the key existed.

## The key

```json
"policy": {
  "floors": {"deployer": {"model": "opus-5.5", "effort": "high"}},
  "deployers": 1,
  "authorisers": ["alice"],
  "allow": ["workers_talk"]
}
```

Every part is optional. A value that breaks a rule below is refused when the declaration is read,
naming the field, and never echoing its value.

| Part          | Meaning                                                                                                                                                        |
| ------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `floors`      | A role to its floor: a `model` and an `effort`. The roles are `coordinator`, `worker`, `reviewer`, `collaborator`, `deployer`.                                 |
| `deployers`   | How many deployers the team allows, 0 to 4. Absent or 0 means none: a team opts in.                                                                            |
| `authorisers` | The humans who may authorise a deploy. Required when `deployers` is above 0, refused when it is 0. Each must be one of the team's `humans`.                    |
| `allow`       | Extra channels, all off unless named: `workers_talk`, `reviewers_talk`, `collaborators_with_workers`, `collaborators_with_humans`. None can name the deployer. |

## What a floor is

A floor is the least a seat in that role may run: a model family, optionally from a version, at an
effort. The model is a family alone (`sonnet`) or a family from a version (`opus-5.5`). Families rank
`haiku`, `sonnet`, `opus`, `fable`, lowest first, and a higher family meets a floor of a lower one
whatever its version; a version counts only within a family. Efforts rank `low`, `medium`, `high`,
`xhigh`, `max`. A session whose model or effort is not known never meets a floor.

## Defaults and the absolute floor

- A role with no declared floor and no default has none: **a team that declares no policy sets no
  floor on its coordinator or workers**, so no existing seat is held below anything by an upgrade.
- The deployer's default floor is `opus-5.5` at `medium`.
- The deployer's **absolute floor** is `sonnet` at `medium`: a team may raise the deployer's floor
  and may never declare one below it. The smallest family never deploys.

This release reads, checks and shows the policy. Nothing enforces a floor yet; that follows in later
releases of the plan.

## Approval

`policy` is a security field. It is gated with `humans`, `coordinator` and the others: a changed
policy is a `SECURITY` difference until the owner approves it. An approval written before the key
existed approves no policy. Approve one change with `team approve --only policy --set '<policy object>'`.

## Seeing the effective policy

`teamchat-admin team policy --team <team>` prints the policy in force and each seat's role, one
tab-separated line each:

```text
floor      deployer   opus-5.5 high   declared   sonnet medium
deployers  1
authorisers alice
allow      workers_talk
seat       <handle>   worker          enrolled
```

It reads the applied team file and the roster and writes nothing.

## What a seat declares, and how a launch is held to it

A team may also declare, per seat, the model and effort the seat runs, under `models`, a seat's
handle to `{"model": ..., "effort": ...}`. A seat whose declared model or effort is below the floor
of its role is refused when the declaration is read. A seat that declares nothing is never
checked.

The launcher passes a seat's role and effective floor on the launch line, all three together or
none: `teamchat run --claude --role worker --floor opus-5.5 --floor-effort high ...`. With a floor,
`run` appends `--model` and `--effort` at the floor for whichever the command line and the
environment (`ANTHROPIC_MODEL`, `CLAUDE_CODE_EFFORT_LEVEL`) do not name. A model or effort either
names must be on the ladder and at or above the floor, or the launch is refused before anything is
started. A launch line without the flags is unchanged. The role is `coordinator`, `worker` or
`deployer`; `deployer` is accepted only with `--kind host`, since only a host member may deploy. The launch
records its floor in the run, and the session's start text states the role, the floor and the
effort.

## Rolling it out

A declaration with a `policy` is written into the team's applied file with that key. A reader of an
older release refuses a key it does not know, so upgrade every installation that reads the file
before any team declares a policy.
