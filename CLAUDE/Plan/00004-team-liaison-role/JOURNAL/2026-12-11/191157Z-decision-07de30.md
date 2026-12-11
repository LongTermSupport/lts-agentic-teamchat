## 19:11 · decision · — — Task 3.1 built; the ring and Task 3.2 are not

Task 3.1 built on the coordinator's rulings, with two departures to put to the owner.

Built: a report in the reports room is the verdict `Fact` for the liaison alone (`Judge.reports`); the liaison reads the facts with `history --room reports`, by `--limit` or by window, each a peer item; `roomOf` names the reports room for the liaison alone; `readsWindow` gives the liaison the time window.

Departure 1, the ring: none is built. The history read asks the homeserver each time, so a ring rebuilt from room history on start would hold the same facts a second time and nothing would read it.

Departure 2, Task 3.2's wake: not built. The coordinator's ruling says a plain human post wakes the liaison. Phase 6 made the liaison deliver nothing (`Judge.readOnly`, no item, no store key), and a wake is a delivery through the pending store. Building it reverses that ruling; the owner decides whether the liaison gets a delivery path. The hand-off field of kind update (ruling 4) rides on the same question: the liaison has no envelope to carry it.
