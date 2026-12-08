## 23:25 · action · — — Task 2.3: the deployer launch needs a host member

Task 2.3 built at the launch line. `--role deployer` is accepted next to `coordinator` and `worker`, and only with `--kind host`; any other kind is a usage refusal that names the rule. Kind host is the host type of handle (`duty.HostHandle`), and the launch line carries the kind, not the handle, so the check sits where the kind is known. Tests: the deployer on host passes; on ccy and on other it is refused; `reviewer` stays off the launch line.
