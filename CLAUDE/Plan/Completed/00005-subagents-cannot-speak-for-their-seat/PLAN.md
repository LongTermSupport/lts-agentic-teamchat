# Plan 00005: a sub-agent cannot speak for its seat

**Status**: Complete (the guard is a text filter with documented limits, see docs/subagents.md; every decision had a default, owner may change)
**Created**: 2026-12-08
**Owner**: dev
**Priority**: Medium

## Overview

A sub-agent a member session starts inherits that session's seat: the environment, the runtime
directory and the link socket are the parent's. What it sends with `teamchat say`, `ping`, `report`,
`ask-human` or `thread` goes out under the seat's handle, and when the seat is the coordinator's a
sub-agent speaks as the coordinator. Nothing tells the team the sender is not the session that holds
the seat. Issue [93](https://github.com/LongTermSupport/lts-agentic-teamchat/issues/93) records the
owner's decision: inside a sub-agent only, refuse the speaking commands, the team mutations and the
starting of further sub-agents, however the command is reached; leave reads and the main session alone;
make every refusal point the sub-agent at its final reply to its parent; tell coordinators not to use
fork sub-agents for worker tasks.

This plan builds that as one new hook of the plugin, written in Go inside the member binary. An earlier
design, a hooks-daemon project handler written for the v1 bus in the repository this code came from, was
read as background only; nothing of it is carried over except the owner's decision.

## The decision this plan makes: the plugin's hook, not the command

Where the refusal sits was left open. The evidence from this repository:

- A `teamchat <verb>` process is started by the sub-agent's Bash tool call. Its argv, environment and
  working directory are the parent's (`client.Runtime(e.Getenv)` finds the seat from them alone), and
  Claude Code does not mark a sub-agent's child process. The command cannot tell who started it. A
  refusal inside `member/cli` has nothing to key on.
- Claude Code's hook payload does carry the fact: a PreToolUse payload of a sub-agent's call holds an
  `agent_id` (the issue's "a call that carries an agent id"); the main session's holds none. The
  payload also holds the tool name and its input, which is the only place the Bash command text and the
  Agent tool are visible before they run. `internal/member/hook` already reads this payload from
  stdin (`payload`, `proto.ForeignObject`), but only for four lifecycle events; none reads a tool call.
- The plugin already ships hooks for the member kit (`internal/member/kit` `Hooks`, written into
  `plugin/plugin/teamchat/hooks/hooks.json` by `kit assemble`), so a fifth hook reaches every seat the
  kit launches with no change to the launcher or to any project's configuration.

Decision: **the plugin ships the guard, as `teamchat hook pre-tool-use`**, a PreToolUse hook on the
Bash tool and the Agent tool, implemented in Go in `internal/member/hook` with its decision as a pure
function in a new package. teamchat's commands are not changed, so a person at a terminal, a script and
the host's own tools keep working; the refusal exists only where the agent id exists.

## Goals

- In a call that carries an agent id, the hook denies: a Bash command that runs a speaking verb, a
  team-changing verb or a lifecycle verb of `teamchat` or `teamchat-admin`, however reached (bare name,
  a path, `env`, `command`, `exec`, a chain, a pipe, a subshell, `$( )`, `bash -c`, `xargs`); and the
  Agent tool (the name `Task` too).
- A verb on neither the allowed list nor the denied list is denied (fail closed), and a test fails the
  build until a new verb in `cli.Verbs()` is classified.
- Every denial's reason names the verb and tells the sub-agent to put what it wanted to say or do in
  its final reply to its parent.
- A call with no agent id is never affected, whatever its text.
- The coordinator's text says not to use fork sub-agents for worker tasks; a worker is a team member.

## Non-Goals

- Refusing anything in the main session, or giving a sub-agent its own seat or handle.
- Stopping a sub-agent that does not go through the hook's tools (a plugin tool of another kind).
  The hook sees Bash and Agent calls; that is the whole of how a sub-agent reaches the bus today.
- Defeating a sub-agent set on evasion (a renamed copy of the binary, a script written then run).
  Task 2.2 closes the cheap forms; the rest is the risk section.
- Changes to the homeserver, the roster, roles or the wire.

## Decisions (owner may change any)

- **D1** Plugin hook, not CLI refusal: above. Reason: only the hook payload carries the agent id.
- **D2** Implemented in the `teamchat` binary as `hook pre-tool-use`, answered locally with no link
  round trip. Reason: the decision needs the payload alone, and a down link must not lift the guard.
- **D3** Shell text is parsed with `mvdan.cc/sh/v3/syntax` (a new dependency; the repository has no
  shell parser). Reason: a regex over a command line is the evadable form the issue forbids.
- **D4** Fail closed. In a sub-agent, a Bash text that does not parse but contains `teamchat`, or whose
  command word is dynamic (`$x`, `$(..)`) while the text names `teamchat`, is denied. An unusable
  PreToolUse payload (no verdict on whether it is a sub-agent) is denied for Bash and Agent, naming why.
- **D5** Allowed in a sub-agent: `inbox`, `history`, `verify`, `permalink`, `media`, `status`,
  `questions` without `--digest`, `version`, `help`, `whoami`, `work` actions that only list, and
  `status-line`. Denied: `say`, `ping`, `report`, `ask-human`, `thread`, `reply`, `close`, `retitle`,
  `bump`, `questions --digest`, `work` actions that change, `run`, `link`, `reach` is allowed, `tls`,
  `seat *`, `guest *`, `kit assemble`, and every `teamchat-admin` verb. Reason: `recv`, `wait` and
  `dropped --redeliver` also consume the seat's inbox, so they are denied: a sub-agent that takes the
  parent's deliveries starves the parent. `work` is split by action (`WorkActions`).
- **D6** `teamchat-loadgen` is denied outright in a sub-agent. Reason: it exists only to speak.
- **D7** The reason text is one function's output, kept in `hooktext` beside the other session texts,
  and the plugin skill gains one sentence that a sub-agent's only channel is its final reply.

## Tasks

Each task: the test is written first and seen to fail, then the code. Defence Before Fix applies to the
class "a code path that lets a non-seat-holder speak under a seat": Task 1.1 is its detector.

### Phase 1: the guard on the verbs a sub-agent can name (smallest useful slice, mergeable alone)

- [x] ✅ **Task 1.1** (confirmed from Claude Code documentation; see the journal): Prove the hook input. Record two PreToolUse payloads (a main-session Bash call, a
  sub-agent Bash call and a sub-agent Agent call) as fixtures under `internal/member/hook/testdata`,
  taken from a real session, and a test that the key read is exactly `agent_id`, `tool_name`,
  `tool_input.command`. If the real key differs, the plan's key names change here before any code.
- [x] ✅ **Task 1.2**: The classifier, a new package `internal/member/subagent`: a table test first over
  every verb in `cli.Verbs()` (a test iterates the table and fails on an unclassified name, calling
  `internal/pkgexists.Named` first on every package path it names), then `Classify(verb, args)` returning
  allow or deny with a reason. D5's lists live here; flags decide `questions` and `work`.
- [x] ✅ **Task 1.3**: The command finder, same package: given a Bash command text, return every
  `teamchat` or `teamchat-admin` invocation found as a command word (bare, by path, behind `env`,
  `command`, `exec`, `nohup`, `time`, in `&&`, `||`, `;`, pipes, subshells, `$( )`, backticks), each
  with its verb and args. Table test first: each evasion form above denied, and `grep 'teamchat say' f`,
  `echo teamchat say` and a comment allowed (the words are mentioned, not run).
- [x] ✅ **Task 1.4**: The decision function `Decide(Call) Verdict`: no agent id means allow; an agent id
  with the Agent tool means deny; an agent id with Bash means every found invocation classified, any deny
  denies, a parse failure follows D4. Test first, including the main-session control for every denied case.
- [x] ✅ **Task 1.5**: The hook: `pre-tool-use` joins `kit.Hooks` (with its matcher, `Bash|Agent|Task`;
  the `Hook` struct gains `Matcher`) and `cli.HookEvents`/`checkHook`; `internal/member/hook` reads the
  payload keys of Task 1.1 (nested `tool_input`), calls `Decide`, and prints Claude Code's deny answer
  (`hookSpecificOutput`: `permissionDecision` deny and the reason) on stdout, exit 0, nothing on stderr
  for a normal denial. It never dials the link (D2). Tests: the existing `hook_test.go` style with a fake
  stdin, no socket, asserting the link is not touched; `kit_test.go` pins the new hooks.json, and
  `kit assemble` output matches `plugin/plugin/teamchat/hooks/hooks.json` (regenerate and commit it).
- [x] ✅ **Task 1.6** (the text is in the subagent package, with its test): Refusal text in `hooktext` (D7), asserted to name the verb and the final reply and
  to carry no seat number, handle or room name (the `project_seat_number_text` rule runs on it).
- [x] ✅ **Task 1.7**: Detector: a go-qa test (in `qa/rules` or an ordinary test over `cli.Verbs()`) that
  fails when a verb is added without a classification; wired so the QA gate is blocking. Run
  `go -C qa tool go-qa --root .. run`; commit; open the pull request.

### Phase 2: hard cases and the coordinator's text

- [x] ✅ **Task 2.1**: Indirection forms: `bash -c '<text>'`, `sh -c`, `eval`, `xargs teamchat`, `find -exec`,
  here-documents fed to a shell, and a command word that is a variable assigned earlier in the same text
  (`t=teamchat; $t say`). Parse the inner text recursively to a fixed depth; past it, deny. Tests first.
- [x] ✅ **Task 2.2** (subagent.FindOwn, OwnBinary and SelfOwn; the hook sets Call.Own from the running binary; the kit-directory text check is not built, a renamed copy outside the running binary is not found): Cheap renames: a command word whose resolved basename or path is the running
  binary's own (`os.Executable` and the kit's `bin/teamchat`) is treated as `teamchat`; a symlink to it is
  resolved; a command text naming the kit directory is checked. Tests with a fake filesystem.
- [x] ✅ **Task 2.3** (the coordinator half is in both copies; the member sentence is dropped, see the journal: skill.txt has 4 bytes of its cap left and the refusal text says it): The coordinator's text: one sentence in both copies of the coordinator skill
  (`internal/member/kit/coordinator.txt` and `plugin/plugin/teamchat/skills/coordinator/SKILL.md`; the
  kit test already holds them equal) that a coordinator does not use fork sub-agents for worker tasks, a
  worker is a team member, and a sub-agent's only channel is its final reply; the same fact once in
  `skill.txt` for a member. Test first in `text_test.go`; stay within the skill size cap.
- [x] ✅ **Task 2.4** (no frame line needed; see the journal): The SessionStart frame is unchanged; check `hooktext` does not need a line.
  Decide from the test, record the result in the journal, no code unless a test fails.

### Phase 3: review

- [x] ✅ **Task 3.1** (written in [docs/subagents.md](../../../../docs/subagents.md)): Documentation for a team's owner: what a sub-agent is refused and why, how to read a
  refusal, where the lists live. One page, linked from the plan, no duplication of the verb table.
- [x] ✅ **Task 3.2** (an independent review found bypasses; fixed: backslash escapes, shell flag groups, here-strings, a variable standing for a conditional flag, hard links; kept as documented limits in docs/subagents.md: unknown wrappers and value-taking wrapper options, pipes into a shell, runtimes calling the binary, a command word built from a variable, other shell tools, an over-limit payload): An independent review of the whole diff as the final step; every blocking finding
  resolved; coverage at or above the 90 percent floor.

## Success Criteria

- [x] In a call carrying an agent id, each speaking, team-changing and lifecycle verb, by every form of
  Task 1.3 and 2.1, is denied with a reason naming the final reply; the reads in D5 pass.
- [x] The Agent tool is denied in a sub-agent and allowed in the main session.
- [x] A call with no agent id gets no denial for any text, proved by a control row for each denied row.
- [x] A new verb with no classification fails a test; an unusable payload or an unparsable text that
  names `teamchat` is a named denial, never a pass.
- [x] The hook runs with the link down and never opens the link socket.
- [x] The kit's `hooks.json` carries the hook and matches what `kit assemble` writes; the coordinator
  text says no fork sub-agents for worker tasks, in both copies.
- [x] Every new test was seen red before its code; the go-qa gate is green.

## Risks

- **The payload key differs from `agent_id`** or is absent in some Claude Code versions: Task 1.1 proves it
  on a real payload first. A version that sends none makes every call look like the main session, so the
  guard is silent there; the kit's documented minimum Claude Code version is raised to one that sends it.
- **Evasion beyond the parser** (a script written then run, a renamed copy of the binary, a network
  client speaking Matrix directly with stolen credentials): the hook is a guard against an agent that
  forgot, not a sandbox. The seat's token is not in a sub-agent's argv, but is in its environment; moving
  the secret out of reach is a separate plan and is not claimed here.
- **Over-refusal**: a harmless command that merely names `teamchat` and cannot be parsed is denied by D4.
  The reason says why and what to do; the text rows in Task 1.3 keep the common mentions allowed.
- **A new dependency** (D3): a pinned release of the parser, vendored through `go.sum`; the owner may
  prefer a hand tokeniser, at the cost of more evasion tests.
- **Hook cost**: the hook runs on every Bash and Agent call of the main session too; it must return
  before any parse when no agent id is present (Task 1.4 tests that no parse happens).

## Delivery & Milestones

- Phase 1: the pull request that merges the hook, its classifier and the regenerated hooks.json.
- Phase 2: the pull request carrying the indirection forms and the coordinator text.
- Plan and its independent review: the commit that merges this plan.
