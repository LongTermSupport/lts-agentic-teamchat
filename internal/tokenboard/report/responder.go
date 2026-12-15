package report

import (
	"fmt"
	"io"
	"os"
	"regexp"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/tokenboard/leakcheck"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// Request is a `tokens` ping as the seat received it: the event, its verb and its sender.
type Request struct {
	EventID, Verb, Sender string
}

// Responder answers a `tokens` request for one seat. Only a request the verb table lets the
// sender's class send is answered; every other gets no answer and one named line on stderr. A
// refused request reads nothing: the snapshot is read once per answered request, through the
// Reporter's Source, and no other file is read here.
type Responder struct {
	Roster   proto.Roster
	Server   string
	Self     string
	Reporter Reporter
	// Stderr takes the diagnostics, os.Stderr when nil.
	Stderr io.Writer
}

var idText = regexp.MustCompile(`^[A-Za-z0-9@_.+:-]{1,128}$`)

// Respond is the seat's answer to the request, and whether there is one. A request from the seat
// itself, from anyone not allowed to send the verb, or for another verb is refused.
func (r Responder) Respond(req Request) (proto.TokensAnswer, bool) {
	if why := r.refusal(req); why != "" {
		r.logf("teamchat: tokens request %s from %s refused: %s", eventText(req.EventID), senderText(req.Sender), why)
		return proto.TokensAnswer{}, false
	}
	res := r.Reporter.Report()
	if res.Note != "" {
		r.logf("teamchat: tokens request %s answered with reason %s: %s", eventText(req.EventID), res.Answer.Reason, res.Note)
	}
	return res.Answer, true
}

// Outgoing is Respond composed for the bus as the answer to the request's event. A refused request
// composes nothing and is no error; a composer that cannot send the answer is one.
func (r Responder) Outgoing(c proto.Composer, req Request) (proto.Outgoing, bool, error) {
	answer, ok := r.Respond(req)
	if !ok {
		return proto.Outgoing{}, false, nil
	}
	out, err := c.TokensAnswer(answer, req.EventID)
	if err != nil {
		return proto.Outgoing{}, false, fmt.Errorf("compose the tokens answer: %w", err)
	}
	return out, true, nil
}

// refusal is why the request is not answered, "" when it is.
func (r Responder) refusal(req Request) string {
	switch class := r.Roster.Sender(req.Sender, r.Server); {
	case req.Verb != proto.VerbTokens:
		return "the verb is not tokens"
	case req.Sender == r.Self:
		return "the sender is this seat"
	case !proto.ValidEventID(req.EventID):
		return "the request is not an event"
	case !proto.Verbs[proto.VerbTokens].SentBy(class):
		return "the sender is not the coordinator"
	}
	return ""
}

func (r Responder) logf(format string, args ...any) {
	w := r.Stderr
	if w == nil {
		w = os.Stderr
	}
	if _, err := fmt.Fprintf(w, format+"\n", args...); err != nil {
		panic(fmt.Errorf("write the token board log line: %w", err))
	}
}

// eventText is the event ID when it is one, else a fixed word: an ID is public and never a secret.
func eventText(id string) string {
	if proto.ValidEventID(id) {
		return id
	}
	return "(not an event)"
}

// senderText is a sender as a log line shows it: a plain ID that holds no credential shape, else a
// fixed word. A sender is a string another member chose.
func senderText(s string) string {
	if _, leak := leakcheck.Leak(s); leak || !idText.MatchString(s) {
		return "(withheld)"
	}
	return s
}
