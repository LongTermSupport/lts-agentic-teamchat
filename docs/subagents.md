# What a sub-agent may do with teamchat

A sub-agent that a seat's Claude Code session starts (a fork, or the `Agent` and `Task` tools)
inherits the seat's environment, so the seat's teamchat identity. Whatever it sent would go out
under the seat's handle, and a sub-agent that took the seat's deliveries would starve the seat. The
`teamchat hook pre-tool-use` guard therefore refuses it the verbs that speak, change the team or take
what is the seat's, and leaves the reads alone. The guard is in the plugin's hook file and runs
for every tool call of every seat; a call with no sub-agent id is the main session's and is never
refused.

## What is refused, and what passes

- Every verb that speaks (`say`, `reply`, `ping`, `thread`, `ask-human`, `report`), changes a
  thread (`close`, `reopen`, `retitle`, `bump`), takes the seat's deliveries (`recv`, `wait`, and
  `dropped --redeliver`), or starts or changes the seat (`run`, `hook`, `link`, `tls`, `seat ...`,
  `guest ...`, `kit assemble`, `skills check`).
- `questions --digest` (it posts) and every `work` action but `list`.
- Every `teamchat-admin` and `teamchat-loadgen` verb.
- The `Agent` and `Task` tools, so a sub-agent starts no further sub-agent.
- A verb the table does not name is refused: no verdict is never a pass.
- Reads pass: `inbox`, `history`, `verify`, `permalink`, `media`, `failures`, `status`, `reach`, `version`,
  `help`, `whoami`, `status-line`, `questions`, `dropped`, `work list`.

The guard reads the command text and refuses what it can see: the verb behind `env`, `nohup`,
`timeout`, `nice`, `xargs`, `find -exec`, `bash -c` (also `-ce`), `eval`, and a here-document or
here-string fed to a shell, to a fixed depth, with backslash escapes read, and a renamed,
symlinked or hard-linked copy of the running binary. A command text that names teamchat and cannot
be judged (it does not parse, a command word is a variable, it nests too deep) is refused, never
passed, and so is a conditional verb (`questions`, `dropped`) given an
argument the guard could not read.

## Reading a refusal

A refusal names the command and ends with the same sentence: the sub-agent's only channel is its
final reply to its parent, so what it wanted to say or do goes there, and the parent, the seat,
acts on it. The refusal carries nothing of the seat: no handle, seat number or room name.

## Where the lists live

- The verb table is `byName` in `internal/member/subagent/classify.go`. A test fails when a verb
  of `cli.Verbs()` is missing from it, so a new verb is classified when it is added.
- The finder (forms of running a binary) is `internal/member/subagent/find.go`; renames are
  `own.go`.
- The hook, its payload keys and its deny answer are `internal/member/hook/pretooluse.go`.
- The plan and its reasons are [Plan 00005](../CLAUDE/Plan/Completed/00005-subagents-cannot-speak-for-their-seat/PLAN.md).

## Known limits

The guard is a text filter, not a security boundary. A sub-agent set on speaking can get past it
with a wrapper it does not know (`sudo`, `stdbuf`, `flock`, `script -c`), a wrapper option that
takes a value (`env -u X`, `timeout -s KILL`), `echo ... | bash`, a language runtime calling the
binary, a command word built from a variable when the text never says teamchat, or a shell tool
other than Bash. It stops the accident and the casual attempt, and says why. Closing the rest
needs the seat's identity kept from the sub-agent, which this guard does not do.

The payload keys the hook reads (`agent_id`, `tool_name`, `tool_input.command`) come from Claude
Code's documentation; no real payload has been recorded. A payload the hook cannot read, or one
over the size limit, is allowed, because refusing it would block the main session's every call.
