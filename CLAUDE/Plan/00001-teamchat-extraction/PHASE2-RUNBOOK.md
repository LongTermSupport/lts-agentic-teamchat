# Plan 00001: Phase 2 runbook (the import)

The steps of Tasks 2.1 to 2.4 in the order they run, what must hold before each starts, and the
command that proves each. Nothing here is run until every precondition holds; a precondition that
cannot be checked is a failed precondition.

## Preconditions

Each is checked by a command whose output goes in the journal (Task 1.1).

| Precondition                                                                  | Check                                                                                                 |
| ----------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------- |
| lts-agentic-go-kit has a release tag, and it carries all sixteen kit packages | `gh api repos/LongTermSupport/lts-agentic-go-kit/tags --jq '.[].name'`; the packages are in LAYOUT.md |
| fedora-desktop's `extract.bash` is on its `F44` branch and green in its CI    | `gh api` on the file at `F44`, and its latest CI run on that commit                                   |
| the Go import rewriter is on `F44` and green in its CI                        | as above                                                                                              |
| the two v1 packages (`migrate/v1`, `v1names`) are decided                     | LAYOUT.md, "The two v1 packages": removed upstream first, or the owner lets them arrive               |
| the fedora-desktop teamchat trees are quiet                                   | no open teamchat plan still landing in `src-go/internal/teamchat/`; the freeze row is ready           |
| `main` here is green and the repository holds no unmerged import branch       | `gh run list --branch main`; `git branch -r`                                                          |

`PLAN.md`'s Dependencies section names the owner of each. The package layout is LAYOUT.md, which
rides on the pull request for Tasks 1.2 and 1.3 and must be on `main` first.

## Task 2.1: the import commit

1. Name the source: one fedora-desktop commit sha, recorded before anything is copied.
2. Branch `ci/import` from `main` in a clone of this repository.
3. Run fedora-desktop's `extract.bash teamchat` at that sha into the clone. It follows LAYOUT.md.
4. Refusals, each of which stops the run before any commit: the private-names scan, gitleaks, a v1
   package, a v1 parity test, a v1 name in the tree. Each refusal is proved red on a fixture
   first (Fail Fast, Defence Before Fix).
5. One commit, signed, whose message names the source sha. No `git filter-repo`, no `git subtree`.
6. Push `ci/import`; the public-safety and gitleaks jobs must pass on it.

## Task 2.2: module path and imports

1. Run the import rewriter over the tree. It works on `go/ast`, never `sed`.
2. `go.mod` requires kit at the released tag.
3. Proof: `go build ./...`, `go vet ./...`; `go list -deps ./...` names kit at the tag and no
   fedora-desktop path; `git grep fedora-desktop/src-go` finds nothing in Go source.

## Task 2.3: tests that read a checkout

1. Find every test that reads a fedora-desktop checkout path (two in teamchat) and the
   `declare/hostvars` tests that read a real `host_vars`.
2. Move what they read to `testdata/` fixtures.
3. Proof: `go test -race ./...` in a clone with no fedora-desktop checkout beside it.

## Task 2.4: HANDOVER.md

1. The source sha, each source path and where it landed (LAYOUT.md's tables), and the commands to
   read a file's history in a fedora-desktop clone: `git log --follow <sha> -- <path>` and
   `git blame <sha> -- <path>`.
2. Proof: each command run in a fresh fedora-desktop clone prints the file's history.

## Gates before the import merges

- `go -C qa tool go-qa --root .. run` passes locally, coverage floor included. Phase 3 brings the
  teamchat stages and rules, so the first import may need the floor and stages decided with it.
- CI green on `ci/import` on both architectures; the full suite runs because the change touches
  `go.mod`.
- An independent review of the import commit before `main` moves.
