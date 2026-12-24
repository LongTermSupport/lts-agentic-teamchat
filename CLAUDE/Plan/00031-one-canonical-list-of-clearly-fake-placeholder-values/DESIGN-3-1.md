# Task 3.1: the fixture check, designed before any code

This answers the five questions the independent reviewer set. No code is written until it is read.

## 1. What it refuses that the scan lets through

**The purpose, in one line:** it refuses a secret-shaped value that the scan cannot see because it
is never written whole in the source, and it refuses a secret-shaped literal before a push rather
than after.

The secret scan already flags an unlisted secret-shaped literal, but only on push, and it cannot
see a value assembled at run time (a concatenation or a format of parts that are each harmless).
That assembled value is the failover test's workaround that Plan 00031 removes, and nothing finds
the next one.

## 2. Does the pass hold its own test for "secret-shaped"?

**No, by design: the check holds no pattern.** It has two halves, and neither decides.

- **The collector** reads the Go test files and the testdata of the repository, folds every
  constant string (a literal, a constant concatenation, a constant `Sprintf` of constants) to its
  whole value with the type checker, and writes the set of values with their positions. It holds
  no pattern and no keyword. A concatenation is folded, so an assembled credential is seen whole.
- **The decider** is the real secret scan: the gitleaks binary the gate installs, run with the
  configuration generated from the pinned list (`GitleaksConfig`), over a file made of the
  collected values. A finding is a failure, and the message names the position the value came from
  and the listed shape to use. Keywords and entropy are the scan's own, so the check and the scan
  cannot disagree.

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

**An open point this plan will not paper over:** a Go-only pull request runs the gate's diff mode,
and whether that mode runs `rules-tests` is not known to this plan. Task 3.1 starts by finding out,
with a failing case: a fixture secret added in a package-only change. If diff mode does not run it,
the check does not catch that change before the nightly run, and the plan then asks for either the
stage to run in diff mode or B, which is a pass that runs in the analyzers stage.

## 4. A missing or wrong gitleaks

The test fails, never skips. It resolves the binary the way the gate does, checks the version
against the one the QA tool pins (`tools.lock`), and fails by name when the binary is missing, when
its version differs, or when the version cannot be read: a check that could not reach a verdict is
a failure. A case proves each: no binary on the path, a binary printing another version.

There is no existing seam in `qa/rules` for calling an external tool, so Task 3.1 adds one: a small
interface with a real implementation and a fake, so the failure cases are unit tests and only one
test runs the real binary.

## 5. The case list, each red first

1. **A listed value passes:** `FAKE_0123456789abcdef` in a test file. Red proof: the check does not
   exist yet, so a fixture with an unlisted twin fails first and this one passes only once the
   config is generated from the list.
2. **An unlisted provider-shaped literal in a test file fails** and the message names the position
   and the listed shape. The value is built in the test from parts, never written whole in the
   repository.
3. **The same value assembled by concatenation fails** (the run-time workaround): the folded value
   is what is checked.
4. **A secret-shaped value in a testdata file fails.**
5. **A listed prefix with a real-looking body is not a fake:** it is flagged by the real scan only
   if a rule flags it; the case says which, so a row cannot hide a real shape (R3).
6. **gitleaks missing fails; gitleaks of another version fails;** the version unreadable fails.
7. **A non-constant value is not seen:** the case documents the limit and passes.

Each case is shown failing before the code that makes it pass. The repository sweep (the other half
of Task 3.1) moves each flagged fixture to a listed shape in the same change, and the failover
test's run-time assembly goes back to a listed pattern then, in that change.
