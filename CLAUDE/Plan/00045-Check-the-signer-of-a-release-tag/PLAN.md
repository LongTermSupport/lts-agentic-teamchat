# Plan 00045: Check the signer of a release tag

**Status**: Not Started
**Created**: 2027-01-01
**Owner**: dev
**Priority**: Medium

## Overview

A release publishes signed assets. This plan adds the matching check at the start: a release is
cut only from a signed tag whose signer the repository lists.

## Goals

- The repository holds the list of keys trusted to sign a release tag.
- The release workflow publishes only for a tag signed by a listed key that names the version and
  the commit being released.

## Non-Goals

- Changing how release assets are signed or verified.

## Design

- `.github/release-tag-signers`: an SSH allowed-signers file, public keys only, each under a role
  label rather than a person's name.
- The list is read from `main`, whatever the tag points at.
- The check is Go, test first, and runs in the workflow's first job. It accepts an annotated tag
  with a good signature by a listed key, whose own tag name and object are the ones being
  released, and refuses every other case by name.

## Decisions

- The list holds the one key that signs releases today, so the agent that tags can still sign.
- The check is a guard against mistakes. No rule or reviewer on the forge is asked for.

## Tasks

### Phase 1: the check

- [x] ✅ **Task 1.1**: which key is listed (Decisions).
- [ ] ⬜ **Task 1.2**: the check, test first: unsigned, unlisted signer, wrong name and wrong
  commit each refused.
- [ ] ⬜ **Task 1.3**: the signers file and the workflow step.

## Success Criteria

- [ ] A tag signed by a listed key is released.
- [ ] Every other tag stops before anything is published.

## Delivery & Milestones

- The plan.
