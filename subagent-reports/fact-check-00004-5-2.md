# Fact check: plans 00002 Task 3.4 and 00004 Tasks 4.4 / 5.2 (branch ci/liaison-display-5-2)

Checked against the current tree of the w151 checkout.

## REFUTED

### 3. "the health view is the only board in this repository that lists members with their role"

Task 5.2 says "the board is the health view, there is no other". The tree has a second listing.

- `internal/member/engine/status.go:536-552` (`memberRecords`) builds one `records.Member` per roster member.
  `Role` is `roster.Members[id].Role` (line 547), and the struct carries `json:"role"` (`internal/member/records/records.go:407`, `:474` and `:545`; I did not check which of the three is the Member struct).
  It is a member-side status record of the team's members and their roles.
- It shows the roster's own role, so a liaison appears there as `liaison` without a `teamroles.ForDuty` step.
  I read no test of this path, so whether the liaison output is pinned there is not known.
- `internal/admin/answerops.go:287-296` (`encodeView`) is a second encoding of the same health view, not a separate board.
- `internal/member/guest/handle.go:266-290` (`roleCounts`) counts seats by role for an error message.
  It lists only coordinator, worker, probe and unknown, so a liaison seat is not named there.
  It is not a members board, but it is a display of roles that omits the liaison.

Change to the plan: "there is no other" should be narrowed. Either name the member status record as a second place that shows the role, or drop the "only board" claim.

## Verified

| #   | Claim                                                                                          | Verdict  | Evidence                                                                                                                                                                                                                                                           |
| --- | ---------------------------------------------------------------------------------------------- | -------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| 1a  | The status line shows `l` for a liaison                                                        | VERIFIED | `internal/member/statusline/segment.go:29`: `letters` maps `proto.RoleLiaison` to `"l"`; used at `segment.go:156-157`.                                                                                                                                             |
| 1b  | A test pins it                                                                                 | VERIFIED | `internal/member/statusline/statusline_test.go:1036` `TestPieceShowsTheLiaisonsLetter` expects `(l)` in the output. Its comment says "Plan 00004 Task 1.6".                                                                                                        |
| 2a  | The health view gives a declared liaison the role `liaison` through `teamroles.ForDuty`        | VERIFIED | `internal/health/view/view.go:224`: `role := teamroles.ForDuty(handle == f.Coordinator, d)`. `internal/roles/roles.go:147-155`: coordinator first, then `duty.Liaison` gives `liaison`, else worker.                                                               |
| 2b  | `TestALiaisonIsShownApartFromWorkers` exists and asserts coordinator, worker and liaison roles | VERIFIED | `internal/health/view/view_test.go:309-323`. It declares the duty `liaison` and compares roles with `maps.Equal` against `{coord: RoleCoordinator, worker: RoleWorker, liaison: RoleLiaison}`.                                                                     |
| 4a  | Plan 00002 has no text that makes a liaison a standby or a site lead                           | VERIFIED | The only liaison text in `CLAUDE/Plan/00002-*/PLAN.md` is line 96, Task 3.4. It says "never a standby or a site lead".                                                                                                                                             |
| 4b  | `proto.RoleLiaison` is defined once                                                            | VERIFIED | `grep "RoleLiaison *="` finds only `proto/roster.go:26`. The string `"liaison"` also appears as `roles.Liaison` (`internal/roles/roles.go:28`) and `duty.Liaison` (`duty/duty.go:32`). Those are a role type and a duty type, not a second roster role definition. |
| 5   | Task 1.6 of plan 00004 built the letter `l`                                                    | VERIFIED | The Task 1.6 line in `CLAUDE/Plan/00004-*/PLAN.md` (line 131) says "frame line and status line letter built". The test comment at `statusline_test.go:1035` cites Task 1.6.                                                                                        |

Not checked: the Task 4.4 wording in the 00004 diff, because it was not among the five claims.
Of its premise, only the mounts and credentials in `internal/host/lxc/apply.go` and `internal/apply/files.go` were not read. That premise was covered in `fact-check-00004-4-4.md`.

5 verified, 1 refuted (claim 3).
