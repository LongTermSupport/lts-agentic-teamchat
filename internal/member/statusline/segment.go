package statusline

import (
	"errors"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/LongTermSupport/lts-agentic-go-kit/clock"
	"github.com/LongTermSupport/lts-agentic-teamchat/duty"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/colour"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/homefs"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/lock"
	teamroles "github.com/LongTermSupport/lts-agentic-teamchat/internal/roles"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/client"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

const (
	// label starts the segment; it takes 3 columns, and a continuation row is indented as many.
	label  = "👥 "
	indent = "   "
	// staleMS is how far behind the wall clock status.json may be while the link holds a team.
	staleMS = 90_000
)

// letters are the role letters (n3e-D3).
var letters = map[string]string{proto.RoleCoordinator: "c", proto.RoleWorker: "w", proto.RoleLiaison: "l", proto.RoleProbe: "p"}

// word is one unit the rows wrap between: its text (ASCII, one column a byte), its colour
// escape, and its span: consecutive words of one span share one escape.
type word struct {
	text string
	sgr  string
	span int
}

// segment is the team segment, or "" for none; recorded is a note on the observation of the model,
// "" for none, drawn red with the rest.
func segment(getenv func(string) string, clk clock.Clock, recorded string) string {
	run, err := client.Runtime(getenv)
	if err != nil {
		return ""
	}
	facts := readRun(run)
	st, held, ok := facts.status, facts.held, facts.ok
	var ws words
	switch {
	case !held:
		ws.note(downText(client.ReadDown(run)))
	case ok:
		for i, t := range st.Teams {
			text := piece(t)
			if i < len(st.Teams)-1 {
				text += ","
			}
			ws.team(colour.SGR(t.Colour), text)
		}
		if len(st.Teams) > 0 && clk.WallMS()-st.WrittenMS > staleMS {
			ws.note("teamchat not answering")
		}
	}
	if ok && st.Desired == state.DesiredRefused {
		ws.note("teamchat membership refused")
	}
	if ok {
		for _, text := range sessionNotes(st) {
			ws.note(text)
		}
	}
	if facts.verdict != "" {
		ws.note(facts.verdict)
	}
	if recorded != "" {
		ws.note(recorded)
	}
	if len(ws) == 0 {
		return ""
	}
	return wrapped(ws, columns(getenv("COLUMNS")))
}

// sessionNotes are the red notes about the session's hooks that status.json holds, in order: the
// unusable hook input, then a refused second Claude Code.
func sessionNotes(st state.Status) []string {
	var notes []string
	if st.UnusableHookStdin > 0 {
		text := "teamchat hook input unusable: " + strconv.FormatInt(st.UnusableHookStdin, 10)
		if h := st.UnusableHookLast; h != nil {
			text += " (last: " + h.Event + ", " + h.Reason + ", " + strconv.FormatInt(h.Bytes, 10) + " bytes)"
		}
		notes = append(notes, text)
	}
	if st.SecondClaude != nil {
		notes = append(notes, secondNote(*st.SecondClaude))
	}
	return notes
}

// secondNote is the note for a refused second Claude Code (issue 183): while the run's own Claude
// Code lives, that only its conversation receives deliveries; once it has ended, that a new run is
// what takes deliveries again.
func secondNote(s state.StatusSecondClaude) string {
	pid := strconv.Itoa(s.PID)
	if s.FirstGone {
		return "teamchat second Claude Code refused (pid " + pid + ") and the first has ended: start a new run"
	}
	return "teamchat second Claude Code refused (pid " + pid + ", at least " + strconv.FormatInt(s.Count, 10) +
		" times): only the first conversation receives deliveries"
}

// words are the segment's words in order.
type words []word

// team adds one team's piece as a span of its own.
func (ws *words) team(sgr, text string) {
	*ws = append(*ws, word{text: text, sgr: sgr, span: len(*ws) + 1})
}

// note adds a red note, one word a space, all in one span.
func (ws *words) note(text string) {
	span := len(*ws) + 1
	for f := range strings.FieldsSeq(text) {
		*ws = append(*ws, word{text: f, sgr: red, span: span})
	}
}

// runFacts are what one probe of link.lock and one read of status.json give: the file, whether
// the link holds its lock, and whether the file was this run's and read whole.
type runFacts struct {
	status  state.Status
	held    bool
	ok      bool
	verdict string
}

// readRun is the run's facts. A run directory that cannot be opened is a link not held; a
// status.json that cannot be read, or is another run's, is not ok.
func readRun(run paths.Run) runFacts {
	root, err := homefs.Open(run.Dir(), homefs.Private)
	if err != nil {
		return runFacts{}
	}
	defer func() {
		if cerr := root.Close(); cerr != nil {
			return
		}
	}()
	held, probeErr := lock.Probe(root, run.LinkLock())
	st, readErr := state.Read(root, run.Status(), state.MaxStatus, state.DecodeStatus)
	return runFacts{
		status:  st,
		held:    held && probeErr == nil,
		ok:      readErr == nil && st.Run.String() == filepath.Base(run.Dir()),
		verdict: verdictNote(root, run),
	}
}

// verdictNote is the red note the keeper's verdict gives: below its floor, or a verdict that
// is there and does not read (a check that reached no verdict is not a pass). No verdict file is
// no note: the launch had no floor, or the keeper has not judged yet.
func verdictNote(root *homefs.Root, run paths.Run) string {
	v, err := state.Read(root, run.Verdict(), state.MaxVerdict, state.DecodeVerdict)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return ""
	case err != nil:
		return "teamchat model verdict unreadable"
	case v.State == state.VerdictBelow:
		return "model below the floor of this role"
	}
	return ""
}

// roleForm is the role letter of a team's piece and, for a failover, the mark that follows it: a
// standby that is not leading is (s); the standby leading in the primary's place is (c) with
// "standing in"; the primary a stand-in has replaced is (w) with "away" (Plan 00002 Task 1.9). The
// letter is "role?" while the role is not known, and a duty that fits its role has no mark.
func roleForm(t state.StatusTeam) (string, string) {
	if t.Role == nil {
		return "role?", ""
	}
	letter, ok := letters[*t.Role]
	if !ok {
		letter = "role?"
	}
	if t.Duty == nil {
		return letter, ""
	}
	switch {
	case *t.Duty == duty.Standby && teamroles.IsWorker(*t.Role):
		return "s", ""
	case *t.Duty == duty.Standby && teamroles.IsCoordinator(*t.Role):
		return letter, "(standing in)"
	case *t.Duty == duty.Coordinator && teamroles.IsWorker(*t.Role):
		return letter, "(away)"
	}
	return letter, ""
}

// piece is one team's text: `<team>: <member> (<r>)` and its marks.
func piece(t state.StatusTeam) string {
	member := "member?"
	if t.Member != nil {
		member = *t.Member
	}
	role, roleMark := roleForm(t)
	var b strings.Builder
	b.WriteString(t.Team.String() + ": " + member + " (" + role + ")")
	if roleMark != "" {
		b.WriteString(" " + roleMark)
	}
	for _, m := range []struct {
		on   bool
		mark string
	}{{t.Down, "(down)"}, {t.Stalled, "(stalled)"}, {t.Missing > 0, "(missing)"}, {t.Failed != nil, "(failed)"}} {
		if m.on {
			b.WriteString(" " + m.mark)
		}
	}
	return b.String()
}

// downText is the red form of a link that does not answer (LN3's reading, n3e-D17).
func downText(d client.Down) string {
	switch d.State {
	case client.DownRestarting:
		return "teamchat restarting"
	case client.DownStarting:
		return "teamchat starting"
	case client.DownBusy:
		return "teamchat busy"
	}
	if (d.Kind == state.KindCCY || d.Kind == state.KindLXC) && d.Session != "" {
		return "teamchat stopped: ccy-teams restart " + d.Session
	}
	return "teamchat stopped: relaunch this session"
}

// columns is COLUMNS when it is 1 to 6 digits above zero, else 0: one row (S28).
func columns(v string) int {
	if v == "" || len(v) > 6 {
		return 0
	}
	for _, c := range v {
		if c < '0' || c > '9' {
			return 0
		}
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0
	}
	return n
}

// wrapped is the label and the words in rows no wider than cols (one row for 0), breaking only
// between words, a later row indented; each span is its escape, its words and a reset, and the
// row's label or indent is inside its first span.
func wrapped(words []word, cols int) string {
	var rows [][]word
	cur := make([]word, 0, len(words))
	width := len(indent)
	for _, w := range words {
		if len(cur) > 0 && cols > 0 && width+1+len(w.text) > cols {
			rows, cur, width = append(rows, cur), make([]word, 0, len(words)), len(indent)
		}
		if len(cur) > 0 {
			width++
		}
		width += len(w.text)
		cur = append(cur, w)
	}
	rows = append(rows, cur)
	var b strings.Builder
	for r, row := range rows {
		if r > 0 {
			b.WriteByte('\n')
		}
		prefix := label
		if r > 0 {
			prefix = indent
		}
		for i, w := range row {
			switch {
			case i == 0:
				b.WriteString(w.sgr + prefix + w.text)
			case w.span == row[i-1].span:
				b.WriteString(" " + w.text)
			default:
				b.WriteString(colour.Reset + " " + w.sgr + w.text)
			}
		}
		b.WriteString(colour.Reset)
	}
	return b.String()
}
