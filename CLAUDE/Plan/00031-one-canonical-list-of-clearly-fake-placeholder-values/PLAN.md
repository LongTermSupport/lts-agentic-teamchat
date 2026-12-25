# Plan 00031: one canonical list of clearly fake placeholder values

**Status**: In Progress
**Created**: 2026-12-24
**Owner**: dev
**Priority**: High

## Overview

A design for the owner's rule (issue 199): the safety system has one canonical list of clearly fake
placeholder patterns for tokens, addresses and hosts, which the scanners always allow and which every
fixture and document uses. This plan is a design to be reviewed before any build.

**Root problem.** Nothing defines "clearly fake". A fixture that needs a token writes a value that
looks real, the secret scan flags it, and the answer each time is a workaround: the value assembled
from pieces at run time, or one finding excluded by fingerprint. Both leave the next fixture to trip the
same scan and say nothing to an author about what is allowed.

**What stops it coming back.** A definition the scanners and the QA gate share: one data file of fake
shapes, read by the secret scan, the denylist scan and a QA check that fails a secret-shaped fixture
string that is not on it. A new fixture either uses a listed pattern or fails the gate, so the workaround
is no longer the easy path.

## Design

- **A fake value is a shape matched in full, never a substring.** A token is fake when the whole of it
  is a reserved prefix plus fixed words and digits from a short alphabet; an address is fake when its
  domain is a reserved one (RFC 2606's `example.com`, `.test`, `.invalid`, and the project's own
  `fakedomain.example` forms); a host likewise. A substring marker is refused: it would let a real
  secret with the marker added to it pass.
- **One data file, one home.** The list is one file read by every scanner at the version that scanner
  is pinned to, so no repository keeps a copy. The home is the QA tool repository's public-safety
  workflow (every repository already pins it, and the secret scan and the denylist scan both run
  from it), with the shared kit's test helpers reading the list at a pinned tag of it.
- **Scanners consume it, they do not duplicate it.** The secret scan's configuration is generated from
  the file (an allowlist of full-match patterns on the scanner's rules); the denylist scan skips
  the listed address and host shapes. No fingerprint is ever recorded.
- **A QA check holds the fixtures to it.** An analyzer in the QA tool finds string literals in test files
  and testdata that have a secret shape (a rule of the secret scan), an address or a host, and
  fails each that is not on the list, naming the listed pattern to use instead.
- **The two workarounds are removed.** The repository's run-time assembly of a token in the failover
  test goes back to a listed pattern once the list exists, in the same change as the check.
- **The old finding stays.** A commit that contains the old fixture cannot be rewritten, so the
  one remote branch whose history holds it keeps every branch of the repository red until it is
  removed by the owner's vote. The list prevents the next one; it does not clear this one, and a list
  entry that names only that token is the symptom fix and is refused.

## Goals

- One list of fake token, address and host shapes, in one place, read by the secret scan, the denylist
  scan and the QA check.
- A test shows a listed value passes both scans, and the same value with a real-looking body is still
  flagged.
- The QA check fails an unlisted secret-shaped fixture string and names the pattern to use.

## Non-Goals

- No exemption for one token, one file or one fingerprint.
- No rewrite of history.
- No change to a scanner's rules for what a secret looks like.

## Tasks

### Phase 1: the design, agreed

- [ ] ⬜ **Task 1.1**: the home and the file's form, and the five points of the design review,
  each written down before anything is built:
  - **The home.** The QA tool repository, next to the public-safety workflow that both scans run
    from; the owner steered it there. The shared kit's owner had recommended the kit, so that Go test
    helpers could read the list without a leaf depending on a tool; the owner's answer is that a
    kit may depend on a dev tool for dev work, and that the kit's own QA is, and stays, coupled to
    the QA tool. So the kit's helpers read the list from the QA tool at a pinned tag. Who builds
    the file and its reader there is asked of the QA tool's owner. The file is one tab-separated data file (name, kind, an anchored whole-value pattern, one
    example), with one small reader (`Load`, `Match`, `Example`), and the scan configurations are
    generated from the same rows.
  - **R1, the list is not an exemption dump.** A guard test over the list itself: every row is
    anchored at both ends, matched against the secret and not the line, has a reserved prefix, a
    bounded length and a fixed body alphabet, no wildcard over a free body, and its example
    matches its own pattern. Who may add a row: only by a reviewed change, read as a loosening
    by the QA tool's reviewer.
  - **R1, the reader's refusals are tested by rows.** Anchored is not narrow (`^.*$` is
    anchored), so the reader also refuses a row with no reserved prefix, no bounded length, or a
    free body (a dot or a wide class with an open repeat); its tests refuse `^.*$`, `^x.*$` and
    `^[A-Za-z0-9]+$`.
  - **"Matches a value the scanners treat as real" has a corpus.** The reader's tests keep, in
    the kit's testdata, a corpus of real-shaped values per scan rule and fail a row that matches
    any of them; a check with no corpus passes whatever it is given.
  - **R2, the denylist skip takes no free local part.** Only whole fixed addresses (a fixed
    local part and a reserved domain, or a fixed word list), and fixed host names, never "any
    address on a reserved domain" or "anything under a reserved top-level domain".
  - **R3, what a listed token is for.** A prefix no provider issues is matched by no scan rule
    and needs no allowlist. A fake with a real provider's shape, used to test our own rules,
    is allowed only with a test per rule that the rule still bites with the allowlist on.
  - **R4, one source of "secret-shaped".** The QA check reuses the secret scan's rules,
    generated from the same configuration, not a second pattern set. Its reach is stated: an
    analyzer sees Go test files and testdata; what covers shell, workflow and markdown fixtures
    is the secret scan itself plus the rule that documents use only listed shapes, checked by the
    scan on those files.
  - **R5, the last success criterion has a check.** The run-time assembly of a credential-shaped
    value is found by the same analyzer (a concatenation whose parts form a secret-shaped value)
    and fails the gate.
  - **A named wait.** The gate's lint stage judges `qa/` by go-qa-ci's baseline, not by the
    repository's own `.golangci.yml` (go-qa-ci issue 131), so one gosec G204 finding on the
    scanner's start line stays until the stage reads the project's file. No suppression and no
    reshaping of the call; the branch's other lint fixes stay.
  - **A known limit of the fixture check.** A value built by a call (Join, Sprintf, a byte
    slice, a reversal) is not judged; only constants are. A case pins this, so a later
    widening turns it red on purpose.
  - **Order.** The list lands first; each consumer then bumps its pin. A change to a scanner
    configuration or allowlist is owner-bound and read as a loosening.

### Phase 2: the list and the scanners

- [ ] ⬜ **Task 2.1**: the list file and its test (listed shapes accepted, a real-looking body with a
  listed prefix refused), in the home repository.
- [ ] ⬜ **Task 2.2**: the secret scan's configuration generated from the list; the denylist scan
  skips the listed address and host shapes; each seen red on a fixture first.

### Phase 3: the check and the repositories

- [ ] ⬜ **Task 3.1**: the QA check on fixtures, red on an unlisted secret-shaped literal, blocking in
  the gate; each repository's current fixtures swept and moved to listed patterns. The design is
  [DESIGN-3-1.md](DESIGN-3-1.md); no code until the independent reviewer has read it.
  - Root problem: a fixture value that looks like a credential trips the secret scan, and the usual
    escape was to assemble it at run time or to exclude it, which hides the class.
  - What stops it coming back: the `rules` package of `qa/` runs the real, version-verified secret
    scan over every `_test.go` file on disk, constants folded whole, blocking in the gate; the
    only values it passes are the listed shapes. Built on `ci/fixtures-31`; its landing waits on
    the named wait above.
- [ ] ⬜ **Task 3.2**: the documentation says where the list is and that a fixture starts there; the
  run-time assembly in the failover test is removed.
  - Root problem: nobody was told where clearly fake values come from, so each fixture invented one.
  - What stops it coming back: the line in the project rules (public-repository section) and the
    check's own failure text, which names the listed shapes to use. The failover test's run-time
    assembly is gone (constants, found by the same check).

## Success Criteria

- [ ] A listed value passes both scans; the same shape with a real-looking body is flagged.
- [ ] The QA check fails an unlisted secret-shaped fixture string and names the pattern to use.
- [ ] No fingerprint exclusion and no run-time assembly of a credential-shaped value remains.

## Delivery & Milestones

- None yet.
