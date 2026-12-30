// Package pollhelp is a fixture's helper in another package: functions that wait by polling.
package pollhelp

import (
	"runtime"
	"time"
)

// SleepUntil polls the condition, sleeping between looks.
func SleepUntil(cond func() bool) {
	for !cond() {
		time.Sleep(time.Millisecond)
	}
}

// YieldUntil polls the condition, yielding between looks.
func YieldUntil(cond func() bool) {
	for !cond() {
		runtime.Gosched()
	}
}
