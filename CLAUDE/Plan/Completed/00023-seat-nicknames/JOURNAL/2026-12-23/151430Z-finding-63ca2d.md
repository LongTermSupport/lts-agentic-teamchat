## 15:14 · finding · T2.3 — Task 2.3 passed on a real Tuwunel 1.9.4

Task 2.3 run on 2026-12-23 against a real Tuwunel 1.9.4 (aarch64, binary sha256 checked against the repo's pin) through FAKEHS_TUWUNEL_BIN:
`go test -tags tuwunel ./internal/apply/ -run TestTuwunelAdminSetsADisplayName -count=1 -v`
ran `TestTuwunelAdminSetsADisplayNameWhileUsersMayNot`: PASS (4.35 s). The admin API's display name write reads back on the pinned homeserver, and a rename does. Task 2.3 is ticked.
