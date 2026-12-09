# Plan 00001: the package layout (Task 1.2)

Where each teamchat tree of fedora-desktop lands in this repository, and which packages are public
API. Read at fedora-desktop `F44` commit `a588f2e9e3df5291ad8ced8582810d22b4c08515`; the import
(Task 2.1) re-reads it at the commit it takes.

## The rule

- **Public**: the packages in fedora-desktop's `teamchatAPI` list (`src-go/qa/rules/table.go`,
  its Plan 00270 Task 1.3), the only teamchat packages another group (ccy above all) may import.
  There are 24, `tripwire` among them. Each lands at the module root under its path below
  `internal/teamchat/`, so `internal/teamchat/proto` becomes
  `github.com/LongTermSupport/lts-agentic-teamchat/proto`. Each one's package doc already says it
  is teamchat's published API (checked at the commit above), and that comment arrives with the
  import.
- **Internal**: every other teamchat package lands under `internal/`, at its path below
  `internal/teamchat/`.
- **Commands**: `src-go/cmd/<name>` lands at `cmd/<name>`.
- **Plugin**: `files/opt/claude-yolo/optional/teamchat/` (the member kit's tree in the ccy image)
  lands at `plugin/`, its inner layout kept, so the plugin root is `plugin/plugin/teamchat/`, and
  `plugin/` is the kit `internal/member/kit` assembles, the binary aside (its test
  `TestTheImageKitFilesAreTheKitAssembledForTheImage` holds the two equal).
- **Stays in fedora-desktop**: `src-go/internal/teamchat/installplay` (it tests fedora-desktop's
  play; Non-Goals).
- A package's non-Go files (`testdata/` and the like) move with it.

## Commands

| Source (fedora-desktop)       | Destination (this repository) | Kind    |
| ----------------------------- | ----------------------------- | ------- |
| `src-go/cmd/teamchat`         | `cmd/teamchat/`               | command |
| `src-go/cmd/teamchat-admin`   | `cmd/teamchat-admin/`         | command |
| `src-go/cmd/teamchat-loadgen` | `cmd/teamchat-loadgen/`       | command |

`cmd/teamchat-loadgen` is in fedora-desktop's teamchat group (`table.go`) though the plan's
overview names only the first two: it is the load generator over `internal/loadgen`, and it moves
with it. It is not a release binary (Task 4.2 builds `teamchat` and `teamchat-admin`).

## Plugin and skills

| Source (fedora-desktop)                                                               | Destination                                          |
| ------------------------------------------------------------------------------------- | ---------------------------------------------------- |
| `files/opt/claude-yolo/optional/teamchat/plugin/teamchat/.claude-plugin/plugin.json`  | `plugin/plugin/teamchat/.claude-plugin/plugin.json`  |
| `files/opt/claude-yolo/optional/teamchat/plugin/teamchat/hooks/hooks.json`            | `plugin/plugin/teamchat/hooks/hooks.json`            |
| `files/opt/claude-yolo/optional/teamchat/plugin/teamchat/skills/coordinator/SKILL.md` | `plugin/plugin/teamchat/skills/coordinator/SKILL.md` |
| `files/opt/claude-yolo/optional/teamchat/plugin/teamchat/skills/teamchat/SKILL.md`    | `plugin/plugin/teamchat/skills/teamchat/SKILL.md`    |
| `files/opt/claude-yolo/optional/teamchat/settings.json`                               | `plugin/settings.json`                               |

`settings.json` is the member kit's status-line setting and names the ccy image's install path of
the `teamchat` binary; whether it stays with the plugin here or moves to the ccy repository's
image is for the reviewer. Task 1.3 allows the markdown under `plugin/plugin/teamchat/`.

## Packages

| Source (fedora-desktop)                          | Destination                       | Visibility           |
| ------------------------------------------------ | --------------------------------- | -------------------- |
| `src-go/internal/teamchat/declare`               | `declare/`                        | public               |
| `src-go/internal/teamchat/declare/hostvars`      | `declare/hostvars/`               | public               |
| `src-go/internal/teamchat/duty`                  | `duty/`                           | public               |
| `src-go/internal/teamchat/element`               | `element/`                        | public               |
| `src-go/internal/teamchat/host/lxc/guestfacts`   | `host/lxc/guestfacts/`            | public               |
| `src-go/internal/teamchat/host/lxc/lxcset`       | `host/lxc/lxcset/`                | public               |
| `src-go/internal/teamchat/host/lxc/lxcstate`     | `host/lxc/lxcstate/`              | public               |
| `src-go/internal/teamchat/matrix`                | `matrix/`                         | public               |
| `src-go/internal/teamchat/member/cli`            | `member/cli/`                     | public               |
| `src-go/internal/teamchat/member/client`         | `member/client/`                  | public               |
| `src-go/internal/teamchat/member/placeissued`    | `member/placeissued/`             | public               |
| `src-go/internal/teamchat/member/state`          | `member/state/`                   | public               |
| `src-go/internal/teamchat/paths`                 | `paths/`                          | public               |
| `src-go/internal/teamchat/pinnote`               | `pinnote/`                        | public               |
| `src-go/internal/teamchat/proto`                 | `proto/`                          | public               |
| `src-go/internal/teamchat/seat`                  | `seat/`                           | public               |
| `src-go/internal/teamchat/seatchoice`            | `seatchoice/`                     | public               |
| `src-go/internal/teamchat/state`                 | `state/`                          | public               |
| `src-go/internal/teamchat/staterefusal`          | `staterefusal/`                   | public               |
| `src-go/internal/teamchat/status`                | `status/`                         | public               |
| `src-go/internal/teamchat/sweep`                 | `sweep/`                          | public               |
| `src-go/internal/teamchat/transcript`            | `transcript/`                     | public               |
| `src-go/internal/teamchat/tripwire`              | `tripwire/`                       | public               |
| `src-go/internal/teamchat/unitfiles`             | `unitfiles/`                      | public               |
| `src-go/internal/teamchat/admin`                 | `internal/admin/`                 | internal             |
| `src-go/internal/teamchat/admin/wire`            | `internal/admin/wire/`            | internal             |
| `src-go/internal/teamchat/apply`                 | `internal/apply/`                 | internal             |
| `src-go/internal/teamchat/backup`                | `internal/backup/`                | internal             |
| `src-go/internal/teamchat/carry`                 | `internal/carry/`                 | internal             |
| `src-go/internal/teamchat/colour`                | `internal/colour/`                | internal             |
| `src-go/internal/teamchat/ctl`                   | `internal/ctl/`                   | internal             |
| `src-go/internal/teamchat/failpoint`             | `internal/failpoint/`             | internal             |
| `src-go/internal/teamchat/health`                | `internal/health/`                | internal             |
| `src-go/internal/teamchat/health/view`           | `internal/health/view/`           | internal             |
| `src-go/internal/teamchat/host`                  | `internal/host/`                  | internal             |
| `src-go/internal/teamchat/host/lxc`              | `internal/host/lxc/`              | internal             |
| `src-go/internal/teamchat/host/lxc/guestbus`     | `internal/host/lxc/guestbus/`     | internal             |
| `src-go/internal/teamchat/host/lxc/guestroot`    | `internal/host/lxc/guestroot/`    | internal             |
| `src-go/internal/teamchat/host/lxc/lxccmd`       | `internal/host/lxc/lxccmd/`       | internal             |
| `src-go/internal/teamchat/host/lxc/seatsoak`     | `internal/host/lxc/seatsoak/`     | internal             |
| `src-go/internal/teamchat/host/lxc/unit`         | `internal/host/lxc/unit/`         | internal             |
| `src-go/internal/teamchat/hostnet`               | `internal/hostnet/`               | internal             |
| `src-go/internal/teamchat/loadgen`               | `internal/loadgen/`               | internal             |
| `src-go/internal/teamchat/matrix/fakehs`         | `internal/matrix/fakehs/`         | internal             |
| `src-go/internal/teamchat/matrix/tuwunelhs`      | `internal/matrix/tuwunelhs/`      | internal             |
| `src-go/internal/teamchat/member/agent`          | `internal/member/agent/`          | internal             |
| `src-go/internal/teamchat/member/bundle`         | `internal/member/bundle/`         | internal             |
| `src-go/internal/teamchat/member/deliver`        | `internal/member/deliver/`        | internal             |
| `src-go/internal/teamchat/member/ends`           | `internal/member/ends/`           | internal             |
| `src-go/internal/teamchat/member/engine`         | `internal/member/engine/`         | internal             |
| `src-go/internal/teamchat/member/exits`          | `internal/member/exits/`          | internal             |
| `src-go/internal/teamchat/member/fakeinbox`      | `internal/member/fakeinbox/`      | internal             |
| `src-go/internal/teamchat/member/faketranscript` | `internal/member/faketranscript/` | internal             |
| `src-go/internal/teamchat/member/forge`          | `internal/member/forge/`          | internal             |
| `src-go/internal/teamchat/member/guest`          | `internal/member/guest/`          | internal             |
| `src-go/internal/teamchat/member/homefs`         | `internal/member/homefs/`         | internal             |
| `src-go/internal/teamchat/member/hook`           | `internal/member/hook/`           | internal             |
| `src-go/internal/teamchat/member/hooktext`       | `internal/member/hooktext/`       | internal             |
| `src-go/internal/teamchat/member/inbox`          | `internal/member/inbox/`          | internal             |
| `src-go/internal/teamchat/member/keeper`         | `internal/member/keeper/`         | internal             |
| `src-go/internal/teamchat/member/kit`            | `internal/member/kit/`            | internal             |
| `src-go/internal/teamchat/member/link`           | `internal/member/link/`           | internal             |
| `src-go/internal/teamchat/member/lock`           | `internal/member/lock/`           | internal             |
| `src-go/internal/teamchat/member/proof`          | `internal/member/proof/`          | internal             |
| `src-go/internal/teamchat/member/records`        | `internal/member/records/`        | internal             |
| `src-go/internal/teamchat/member/statusline`     | `internal/member/statusline/`     | internal             |
| `src-go/internal/teamchat/member/team`           | `internal/member/team/`           | internal             |
| `src-go/internal/teamchat/member/teamsync`       | `internal/member/teamsync/`       | internal             |
| `src-go/internal/teamchat/member/tlsverb`        | `internal/member/tlsverb/`        | internal             |
| `src-go/internal/teamchat/member/whoami`         | `internal/member/whoami/`         | internal             |
| `src-go/internal/teamchat/member/wire`           | `internal/member/wire/`           | internal             |
| `src-go/internal/teamchat/member/wiring`         | `internal/member/wiring/`         | internal             |
| `src-go/internal/teamchat/migrate/v1`            | `internal/migrate/v1/`            | internal (v1, below) |
| `src-go/internal/teamchat/notice`                | `internal/notice/`                | internal             |
| `src-go/internal/teamchat/pki`                   | `internal/pki/`                   | internal             |
| `src-go/internal/teamchat/reissue`               | `internal/reissue/`               | internal             |
| `src-go/internal/teamchat/restore`               | `internal/restore/`               | internal             |
| `src-go/internal/teamchat/restore/drill`         | `internal/restore/drill/`         | internal             |
| `src-go/internal/teamchat/richtext`              | `internal/richtext/`              | internal             |
| `src-go/internal/teamchat/rooms`                 | `internal/rooms/`                 | internal             |
| `src-go/internal/teamchat/teamlock`              | `internal/teamlock/`              | internal             |
| `src-go/internal/teamchat/testfiles`             | `internal/testfiles/`             | internal             |
| `src-go/internal/teamchat/tlsterm`               | `internal/tlsterm/`               | internal             |
| `src-go/internal/teamchat/traffic`               | `internal/traffic/`               | internal             |
| `src-go/internal/teamchat/units`                 | `internal/units/`                 | internal             |
| `src-go/internal/teamchat/v1names`               | `internal/v1names/`               | internal (v1, below) |
| `src-go/internal/teamchat/installplay`           | stays in fedora-desktop           | —                    |

### The two v1 packages

`migrate/v1` (imported by `admin` and `admin/wire`) and `v1names` (imported by `backup`, `host`,
`restore` and `unitfiles`) carry v1 names. Moving packages import them, so a plain lift and shift
cannot leave them behind, but the Non-Goals and Task 2.1's v1 refusal keep every v1 name out of
this repository. Either fedora-desktop's Plan 00282 removes them and their importers' use of them
before the import's source commit, or the owner lets them arrive and be removed here. Until one
of the two is decided, Task 2.1 refuses the tree.

## Imports out of the teamchat trees

Every package the moving trees import from outside the teamchat group, at the commit above
(`git grep` of the module's import path over `src-go/internal/teamchat/**`, `src-go/cmd/teamchat`,
`src-go/cmd/teamchat-admin` and `src-go/cmd/teamchat-loadgen`). Each is in fedora-desktop's kit
group and comes from lts-agentic-go-kit; none is in fedora-desktop's stays or ccy group.

| fedora-desktop package | Group | Imported by (below `src-go/internal/teamchat/` unless a command)                                                                                                                                                                                                                                |
| ---------------------- | ----- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `internal/clock`       | kit   | 39 packages: admin, admin/wire, carry, ctl, element, health, host, host/lxc and three below it, loadgen, matrix and both below it, nineteen under member, pki, seat, teamlock, tlsterm, units; and `cmd/teamchat-loadgen`                                                                       |
| `internal/duration`    | kit   | loadgen, matrix, matrix/fakehs                                                                                                                                                                                                                                                                  |
| `internal/execx`       | kit   | admin, admin/wire, failpoint, host/lxc/lxccmd, host/lxc/seatsoak, hostnet, matrix/tuwunelhs, member/cli, member/forge, member/guest, member/keeper, member/kit, member/link, member/statusline, member/wiring, reissue, restore, seat, units                                                    |
| `internal/fifotest`    | kit   | matrix/tuwunelhs, testfiles                                                                                                                                                                                                                                                                     |
| `internal/fsx`         | kit   | loadgen, matrix/tuwunelhs, member/guest, member/keeper, member/kit, member/statusline, member/whoami, testfiles                                                                                                                                                                                 |
| `internal/leakcheck`   | kit   | health, host, host/lxc, host/lxc/guestroot, matrix, matrix/fakehs, member/client, member/engine, member/forge, member/hook, member/inbox, member/keeper, member/link, member/proof, member/teamsync, member/wiring, tlsterm, units                                                              |
| `internal/procend`     | kit   | member/wiring                                                                                                                                                                                                                                                                                   |
| `internal/reexec`      | kit   | host/lxc/guestroot, member/guest, member/homefs, member/keeper, member/kit, member/link, member/lock                                                                                                                                                                                            |
| `internal/stdinread`   | kit   | admin, element, member/cli, member/client, member/guest, member/hook, member/placeissued, member/statusline                                                                                                                                                                                     |
| `internal/sudo`        | kit   | host/lxc/seatsoak                                                                                                                                                                                                                                                                               |
| `internal/systemd`     | kit   | admin, backup, carry, health, host, restore, status                                                                                                                                                                                                                                             |
| `internal/term`        | kit   | `cmd/teamchat`, `cmd/teamchat-admin`, `cmd/teamchat-loadgen`, admin, host, loadgen, matrix, member/cli, member/client, member/exits, member/guest, member/hook, member/keeper, member/link, member/placeissued, member/records, member/statusline, member/tlsverb, member/whoami, member/wiring |
| `internal/testchild`   | kit   | member/kit, member/wiring                                                                                                                                                                                                                                                                       |
| `internal/testconn`    | kit   | host, host/lxc/guestbus, host/lxc/guestroot, member/client, member/fakeinbox, member/hook, member/inbox, member/keeper, member/kit, member/link, member/wire, tlsterm, units                                                                                                                    |
| `internal/ui`          | kit   | admin, member/cli                                                                                                                                                                                                                                                                               |
| `internal/unitsandbox` | kit   | unitfiles                                                                                                                                                                                                                                                                                       |

The plan's Dependencies list names eight kit packages; the trees use sixteen. The other eight
(`fifotest`, `leakcheck`, `procend`, `reexec`, `sudo`, `testchild`, `testconn`, `unitsandbox`) must
be in kit's `v0.1.0` too, which Task 1.1 checks.

## Imports into the teamchat trees from fedora-desktop

For the record, fedora-desktop's repository-boundary ratchet (`repoBoundaryEdges` in the same
file) holds the edges from its own packages into internal teamchat packages, each cut by a Plan
00270 task before the split: `checkoutguards` to `host/lxc/unit` and `v1names`, `helpcheck` to
`admin` and `loadgen`, and `installplay` (which stays) to `host`, `host/lxc` and `member/kit`.
None of them changes the layout: those packages are internal here.

### Facades the consumer's tests read through (fedora-desktop Plan 00270 Task 3.1)

Five tests that stay in fedora-desktop judge it against what the program writes, and need a few
symbols that live in internal packages. Each is exported by a thin public package whose names are
the internal package's own (a type alias, a constant, or a function that calls it), so the consumer
holds one definition and no copy. The tests read fedora-desktop's own plays and documents, so they
cannot move here.

| Public package     | Exports                                                      | Reads from                                   |
| ------------------ | ------------------------------------------------------------ | -------------------------------------------- |
| `member/kitparts`  | `Parts`, `Dirs`                                              | `internal/member/kit`                        |
| `host/lxc/lxcline` | `Line`, `Kind`, `Changed`, `Skipped`, `Deferred`, `WhyReach` | `internal/host/lxc`                          |
| `host/dropins`     | `Pin`, `Render`                                              | `internal/host`                              |
| `host/lxc/lxcunit` | `Session`, `Render`, `SeatDoc`                               | `internal/host/lxc/unit`, `internal/v1names` |
| `unitfiles`        | `InaccessiblePaths`                                          | `internal/v1names`                           |
