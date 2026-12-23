package wire

import (
	"errors"
	"fmt"
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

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
	// Diag writes a step's cause to the diagnostic output as one line, and returns the write's
	// error; nil while the machine has no output, which the tick refuses.
	Diag func(team paths.TeamID, what string, err error) error
}

// failoverSeam is the tick's seam over the child, or the zero seam while the host's switch is off.
func (m machine) failoverSeam(child admin.Child) failoverSeam {
	if !m.failover {
		return failoverSeam{}
	}
	root := m.root
	var diag func(paths.TeamID, string, error) error
	if m.diag != nil {
		out := m.diag
		diag = func(team paths.TeamID, what string, err error) error {
			_, werr := fmt.Fprintf(out, "health: team %s: %s: %s\n", team, what, diagText(err))
			return werr
		}
	}
	return failoverSeam{
		Diag:     diag,
		Failover: admin.ChildFailover{Child: child, Root: root, OwnerUID: m.stateOwnerUID},
		Boot:     m.bootClock, Period: tickPeriod,
		Path: func(team paths.TeamID) string { return root + paths.FailoverFile(team) },
		// The step makes no switch while a restore, a carry or a drill import is recorded, as
		// every lock-taking verb refuses them (SG3).
		Guard: teamlock.All(restore.Guard(root), carry.Guard(root), carry.DrillImportGuard(root, m.stateOwnerUID)),
	}
}

// maxDiagText bounds a cause on the diagnostic output.
const maxDiagText = 400

var (
	// secretWord is a word that names a secret and what follows it: the value after a colon or an
	// equals sign, after a bearer scheme, or after a space.
	secretWord = regexp.MustCompile(`(?i)(access_token|password|passwd|secret|token|authorization)(["']?\s*[:=]\s*|\s+)(bearer\s+)?\S+`)
	// bearerValue is a bearer credential with no word before it.
	bearerValue = regexp.MustCompile(`(?i)bearer\s+\S+`)
	// longRun is a run of token characters too long to be a word: a token, a key or a digest.
	longRun = regexp.MustCompile(`[A-Za-z0-9_-]{24,}`)
)

// diagText is a cause as the diagnostic output carries it (issue 175): one line, with nothing that
// looks like a secret and not more than maxDiagText bytes. The step's errors are not built from
// credential values, and the child's answer to a failover operation is checked to carry none, but
// the child's own words inside an error are not a thing this rests on, so the text is cleaned here
// whatever it says. Over-redacting a long word is the safe error.
func diagText(err error) string {
	s := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, err.Error())
	s = secretWord.ReplaceAllString(s, "${1}${2}[redacted]")
	s = bearerValue.ReplaceAllString(s, "[redacted]")
	s = longRun.ReplaceAllString(s, "[redacted]")
	if len(s) > maxDiagText {
		s = strings.ToValidUTF8(s[:maxDiagText], "") + " [cut]"
	}
	return s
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
