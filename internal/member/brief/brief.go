// Package brief is `teamchat brief`, the outgoing coordinator's hand-over of what it knows
// (Plan 00009 Task 2.1): one say to the incoming seat holding the goals the coordinator
// writes on stdin, this seat's open work rows and the team's open questions.
//
// It is built from the verbs that already exist, called through cli.Env.Verbs: `work list` and
// `questions` read, `say` sends, so the link's role and rate checks apply to the briefing as to
// any say. Nothing is sent unless every read succeeded and every record was understood; a
// failure of any part is the verb's exit with that part's own words, and the briefing over say's
// 4096-byte cap is refused whole, never cut.
package brief

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/cli"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// MaxMessage is the most bytes say takes, which bounds the briefing.
const MaxMessage = 4096

const (
	msgGoals    exits.Template = "teamchat brief needs the goals on stdin: what the incoming coordinator is to carry on, as text"
	msgUTF8     exits.Template = "teamchat brief's goals are not UTF-8 text"
	msgTooLong  exits.Template = "the briefing is over {} bytes, which one say cannot carry; shorten the goals, or close work rows and questions that are done"
	msgNoVerb   exits.Template = "teamchat brief could not find the {} verb it is built from; tell a human"
	msgRecord   exits.Template = "teamchat brief could not read a record that {} printed; tell a human"
	msgInternal exits.Template = "teamchat brief could not {}; tell a human"
)

// Main is the verb; wiring.Verbs passes it as "brief".
func Main(e cli.Env, inv cli.Invocation) term.ExitCode {
	text, err := briefing(e, inv)
	if err != nil {
		return exitOf(e, err)
	}
	to, ok := inv.Flag("to")
	if !ok {
		return exits.Write(e.Stderr, exits.New(exits.CodeInternal, inv.Team, msgInternal, exits.Words("read its --to")))
	}
	args := append([]string{"--to", to}, teamArgs(inv)...)
	out, code, err := call(e, "say", args, text)
	if err != nil {
		return exitOf(e, err)
	}
	if _, err := e.Stdout.Write(out); err != nil {
		return exits.Write(e.Stderr, err)
	}
	return code
}

// failure is a called verb's own failed exit; its words are already on stderr.
type failure struct{ code term.ExitCode }

func (f failure) Error() string { return fmt.Sprintf("exit %d", f.code) }

func exitOf(e cli.Env, err error) term.ExitCode {
	if f, ok := errors.AsType[failure](err); ok {
		return f.code
	}
	return exits.Write(e.Stderr, err)
}

// briefing is the message: the goals, the open work and the open questions.
func briefing(e cli.Env, inv cli.Invocation) (string, error) {
	goals, err := readGoals(e, inv)
	if err != nil {
		return "", err
	}
	rows, err := readWork(e, inv)
	if err != nil {
		return "", err
	}
	qs, err := openQuestions(e, inv)
	if err != nil {
		return "", err
	}
	text := compose(goals, rows, qs)
	if len(text) > MaxMessage {
		return "", exits.New(exits.CodeSize, inv.Team, msgTooLong, exits.Count(MaxMessage))
	}
	return text, nil
}

func teamArgs(inv cli.Invocation) []string {
	if inv.Team == nil {
		return nil
	}
	return []string{"--team", inv.Team.String()}
}

// readGoals is stdin as the goals: not empty, UTF-8, and itself within the cap.
func readGoals(e cli.Env, inv cli.Invocation) (string, error) {
	if e.Stdin == nil {
		return "", exits.New(exits.CodeUsage, inv.Team, msgGoals)
	}
	data, err := io.ReadAll(io.LimitReader(e.Stdin, MaxMessage+1))
	if err != nil {
		return "", exits.New(exits.CodeInternal, inv.Team, msgInternal, exits.Words("read stdin"))
	}
	if len(data) > MaxMessage {
		return "", exits.New(exits.CodeSize, inv.Team, msgTooLong, exits.Count(MaxMessage))
	}
	if !utf8.Valid(data) {
		return "", exits.New(exits.CodeSchema, inv.Team, msgUTF8)
	}
	goals := strings.TrimSpace(string(data))
	if goals == "" {
		return "", exits.New(exits.CodeUsage, inv.Team, msgGoals)
	}
	return goals, nil
}

// call runs one of the verbs with args and stdin, and is what it printed and its exit; a verb
// that exits non-zero is a failure, with its stderr already written.
func call(e cli.Env, name string, args []string, stdin string) ([]byte, term.ExitCode, error) {
	run, ok := e.Verbs[name]
	if !ok {
		return nil, 0, exits.New(exits.CodeInternal, nil, msgNoVerb, exits.Name(name))
	}
	inv, err := cli.Parse(append([]string{name}, args...))
	if err != nil {
		return nil, 0, err
	}
	var out bytes.Buffer
	sub := e
	sub.Args, sub.Stdin, sub.Stdout = args, strings.NewReader(stdin), &out
	if code := run(sub, inv); code != term.ExitOK {
		return nil, code, failure{code}
	}
	return out.Bytes(), term.ExitOK, nil
}

// workRow is a work record, as much as the briefing says of it.
type workRow struct {
	Kind    string   `json:"kind"`
	ID      string   `json:"id"`
	What    string   `json:"what"`
	Owner   *string  `json:"owner"`
	WaitsOn *string  `json:"waits_on"`
	Links   []string `json:"links"`
	Status  string   `json:"status"`
	Overdue bool     `json:"overdue"`
}

// question is a question record, as much as the briefing says of it.
type question struct {
	Kind     string `json:"kind"`
	N        *int64 `json:"n"`
	State    string `json:"state"`
	Headline string `json:"headline"`
}

func readWork(e cli.Env, inv cli.Invocation) ([]workRow, error) {
	out, err := listed(e, inv, "work", []string{"list"})
	if err != nil {
		return nil, err
	}
	rows, err := decode[workRow](out, "work")
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		if r.Kind != "work" || r.ID == "" {
			return nil, exits.New(exits.CodeInternal, inv.Team, msgRecord, exits.Name("work"))
		}
	}
	return rows, nil
}

// openQuestions is the questions not closed; a record of another kind (a human reply not yet
// answered) is not a question and is passed over, a question with no number is a failure.
func openQuestions(e cli.Env, inv cli.Invocation) ([]question, error) {
	out, err := listed(e, inv, "questions", nil)
	if err != nil {
		return nil, err
	}
	all, err := decode[question](out, "questions")
	if err != nil {
		return nil, err
	}
	var open []question
	for _, q := range all {
		if q.Kind != "question" || q.State == proto.QuestionClosed {
			continue
		}
		if q.N == nil {
			return nil, exits.New(exits.CodeInternal, inv.Team, msgRecord, exits.Name("questions"))
		}
		open = append(open, q)
	}
	return open, nil
}

func listed(e cli.Env, inv cli.Invocation, name string, args []string) ([]byte, error) {
	out, _, err := call(e, name, append(args, teamArgs(inv)...), "")
	return out, err
}

// decode is every JSON value in out as a T; one that does not decode is a failure.
func decode[T any](out []byte, verb string) ([]T, error) {
	dec := json.NewDecoder(bytes.NewReader(out))
	var all []T
	for {
		var v T
		err := dec.Decode(&v)
		if errors.Is(err, io.EOF) {
			return all, nil
		}
		if err != nil {
			return nil, exits.New(exits.CodeInternal, nil, msgRecord, exits.Name(verb))
		}
		all = append(all, v)
	}
}

// compose is the message text.
func compose(goals string, rows []workRow, qs []question) string {
	var b strings.Builder
	b.WriteString("Coordinator briefing.\n\nGoals:\n" + goals + "\n\nOpen work:\n")
	if len(rows) == 0 {
		b.WriteString("- no open work rows\n")
	}
	for _, r := range rows {
		b.WriteString("- " + r.ID + " [" + r.Status + "] " + r.What)
		if r.Overdue {
			b.WriteString(" (overdue)")
		}
		if r.Owner != nil {
			b.WriteString("; owner " + *r.Owner)
		}
		if r.WaitsOn != nil {
			b.WriteString("; waits on " + *r.WaitsOn)
		}
		if len(r.Links) > 0 {
			b.WriteString("; " + strings.Join(r.Links, " "))
		}
		b.WriteString("\n")
	}
	b.WriteString("\nOpen questions:\n")
	if len(qs) == 0 {
		b.WriteString("- no open question\n")
	}
	for _, q := range qs {
		b.WriteString("- " + proto.QuestionName(int(*q.N)) + " " + q.Headline + "\n")
	}
	return b.String()
}
