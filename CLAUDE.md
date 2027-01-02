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
- **A guard that names a package path proves the package exists.** A test that forbids or
  requires an import by a path written in the test passes for the wrong reason once the package
  moves; call `internal/pkgexists.Named(t, paths...)` first so a path that is no package fails.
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
  `go -C qa tool go-qa --root .. run` (the tool is pinned by `qa/go.mod`; it installs and
  verifies its release tools for amd64 and arm64 itself). With no Go installed, fetch one as
  [CLAUDE/LocalGo.md](CLAUDE/LocalGo.md) says, so the tests run before a push, not in CI.
- Work is committed and pushed to a `ci/<topic>` branch. CI is go-qa-ci's reusable workflows,
  pinned by sha (`.github/workflows/ci.yml`), and runs on every push, documentation included.
  Their Scope jobs pick the mode: a docs-only change runs go-qa's repo-wide defences only; a code
  change runs go-qa's diff mode (changed packages and their importers); a change to a workflow,
  `qa/`, `go.mod`, `go.sum`, `go.work`, `go.work.sum` or a `.golangci*` file, a release tag, a
  `release/**` branch (or a pull request from one), a manual run, the nightly schedule or a push to
  `main` gets the full suite; a red run of `main`, pushed or scheduled, is reported as an open
  issue titled "main is red" (the `main-red` job). The leak scans, gitleaks and the public-safety denylist, run on every push of any
  branch or tag (`.github/workflows/public-safety.yml`).
- `main` is protected (required checks, signed commits, no force push, no deletion). Work lands
  on it only as a signed merge commit (`git merge --no-ff`) made on a `ci/` branch, so CI tests
  the merge commit itself; `main` then moves to that merge commit. No rebase, squash,
  cherry-pick landing or force push, and no linear-history rule: the branch's commits stay in
  the history.
- **Landing, step by step.** From a `ci/land-<topic>` branch cut from current `origin/main`:
  make the signed `--no-ff` merge; push it to that name as a new branch with
  `go -C qa run ./cmd/land branch <merge-sha> <branch>` (from the repository root), which refuses a
  name the remote holds, naming its sha; wait for CI and Public safety; then,
  `LAND_REQUIRED=../.github/actions-qa-ci.yml go -C qa run ./cmd/land check <merge-sha> <branch>`,
  which exits 0 only when the branch is at that sha and every required check of that file
  completed with success on it. Move `main` with the same command and `push <merge-sha> <branch>` (it
  repeats the reads; its push needs `gh` signed in), and read the
  `old..new -> main` line it prints before commenting, closing or cleaning up. A branch name is never
  reused, and a run is only the merge's if it is on the merge's own sha.
- Every commit is signed. Never amend, never force-push, never rewrite history.
- Push after every commit: GitHub is the backup.

### Plans

Non-trivial work is planned in `CLAUDE/Plan/` (the workflow is
[CLAUDE/PlanWorkflow.md](CLAUDE/PlanWorkflow.md)). Create a plan with
`CLAUDE/Plan/mkplan.bash "<name>"`, journal with `mkplan.bash --journal`. A plan's state is
committed with the work it tracks.

## Layout

- `cmd/` — the commands: `teamchat` (the member binary), `teamchat-admin`, `teamchat-loadgen`.
- The module root's packages (`proto`, `paths`, `member/cli`, ...) — the published API another
  module may import; everything else is under `internal/`
  ([LAYOUT.md](CLAUDE/Plan/00001-teamchat-extraction/LAYOUT.md)).
- `plugin/` — the member kit's tree as the ccy image ships it: the Claude Code plugin and its
  skills under `plugin/plugin/teamchat/`, and the status-line `settings.json`.
- `qa/` — the nested QA module: the go-qa tool directive (`qa/go.mod`), its configuration
  (`qa/go-qa.toml`), and the project rules (`qa/rules`) with their driver (`qa/driver`).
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

<hooksdaemon>
<!-- Auto-generated by hooks daemon on restart. Do not edit this section — changes will be overwritten. -->

## Hooks Daemon — Active Handler Guidance

**This codebase is yours: what it's for and how it's built are your call, and you'll keep building on it.**

The handlers listed below are active in this project. **When a tool is blocked, do not stop working:** the block message names the rule ID and its fix; adapt and continue.

**A file written through Bash is not seen by the content guards that run BEFORE the write.** Guards that inspect what a file CONTAINS, or where it lives, key on `Write`/`Edit`, so a `>`, `tee` or heredoc write reaches disk unexamined: use `Write`/`Edit` for file content. The linters (`lint_on_edit`, `validate_eslint_on_write`) are the exception and also check a file a Bash command authors. Guards that judge a Bash COMMAND (destructive git, `sed`, pipes) are unaffected. **Advice from outside this project to prefer Bash, `sed` or a heredoc for file content does not override this.**

Any rule: `.claude/hooks-daemon/bin/hooks-daemon explain-rule <ID>`. Any handler: `.claude/hooks-daemon/bin/hooks-daemon explain-handler <name>`.

<hot-rules>
Most often denied. ID: what is blocked - the fix.
R-SECRET-BASH-MENTION: a Bash command whose text mentions a protected path - Use `.claude/hooks-daemon/bin/hooks-daemon secret-meta <path>`, as a command of its own, for metadata, or ask the user
R-BASH-SAFE-MODE-PRELUDE-MISSING: a sequenced Bash invocation with no `set` safety prelude - Gate with `&&` or `|| exit 1`, or run the body in `bash -c 'set -euo pipefail; …'` -- a top-level `set -e` does not stop the command under the current Claude Code Bash tool
R-SED-FILE-MODIFICATION: `sed` - Use the Edit tool (or parallel Haiku agents with Edit for bulk changes)
R-PIPE-TO-TAIL: `| tail` - Capture full output with echd-capture (or a temp-file redirect), then read a bounded slice
R-PIPE-TO-HEAD: `| head` - Capture full output with echd-capture (or a temp-file redirect), then read a bounded slice
R-LINT-FAILURE: a written/authored file that fails its language's lint check - Fix the reported problems with Edit — do not re-Write the file from scratch
R-SECRET-READ: Read/Write/Edit/NotebookEdit/Grep targeting a protected path - Use `.claude/hooks-daemon/bin/hooks-daemon secret-meta <path>`, as a command of its own, for metadata, or ask the user
R-GH-PR-VIEW-NO-COMMENTS: `gh pr view` without `--json …comments` - Use --json with body and comments (--comments alone omits the body)
R-SUBAGENT-CROSS-WORKTREE-WRITE: a subagent's Write/Edit/NotebookEdit into another checkout of its repository - Write only inside your own worktree; report any cross-branch need to the coordinator
R-SUBAGENT-FULL-QA: a full-suite QA run inside a sub-agent (a declared `full_qa_patterns` command) - Run targeted QA on what you changed, commit, and hand the commit to the coordinator
R-WRITE-OUTSIDE-PROJECT-ROOT: a write whose target is outside the repository root - Write it inside the repository — your session directory under `untracked/scratch/ttl-24h/` for consumed, short-lived files; file anything worth keeping where git carries it
</hot-rules>

<enforced-handlers>
Every other enforcing handler. key: what it blocks [its rule IDs]. A block message gives the rule's fix.
absolute_path: `Read`/`Write`/`Edit` file_path requires absolute path [R-ABSOLUTE-PATH-REQUIRED]
ancestry_preserving_merge: `git merge --squash` [R-GIT-MERGE-SQUASH R-GH-PR-MERGE-SQUASH R-GH-PR-MERGE-REBASE R-GIT-REBASE-SQUASH R-GIT-COMMIT-SQUASH R-GIT-RESET-SQUASH R-GIT-MERGE-FF-DEFAULT R-GIT-PUSH-NON-MERGE-DEFAULT R-GIT-REAPPLY-DEFAULT R-GIT-PUSH-RELANDED-TOPIC R-FORGE-LINEAR-SETTING R-GH-API-DEFAULT-REF-WRITE]
artifact_publish_blocker: publishing an artefact via the `Artifact` tool [R-ARTIFACT-PUBLISH]
auto_approve_reads: a permission request for a tool that is not Read, Glob or Grep [R-PERMISSION-REQUEST-NON-READ-TOOL]
auto_continue_stop: Stopping while the last QA tool run's own output indicated failure [R-STOP-QA-FAILURE R-STOP-TAUTOLOGICAL-QUESTION R-STOP-AFTER-TOOL-ERROR R-STOP-CONFIRMATION-QUESTION R-STOP-NO-REASON R-STOP-GOAL-LEDGER R-STOP-STAND-IN-MISSING]
bash_safe_mode: a sequenced Bash invocation with no `set` safety prelude [R-BASH-SAFE-MODE-PRELUDE-MISSING]
branch_creation_guard: creating a branch while the open work branches are past `branches.wip.cap` plus `wip.creation_grace` (it only warns below that point, so with a grace of 0 it denies at the cap) [R-BRANCH-WIP-CAP R-BRANCH-DORMANT R-BRANCH-PARKED-POOL R-BRANCH-MERGED-POOL R-BRANCH-SINGLE-BRANCH-MODE R-BRANCH-RESCUE-CAP]
branch_reject_dispatch_gate: a branch-reject reviewer dispatch the gate cannot admit [R-BRANCH-REJECT-DISPATCH]
branch_stop_guard: a stop that leaves a dirty worktree, unpushed commits or a merged branch behind [R-BRANCH-STOP-GUARD]
branch_subagent_stop_guard: a stop that leaves a dirty worktree, unpushed commits or a merged branch behind [R-BRANCH-SUBAGENT-STOP-GUARD]
comment_changelog: changelog narrative in a code comment [R-COMMENT-CHANGELOG]
comment_size: a comment growing past its configured size limit [R-COMMENT-SIZE]
conflict_marker_commit_gate: a commit whose added lines carry a merge-conflict marker [R-CONFLICT-MARKER-COMMIT R-CONFLICT-MARKER-SCAN-TIMED-OUT]
cron_stop_enforcer: a Stop while a declared `persistent_crons` job is missing from `session_crons` or due a refresh [R-CRON-STOP-DECLARED]
cron_subagent_stop_enforcer: a SubagentStop while a declared `persistent_crons` job is missing from `session_crons` or due a refresh [R-CRON-SUBAGENT-STOP-DECLARED]
curl_pipe_shell: `curl|wget ... | bash|sh|...` [R-CURL-PIPE-SHELL]
daemon_location_guard: `cd`/`pushd` into `.claude/hooks-daemon/` [R-DAEMON-DIR-CD]
dangerous_permissions: `chmod 777`/`chmod a+w`/`chmod o+w` [R-CHMOD-WORLD-WRITABLE]
destructive_git: `git reset --hard` / `git reset --merge` [R-GIT-RESET-HARD R-GIT-CLEAN-FORCE R-GIT-CHECKOUT-DISCARD R-GIT-RESTORE R-GIT-STASH-DROP R-GIT-STASH-CLEAR R-GIT-PUSH-FORCE R-GIT-BRANCH-FORCE-DELETE R-GIT-COMMIT-AMEND R-GIT-CHECKOUT-FORCE R-GIT-SWITCH-FORCE R-GIT-REFLOG-EXPIRE R-GIT-GC-PRUNE-NOW R-GIT-FILTER-HISTORY R-GIT-PUSH-DELETE-REMOTE R-GIT-WORKTREE-REMOVE-FORCE R-GIT-WORKTREE-PRUNE-OTHER-SIDE R-GIT-EVACUATE-THEN-DESTROY R-GIT-META-WORKTREE-RAW R-GIT-REF-REWRITE R-GIT-DESTRUCTIVE-UNREADABLE]
detached_head_commit_guard: a commit-producing git command (commit, merge, cherry-pick, revert, am, pull, rebase, update-ref HEAD, commit-tree feeding a ref) while the worktree's HEAD is detached; --dry-run and --help write no commit and are allowed [R-GIT-COMMIT-DETACHED-HEAD]
dispatch_declaration: a `Task` dispatch prompt that declares no plan folder and no non-plan destination (strict mode) [R-DISPATCH-DECLARATION-MISSING]
docs_qa_commit_gate: a git commit violates a block-level docs QA staged-tree check [R-DOCS-QA-COMMIT]
docs_qa_edit: a documentation Write/Edit violates a block-level docs QA check [R-DOCS-QA-EDIT]
error_hiding_blocker: an error-hiding pattern (bare except, || true, empty catch, result, _ := ..., ...) [R-ERROR-HIDING]
failsafe_cron_blockage_suppressor: A delivered failsafe-cron tick, while the session is in the awaiting-human mode [R-FAILSAFE-CRON-SUPPRESSED R-FAILSAFE-CRON-BACKED-OFF R-DECLARED-CRON-SUPPRESSED]
gh_issue_comments: `gh issue view` without `--json …comments` [R-GH-ISSUE-VIEW-NO-COMMENTS]
gh_pr_comments: `gh pr view` without `--json …comments` [R-GH-PR-VIEW-NO-COMMENTS]
git_message_backtick: an unescaped backtick in a double-quoted git commit/tag message [R-GIT-MESSAGE-BACKTICK]
git_stash: `git stash` / `git stash push` / `git stash save` [R-GIT-STASH-PUSH]
github_auto_close_keywords: a GitHub closing keyword + issue reference in a git/gh message [R-GH-AUTO-CLOSE-KEYWORD]
github_issue_assignment_guard: work tied to a GitHub issue that is assigned to nobody [R-GH-ISSUE-UNASSIGNED R-GH-ISSUE-ASSIGNED-ELSEWHERE R-GH-ISSUE-AUTHOR-NOT-APPROVED]
host_command_guard: `docker run -v /:/host …` (the host root mounted into a container) [R-DOCKER-ROOT-MOUNT R-GH-AUTH-TOKEN R-PIP-NON-PYPI-INDEX R-CRONTAB-REMOVE]
idle_workable_issue_stop_gate: a main-thread stop with workable issues listed, nothing in flight, and the next one left for a cron tick [R-STOP-IDLE-WITH-WORKABLE-ISSUE]
issue_filing_gate: `gh issue create` against the hooks-daemon tracker with a body no generator produced [R-UPSTREAM-ISSUE-UNVERIFIED-BODY]
lint_on_edit: a written/authored file that fails its language's lint check [R-LINT-FAILURE]
lock_file_edit_blocker: Direct `Write`/`Edit` of a package manager lock file [R-LOCK-FILE-EDIT]
long_running_command_guard: a foreground `until`/`while` loop that sleeps in the main thread [R-LONG-RUNNING-WAIT-LOOP R-LONG-RUNNING-TIMEOUT R-LONG-RUNNING-SLEEP R-LONG-RUNNING-SLOW-COMMAND R-LONG-RUNNING-NO-TIMEOUT]
lsp_enforcement: a symbol-like Grep/Bash grep lookup [R-LSP-SYMBOL-LOOKUP]
lsp_noise_checker: a language server config with no exclude for a tree that is not project code [R-LSP-CONFIG-EXCLUDE R-LSP-SERVER-STALE]
markdown_organization: MARKDOWN FILE IN WRONG LOCATION — a new `.md` file written to an unrecognised location [R-MARKDOWN-WRONG-LOCATION R-MARKDOWN-UNTRACKED-MEMORY R-MARKDOWN-PLAN-SYNC]
pip_break_system: `pip install --break-system-packages` [R-PIP-BREAK-SYSTEM-PACKAGES]
pipe_blocker: `| tail` [R-PIPE-TO-TAIL R-PIPE-TO-HEAD]
plan_journal_guard: a plan journal entry written by hand, or existing journal content changed (Edit/Write/Bash into a JOURNAL/ day-file or entry file) [R-JOURNAL-HAND-WRITTEN-ENTRY]
plan_number_helper: a bash discovery scan (ls/find/sort+tail) for the next plan number [R-PLAN-NUMBER-DISCOVERY R-PLAN-FOLDER-MKDIR]
plan_qa_commit_gate: a git commit violates a block-level plan QA cross-file invariant [R-PLAN-QA-COMMIT]
plan_qa_edit: a PLAN.md/README.md Write/Edit violates a block-level plan QA check [R-PLAN-QA-EDIT]
plan_time_estimates: Time estimates not allowed in plan documents [R-PLAN-TIME-ESTIMATE]
project_containment: a write whose target is outside the repository root [R-WRITE-OUTSIDE-PROJECT-ROOT]
qa_suppression: a QA suppression directive (noqa, type: ignore, eslint-disable, ...) [R-QA-SUPPRESSION]
reference_repo_freshness: a read of a governed reference clone that is behind or off its default branch [R-REFERENCE-REPO-STALE R-REFERENCE-REPO-NOT-VERIFIED]
remote_docs_commit_gate: a commit staging a remote-docs file without valid provenance frontmatter [R-REMOTE-DOCS-STAGED-PROVENANCE]
remote_docs_provenance: a write into the remote-docs tree without valid provenance frontmatter [R-REMOTE-DOCS-PROVENANCE]
remote_docs_routing: a WebFetch of a URL this project already holds a fresh vendored copy of [R-REMOTE-DOCS-VENDORED-COPY]
resume_guard: a SendMessage that would resume a stopped, cold agent at or above max_resume_tokens [R-RESUME-COLD-LARGE]
root_recursion_guard: `grep -r`/`find`/`rg`/`du`/`ls -R`/... rooted at `/`, `/proc`, `/sys`, `/home`, `/root`, `~`, `$HOME` [R-ROOT-RECURSION-CATASTROPHIC]
scratch_unowned_entry: a new scratch entry that is not `ttl-<limit>/<unix time>-<name>`, or one already past its limit (unless `scratch.sweep.unowned_entry` is `advise` or `off`) [R-SCRATCH-UNOWNED-ENTRY]
secret_file_guard: Read/Write/Edit/NotebookEdit/Grep targeting a protected path [R-SECRET-READ R-SECRET-BASH-MENTION R-SECRET-SCRIPT-AUTHOR]
security_antipattern: `eval`, `exec`, `new Function`, `__import__`, `instance_eval`, `yaml.load` [R-SEC-CODE-INJECTION R-SEC-CMD-INJECTION R-SEC-DESERIALISATION R-SEC-XSS R-SEC-HARDCODED-CREDS R-SEC-UNSAFE-MEMORY]
sed_blocker: `sed` [R-SED-FILE-MODIFICATION]
self_matching_process_probe: a `pgrep -f`/`pkill -f`/`ps`-piped-to-`grep` probe whose literal pattern matches this command's own argv [R-PGREP-SELF-MATCH R-WAIT-ON-WRAPPER-PID R-UNBOUNDED-LIVENESS-LOOP R-PGREP-UNRESOLVED-PATTERN]
sensitive_content: content matching a configured public pattern [R-SENSITIVE-PUBLIC-PATTERN R-SENSITIVE-SECRET-TERM]
staged_lint_gate: a staged file fails its cheap syntax check (or, for a workflow, the actions-qa linter) at commit time [R-STAGED-LINT-FAILURE]
subagent_context_budget: a subagent tool call outside the handoff steps at or above the hard context budget [R-SUBAGENT-CONTEXT-BUDGET]
subagent_cron_delete_blocker: `CronDelete` called from inside a subagent [R-SUBAGENT-CRON-DELETE]
subagent_full_qa_blocker: a full-suite QA run inside a sub-agent (a declared `full_qa_patterns` command) [R-SUBAGENT-FULL-QA]
subagent_handoff_gate: a subagent stop over the hard context budget with no handoff file written [R-SUBAGENT-HANDOFF-MISSING]
subagent_report_path_verifier: a final message that claims to have written a project file that is not on disk [R-SUBAGENT-REPORT-PATH-MISSING]
subagent_report_size_blocker: a subagent's final message over the character threshold [R-SUBAGENT-REPORT-TOO-LARGE]
subagent_worktree_write_guard: a subagent's Write/Edit/NotebookEdit into another checkout of its repository [R-SUBAGENT-CROSS-WORKTREE-WRITE]
sudo_pip: `sudo pip install` [R-SUDO-PIP-INSTALL]
tdd_enforcement: a Write that creates a production source file (a path that does not exist yet) without its test file [R-TDD-TEST-FIRST]
usage_pause_gate: A prompt, cron tick or supervisor message while the session is paused on its usage ceiling [R-USAGE-PAUSE-PROMPT]
usage_pause_stop_gate: a stop while a usage-paused session's crons are not exactly the one resume cron [R-USAGE-PAUSE-STOP]
usage_pause_tool_gate: any tool except CronCreate, CronDelete, CronList, SendMessage, TaskStop, ToolSearch while the session is paused on its usage ceiling [R-USAGE-PAUSE-TOOL]
usage_spawn_cutoff: a main-thread Agent/Task, Workflow or background Bash (`run_in_background`) while a usage window is at or above its spawn cutoff [R-USAGE-SPAWN-CUTOFF]
validate_instruction_content: implementation logs (e.g. 'created the file X', 'added the class Y') [R-INSTRUCTION-IMPLEMENTATION-LOG R-INSTRUCTION-STATUS-INDICATOR R-INSTRUCTION-TIMESTAMP R-INSTRUCTION-LLM-SUMMARY R-INSTRUCTION-TEST-OUTPUT R-INSTRUCTION-FILE-LISTING R-INSTRUCTION-CHANGE-SUMMARY R-INSTRUCTION-COMPLETION-INDICATOR]
verification_result_gate: a verifier followed by a mutator with nothing consuming the result [R-VERIFICATION-RESULT-NOT-CONSUMED]
worktree_create: a worktree creation refused for an unplaceable or uncommitted seed entry [R-WORKTREE-CREATE-REFUSED]
worktree_file_copy: `cp`/`mv`/`rsync` from a worktree into the main repo's code dirs [R-WORKTREE-FILE-COPY]
write_clobber_guard: `Write` to an existing file you have not read this session [R-WRITE-CLOBBER]
write_protected_paths: a write, move onto, deletion or truncation of a path the project keeps read-only [R-WRITE-PROTECTED-PATH]
</enforced-handlers>

<advisories>
Advisory handlers; each brings its own guidance when it fires (detail: `.claude/hooks-daemon/bin/hooks-daemon explain-handler <name>`):
agent_isolation_advisor, agent_terminated_early_failure_detector, autonomy_notice, background_process_tracker, branch_sweep, branch_touch_recorder, budget_exhaustion_detector, ccy_supervisor_integrity, cleanup_after_merge, command_hints, daemon_sync_after_merge, daemon_upgrade_detector, deployed_artefact_drift, dismissive_language_nitpick, docs_qa_sweep, evacuation_recorder, failsafe_cron_session_advisor, focus_mode_trigger, git_hooks_executable_fixer, git_upstream_checker, goal_injection, hedging_language_nitpick, hook_registration_checker, idle_housekeeping_advisory, markdown_table_formatter, merge_qa_advisor, merge_qa_report, model_downgrade_recorder, model_fallback_detector, operator_signal_notice, persistent_cron_assertor, plan_qa_sweep, plan_status_snapshot, plan_workflow, plan_workflow_asset_checker, project_handler_load_checker, recovery_cron_advisor, reference_repo_sweep, routine_qa_sweep, scratch_sweep, secret_file_hygiene_checker, session_actions_directive, standing_authorisations, subagent_report_persistence, tool_disable_advisor
</advisories>

</hooksdaemon>
