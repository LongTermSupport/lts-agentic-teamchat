## 12:38 · finding · — — Task 4.7 was ticked with its guard half open

Task 4.7 was ticked as done when only its restore half was. The tick said the child verbs make their own guard check, citing `allowSwitch`, `allowTarget` and the returning verb's standby check. Those are roster checks. The review's item 2 is about the guard against a restore, a carry, a drill import and a seal, and that guard (`FailoverGuard`, built from the restore, carry and drill-import guards) is asked only by the health tick, before it calls the child; the two child verbs run none of it. A record made between the tick's check and the child's write is not seen.

The tick is corrected and the task is open again for that half. The restore half stands: both restore merges kept the coordinator and dropped `StandingFor` and `Returning`, and carry both now, test first.

The open question is how the child reads the same records: its environment is `PATH` alone, so it needs the state root and owner it would pass to those guards from the request, as it does `armed`, or another route. The coordinator is asked.
