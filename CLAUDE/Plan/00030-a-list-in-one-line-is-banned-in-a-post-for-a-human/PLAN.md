# Plan 00030: a list in one line is banned in a post for a human

**Status**: Not Started
**Created**: 2026-12-24
**Owner**: dev
**Priority**: High

## Overview

A post written for a human can run a list of items together in one line, such as
"(a) first; (b) second; (c) third" as one paragraph. A human reads on a client that renders
markdown, often on a phone, and cannot find one item in it. The coordinator skill's section on
writing for a human asks for short blocks and says "never a wall of text", but it does not name
this shape and nothing refuses it (issue 198).

The owner's words, as the coordinator relayed them and as the owner's own standing rule: a single-line
list is banned; markdown has line breaks and formatting to make a post easy to read; and the rule is
baked into the coordinator skills and the docs. This plan puts the rule in the coordinator skill as a
hard rule and makes the check a question passes before it is sent refuse the shape.

## Goals

- The coordinator skill's section on writing for a human names the banned shape and the fix: one
  item per block, line breaks, a bold lead line.
- `teamchat ask-human --check` refuses a line that is a list of items run together, names the line,
  and says how to lay it out; the same items one per block pass.
- The skill's rule is added without raising the skill's size budget.

## Non-Goals

- No check on a post that is not for a human (a note between seats).
- No rewrite of a post: the check names the line and the coordinator rewrites it.
- No change to the budget on a skill's size: if the rule does not fit, it goes to the owner.

## Tasks

### Phase 1: the shape, named and tested

- [ ] ⬜ **Task 1.1**: write down the shape as a detector's definition in the plan's own words: a
  line outside a code block that holds two or more enumerators in one line (`(a)`, `(b)`, or `1)`,
  `2)`, or `1.`, `2.`), or three or more clauses split by semicolons past a length. Test file first,
  with each form as a refused case and the same items one per block, a table, and a short sentence
  with one semicolon as accepted cases.
- [ ] ⬜ **Task 1.2**: the check in the question form's code (`ask-human --check`), red first, then
  green; its refusal names the line and the layout wanted. A tightening, so inside what an agent may
  do; the form's other checks are untouched.

### Phase 2: the skill and the docs

- [ ] ⬜ **Task 2.1**: the rule in the coordinator skill's section 4 as a hard rule, with the banned
  shape and the layout. Measure the skill's size first: if the rule does not fit the budget, take
  bytes from the section's own text, never raise the budget.
- [ ] ⬜ **Task 2.2**: the same rule where a post for a human is described elsewhere in the skill
  files, by a single sentence that points at section 4.

### Phase 3: review and land

- [ ] ⬜ **Task 3.1**: independent review by go-qa-ci.8 of the diff; full gate; land by a signed merge
  from `main`.

## Success Criteria

- [ ] A test refuses each form of the single-line list and accepts the same items one per block.
- [ ] The coordinator skill carries the rule within its size budget.
- [ ] The full gate is green.

## Delivery & Milestones

- None yet.
