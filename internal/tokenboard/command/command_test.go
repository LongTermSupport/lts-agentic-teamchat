package command_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/tokenboard/command"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/tokenboard/gather"
)

var reset = time.Date(2026, 12, 14, 15, 0, 0, 0, time.UTC)

type fakeGather struct {
	board gather.Board
	err   error
	calls int
	teams []gather.Team
}

func (f *fakeGather) Gather(_ context.Context, teams []gather.Team) (gather.Board, error) {
	f.calls++
	f.teams = teams
	return f.board, f.err
}

func reported(team, seat string) gather.Row {
	return gather.Row{
		Team: team, Seat: seat, Machine: "host-a", State: gather.StateReported, Age: 90 * time.Second, ReadAt: reset.Add(-time.Hour), Group: "g1",
		Windows: []gather.Window{
			{Name: "5h", Hundredths: 4250, ResetsAt: reset},
			{Name: "weekly", Hundredths: 700, ResetsAt: reset.Add(48 * time.Hour)},
		},
	}
}

type result struct {
	code           term.ExitCode
	stdout, stderr string
	gather         *fakeGather
}

func run(t *testing.T, board gather.Board, jsonOut bool, teams []gather.Team, teamsErr error) result {
	t.Helper()
	g := &fakeGather{board: board}
	var out, errOut bytes.Buffer
	code := command.Run(context.Background(), command.Deps{
		Teams:    func() ([]gather.Team, error) { return teams, teamsErr },
		Gatherer: g, Stdout: &out, Stderr: &errOut,
	}, command.Options{JSON: jsonOut})
	return result{code, out.String(), errOut.String(), g}
}

var oneTeam = []gather.Team{{ID: "team-A", Seats: []gather.Seat{{Handle: "seat-A", Machine: "host-a"}}}}

func TestCompleteBoardPrintsTheTableAndExitsZero(t *testing.T) {
	board := gather.Board{
		Rows:   []gather.Row{reported("team-A", "seat-A")},
		Totals: []gather.Total{{Group: "g1", Seats: []string{"seat-A"}, Windows: reported("team-A", "seat-A").Windows}},
	}
	r := run(t, board, false, oneTeam, nil)
	if r.code != term.ExitOK || r.stderr != "" {
		t.Fatalf("code %d stderr %q", r.code, r.stderr)
	}
	for _, want := range []string{"SEAT", "TEAM", "MACHINE", "TOKEN", "5H", "WEEKLY", "AGE", "STATE", "seat-A", "team-A", "host-a", "42.5%", "7%", "1m30s", "reported", "total g1"} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("table lacks %q:\n%s", want, r.stdout)
		}
	}
	if len(r.gather.teams) != 1 {
		t.Fatalf("gathered for %v", r.gather.teams)
	}
}

func TestJSONRowsAreTheTableRows(t *testing.T) {
	board := gather.Board{Rows: []gather.Row{
		reported("team-A", "seat-A"),
		{Team: "team-A", Seat: "seat-B", State: gather.StateNoAnswer},
		{Team: "team-A", Seat: "seat-C", State: gather.StateUnreadable, Reason: "no-source"},
	}}
	table := run(t, board, false, oneTeam, nil)
	js := run(t, board, true, oneTeam, nil)
	if table.code != js.code || js.code != exits.ExitPartial {
		t.Fatalf("codes %d %d", table.code, js.code)
	}
	var doc struct {
		Rows []struct {
			Seat, Team, State, Reason string
			Percent5h                 *json.Number `json:"five_hour_percent"`
		} `json:"rows"`
		Complete bool `json:"complete"`
	}
	if err := json.Unmarshal([]byte(js.stdout), &doc); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, js.stdout)
	}
	if len(doc.Rows) != 3 || doc.Complete {
		t.Fatalf("doc %+v", doc)
	}
	for _, row := range doc.Rows {
		if !strings.Contains(table.stdout, row.Seat) || !strings.Contains(table.stdout, row.State) {
			t.Errorf("row %+v is not in the table:\n%s", row, table.stdout)
		}
	}
	if doc.Rows[0].Percent5h == nil || *doc.Rows[0].Percent5h != "42.5" || doc.Rows[1].Percent5h != nil || doc.Rows[2].Reason != "no-source" {
		t.Fatalf("rows %+v", doc.Rows)
	}
}

func TestIncompleteBoardExitsPartialAndSaysWhy(t *testing.T) {
	board := gather.Board{Rows: []gather.Row{
		reported("team-A", "seat-A"),
		{Team: "team-A", Seat: "seat-B", State: gather.StateAbsent},
		{Team: "team-A", Seat: "seat-C", State: gather.StateStale, Reason: "stale"},
		{Team: "team-A", Seat: "seat-Z", State: gather.StateUnexpected},
	}}
	r := run(t, board, false, oneTeam, nil)
	if r.code != exits.ExitPartial {
		t.Fatalf("code %d", r.code)
	}
	for _, want := range []string{"incomplete", "absent 1", "stale 1", "unexpected 1"} {
		if !strings.Contains(r.stderr, want) {
			t.Errorf("stderr lacks %q: %q", want, r.stderr)
		}
	}
	if !strings.Contains(r.stdout, "seat-B") {
		t.Fatal("the payload is still printed on a partial board")
	}
}

func TestUnreachableTeamIsNamedAndWhenAllAreUnreachableTheExitSaysSo(t *testing.T) {
	down := gather.Board{
		Rows:        []gather.Row{{Team: "team-A", Seat: "seat-A", State: gather.StateUnreachable}},
		Unreachable: []string{"team-A"},
	}
	r := run(t, down, false, oneTeam, nil)
	if r.code != exits.ExitUnreachable || !strings.Contains(r.stderr, "team-A") || !strings.Contains(r.stdout, "team unreachable") {
		t.Fatalf("code %d stderr %q stdout %q", r.code, r.stderr, r.stdout)
	}
	mixed := gather.Board{
		Rows:        []gather.Row{{Team: "team-A", Seat: "seat-A", State: gather.StateUnreachable}, reported("team-B", "seat-D")},
		Unreachable: []string{"team-A"},
	}
	twoTeams := append([]gather.Team{{ID: "team-B"}}, oneTeam...)
	if r := run(t, mixed, false, twoTeams, nil); r.code != exits.ExitPartial {
		t.Fatalf("a team reached is partial: %d", r.code)
	}
}

func TestOnlyACoordinatorMayRunIt(t *testing.T) {
	r := run(t, gather.Board{}, false, nil, command.ErrNotCoordinator)
	if r.code != exits.ExitRole || r.stdout != "" || r.gather.calls != 0 {
		t.Fatalf("code %d stdout %q calls %d", r.code, r.stdout, r.gather.calls)
	}
	if !strings.Contains(r.stderr, "coordinator") {
		t.Fatalf("stderr %q", r.stderr)
	}
	if r := run(t, gather.Board{}, false, nil, nil); r.code != exits.ExitRole || r.gather.calls != 0 {
		t.Fatalf("a coordinator of no team is refused: %d", r.code)
	}
}

func TestErrorsStopTheRunNamed(t *testing.T) {
	if r := run(t, gather.Board{}, false, nil, errors.New("roster unreadable")); r.code != exits.ExitInternal || r.stdout != "" || !strings.Contains(r.stderr, "roster unreadable") {
		t.Fatalf("%+v", r)
	}
	g := &fakeGather{err: errors.New("the wait failed")}
	var out, errOut bytes.Buffer
	code := command.Run(context.Background(), command.Deps{
		Teams: func() ([]gather.Team, error) { return oneTeam, nil }, Gatherer: g, Stdout: &out, Stderr: &errOut,
	}, command.Options{})
	if code != exits.ExitInternal || out.Len() != 0 || !strings.Contains(errOut.String(), "the wait failed") {
		t.Fatalf("code %d out %q err %q", code, out.String(), errOut.String())
	}
}

func TestResetWindowAndStaleExclusionAreStated(t *testing.T) {
	row := reported("team-A", "seat-A")
	row.Windows[0].Reset = true
	board := gather.Board{
		Rows:      []gather.Row{row, {Team: "team-A", Seat: "seat-B", State: gather.StateStale, Windows: row.Windows}},
		Totals:    []gather.Total{{Group: "g1", Seats: []string{"seat-A"}, Excluded: []string{"seat-B"}, Windows: row.Windows, Disagree: true}},
		Ungrouped: 2,
	}
	r := run(t, board, false, oneTeam, nil)
	for _, want := range []string{"window reset", "excluded as stale: seat-B", "disagree", "2 figure"} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("stdout lacks %q:\n%s", want, r.stdout)
		}
	}
	if strings.Contains(strings.Split(r.stdout, "\n")[1], "42%") {
		t.Fatalf("a reset window shows no old percentage:\n%s", r.stdout)
	}
}

type failWriter struct{}

func (failWriter) Write([]byte) (int, error) { return 0, errors.New("closed") }

func TestAWriteFailureIsAnExit(t *testing.T) {
	g := &fakeGather{board: gather.Board{Rows: []gather.Row{reported("team-A", "seat-A")}}}
	var errOut bytes.Buffer
	code := command.Run(context.Background(), command.Deps{
		Teams: func() ([]gather.Team, error) { return oneTeam, nil }, Gatherer: g, Stdout: failWriter{}, Stderr: &errOut,
	}, command.Options{})
	if code != exits.ExitInternal || !strings.Contains(errOut.String(), "stdout") {
		t.Fatalf("code %d err %q", code, errOut.String())
	}
}
