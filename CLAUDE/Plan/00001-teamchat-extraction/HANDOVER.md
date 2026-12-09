# Plan 00001: the handover from fedora-desktop (Task 2.4)

The code in this repository was imported, with no history, from fedora-desktop
(<https://github.com/LongTermSupport/fedora-desktop>) at commit:

`9dd09a206503024bbf543a765d1a5b8c026106fd`

That commit is on fedora-desktop's protected branch `F44`. The import commit names it in its
message. Every file's history before the import is read there, at that commit, by its source path
in the tables below.

## Reading a file's history

In a clone of fedora-desktop (`git clone https://github.com/LongTermSupport/fedora-desktop.git`),
take the file's source path from the tables below and run:

```bash
git log --follow 9dd09a206503024bbf543a765d1a5b8c026106fd -- <source path>
git blame 9dd09a206503024bbf543a765d1a5b8c026106fd -- <source path>
```

For example, this repository's `proto/bounce.go` and `cmd/teamchat/main.go`:

```bash
git log --follow 9dd09a206503024bbf543a765d1a5b8c026106fd -- src-go/internal/teamchat/proto/bounce.go
git blame 9dd09a206503024bbf543a765d1a5b8c026106fd -- src-go/cmd/teamchat/main.go
```

A path below a package directory keeps its name and place within the package: `<dest>/<file>`
came from `<source>/<file>`.

## Commands and packages

Each command and package directory with its `testdata/` (a nested package is a row of its own). The 24 public
packages sit at the module root, the rest under `internal/` ([LAYOUT.md](LAYOUT.md)).

| Source (fedora-desktop) | This repository |
| ----------------------- | --------------- |
| `src-go/internal/teamchat/admin` | `internal/admin` |
| `src-go/internal/teamchat/admin/wire` | `internal/admin/wire` |
| `src-go/internal/teamchat/apply` | `internal/apply` |
| `src-go/internal/teamchat/backup` | `internal/backup` |
| `src-go/internal/teamchat/carry` | `internal/carry` |
| `src-go/internal/teamchat/colour` | `internal/colour` |
| `src-go/internal/teamchat/ctl` | `internal/ctl` |
| `src-go/internal/teamchat/declare` | `declare` |
| `src-go/internal/teamchat/declare/hostvars` | `declare/hostvars` |
| `src-go/internal/teamchat/duty` | `duty` |
| `src-go/internal/teamchat/element` | `element` |
| `src-go/internal/teamchat/failpoint` | `internal/failpoint` |
| `src-go/internal/teamchat/health` | `internal/health` |
| `src-go/internal/teamchat/health/view` | `internal/health/view` |
| `src-go/internal/teamchat/host` | `internal/host` |
| `src-go/internal/teamchat/host/lxc` | `internal/host/lxc` |
| `src-go/internal/teamchat/host/lxc/guestbus` | `internal/host/lxc/guestbus` |
| `src-go/internal/teamchat/host/lxc/guestfacts` | `host/lxc/guestfacts` |
| `src-go/internal/teamchat/host/lxc/guestroot` | `internal/host/lxc/guestroot` |
| `src-go/internal/teamchat/host/lxc/lxccmd` | `internal/host/lxc/lxccmd` |
| `src-go/internal/teamchat/host/lxc/lxcset` | `host/lxc/lxcset` |
| `src-go/internal/teamchat/host/lxc/lxcstate` | `host/lxc/lxcstate` |
| `src-go/internal/teamchat/host/lxc/seatsoak` | `internal/host/lxc/seatsoak` |
| `src-go/internal/teamchat/host/lxc/unit` | `internal/host/lxc/unit` |
| `src-go/internal/teamchat/hostnet` | `internal/hostnet` |
| `src-go/internal/teamchat/loadgen` | `internal/loadgen` |
| `src-go/internal/teamchat/matrix` | `matrix` |
| `src-go/internal/teamchat/matrix/fakehs` | `internal/matrix/fakehs` |
| `src-go/internal/teamchat/matrix/tuwunelhs` | `internal/matrix/tuwunelhs` |
| `src-go/internal/teamchat/member/agent` | `internal/member/agent` |
| `src-go/internal/teamchat/member/bundle` | `internal/member/bundle` |
| `src-go/internal/teamchat/member/cli` | `member/cli` |
| `src-go/internal/teamchat/member/client` | `member/client` |
| `src-go/internal/teamchat/member/deliver` | `internal/member/deliver` |
| `src-go/internal/teamchat/member/ends` | `internal/member/ends` |
| `src-go/internal/teamchat/member/engine` | `internal/member/engine` |
| `src-go/internal/teamchat/member/exits` | `internal/member/exits` |
| `src-go/internal/teamchat/member/fakeinbox` | `internal/member/fakeinbox` |
| `src-go/internal/teamchat/member/faketranscript` | `internal/member/faketranscript` |
| `src-go/internal/teamchat/member/forge` | `internal/member/forge` |
| `src-go/internal/teamchat/member/guest` | `internal/member/guest` |
| `src-go/internal/teamchat/member/homefs` | `internal/member/homefs` |
| `src-go/internal/teamchat/member/hook` | `internal/member/hook` |
| `src-go/internal/teamchat/member/hooktext` | `internal/member/hooktext` |
| `src-go/internal/teamchat/member/inbox` | `internal/member/inbox` |
| `src-go/internal/teamchat/member/keeper` | `internal/member/keeper` |
| `src-go/internal/teamchat/member/kit` | `internal/member/kit` |
| `src-go/internal/teamchat/member/link` | `internal/member/link` |
| `src-go/internal/teamchat/member/lock` | `internal/member/lock` |
| `src-go/internal/teamchat/member/placeissued` | `member/placeissued` |
| `src-go/internal/teamchat/member/proof` | `internal/member/proof` |
| `src-go/internal/teamchat/member/records` | `internal/member/records` |
| `src-go/internal/teamchat/member/state` | `member/state` |
| `src-go/internal/teamchat/member/statusline` | `internal/member/statusline` |
| `src-go/internal/teamchat/member/team` | `internal/member/team` |
| `src-go/internal/teamchat/member/teamsync` | `internal/member/teamsync` |
| `src-go/internal/teamchat/member/tlsverb` | `internal/member/tlsverb` |
| `src-go/internal/teamchat/member/whoami` | `internal/member/whoami` |
| `src-go/internal/teamchat/member/wire` | `internal/member/wire` |
| `src-go/internal/teamchat/member/wiring` | `internal/member/wiring` |
| `src-go/internal/teamchat/member/work` | `internal/member/work` |
| `src-go/internal/teamchat/migrate/v1` | `internal/migrate/v1` |
| `src-go/internal/teamchat/notice` | `internal/notice` |
| `src-go/internal/teamchat/paths` | `paths` |
| `src-go/internal/teamchat/pinnote` | `pinnote` |
| `src-go/internal/teamchat/pki` | `internal/pki` |
| `src-go/internal/teamchat/proto` | `proto` |
| `src-go/internal/teamchat/reissue` | `internal/reissue` |
| `src-go/internal/teamchat/restore` | `internal/restore` |
| `src-go/internal/teamchat/restore/drill` | `internal/restore/drill` |
| `src-go/internal/teamchat/richtext` | `internal/richtext` |
| `src-go/internal/teamchat/rooms` | `internal/rooms` |
| `src-go/internal/teamchat/seat` | `seat` |
| `src-go/internal/teamchat/seatchoice` | `seatchoice` |
| `src-go/internal/teamchat/state` | `state` |
| `src-go/internal/teamchat/staterefusal` | `staterefusal` |
| `src-go/internal/teamchat/status` | `status` |
| `src-go/internal/teamchat/sweep` | `sweep` |
| `src-go/internal/teamchat/teamlock` | `internal/teamlock` |
| `src-go/internal/teamchat/testfiles` | `internal/testfiles` |
| `src-go/internal/teamchat/tlsterm` | `internal/tlsterm` |
| `src-go/internal/teamchat/traffic` | `internal/traffic` |
| `src-go/internal/teamchat/transcript` | `transcript` |
| `src-go/internal/teamchat/tripwire` | `tripwire` |
| `src-go/internal/teamchat/unitfiles` | `unitfiles` |
| `src-go/internal/teamchat/units` | `internal/units` |
| `src-go/internal/teamchat/v1names` | `internal/v1names` |
| `src-go/cmd/teamchat` | `cmd/teamchat` |
| `src-go/cmd/teamchat-admin` | `cmd/teamchat-admin` |
| `src-go/cmd/teamchat-loadgen` | `cmd/teamchat-loadgen` |

## Plugin

| Source (fedora-desktop)                     | This repository |
| ------------------------------------------- | --------------- |
| `files/opt/claude-yolo/optional/teamchat/`  | `plugin/`       |

## Not imported

- `src-go/internal/teamchat/installplay`: it tests fedora-desktop's Ansible play and stays there.
- The shared packages the bus imports are not here: they are in lts-agentic-go-kit
  (<https://github.com/LongTermSupport/lts-agentic-go-kit>), required in `go.mod` (`v0.1.0` at the import).
  Their history is read in fedora-desktop the same way, under `src-go/internal/`.

## Changed after the import

The import commit is the tree as it stood at the source commit. The commits after it on this
repository's `main` (Tasks 2.2 and 2.3) rewrote import paths and the test paths that named
fedora-desktop's layout; `git log` here shows each.
