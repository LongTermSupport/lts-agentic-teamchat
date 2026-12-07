// Package elsewhereagent is outside teamchat: the rule does not judge it.
package elsewhereagent

import "fix/member/state"

func plain(p state.SessionPID) bool { return p.Launch == state.LaunchPlain }
