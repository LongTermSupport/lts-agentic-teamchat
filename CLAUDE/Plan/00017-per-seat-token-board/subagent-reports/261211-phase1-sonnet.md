# Plan 00017 Phase 1 report

Built: `internal/tokenboard/leakcheck` (Task 1.2) and the analyzer `project_token_board_leak` in
`qa/rules` (Task 1.3), registered in `All()` so the driver runs it in the gate.

Not done, and why:

- Task 1.1 is not ticked: the collection path across teams, the cross-seat running state (D5),
  that a site names a machine (D7) and the log sites are pinned in Phases 2 and 3 where they are
  used. The journal records what was pinned.
- The analyzer has no seam-file exemption yet: the seam file is a Phase 2 file, and the scope test
  requires every module path named in the rules to exist. Phase 2 adds both.
- A field copied from raw output cannot be expressed as a detector; Task 3.3 carries it.
- `qa/rules` `TestEveryFileOfTheStartPathPackagesIsInOrOutOfScope` fails at origin/main on
  `internal/member/link/keptholds.go` (Plan 00012), independent of this work.
- The token name on the bus is held back for the owner; none is read or invented.
