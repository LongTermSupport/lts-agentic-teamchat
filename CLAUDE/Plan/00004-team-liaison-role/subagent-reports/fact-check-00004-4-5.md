# Fact check: plan 00004 Task 4.5 edit

4 claims: 4 verified, 0 refuted, 0 unverifiable.

| # | Claim | Verdict | Evidence |
|---|-------|---------|----------|
| 1 | A table test of the guard exists in internal/member/toolguard (guard_test.go) | VERIFIED | internal/member/toolguard/guard_test.go:18 `TestDecide` builds a `cases` struct table and loops `for _, c := range cases` (line 56); line 72 `TestDecideRefusesWhatItCannotJudge` is a second table. |
| 2 | TestHookTeamSaysWhetherALiaisonIsActive exists in internal/member/engine/hookview_test.go | VERIFIED | internal/member/engine/hookview_test.go:288 `func TestHookTeamSaysWhetherALiaisonIsActive`. Only one match in internal/. |
| 3 | No non-test Go code mounts a code checkout into a seat; no test exists for one | VERIFIED | `grep -rniE "mount\|bind=\|device add\|ro,bind"` over non-test .go files finds only comments and the prose string in element/element.go:43, plus the guestroot code (read.go:68, :224) that refuses reads and writes crossing a mount. None of it mounts anything. Test files: mount appears only in guestroot tests (`TestWriterRefusesABindMount`, write_test.go:180, which checks that a write refuses a bind mount below the guest root) and in comments. None mounts or tests mounting a checkout into a seat. "Checkout" in internal/host/lxc and internal/host is a record key or path label. |
| 4 | The only tagged (//go:build) real-host test related to LXC is the seat soak in internal/host/lxc/seatsoak, which is not a mount test | VERIFIED | Tag census: busfailpoints (16 files incl. the negated form), tuwunel (14), teamchatrelease (1), lxchost (1). The only `lxchost` file is internal/host/lxc/seatsoak/host_lxchost_test.go:1. No other tagged file mentions lxc. Its package (seatsoak.go) renders a unit, starts a tmux session and clones a repo, which is not a mount test. |

## REFUTED claims

None.
