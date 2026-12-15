// Package command is `teamchat tokens` (Plan 00017 Task 3.2): the coordinator's one view of every
// rostered seat's usage windows across the teams it coordinates. The logic lives here, behind
// seams a test fakes: the coordinator's teams, the gather, and the two writers. One builder (Build)
// makes the rows, and the human table and the `--json` document are both printed from it, so they
// cannot differ. The payload goes to stdout and the diagnostics to stderr.
//
// Exit codes: 0 when every rostered seat reported; 5 (partial) when any seat is in another state,
// so an incomplete board is never read as a complete one; 20 (unreachable) when no team could be
// reached; 11 (role) for a member that coordinates no team; 1 for any other failure.
package command

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/tokenboard/gather"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// ErrNotCoordinator is what Deps.Teams returns for a member that coordinates no team.
var ErrNotCoordinator = errors.New("this member is not a coordinator")

const msgRole exits.Template = "tokens is for a team's coordinator only; this member coordinates no team"

// Gatherer is the gather the command runs.
type Gatherer interface {
	Gather(ctx context.Context, teams []gather.Team) (gather.Board, error)
}

// Deps are the command's seams.
type Deps struct {
	// Teams are the teams this member coordinates, with their rostered seats, or an error:
	// ErrNotCoordinator for a member that is not a coordinator.
	Teams    func() ([]gather.Team, error)
	Gatherer Gatherer
	Stdout   io.Writer
	Stderr   io.Writer
}

// Options are the command line's.
type Options struct {
	JSON bool
}

// Run is the verb: the exit code of one board.
func Run(ctx context.Context, d Deps, o Options) term.ExitCode {
	teams, err := d.Teams()
	switch {
	case errors.Is(err, ErrNotCoordinator) || err == nil && len(teams) == 0:
		return exits.Write(d.Stderr, exits.New(exits.CodeRole, nil, msgRole))
	case err != nil:
		return fail(d.Stderr, "the teams are not read", err)
	}
	board, err := d.Gatherer.Gather(ctx, teams)
	if err != nil {
		return fail(d.Stderr, "the board is not gathered", err)
	}
	view := Build(board)
	if err := printView(d.Stdout, view, o.JSON); err != nil {
		return fail(d.Stderr, "stdout is not written", err)
	}
	if view.Complete {
		return term.ExitOK
	}
	code := exits.ExitPartial
	if len(board.Unreachable) == len(teams) {
		code = exits.ExitUnreachable
	}
	if err := say(d.Stderr, "teamchat: tokens board incomplete: "+view.incompleteReason()); err != nil {
		return exits.ExitInternal
	}
	return code
}

// fail names the failure on stderr and is the internal exit; a stderr that cannot be written is
// the same exit.
func fail(w io.Writer, what string, err error) term.ExitCode {
	if werr := say(w, "teamchat: tokens: "+what+": "+err.Error()); werr != nil {
		return exits.ExitInternal
	}
	return exits.ExitInternal
}

func say(w io.Writer, line string) error {
	_, err := io.WriteString(w, line+"\n")
	return err
}

// View is the board as it is shown: the one builder's product.
type View struct {
	Rows        []ViewRow   `json:"rows"`
	Totals      []ViewTotal `json:"totals"`
	Unreachable []string    `json:"unreachable"`
	Ungrouped   int         `json:"ungrouped"`
	Complete    bool        `json:"complete"`
	counts      map[gather.State]int
}

// ViewRow is one seat's row. A percent is absent for a window that was reset or never read.
type ViewRow struct {
	Team            string       `json:"team"`
	Seat            string       `json:"seat"`
	Machine         string       `json:"machine"`
	Token           string       `json:"token"`
	State           string       `json:"state"`
	Reason          string       `json:"reason,omitempty"`
	FiveHourPercent *json.Number `json:"five_hour_percent"`
	FiveHourResets  string       `json:"five_hour_resets_at,omitempty"`
	FiveHourReset   bool         `json:"five_hour_window_reset,omitempty"`
	WeeklyPercent   *json.Number `json:"weekly_percent"`
	WeeklyResets    string       `json:"weekly_resets_at,omitempty"`
	WeeklyReset     bool         `json:"weekly_window_reset,omitempty"`
	AgeSeconds      *int64       `json:"age_seconds"`
	age             string
	five            string
	weekly          string
}

// ViewTotal is one group's figure.
type ViewTotal struct {
	Group    string   `json:"group"`
	Seats    []string `json:"seats"`
	Excluded []string `json:"excluded_stale"`
	Disagree bool     `json:"disagree"`
	FiveHour string   `json:"five_hour"`
	Weekly   string   `json:"weekly"`
}

// Build makes the rows and totals every output is printed from.
func Build(b gather.Board) View {
	v := View{Rows: []ViewRow{}, Totals: []ViewTotal{}, Unreachable: nonNil(b.Unreachable), Ungrouped: b.Ungrouped, Complete: b.Complete(), counts: map[gather.State]int{}}
	for _, r := range b.Rows {
		v.counts[r.State]++
		v.Rows = append(v.Rows, viewRow(r))
	}
	for _, t := range b.Totals {
		vt := ViewTotal{Group: t.Group, Seats: nonNil(t.Seats), Excluded: nonNil(t.Excluded), Disagree: t.Disagree, FiveHour: "-", Weekly: "-"}
		for _, w := range t.Windows {
			if w.Name == "5h" {
				vt.FiveHour = windowText(w)
			} else {
				vt.Weekly = windowText(w)
			}
		}
		v.Totals = append(v.Totals, vt)
	}
	return v
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func viewRow(r gather.Row) ViewRow {
	row := ViewRow{
		Team: r.Team, Seat: r.Seat, Machine: orDash(r.Machine), Token: orDash(r.Group), State: string(r.State), Reason: r.Reason,
		age: "-", five: "-", weekly: "-",
	}
	if !r.ReadAt.IsZero() {
		secs := int64(r.Age / time.Second)
		row.AgeSeconds = &secs
		row.age = r.Age.Round(time.Second).String()
	}
	for _, w := range r.Windows {
		resets := w.ResetsAt.UTC().Format(time.RFC3339)
		if w.Name == "5h" {
			row.five, row.FiveHourPercent, row.FiveHourResets, row.FiveHourReset = windowText(w), windowPercent(w), resets, w.Reset
		} else {
			row.weekly, row.WeeklyPercent, row.WeeklyResets, row.WeeklyReset = windowText(w), windowPercent(w), resets, w.Reset
		}
	}
	return row
}

// windowText is a window's table cell: once it has reset the old percentage is no figure.
func windowText(w gather.Window) string {
	if w.Reset {
		return "window reset"
	}
	return proto.FormatHundredths(w.Hundredths) + "% (resets " + w.ResetsAt.UTC().Format(time.RFC3339) + ")"
}

// windowPercent is the percent as a JSON number with at most two decimals, nil once reset.
func windowPercent(w gather.Window) *json.Number {
	if w.Reset {
		return nil
	}
	p := json.Number(proto.FormatHundredths(w.Hundredths))
	return &p
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// incompleteReason is the states that keep the board from being complete, by name and count.
func (v View) incompleteReason() string {
	var parts []string
	for _, s := range []gather.State{gather.StateAbsent, gather.StateNoAnswer, gather.StateUnreadable, gather.StateStale, gather.StateUnexpected, gather.StateUnreachable} {
		if n := v.counts[s]; n > 0 {
			parts = append(parts, string(s)+" "+strconv.Itoa(n))
		}
	}
	if len(v.Unreachable) > 0 {
		parts = append(parts, "teams unreachable: "+strings.Join(v.Unreachable, ", "))
	}
	return strings.Join(parts, "; ")
}

func printView(w io.Writer, v View, asJSON bool) error {
	if asJSON {
		raw, err := json.MarshalIndent(v, "", "  ")
		if err != nil {
			return err
		}
		_, err = w.Write(append(raw, '\n'))
		return err
	}
	text, err := table(v)
	if err != nil {
		return err
	}
	_, err = io.WriteString(w, text)
	return err
}

// table is the human form of the view, built in memory so one write carries it.
func table(v View) (string, error) {
	var sb strings.Builder
	tw := tabwriter.NewWriter(&sb, 0, 0, 2, ' ', 0)
	cells := [][]string{{"SEAT", "TEAM", "MACHINE", "TOKEN", "5H", "WEEKLY", "AGE", "STATE"}}
	for _, r := range v.Rows {
		state := r.State
		if r.Reason != "" {
			state += " (" + r.Reason + ")"
		}
		cells = append(cells, []string{r.Seat, r.Team, r.Machine, r.Token, r.five, r.weekly, r.age, state})
	}
	for _, c := range cells {
		if _, err := io.WriteString(tw, strings.Join(c, "\t")+"\n"); err != nil {
			return "", err
		}
	}
	if err := tw.Flush(); err != nil {
		return "", err
	}
	for _, t := range v.Totals {
		line := "total " + t.Group + ": 5h " + t.FiveHour + ", weekly " + t.Weekly + "; seats: " + strings.Join(t.Seats, ", ")
		if len(t.Excluded) > 0 {
			line += "; excluded as stale: " + strings.Join(t.Excluded, ", ")
		}
		if t.Disagree {
			line += "; seats disagree, the freshest figure is shown"
		}
		sb.WriteString(line + "\n")
	}
	if v.Ungrouped > 0 {
		sb.WriteString(strconv.Itoa(v.Ungrouped) + " figure(s) are in no total: the answer carries no token name\n")
	}
	return sb.String(), nil
}
