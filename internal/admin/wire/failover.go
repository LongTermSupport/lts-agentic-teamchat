package wire

import (
	"errors"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/admin"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/carry"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/health"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/restore"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/teamlock"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
)

// FailoverEnv is the host's switch for the coordinator failover (Plan 00002): the health tick decides
// and makes a coordinator switch only when the environment of the admin binary sets it to FailoverOn.
// It is off when unset.
const (
	FailoverEnv = "TEAMCHAT_FAILOVER"
	FailoverOn  = "1"
)

// tickPeriod is the interval the health timer fires at (the unit's OnUnitActiveSec).
const tickPeriod = time.Minute

// failoverSeam is what the health tick is given for the coordinator failover: the seam that makes a
// switch, the boot clock, the tick's period and the runs file's path. All four are zero when the
// switch is off, which is how health.Config takes them: together or not at all.
type failoverSeam struct {
	Failover health.Failover
	Boot     health.BootClock
	Period   time.Duration
	Path     func(paths.TeamID) string
	Guard    func(paths.TeamID) error
}

// failoverSeam is the tick's seam over the child, or the zero seam while the host's switch is off.
func (m machine) failoverSeam(child admin.Child) failoverSeam {
	if !m.failover {
		return failoverSeam{}
	}
	root := m.root
	return failoverSeam{
		Failover: admin.ChildFailover{Child: child, Root: root, OwnerUID: m.stateOwnerUID},
		Boot:     m.bootClock, Period: tickPeriod,
		Path: func(team paths.TeamID) string { return root + paths.FailoverFile(team) },
		// The step makes no switch while a restore, a carry or a drill import is recorded, as
		// every lock-taking verb refuses them (SG3).
		Guard: teamlock.All(restore.Guard(root), carry.Guard(root), carry.DrillImportGuard(root, m.stateOwnerUID)),
	}
}

// bootClock is the host's boot id and the milliseconds its monotonic clock has run, which does not
// jump with the wall clock.
func (m machine) bootClock() (string, int64, error) {
	raw, err := os.ReadFile(m.proc + "/sys/kernel/random/boot_id")
	if err != nil {
		return "", 0, fmt.Errorf("the boot id: %w", err)
	}
	id := strings.TrimSpace(string(raw))
	if id == "" {
		return "", 0, errors.New("the boot id is empty")
	}
	up, err := os.ReadFile(m.proc + "/uptime")
	if err != nil {
		return "", 0, fmt.Errorf("the uptime: %w", err)
	}
	fields := strings.Fields(string(up))
	if len(fields) == 0 {
		return "", 0, errors.New("the uptime is empty")
	}
	secs, err := strconv.ParseFloat(fields[0], 64)
	if err != nil || secs < 0 || math.IsInf(secs, 0) || math.IsNaN(secs) {
		return "", 0, fmt.Errorf("the uptime %q is not a clock", fields[0])
	}
	return id, int64(math.Round(secs * 1000)), nil
}
