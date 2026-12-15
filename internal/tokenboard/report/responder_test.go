package report_test

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/tokenboard/leakcheck"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/tokenboard/report"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

const server = "team-A.teamchat.internal"

var (
	coord  = proto.UserID("repo-A.1+host-A.podman", server)
	worker = proto.UserID("repo-A.2+host-A.podman", server)
	other  = proto.UserID("repo-A.3+host-A.podman", server)
	human  = proto.UserID("owner-A", server)
	event  = "$" + strings.Repeat("e", 43)
)

type countingSource struct {
	reads int
	data  []byte
}

func (c *countingSource) Read() ([]byte, error) {
	c.reads++
	return c.data, nil
}

func roster() proto.Roster {
	return proto.Roster{
		Humans: []string{human},
		Members: map[string]proto.RosterMember{
			coord:  {Role: proto.RoleCoordinator, HumanText: true},
			worker: {Role: proto.RoleWorker, HumanText: true},
			other:  {Role: proto.RoleWorker, HumanText: true},
		},
	}
}

func responder(src report.Source, stderr *bytes.Buffer, self string) report.Responder {
	return report.Responder{
		Roster: roster(), Server: server, Self: self, Stderr: stderr,
		Reporter: report.Reporter{Source: src, Now: func() time.Time { return now }},
	}
}

func TestACoordinatorRequestIsAnswered(t *testing.T) {
	src := &countingSource{data: []byte(snapshot(now.Add(-time.Minute)))}
	var stderr bytes.Buffer
	answer, ok := responder(src, &stderr, worker).Respond(report.Request{EventID: event, Verb: proto.VerbTokens, Sender: coord})
	if !ok || len(answer.Windows) != 2 || src.reads != 1 {
		t.Fatalf("ok %v answer %+v reads %d", ok, answer, src.reads)
	}
	if stderr.Len() != 0 {
		t.Fatalf("an answered request logs nothing: %q", stderr.String())
	}
}

func TestAReasonedAnswerIsStillAnAnswerWithANamedLine(t *testing.T) {
	var stderr bytes.Buffer
	answer, ok := responder(nil, &stderr, worker).Respond(report.Request{EventID: event, Verb: proto.VerbTokens, Sender: coord})
	if !ok || answer.Reason != proto.TokensNoSource {
		t.Fatalf("ok %v answer %+v", ok, answer)
	}
	line := stderr.String()
	if !strings.Contains(line, event) || !strings.Contains(line, proto.TokensNoSource) || !strings.HasSuffix(line, "\n") {
		t.Fatalf("log line %q", line)
	}
}

// A request from anyone but the coordinator gets no answer, a named line on stderr, and no read
// of the snapshot or of anything else.
func TestOnlyTheCoordinatorIsAnswered(t *testing.T) {
	cases := map[string]report.Request{
		"a worker":       {EventID: event, Verb: proto.VerbTokens, Sender: worker},
		"a human":        {EventID: event, Verb: proto.VerbTokens, Sender: human},
		"a stranger":     {EventID: event, Verb: proto.VerbTokens, Sender: proto.UserID("nobody.9+host-Z.podman", server)},
		"the admin":      {EventID: event, Verb: proto.VerbTokens, Sender: proto.AdminID(server)},
		"another verb":   {EventID: event, Verb: proto.VerbCheck, Sender: coord},
		"an empty actor": {EventID: event, Verb: proto.VerbTokens, Sender: ""},
	}
	for name, req := range cases {
		src := &countingSource{data: []byte(snapshot(now))}
		var stderr bytes.Buffer
		answer, ok := responder(src, &stderr, other).Respond(req)
		if ok || len(answer.Windows) != 0 || answer.Reason != "" {
			t.Errorf("%s: answered %+v", name, answer)
		}
		if src.reads != 0 {
			t.Errorf("%s: the snapshot was read %d times", name, src.reads)
		}
		line := stderr.String()
		if !strings.Contains(line, "refused") || !strings.Contains(line, event) || strings.Count(line, "\n") != 1 {
			t.Errorf("%s: log line %q", name, line)
		}
		if name == "a worker" && !strings.Contains(line, worker) {
			t.Errorf("%s: the line names the sender: %q", name, line)
		}
	}
}

func TestARequestToSelfFromSelfIsRefused(t *testing.T) {
	src := &countingSource{data: []byte(snapshot(now))}
	var stderr bytes.Buffer
	if _, ok := responder(src, &stderr, coord).Respond(report.Request{EventID: event, Verb: proto.VerbTokens, Sender: coord}); ok || src.reads != 0 {
		t.Fatal("a seat never answers its own request")
	}
}

// A sender's text that is shaped like a credential is never repeated in the log.
func TestACredentialShapedSenderIsWithheldFromTheLog(t *testing.T) {
	secret := "sk-" + "ant-oat01-" + strings.Repeat("a1B2", 8)
	var stderr bytes.Buffer
	responder(&countingSource{}, &stderr, other).Respond(report.Request{EventID: event, Verb: proto.VerbTokens, Sender: secret})
	if strings.Contains(stderr.String(), secret) {
		t.Fatalf("the log repeats the sender: %q", stderr.String())
	}
	if shape, found := leakcheck.Leak(stderr.String()); found {
		t.Fatalf("leakcheck finds %s in the log", shape)
	}
}

func TestTheAnswerIsComposedForTheBus(t *testing.T) {
	var stderr bytes.Buffer
	r := responder(&countingSource{data: []byte(snapshot(now.Add(-time.Minute)))}, &stderr, worker)
	composer := proto.Composer{Server: server, Self: worker, Roster: roster()}
	out, ok, err := r.Outgoing(composer, report.Request{EventID: event, Verb: proto.VerbTokens, Sender: coord})
	if err != nil || !ok {
		t.Fatalf("ok %v err %v", ok, err)
	}
	c, reason := proto.DecodeContent(out.Content, proto.TokensKeys)
	if reason != "" || len(c.Tokens.Windows) != 2 || !c.Relation.IsAnswer() || c.Relation.Root != event {
		t.Fatalf("decode %q %+v", reason, c)
	}
	if shape, found := leakcheck.ValueLeak(out.Content); found {
		t.Fatalf("leakcheck finds %s in the event", shape)
	}
	_, ok, err = r.Outgoing(composer, report.Request{EventID: event, Verb: proto.VerbTokens, Sender: worker})
	if err != nil || ok {
		t.Fatalf("a refused request composes nothing: ok %v err %v", ok, err)
	}
	if _, _, err := r.Outgoing(proto.Composer{Server: server, Self: human, Roster: roster()}, report.Request{EventID: event, Verb: proto.VerbTokens, Sender: coord}); err == nil {
		t.Fatal("a composer that cannot send the answer is an error, never a silent drop")
	}
}
