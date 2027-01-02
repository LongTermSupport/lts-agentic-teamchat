package teamcommand

const pinApproval = "approve it: ccy-teams approve mounts <checkout>"

func gate(team string) []string {
	return []string{
		"the owner approves with: ccy-teams approve " + team, // want "no ccy-teams command approves"
		"the owner approves with: ccy-teams approve alpha",   // want "no ccy-teams command approves"
		"run ccy-teams approve",                              // want "no ccy-teams command approves"
		"run ccy-teams accept " + team,                       // want "ccy-teams has no command accept"
		"ask the owner to run ccy-teams restart " + team,
		"run ccy-teams apply " + team + ", then ccy-teams seats renew " + team,
		"ccy-teams approve compose " + team + " and ccy-teams approve last-launch",
		"ccy-teams " + team,
		"the ccy-teams' board",
		pinApproval,
	}
}
