## 02:43 · decision · — — the supervisor goal over eleven plans cannot be met in one session

The supervisor's goal for this session named eleven plans (00002, 00003, 00004, 00008, 00009, 00010,
00011, 00013, 00015, 00017 and 00022) and asked for each to be complete or totally blocked. It cannot
be met from inside one session: ten of them are large builds, not one of them is blocked, and the
coordinator confirmed in writing that none is on the owner's held list and that all ten are to be
built, in a stated order, after Plan 00022 and issue 97. The goal-loop detector saw the session stop
repeatedly with the goal unmet, so the goal was retracted.

State at that point: Plan 00022 is built and tested, its merge is on CI, and it lands next. The other
ten are not started by this session. The order given for them is: 00011 and 00013; 00008 and 00004;
00015; 00017 (a review that no token value is read, printed or sent); 00002, 00003 and 00009 (each
with an independent security review and shipped switched off until the owner approves turning it on);
00010 last. A plan that meets an owner-only decision sends it as a plain question and goes on with
the rest of the plan.
