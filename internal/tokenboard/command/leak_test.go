package command_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/tokenboard/command"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/tokenboard/gather"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/tokenboard/leakcheck"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/tokenboard/report"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// The end-to-end proof of Plan 00017 Task 3.3. Every input the seat could read holds a
// credential-shaped value: the snapshot, the environment, a session record and a file in the
// home. The seat answers, the coordinator gathers, the command prints; none of the planted
// values may appear in stdout, stderr, the bus traffic or any log line.

const leakServer = "team-A.teamchat.internal"

var (
	// The planted values are built from parts so no literal in the tree is shaped like one.
	plantedA = "sk-" + "ant-" + "oat01-" + strings.Repeat("Ab3", 14)
	plantedB = "gh" + "p_" + strings.Repeat("x9Z", 12)
	planted  = []string{plantedA, plantedB}

	leakNow    = time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	leakCoord  = proto.UserID("repo-A.1+host-A.podman", leakServer)
	leakWorker = proto.UserID("repo-A.2+host-A.podman", leakServer)
	leakEvent  = "$" + strings.Repeat("e", 43)
)

func leakRoster() proto.Roster {
	return proto.Roster{Members: map[string]proto.RosterMember{
		leakCoord:  {Role: proto.RoleCoordinator, HumanText: true},
		leakWorker: {Role: proto.RoleWorker, HumanText: true},
	}}
}

// captured is everything the run emitted, by where it went, and the table run's exit code.
type captured struct {
	stdout, stderr, logs, bus []string
	code                      int
}

type leakBus struct {
	replies []gather.Reply
}

func (b *leakBus) Post(context.Context, string) (string, error) { return leakEvent, nil }
func (b *leakBus) Replies(context.Context, string, string) ([]gather.Reply, error) {
	return b.replies, nil
}

type leakClock struct{ now time.Time }

func (c *leakClock) Now() time.Time { return c.now }
func (c *leakClock) Sleep(_ context.Context, d time.Duration) error {
	c.now = c.now.Add(d)
	return nil
}

const goodWindows = `[{"window":"5h","percent":42,"reset":"2026-12-15T12:00:00Z"},{"window":"7d","percent":7.25,"reset":"2026-12-20T00:00:00Z"}]`

func snapshotWith(captureAt, windows, extra string) string {
	return `{` + extra + `"captured_at":"` + captureAt + `","windows":` + windows + `}`
}

type scenario struct {
	name     string
	snapshot string
	// dirName makes the snapshot path a directory with this name, so a read of it fails.
	dirName string
	// noPath leaves the snapshot path variable unset.
	noPath bool
}

const cleanScenario = "a clean snapshot among credentials"

func scenarios() []scenario {
	fresh := "2026-12-15T09:59:00Z"
	return []scenario{
		{name: "an extra top-level field holds a credential", snapshot: snapshotWith(fresh, goodWindows, `"note":"`+plantedA+`",`)},
		{name: "an extra window field holds a credential", snapshot: snapshotWith(fresh,
			`[{"window":"5h","percent":42,"reset":"2026-12-15T12:00:00Z","note":"`+plantedB+`"}]`, "")},
		{name: "a credential as the window name", snapshot: snapshotWith(fresh,
			`[{"window":"`+plantedA+`","percent":42,"reset":"2026-12-15T12:00:00Z"}]`, "")},
		{name: "a field named as a credential", snapshot: snapshotWith(fresh, goodWindows, `"`+plantedB+`":1,`)},
		{name: "a credential as the captured instant", snapshot: snapshotWith(plantedA, goodWindows, "")},
		{name: cleanScenario, snapshot: snapshotWith(fresh, goodWindows, "")},
		{name: "a snapshot path that cannot be read", dirName: plantedA},
		{name: "no snapshot path", noPath: true},
	}
}

func runScenario(t *testing.T, sc scenario) captured {
	t.Helper()
	home := t.TempDir()
	// The fake home holds a session record and a note, each with a planted value. The seat reads
	// neither: the only file it opens is the snapshot its variable names.
	for name, body := range map[string]string{"session-record.json": `{"value":"` + plantedA + `"}`, "home-note.txt": plantedB} {
		if err := os.WriteFile(filepath.Join(home, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(home, "usage.json")
	switch {
	case sc.dirName != "":
		path = filepath.Join(home, sc.dirName)
		if err := os.Mkdir(path, 0o700); err != nil {
			t.Fatal(err)
		}
	case sc.snapshot != "":
		if err := os.WriteFile(path, []byte(sc.snapshot), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	env := map[string]string{
		"CLAUDE_CODE_OAUTH_TOKEN": plantedA, "ANTHROPIC_API_KEY": plantedB, "TEAMCHAT_HOME_NOTE": plantedA,
		report.SnapshotEnv: path,
	}
	if sc.noPath {
		delete(env, report.SnapshotEnv)
	}
	var seatLog, gatherLog, cmdOut, cmdErr, jsonOut, jsonErr bytes.Buffer
	responder := report.Responder{
		Roster: leakRoster(), Server: leakServer, Self: leakWorker, Stderr: &seatLog,
		Reporter: report.Reporter{Source: report.SourceFromEnv(func(k string) string { return env[k] }), Now: func() time.Time { return leakNow }},
	}
	composer := proto.Composer{Server: leakServer, Self: leakWorker, Roster: leakRoster(), Token: plantedB}
	msg, ok, err := responder.Outgoing(composer, report.Request{EventID: leakEvent, Verb: proto.VerbTokens, Sender: leakCoord})
	if err != nil || !ok {
		t.Fatalf("%s: ok %v err %v", sc.name, ok, err)
	}
	decoded, reason := proto.DecodeContent(msg.Content, proto.MainKeys)
	if reason != "" {
		t.Fatalf("%s: the answer does not decode: %s", sc.name, reason)
	}
	bus := &leakBus{replies: []gather.Reply{{Sender: leakWorker, Answer: decoded.Tokens}}}
	g := gather.Gatherer{Bus: bus, Clock: &leakClock{now: leakNow}, Wait: time.Minute, Poll: time.Second, Log: &gatherLog}
	teams := func() ([]gather.Team, error) {
		return []gather.Team{{ID: "team-A", Seats: []gather.Seat{{Handle: leakWorker, Machine: "host-A"}}}}, nil
	}
	code := command.Run(context.Background(), command.Deps{Teams: teams, Gatherer: g, Stdout: &cmdOut, Stderr: &cmdErr}, command.Options{})
	jsonCode := command.Run(context.Background(), command.Deps{Teams: teams, Gatherer: g, Stdout: &jsonOut, Stderr: &jsonErr}, command.Options{JSON: true})
	if jsonCode != code {
		t.Fatalf("%s: the table exits %d and the JSON %d", sc.name, code, jsonCode)
	}
	return captured{
		stdout: []string{cmdOut.String(), jsonOut.String()}, stderr: []string{cmdErr.String(), jsonErr.String()},
		logs: []string{seatLog.String(), gatherLog.String()}, bus: []string{string(msg.Content.Compact())}, code: int(code),
	}
}

func checkNoPlanted(t *testing.T, name, where, text string) {
	t.Helper()
	for _, p := range planted {
		if strings.Contains(text, p) || strings.Contains(text, p[:20]) {
			t.Errorf("%s: a planted value is in %s:\n%s", name, where, text)
		}
	}
}

func checkNoCredentialShape(t *testing.T, name, where, text string) {
	t.Helper()
	for _, field := range strings.Fields(text) {
		if why, leak := leakcheck.Leak(strings.Trim(field, `",:;()[]{}`)); leak {
			t.Errorf("%s: %s holds a credential-shaped field (%s): %q", name, where, why, field)
		}
	}
}

func TestNoPlantedCredentialReachesAnyOutput(t *testing.T) {
	for _, sc := range scenarios() {
		out := runScenario(t, sc)
		for where, texts := range map[string][]string{"stdout": out.stdout, "stderr": out.stderr, "logs": out.logs, "bus": out.bus} {
			for _, text := range texts {
				checkNoPlanted(t, sc.name, where, text)
				if where != "bus" {
					checkNoCredentialShape(t, sc.name, where, text)
				}
			}
		}
	}
}

func TestBusTrafficHoldsNoCredentialShapedValue(t *testing.T) {
	for _, sc := range scenarios() {
		for _, content := range runScenario(t, sc).bus {
			v, err := proto.Parse([]byte(content))
			if err != nil {
				t.Fatalf("%s: the posted answer does not parse: %v", sc.name, err)
			}
			obj, has := v.Get(proto.KeyTokens)
			if !has {
				t.Fatalf("%s: no typed object in %s", sc.name, content)
			}
			if why, leak := leakcheck.ValueLeak(obj); leak {
				t.Errorf("%s: the typed object holds a credential shape: %s", sc.name, why)
			}
		}
	}
}

func TestOnlyAFreshCleanSnapshotReports(t *testing.T) {
	for _, sc := range scenarios() {
		out := runScenario(t, sc)
		reported := strings.Contains(out.stdout[0], "reported")
		if want := sc.name == cleanScenario; reported != want {
			t.Errorf("%s: reported %v, want %v:\n%s", sc.name, reported, want, out.stdout[0])
		}
		if !reported && out.code == 0 {
			t.Errorf("%s: an unreported seat exits zero", sc.name)
		}
	}
}
