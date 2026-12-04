# lts-agentic-teamchat — project rules

teamchat, the v2 agent-team bus, as a standalone Go module
(`github.com/LongTermSupport/lts-agentic-teamchat`). It is being extracted from the
`fedora-desktop` repository; the move is [Plan 00001](CLAUDE/Plan/00001-teamchat-extraction/PLAN.md).

## Critical rules

### Fail Fast — HARD RULE

This is the first principle of this project and it is not negotiable.

- An error stops the run with a clear message. It is returned or reported by name, never
  swallowed, never logged and passed over.
- **Never skip and continue.** If an operation should succeed, its failure is a failure.
- **Never decouple dependent operations.** If B depends on A, A failing prevents B.
- A check that could not reach a verdict is a failure, never a pass.
- Shell (the few lines that remain in workflows and plan scripts) starts with
  `set -euo pipefail`; `|| true` and stderr sent to `/dev/null` to hide a failure are prohibited.

### Defence Before Fix — HARD RULE

**A defect is fixed as a class, never as one instance.** Before the fix: name the class and its
hazard, write a detector for it, prove the detector red on the defect, sweep the whole
repository and fix every instance it finds, make the detector blocking in QA, and only then fix
the original. Leaving a known instance unfixed, suppressing or narrowing a rule is the owner's
decision, never an agent's.

- **Go:** a `go/analysis` analyzer run by go-qa through the project's driver, or an ast-grep
  rule, or a golangci-lint setting (go-qa-ci's README, "Writing rules").
- **Workflows:** a rule in actions-qa-ci, upstream.
- A class no detector can express is said so in the plan, then fixed conventionally.

### Tooling is Go

This repository is Go. No tool is written in bash; a workflow step or plan script stays a few
lines that call Go. A suppression directive (`//nolint`, `nosec`) is never written: fix what the
linter reports, or put the exception to the owner, who records it in `qa/record.toml`.

### Go rules

- **Test first.** The test file exists before the source file (the hooks daemon enforces it),
  and a test is seen to fail before the code that makes it pass.
- **No discarded errors.** Never `_ =` or `_ :=` an error; return it or handle it.
- Thin `cmd/<name>/main.go`: read the environment, call one `run` function that returns an exit
  code, `os.Exit` it. All logic is in packages and unit tested through fakes.
- Diagnostics go to stderr; stdout is the payload a caller captures.
- Secrets never in argv: a secret reaches its consumer on stdin or as a named environment
  variable, never on a command line.
- Coverage floor: 90 percent of statements (`qa/go-qa.toml`).

### Public repository — nothing install-specific

This repository is public. Nothing specific to any install goes anywhere in it: not in code,
docs, plans, journals, comments, commit messages, issues or pull requests. That means no
container, team, seat, host, user, network or checkout names, no project names other than this
repository's own and its public sibling repositories, and no paths of a particular machine. Use
placeholders (`team-A`, `seat-B`, `<checkout>`, `host.example`). Never commit credentials. The
public-safety workflow scans the tree and the whole history on every push: its denylist job
against terms kept outside the repository, its gitleaks job for secrets.

### QA before every commit, CI gates `main`

- Before each commit run the Go gate locally, from the repository root:
  `go -C qa tool go-qa --root .. run` (the tool is pinned by `qa/go.mod`). On an arm64 machine
  the pinned go-qa-ci cannot install its release tools yet (golangci-lint, ast-grep); seed them
  into `GOQA_TOOLS_DIR` as the arm64 CI job does (`.github/workflows/ci.yml`), each archive
  checked against its sha256 first.
- Work is committed and pushed to a `ci/<topic>` branch. CI runs on every push, documentation
  included. Its `changes` job picks the mode: a docs-only change runs only that gate; a code
  change runs go-qa's diff mode (changed packages and their importers); a change
  under `.github/` or `qa/`, to the root `go.mod`, `go.sum`, `go.work` or `go.work.sum` or to a
  `.golangci.*` file, a release tag, a `release/**` branch (or a pull request from one) or a
  manual run gets the full suite (`.github/workflows/ci.yml`). The leak scans, gitleaks and the
  public-safety denylist, run on every push of any branch or tag (`.github/workflows/public-safety.yml`).
- `main` is protected: it moves only by fast-forward to a commit CI passed (required checks,
  signed commits, no force push, no deletion).
- Every commit is signed. Never amend, never force-push, never rewrite history.
- Push after every commit: GitHub is the backup.

### Plans

Non-trivial work is planned in `CLAUDE/Plan/` (the workflow is
[CLAUDE/PlanWorkflow.md](CLAUDE/PlanWorkflow.md)). Create a plan with
`CLAUDE/Plan/mkplan.bash "<name>"`, journal with `mkplan.bash --journal`. A plan's state is
committed with the work it tracks.

## Layout

- `teamchat.go` — the placeholder root package, until the code is imported.
- `qa/` — the nested QA module: the go-qa tool directive (`qa/go.mod`), its configuration
  (`qa/go-qa.toml`) and, once there are project rules, their driver.
- `.github/workflows/` — CI.
- `CLAUDE/Plan/` — plans.

### Hooks Daemon

This project uses [claude-code-hooks-daemon](https://github.com/Edmonds-Commerce-Limited/claude-code-hooks-daemon) for automated safety and workflow enforcement.

After editing `.claude/hooks-daemon.yaml` — restart the daemon using the `hooks-daemon` skill:

- **Restart**: use the `hooks-daemon` skill with args `restart`
- **Health check**: use the `hooks-daemon` skill with args `health`

> **Important**: `/hooks-daemon` is a **skill** (slash command), not a bash command.
> Invoke it using the Skill tool, e.g. `Skill(skill="hooks-daemon", args="restart")`.

**Key files**: `.claude/hooks-daemon.yaml` (handler configuration). A fresh clone provisions
the daemon with `bash .claude/provision.sh`.

**Documentation**: `.claude/hooks-daemon/CLAUDE/LLM-INSTALL.md`
