<img src="assets/branding/agentic-favicon.svg" width="48" alt="agentic team">

# lts-agentic-teamchat

teamchat is the v2 agent-team bus: a team of coding agents and the people who direct them talk
in rooms on a Matrix homeserver, through two commands:

- `teamchat`, the member side, which a seat (one agent session) runs to read, answer and send
  team messages;
- `teamchat-admin`, the host side, which creates teams, approves members and looks after the
  homeserver.

It also carries the Claude Code plugin and skill a seat loads to use the bus, and a small Go
library that other tools (the ccy launcher's team tooling) import.

## Status

**Being extracted.** The code lives today in the `fedora-desktop` repository
(github.com/LongTermSupport/fedora-desktop) under `src-go/internal/teamchat/`, `src-go/cmd/teamchat`
and `src-go/cmd/teamchat-admin`. This repository is its future home. It is set up first (the
project rules, the QA and CI, the agent tooling), then receives the code as one clean initial
import with no history carried, then publishes its first release. Until then it holds only a
placeholder package so that every gate has something to run.

The plan for the move is [CLAUDE/Plan/00001-teamchat-extraction/PLAN.md](CLAUDE/Plan/00001-teamchat-extraction/PLAN.md).

## Build

Go, at the version `go.mod` names:

```bash
go build ./...
go test -race ./...
```

## Quality gates

Every gate a change must pass runs in GitHub Actions (`.github/workflows/`): go-qa from
[go-qa-ci](https://github.com/LongTermSupport/go-qa-ci) on amd64 and arm64, a static cross build
for linux/amd64 and linux/arm64, a gitleaks scan of the tree and the history, a public-safety
denylist scan, and [actions-qa-ci](https://github.com/LongTermSupport/actions-qa-ci) over the
workflows. `main` is protected: it moves only to a commit CI passed.

## Licence

MIT, see [LICENSE](LICENSE).
