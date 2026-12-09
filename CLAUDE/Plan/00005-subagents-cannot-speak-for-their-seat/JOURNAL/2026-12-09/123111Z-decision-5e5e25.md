## 12:31 · decision · — — The pre-tool-use hook is built; an unreadable payload is allowed

Task 1.5 is built: `teamchat hook pre-tool-use` (internal/member/hook/pretooluse.go) reads agent_id, tool_name and tool_input.command, calls subagent.Decide and prints Claude Code's deny answer (hookSpecificOutput, permissionDecision deny) for a sub-agent's refused call, else {}. kit.Hooks gains PreToolUse with matcher Bash|Agent|Task; the shipped hooks.json carries it; cli.HookEvents and the usage text name it. The hook never dials the link.

Decision: a payload the hook cannot read (not UTF-8, not one object, a repeated agent_id) is allowed with {}. It names no sub-agent, and refusing it would block every call of the main session. A call with no agent_id is the main session's and is not read further.

Not yet done: Phase 2's indirection forms, the coordinator text, the docs, the independent review.
