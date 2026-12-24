# Task 3.1: the fixture check, designed before any code

This answers the five questions the independent reviewer set. No code is written until it is read.

## 1. What it refuses that the scan lets through

**The purpose, in one line:** it refuses a secret-shaped value that the scan cannot see because it
is never written whole in the source, and it refuses a secret-shaped literal before a push rather
than after.

**Where the scan runs, as it is:** in CI, by `.github/workflows/public-safety.yml` (its secret-scan
job, on every push, every pull request and the schedule), with the gitleaks release the QA tool
pins. No commit hook and no stage of the local gate runs it (the local gate's stages are fmt,
record, suppression, summary, docs, ci, ast-grep, golangci, analyzers, deadcode, vuln, mod, build,
test, coverage, cross-build and rules-tests), so a secret-shaped literal is first seen after the
push. The purpose line's "before a push" is true because the new check runs in the local gate.

The secret scan already flags an unlisted secret-shaped literal, but only in CI, and it cannot
see a value assembled at run time (a concatenation or a format of parts that are each harmless).
That assembled value is the failover test's workaround that Plan 00031 removes, and nothing finds
the next one.

## 2. Does the pass hold its own test for "secret-shaped"?

**No, by design: the check holds no pattern.** It has two halves, and neither decides.

- **The collector** reads the Go test files of the repository and, with the type checker, finds
  each outermost constant string expression (a literal, or a concatenation of constants that
  folds to one value). It writes a copy of each file in which that expression is replaced, in its
  own place, by the folded whole value as one literal, and nothing else in the file changes. It
  holds no pattern and no keyword. A concatenation is folded, so an assembled credential is seen
  whole, and the value keeps the line it was written on: `key := "AKIA" + "..."` becomes
  `key := "AKIA..."`, with the key name, the assignment and the header around it.
- **The decider** is the real secret scan: the gitleaks binary the gate installs, run with the
  configuration generated from the pinned list (`GitleaksConfig`), over the rewritten copies. A
  finding is a failure, and the message names the original position and the listed shape to use.

**Why the scan and the check see the same thing.** Gitleaks rules judge a value by the words around
it (a key name, an assignment, a header) and by entropy, not by a bare value. Because the copy
keeps every line as written and changes only the folded expressions, the keywords, the entropy and
the allowlists work on what the real scan would see if the value had been written whole. A bare
value is never handed over alone. One case proves it (section 5, case 3).

**If the rewrite proves not to be cheap,** Task 3.1 says so before building and brings B (shape
data with keywords and entropy, generated from the pinned gitleaks, in the QA tool's repository
first) to the coordinator.

**Why that is not a second list.** The only data the check owns is "which strings to look at", and
that is every constant string, not a shape. Everything that decides "looks like a secret" is
gitleaks and the pinned list.

**What it gives up, said plainly.** A value assembled from non-constant parts (read at run time
from a function) is not folded and not seen: the check reaches constants only, as the plan's R4
already states. If the reviewer finds the stage in section 3 decisive, the answer is B (shape
data generated from the pinned gitleaks, in the QA tool's repository first).

## 3. The stage where it runs

It is a test in `qa/rules`, so it runs in the gate's `rules-tests` stage, and in CI wherever that
stage runs (a change to `qa/` and the nightly and `main` runs: the full suite).

**Diff mode, found:** a Go-only pull request runs the gate's diff mode. `qa/go-qa.toml` declares the
`rules-tests` stage with no `when = "full"` and says it runs "in every mode", and the QA tool's
README lists only stages with `when = "full"` as never run in diff mode. So the check runs on a
Go-only change. This is read from the configuration and the tool's documentation, not yet seen:
Task 3.1 still starts with a failing case run in diff mode (a fixture secret added in a
package-only change, `go-qa run --changed`) to confirm it, and if the stage does not run, the plan
asks for the stage to run in diff mode or for B.

## 4. A missing or wrong gitleaks

The test fails, never skips. It resolves the binary the way the gate does and checks its version
against `tools.lock` of the go-qa-ci module at the version this repository pins, read from the
module directory the Go tool resolves (`go list -m -f {{.Dir}}`). This repository holds no
`tools.lock` of its own, so the gitleaks version has one source. The check fails by name when the
binary is missing, when its version differs from that lock, when the lock names no gitleaks, or
when the version cannot be read: a check that could not reach a verdict is a failure. A case
proves each: no binary on the path, a binary printing another version, a lock with no gitleaks
line, an unreadable version.

There is no existing seam in `qa/rules` for calling an external tool, so Task 3.1 adds one: a small
interface with a real implementation and a fake, so the failure cases are unit tests and only one
test runs the real binary.

## 5. The case list, each red first

1. **A listed value passes, in a key-name context too:** `token = "FAKE_0123456789abcdef"` in a test
   file, run through the real gitleaks. The list's own claim is that no scan rule flags its
   shapes (its rows name no rule), so this case pins that claim and **passes first time**; that is
   said, not dressed as a red. Its red proof is the guard it gives the list: a row added that a
   default rule does flag, without naming the rule, is shown flagged here, and the list's reader
   already refuses a row that does not match its own example.
2. **An unlisted provider-shaped literal in a test file fails,** and the message names the position
   and the listed shape to use. The value is built in the test from parts, never written whole in
   the repository. Red first: the check does not exist.
3. **The same value passes bare and fails after a key name.** One fixture holds the value alone in
   a string and the same value after `key :=`; only the second is flagged, which shows the context
   reaches the scan. Red first against a version that hands over the bare value.
4. **The same value assembled by concatenation fails** (the run-time workaround): the folded value
   is what is checked, on its own line.
5. **A value with a listed prefix and a body outside the listed pattern is not exempt.** The one
   fixed value is chosen when the case is written, by running the real gitleaks over `key = "` plus
   the prefix and a forty-character body, and the case asserts the rule id it reported. If no
   default rule flags any such value, this file says so and the case is dropped: a case with no
   verdict is not kept. (Until that run, this case is not in the plan.)
6. **gitleaks missing fails; gitleaks of another version fails;** the version unreadable fails.
7. **A non-constant value is not seen:** the case documents the limit and passes.
8. **A value with a quote, a backslash and a newline keeps the line's meaning.** The folded value
   goes back as one literal quoted by the language's own quoting (`strconv.Quote`), so it cannot
   end the literal early or break the line; the case rewrites one such value and shows the copy
   parses and holds the same value. Red first against a rewrite that pastes the raw text.

A secret-shaped value in a testdata file is not a case of this check: the scan already reads those
files whole, in context, so the check adds nothing there and the earlier case is dropped.

Each case is shown failing before the code that makes it pass. The repository sweep (the other half
of Task 3.1) moves each flagged fixture to a listed shape in the same change, and the failover
test's run-time assembly goes back to a listed pattern then, in that change.
