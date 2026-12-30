# Independent review of Plan 00002 Task 4.9 (branch tip 694b4ff)

Method: read `git diff origin/main..ci/fence-host-switch` and the call sites. No tests were run.

## Coverage of the roster writers (question 1)

Every non-test caller of `apply.DeriveRoster` now passes `armed`: `internal/apply/apply.go:338` (converge),
`internal/apply/member.go:759` (notice), `internal/admin/serverestore.go:274` (securedRoster, restore),
`internal/health/view/view.go:456`. `proto.Roster.Failover` is assigned only inside `DeriveRoster`
(`apply.go:560`). Carry, drill import and the rooms engine take a roster from these callers and do not
derive one. Nothing in `internal/member` writes `Failover`. I found no bypass.

## Findings

### F1 (high): the marker is last-writer-wins across invocations with different environments

`internal/admin/wire/wire.go:97` calls `SetArmed` in `system()`, which `internal/admin/verbs.go:167` runs for
every verb. The switch is a property of the admin binary's environment (`wire.go:78`), and the docs say to pass
it to that binary (`docs/coordinator-failover.md:92,116`). The binary is also run in other ways: from an
operator shell or `sudo`, where `TEAMCHAT_FAILOVER` is normally not set, and from the health unit.

Scenario: the host's health unit runs with `TEAMCHAT_FAILOVER=1` and the marker says on. An operator runs
`teamchat-admin member park ...` or `status` without the variable. `system()` rewrites the marker to off. That
invocation's own apply publishes a roster with no `failover` key, and the members disarm the fence and the replay.
The next tick rewrites the marker to on, but the roster stays stale until the next apply. Two concurrent
invocations (tick and operator) also race on the marker.

The tick view and the apply path read one shared file, not the invoking process's own switch, so the flapping
marker changes what other processes derive. This silently undoes the guarantee the task exists for.

Fix direction: either the marker has a single writer (the unit's tick or a dedicated verb) and the other
invocations only read it, or each invocation derives from its own `m.failover` and does not write a shared file.
Either way, the docs must say how the owner sets the switch for operator-run verbs.

### F2 (high): the production wiring of `ArmedPath` has no test

`internal/ctl/ctl.go:144` is the only place production sets `ArmedPath`. No test references it; the tests set
`ArmedPath` by hand in the apply, view and e2e rigs. If that line were removed, `Deps.Armed` (`apply.go:59`)
returns off for an empty path and the roster never carries the failover in production. The unit tests would still
pass, and the failure is silent: no refusal, just a feature that never arms. `serveView` (`serveview.go:51`) and
`serveSecure` (`serverestore.go:243`) have no test through the admin layer that shows the marker reaching the
roster either.

The empty-path-reads-as-off default (`apply.go:59-63`) is the weak point. Fail-fast says a `Deps` with no marker
path in production should be an error. Suggest a test that builds the child through `ctl.Open` and asserts
`ArmedPath`, and consider making an empty path an error outside tests.

### F3 (medium): a stale roster after the switch flips is the exact hazard the docs warned of

Nothing republishes the roster when the switch flips. Switch on to off: the published roster keeps its `failover`
key until the next apply or restore, so members keep the fence armed while the host's tick is off. That is the
"coordinator stood itself down and nobody acting" state the removed warning described, now confined to a window,
not removed. The new text (`coordinator-failover.md`, "the next apply or restore publishes... withdraws it")
admits the lag but gives no warning for the off direction.

Mitigation: `view.drift` compares the armed-derived roster to the published one, so the flip shows as a problem
with an apply fix. That covers visibility only, not the window. Either republish at the flip (a step in the
parent) or state "turning the switch off requires an apply before it is safe" in the docs. Severity is high for
the off direction only if the tick is the thing members depend on to act.

### F4 (medium): every verb, including read-only ones, now writes a root-owned file

`system()` is the common wiring. `units list`, `units print`, `status`, `--help`-class paths and verbs run by a
non-root or read-only context now fail with `recording the host's failover switch` when the status directory is
not writable. `SetArmed` skips the write only when the value is unchanged (`armed.go:52-55`).

`state.WriteFile` (`state/*.go`, `writeIn`) uses `os.OpenRoot` on the parent directory, which must already exist.
On a host where `/var/lib/teamchat-status` has not been created yet, every verb, including the one that would
create the team's status directories (`host.MkdirStatus` uses a non-recursive `Mkdir`), now fails. `StatusRoot`
is not created anywhere in this repository's Go code (the installer is outside it), so whether it exists before
the first verb is unverified. The wire test creates it by hand (`failover_test.go:62`), which hides the case.

Related: `SetArmed` (`armed.go:52`) treats a failed read of the old marker as "rewrite", so an unreadable or
corrupt marker is overwritten without being reported. That heals it, but it is a swallowed error under the
project's fail-fast rule. At minimum it hides a marker that another actor corrupted.

### F5 (low): permissions and versions

- Mode 0644 and `gid -1` (`armed.go:60`): the child verbs read it as another user. This works only if every
  directory above is traversable by that user; the test checks the file mode only, not the directory. The
  `teams` and team directories are 0755 (`MkdirShared`), so I expect it to work; `StatusRoot` itself is
  unverified.
- Version skew: a marker with `v` not 1 makes every apply, restore and view refuse (`armed.go:39-41`). That is
  fail-fast and correct for the reader, but a rollback of the binary after a newer one wrote v2 would refuse
  every verb until the file is removed. `SetArmed` heals it only on the parent's next `system()`.
- `armedMax` is 1 KiB; fine.

### F6 (low): `returning` while disarmed

`apply.go:562` keeps `Returning` only when `Primary != ""`, so a disarmed roster carries no `returning`. The roster
file keeps `Returning=true`, so arming later brings it back. This is consistent; noting only that the roster file
and the roster can now disagree by design.

## Tautology check (question 4)

- `TestTheParentRecordsTheHostSwitchWhereTheChildrenRead` reads the marker back through `failover.Armed` and
  fails if the `SetArmed` call in `system()` is removed. Not tautological. It does not cover F1 (two
  invocations with different environments).
- `TestDeriveRosterWritesNoFailoverWhileTheHostSwitchIsOff` fails if the `if armed` guard is removed. Real.
- `TestDepsReadTheHostSwitchFromTheMarker` tests `Deps.Armed` only; it does not prove any production caller
  uses it (F2).
- The e2e rigs set `Armed`/`ArmedPath` to true by hand, so they would still pass with `ctl.go:144` reverted
  (F2).
- No test shows a converge, notice or restore under a disarmed marker producing a roster without the key through
  the apply and admin entry points; only `DeriveRoster` is tested with `false`. Reverting `apply.go:338`,
  `member.go:759` or `serverestore.go:243` to pass a constant `true` would not fail a test.

## Docs (question 5)

`docs/coordinator-failover.md` says "the admin records the host's switch where every roster derivation reads it".
That is true of the code, but it omits F1 (any invocation overwrites it) and F3 (the off direction leaves a stale
armed roster). "A marker the admin cannot read is a refusal, never off" is true for `Armed`, but `SetArmed`
overwrites an unreadable one, and a missing directory is a refusal of every verb (F4). Line 92 and the sixth
requirement (line 116) still say the switch is passed to "the admin binary's environment" with no mention that
operator-run invocations must carry it too.

## Verdict

Defects found: F1 and F2 should block turning `TEAMCHAT_FAILOVER` on; F3 and F4 need a decision or doc text.
The roster-writer sweep itself is complete.
