# Re-review of ci/plan-17-phase1 (tip a1f6130), Plan 00017 Phase 1, round 2

Read-only, in a throwaway worktree. Ran `go test ./internal/tokenboard/...` and, in qa, `go test ./rules -run "TokenBoard|Credential|TableRows"` and `go vet ./rules`: all pass, vet clean. I did not run golangci-lint or gocognit.

## Verdicts

- **M1 tick honesty: fixed.** Task 1.3 now says what is built, names the field copy as not expressible, and gives it to Task 3.3. The seam exemption is a line of Task 2.2. The analyzer doc says the same.
- **M2 named constants: fixed.** `stringConstant` no longer excludes identifiers. The Ident exclusion moved into `reportStore`, so a constant is still reported where it is declared. Fixtures cover both directions: bad `FromConst` reports the credential name, good `Named` passes `HOME_DIR` and `GIT_AUTHOR_NAME`.
- **M3 fixtures and denylist: fixed.**
  - `rows.go` has one want-line per rawReads and wholeEnvReads row. `TestTableRowsExist` type-checks every row, including namedEnvReads, against the real packages.
  - ExpandEnv, Expand, syscall, Cmd.Run, Start, StderrPipe, File.Read, io.Copy and fs.\* were added.
  - Remaining gaps are listed in the analyzer doc (readers handed in, Stdin). Accepted.
- **M4 shared list: fixed, with a gap.** `TestAnalyzerListsAreThisPackagesLists` parses the analyzer source, evaluates each element, and compares with `slices.Equal`. It fails on any difference, so it can fail. Not pinned: the `.env.` prefix, the `.pem` handling beyond the suffix list, the credentialWords list, and the two different segment splitters (see N2).
- **M5 opaque-token stance: fixed.** The package doc states the stance. The tests cover a sha (refused), letters only, digits only, and a dash-split run (all pass).

## New findings, ranked

1. **N1, medium, likely QA blocker (unverified).** `analyzerList` in `internal/tokenboard/leakcheck/pin_test.go` has a cognitive complexity of about 22 by my count. The count: 2 for the err checks, 1 for the decl loop, 2 for `if !ok`, 2 for the spec loop, 4 for the spec condition with `||`, 3 for `if !isLit`, 3 for the elts loop, 5 for the evalErr condition. The limit is `min-complexity: 20` in `.golangci.yml`, and tests are not excluded. Fix: split out an `elementStrings(t, src, fset, lit)` helper.
2. **N2, low-medium, false negatives in leakcheck's path split.** `secretPath` splits on `/ \ " ' = : , ; ( ) [ ] ~` and white space only. A segment wrapped in a backtick, `<`, `>`, `{`, `}`, `|`, `*`, `#`, `!` or `?` is not matched. Examples: a backticked env file name, "see `.claude`", "id_rsa!". The old regex had a similar limit, so this is not a regression. Board text is labels and numbers, and the allow-list is the real defence. Add backtick, angle brackets and braces to the cut set.
3. **N3, low, analyzer cut set.** `credentialStore` in `qa/rules` splits on `/` and `\` only. A constant such as `"cp .env /tmp"` or `"--file=.npmrc"` is not caught. The pin does not cover this difference from leakcheck's splitter. It is a small false-negative class in a lint, not a leak path.
4. **N4, low.** `credentialVariable` misses names with no listed word: `SSH_KEY`, `SESSION_KEY`, `AUTHKEY`, `DATABASE_URL`. It is a lint on constant names only.
5. **N5, informational.** No defects found in the other areas you listed. There is no suppression directive, no discarded error, no invented token name and no install-specific name. `matchRow` is simple, and unparam is plausible: `readRow` is used at every call site.
