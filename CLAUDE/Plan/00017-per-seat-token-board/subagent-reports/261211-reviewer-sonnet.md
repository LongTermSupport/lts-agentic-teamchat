# Review of ci/plan-17-phase1 (tip 7b2d8fe), Plan 00017 Phase 1

Run in a throwaway worktree: the targeted qa/rules tests (TokenBoard, CredentialStore, CredentialVariable, AllIsValid, start-path scope) pass. I did not run vet, gocognit or unparam. Judged by reading.

## High

None found. There is no suppression directive, no invented token name, no install-specific name and no discarded error. The tests were written first according to the journal. The sweep claim is plausible: internal/tokenboard holds only leakcheck.

## Medium

1. **Task 1.3 is ticked but its first clause is not built.**
   - The plan's text is "a field or string conversion that takes a raw ccy output". The analyzer expresses only the raw-read calls and the environment and path cases.
   - The journal does say the field copy is not expressible and is carried by Task 3.3. The plan's own rule is "If a part cannot be expressed as a detector, the plan says so here". The task body in PLAN.md was not amended, so the tick over-claims.
   - Either amend Task 1.3 to say so, or leave the tick for the amended task.
   - Related: the "seam exempt file" is also unwritten. That is fine for Phase 1, but it needs a Phase 2 task line so it is not lost.
2. **A named constant passed to os.Getenv is a false positive with the wrong message.**
   - `stringConstant` rejects every bare `*ast.Ident`.
   - So `const name = "HOME_DIR"; os.Getenv(name)` is reported as "not a constant". It is also wrongly accepted as a harmless case if the rule is ever relaxed.
   - Neither the fixtures nor the unit tests cover this. The Ident exclusion is only needed for the "report where declared" walk, not for the Getenv argument.
   - Fix: resolve `tv.Value` for the Getenv argument without the Ident exclusion, and add a good and a bad fixture for it.
3. **The raw-read and environment denylist has gaps, and a table typo would pass.**
   - Missing:
     - `os.ExpandEnv` and `os.Expand`, which read the environment by a string, and `syscall.Getenv` and `syscall.Environ`.
     - `exec.Cmd.Run`/`Start` with `Stdout` set, and `StderrPipe`.
     - `io.Copy`, `bufio` reads and `os.Stdin`.
     - `(*os.File).Read`, and `fs.ReadFile` and `fs.ReadDir`.
   - Fixtures prove only Output, ReadFile, Open and io.ReadAll. The following rawReads rows and constants have no fixture: OpenFile, ReadDir, ioutil.\*, CombinedOutput, StdoutPipe, `.env.x` and `id_ed25519` as constants. A wrong pkg path in one of those rows would stay green.
   - Add one fixture line per row, or a test that iterates `rawReads` against the type-checked packages. That would also satisfy the "a guard that names a package path proves it exists" rule for the "os", "io", "io/ioutil" and "os/exec" rows.
4. **The `leakcheck.secretPath` pattern has false negatives.**
   - Missed: `.env.production.local`. The pattern allows only one `.suffix` followed by a terminator. The analyzer's `.env.` prefix does catch it, so the two checks disagree.
   - Missed: the bare `.claude` directory. The analyzer lists it; leakcheck lists only `.claude.json`.
   - Missed: `secret.json` and the singular `secret.*` names, which the analyzer lists.
   - Missed: `.npmrc`, `.pgpass`, `.git-credentials`, `.docker/config.json`, `.config/gh/hosts.yml`, `*.pem`.
   - Reconcile the two lists into one shared source, or have a test assert that every analyzer segment is also refused by `Leak`.
5. **opaqueToken has a false-positive and a false-negative class.**
   - A 40-hex git sha or 64-hex digest has letters and digits, so it is refused as a token. That is likely to appear in any board text that mentions a commit or build.
   - A token of 32 or more letters with no digit passes (the test table asserts this on purpose).
   - A token with `-` or `+` or `/` splits into runs shorter than 32 and passes. Base64url bodies often contain `-`.
   - Decide and document the accepted limits. At minimum add a sha near-miss case to the tests, whichever way it is decided.

## Low

- `credentialWords` contains `AUTH`, which matches `GIT_AUTHOR_NAME` and `AUTHORITY`. It lacks `PASSPHRASE`, `ACCESS_KEY` and `COOKIE`.
- `TestLeakPassesLabelsAndNearMisses` has no case for "token=" with a short or non-credential value, "Bearer abc" prose, or `.env` inside a word such as `dev.env.example` (the delimiter makes that pass; add the case to pin it).
- The journal quotes a peer message id (`$pcQ...`). It is not an install name, but check that the denylist and the public-safety policy treat chat event ids as acceptable.
- The scope-test fix for `keptholds.go` is unrelated to Plan 17. It is justified in the journal as a finding on main, and it is correct: the file's failures are surfaced as holds. Ideally it would be a separate commit or branch so it does not ride on this plan.
- The `Raw()` fixture in `bad.go` names `exec.Command("ccy")`. That is a public sibling, so it is fine.
