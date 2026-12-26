## 13:37 · action · — — unit 2 of Task 3.3 built

Unit 2 of Task 3.3 is built: `SeatsToSuspend` in the health package decides, from a seat's role and the model verdict of its report, which seats are suspended. Only a worker, reviewer, collaborator or deployer whose verdict is exactly below is marked; the coordinator and the liaison are never demoted, nor is a probe, a seat already suspended or a role not known. No verdict means no floor or not yet judged, and decides nothing.

Held by tests: a table of rows for each of those cases, and a test that walks the closed set of roles and requires each to be either one that holds a floor or named exempt, so a role added later forces a decision. Three planted faults were seen red and reverted: the coordinator among the roles that hold a floor, any word but unverified marking a seat, and the default of the role check returning true.

Unit 3 takes these into its task text: the tick applies the decision through the one role writer, a half-written demotion is finished by the next run, one line by name is logged for each seat below its floor whose role or verdict word the decision does not know (the safe default stays and the miss is visible), and duplicate handles are removed where the facts are built.
