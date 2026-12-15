package command_test

import (
	"bytes"
	"context"
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/tokenboard/gather"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/tokenboard/report"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// The logging audit of Plan 00017 Task 3.4. Every line the token board's packages write is one of
// a closed set of shapes, and each shape names only an event, a seat or team ID and a reason code
// or a fixed sentence: never a value, a path, an error's own text or a name another member chose
// that is shaped like a credential.
const quotedName = `("[A-Za-z0-9_.:-]{1,24}"|\(withheld\))`

var logShapes = []*regexp.Regexp{
	// The coordinator's gather.
	regexp.MustCompile(`^teamchat: tokens team=[A-Za-z0-9_.-]+ unreachable reason=(post-failed|read-failed)$`),
	regexp.MustCompile(`^teamchat: tokens team=[A-Za-z0-9_.-]+ seat=([A-Za-z0-9@_.+:-]{1,128}|\(withheld\)) state=unexpected$`),
	// The seat's responder: a refusal names the request event, the sender and a fixed reason.
	regexp.MustCompile(`^teamchat: tokens request (\$[A-Za-z0-9_-]{43}|\(not an event\)) from ([A-Za-z0-9@_.+:-]{1,128}|\(withheld\)) refused: (the verb is not tokens|the sender is this seat|the request is not an event|the sender is not the coordinator)$`),
	// The seat's answer with a reason: the closed reason and one fixed sentence.
	regexp.MustCompile(`^teamchat: tokens request (\$[A-Za-z0-9_-]{43}|\(not an event\)) answered with reason (no-source|unreadable|invalid|stale): ` +
		`(no usage snapshot is placed|the usage snapshot cannot be read|the usage snapshot is over the size cap|captured_at is in the future|` +
		`the usage snapshot is stale: captured [0-9hms.]+ ago, over [0-9hms.]+|` +
		`the usage snapshot is not a JSON document|the usage snapshot has content after its document|the usage snapshot nests too deeply|` +
		`the usage snapshot is not an object|the usage snapshot holds no windows|captured_at is missing or not a string|` +
		`the usage snapshot says it is unavailable|no window of the usage snapshot is read|` +
		`captured_at is not a UTC instant \(RFC 3339 ending in Z\)|reset is not a UTC instant \(RFC 3339 ending in Z\), or null|` +
		`windows is missing( or not an array)?|windows is not an array|status is not ok or unavailable|` +
		`reason is not a plain string of at most 80 characters|a window needs (a window name|percent, or null|reset, or null)|` +
		`percent is not a number from 0 to 100 with at most two decimals, or null|percent [0-9.]+ is outside 0\.\.100|` +
		`windows holds [0-9]+ windows; at most 2 windows|read_ms is missing or not a non-negative integer|` +
		`(unknown|repeated) field ` + quotedName + `|window ` + quotedName + ` is (repeated|not one of 5h, 7d))$`),
}

func matchesAShape(line string) bool {
	for _, shape := range logShapes {
		if shape.MatchString(line) {
			return true
		}
	}
	return false
}

func holdsPlantedOrPath(line string) bool {
	if strings.Contains(line, "/") {
		return true
	}
	for _, p := range planted {
		if strings.Contains(line, p[:12]) {
			return true
		}
	}
	return false
}

func auditLines(t *testing.T, label string, logs ...string) {
	t.Helper()
	for _, log := range logs {
		for _, line := range strings.Split(strings.TrimSpace(log), "\n") {
			if line == "" {
				continue
			}
			if !matchesAShape(line) {
				t.Errorf("%s: a log line outside every audited shape: %q", label, line)
			}
			if holdsPlantedOrPath(line) {
				t.Errorf("%s: a log line holds a planted value or a path: %q", label, line)
			}
		}
	}
}

func TestEveryScenarioLogLineIsAnAuditedShape(t *testing.T) {
	for _, sc := range scenarios() {
		out := runScenario(t, sc)
		auditLines(t, sc.name, out.logs...)
	}
}

func TestRefusedRequestLogLinesAreAuditedShapes(t *testing.T) {
	var log bytes.Buffer
	r := report.Responder{
		Roster: leakRoster(), Server: leakServer, Self: leakWorker, Stderr: &log,
		Reporter: report.Reporter{Now: func() time.Time { return leakNow }},
	}
	hostile := "@" + plantedA + ":" + leakServer
	for _, req := range []report.Request{
		{EventID: leakEvent, Verb: "review", Sender: leakCoord},
		{EventID: leakEvent, Verb: proto.VerbTokens, Sender: leakWorker},
		{EventID: plantedB, Verb: proto.VerbTokens, Sender: leakCoord},
		{EventID: leakEvent, Verb: proto.VerbTokens, Sender: hostile},
		{EventID: leakEvent, Verb: proto.VerbTokens, Sender: "not an id with spaces"},
	} {
		if _, ok := r.Respond(req); ok {
			t.Fatalf("request %+v was answered", req)
		}
	}
	if strings.Count(log.String(), "\n") != 5 {
		t.Fatalf("one line a refusal:\n%s", log.String())
	}
	auditLines(t, "refused", log.String())
}

func TestGatherLogLinesAreAuditedShapes(t *testing.T) {
	var log bytes.Buffer
	w := proto.TokensAnswer{ReadMs: leakNow.UnixMilli(), Windows: []proto.TokensWindow{{Window: proto.WindowFiveHour, Hundredths: 100, ResetsAt: leakNow.Add(time.Hour)}}}
	bus := &errBus{replies: map[string][]gather.Reply{"team-A": {{Sender: "@" + plantedA + ":x", Answer: w}}}}
	g := gather.Gatherer{Bus: bus, Clock: &leakClock{now: leakNow}, Wait: time.Second, Poll: time.Second, Log: &log}
	teams := []gather.Team{{ID: "team-A", Seats: []gather.Seat{{Handle: leakWorker}}}, {ID: "team-B"}, {ID: "team-C"}}
	if _, err := g.Gather(context.Background(), teams); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(log.String(), "post-failed") || !strings.Contains(log.String(), "read-failed") || !strings.Contains(log.String(), "state=unexpected") {
		t.Fatalf("every gather line was not exercised:\n%s", log.String())
	}
	auditLines(t, "gather", log.String())
}

// errBus fails to post to team-B and to read team-C, with an error text a secret could ride in.
type errBus struct{ replies map[string][]gather.Reply }

func (b *errBus) Post(_ context.Context, team string) (string, error) {
	if team == "team-B" {
		return "", errors.New("post failed for " + plantedA)
	}
	return leakEvent, nil
}

func (b *errBus) Replies(_ context.Context, team, _ string) ([]gather.Reply, error) {
	if team == "team-C" {
		return nil, errors.New("read failed for " + plantedB)
	}
	return b.replies[team], nil
}
