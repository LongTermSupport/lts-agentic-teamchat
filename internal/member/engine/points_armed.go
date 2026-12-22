//go:build busfailpoints

package engine

//startpath:out-file the engine's work once a team is held (delivery, sends, status, questions, reports, the state goroutine): not the add of a team, whose errors are returned to the verb that asked

import "github.com/LongTermSupport/lts-agentic-teamchat/internal/failpoint"

// hitPoint is the engine's failpoint: the named point of TEAMCHAT_FAILPOINTS (failpoint.Hit).
func hitPoint(p point) { failpoint.Hit(p.name()) }
