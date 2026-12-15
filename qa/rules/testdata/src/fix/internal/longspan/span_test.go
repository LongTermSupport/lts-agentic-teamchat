package longspan

import (
	"testing"
	"time"

	"fix/internal/fakeclock"
	"fix/internal/othertimers"
)

const eightDays = 8 * 24 * time.Hour

// The originating defect: eight days advanced in one step fires every timer armed in the span, a
// one-minute heartbeat about eleven and a half thousand times.
func TestOriginating(t *testing.T) {
	clk := &fakeclock.Fake{}
	clk.Advance(8 * 24 * time.Hour) // want `advances the fake clock by 192h0m0s in one step`
}

func TestNamedConstant(t *testing.T) {
	clk := &fakeclock.Fake{}
	clk.Advance(eightDays) // want `advances the fake clock by 192h0m0s in one step`
}

func TestExactlyADay(t *testing.T) {
	clk := &fakeclock.Fake{}
	clk.Advance(24 * time.Hour) // want `advances the fake clock by 24h0m0s in one step`
}

func TestAnotherFake(t *testing.T) {
	var other othertimers.Timers
	other.Advance(400 * 24 * time.Hour) // want `advances the fake clock by 9600h0m0s in one step`
}

// Not flagged: under a day, the wall clock stepped alone, a span that is not a constant, and a
// type that has no Advance.
func TestClean(t *testing.T) {
	clk := &fakeclock.Fake{}
	clk.Advance(23 * time.Hour)
	clk.Advance(time.Minute)
	clk.StepWall((8 * 24 * time.Hour).Milliseconds())
	span := 8 * 24 * time.Hour
	clk.Advance(span)
}
