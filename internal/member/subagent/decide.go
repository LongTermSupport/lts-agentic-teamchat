package subagent

// Call is the part of a PreToolUse payload the decision reads: the sub-agent's id (empty in the
// main session), the tool's name and, for Bash, the command text.
type Call struct {
	AgentID string
	Tool    string
	Command string
	// Own, when set, names the running binary under another name (Plan 00005 Task 2.2).
	Own Own
}

// Decide is the verdict on one tool call (Plan 00005 D1 to D5). A call with no agent id is the
// main session's and is allowed without reading its text. In a sub-agent, the Agent and Task
// tools are refused, and a Bash command is refused when it runs a teamchat binary's verb that
// Classify refuses, or names teamchat and cannot be judged.
func Decide(c Call) Verdict {
	if c.AgentID == "" {
		return Verdict{}
	}
	switch c.Tool {
	case "Agent", "Task":
		return refuse("the " + c.Tool + " tool (starting a further sub-agent)")
	case "Bash":
		return decideBash(c.Command, c.Own)
	}
	return Verdict{}
}

func decideBash(command string, own Own) Verdict {
	invs, err := FindOwn(command, own)
	if err != nil {
		return Verdict{Deny: true, Reason: "This command names teamchat and cannot be judged, so it is refused in a sub-agent. " + finalReply}
	}
	for _, inv := range invs {
		v := ClassifyBinary(inv.Binary, inv.Verb)
		if inv.Binary == "teamchat" {
			v = Classify(inv.Verb, inv.Args)
		}
		if v.Deny {
			return v
		}
	}
	return Verdict{}
}
