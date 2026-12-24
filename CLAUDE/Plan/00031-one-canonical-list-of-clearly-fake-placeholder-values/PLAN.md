# Plan 00031: one canonical list of clearly fake placeholder values

**Status**: Not Started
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
  is pinned to, so no repository keeps a copy. The home is proposed to be the QA tool repository's
  public-safety workflow (every repository already pins it and the secret scan and the denylist scan
  both run from it), with the shared kit pointing to it in its documentation. The home is decided
  with the owner of the shared kit before any build.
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

- [ ] ⬜ **Task 1.1**: the home and the file's form, decided with the shared kit's owner and the QA
  tool's owner; the full-match rule for each shape written down with its accepted and refused
  examples. Nothing is built before this is agreed and reviewed.

### Phase 2: the list and the scanners

- [ ] ⬜ **Task 2.1**: the list file and its test (listed shapes accepted, a real-looking body with a
  listed prefix refused), in the home repository.
- [ ] ⬜ **Task 2.2**: the secret scan's configuration generated from the list; the denylist scan
  skips the listed address and host shapes; each seen red on a fixture first.

### Phase 3: the check and the repositories

- [ ] ⬜ **Task 3.1**: the QA check on fixtures, red on an unlisted secret-shaped literal, blocking in
  the gate; each repository's current fixtures swept and moved to listed patterns.
- [ ] ⬜ **Task 3.2**: the documentation says where the list is and that a fixture starts there; the
  run-time assembly in the failover test is removed.

## Success Criteria

- [ ] A listed value passes both scans; the same shape with a real-looking body is flagged.
- [ ] The QA check fails an unlisted secret-shaped fixture string and names the pattern to use.
- [ ] No fingerprint exclusion and no run-time assembly of a credential-shaped value remains.

## Delivery & Milestones

- None yet.
