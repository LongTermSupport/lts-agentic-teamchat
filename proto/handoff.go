package proto

// DirectAllowed is whether the coordinator may ask the humans directly: always when the team has
// no active liaison, else once a question has waited out the hand-off timeout, the roster's
// liaison_handoff_s (Plan 00004 D3, D7). The first result is the seconds still to wait when it may
// not (the whole timeout when nothing waits yet), 0 when it may.
func DirectAllowed(r Roster, x *QuestionIndex, nowMs int64) (int64, bool) {
	if _, active := r.Liaison(); !active {
		return 0, true
	}
	timeoutS := r.Limits.LiaisonHandoffS
	wait, pending := x.HandoffWait(nowMs, timeoutS)
	switch {
	case !pending:
		return timeoutS, false
	case wait > 0:
		return wait, false
	}
	return 0, true
}

// HandoffWait is the seconds left before the oldest question still open and unanswered has waited
// timeoutS seconds: 0 once it has. The time is the question event's own origin_server_ts, so the
// coordinator keeps no clock of its own. pending is false when no question waits. A question the
// coordinator placed and no echo has been folded for is not counted.
func (x *QuestionIndex) HandoffWait(nowMs, timeoutS int64) (int64, bool) {
	var oldest int64
	pending := false
	for _, n := range x.numbers() {
		q := x.questions[n]
		if q == nil || q.State() != QuestionOpen {
			continue
		}
		if !pending || q.AskedMs < oldest {
			oldest, pending = q.AskedMs, true
		}
	}
	if !pending {
		return 0, false
	}
	leftMs := oldest + timeoutS*1000 - nowMs
	if leftMs <= 0 {
		return 0, true
	}
	return (leftMs + 999) / 1000, true
}
