package cli

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
)

// Plan 00008 D4: `batch` sends several actions in one command, one turn. Its stdin is JSON Lines,
// one action a line: {"args":["reply","$id"],"body":"text"}, the arguments the single verb takes
// after `teamchat`, and the text it reads on stdin. Every line is parsed before the first runs; a
// line that does not parse refuses the whole batch. Each action then runs as the verb it names, in
// order, and answers its own records; one that fails stops the batch, leaving the earlier actions
// sent, and the failure names its line.

const (
	verbBatch = "batch"
	// maxBatchBytes and maxBatchActions bound one batch, so a stuck or runaway writer cannot make
	// the verb hold unbounded text.
	maxBatchBytes   = 256 << 10
	maxBatchActions = 64
)

const (
	msgBatchLine   exits.Template = "teamchat batch refuses the whole batch, nothing was sent: line {}: {}"
	msgBatchRead   exits.Template = "teamchat batch could not read its standard input: {}"
	msgBatchEmpty  exits.Template = "teamchat batch got no action on its standard input; it takes JSON Lines, one action a line"
	msgBatchBig    exits.Template = "teamchat batch takes at most {} bytes and {} actions"
	msgBatchFailed                = "teamchat batch stopped at line %d; sent before it: %d; none after it was run\n"
)

// batchVerbs are the speaking verbs a batch may carry.
var batchVerbs = []string{"reply", "say", "ping", "thread", "close", verbReport}

// batchAction is one line of a batch.
type batchAction struct {
	Args []string `json:"args"`
	Body string   `json:"body"`
}

// planned is one parsed action and the line it came from.
type planned struct {
	line int
	args []string
	body string
}

func runBatch(e Env, inv Invocation) term.ExitCode {
	plan, err := planBatch(e)
	if err != nil {
		return exits.Write(e.Stderr, err)
	}
	for i, p := range plan {
		var out, errOut bytes.Buffer
		sub := e
		sub.Args, sub.Stdin, sub.Stdout, sub.Stderr = p.args, strings.NewReader(p.body), &out, &errOut
		if inv.Team != nil && !slices.Contains(p.args, "--team") {
			sub.Args = append(slices.Clone(p.args), "--team", inv.Team.String())
		}
		code := Run(sub)
		if _, err := e.Stdout.Write(out.Bytes()); err != nil {
			return exits.Write(e.Stderr, err)
		}
		if code != term.ExitOK {
			if _, err := fmt.Fprintf(e.Stderr, msgBatchFailed, p.line, i); err != nil {
				return exits.Write(e.Stderr, err)
			}
			if _, err := e.Stderr.Write(errOut.Bytes()); err != nil {
				return exits.Write(e.Stderr, err)
			}
			return code
		}
	}
	return term.ExitOK
}

// planBatch reads stdin and parses every action, or says which line fails and why.
func planBatch(e Env) ([]planned, error) {
	if e.Stdin == nil {
		return nil, usage(msgBatchEmpty)
	}
	data, err := io.ReadAll(io.LimitReader(e.Stdin, maxBatchBytes+1))
	if err != nil {
		return nil, exits.New(exits.CodeRuntime, nil, msgBatchRead, exits.Words(err.Error()))
	}
	big := exits.New(exits.CodeUsage, nil, msgBatchBig, exits.Words(strconv.Itoa(maxBatchBytes)), exits.Words(strconv.Itoa(maxBatchActions)))
	if len(data) > maxBatchBytes {
		return nil, big
	}
	var plan []planned
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(nil, maxBatchBytes)
	for n := 1; sc.Scan(); n++ {
		text := strings.TrimSpace(sc.Text())
		if text == "" {
			continue
		}
		p, err := planAction(n, text)
		if err != nil {
			return nil, err
		}
		if plan = append(plan, p); len(plan) > maxBatchActions {
			return nil, big
		}
	}
	if err := sc.Err(); err != nil {
		return nil, exits.New(exits.CodeRuntime, nil, msgBatchRead, exits.Words(err.Error()))
	}
	if len(plan) == 0 {
		return nil, usage(msgBatchEmpty)
	}
	return plan, nil
}

// planAction is line n's action: its JSON, its verb among batchVerbs, and its arguments as that
// verb's own grammar takes them.
func planAction(n int, text string) (planned, error) {
	refuse := func(why string) error {
		return usage(msgBatchLine, exits.Words(strconv.Itoa(n)), exits.Words(why))
	}
	var a batchAction
	dec := json.NewDecoder(strings.NewReader(text))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&a); err != nil {
		return planned{}, refuse("it is not one action as JSON with args and body: " + err.Error())
	}
	if dec.More() {
		return planned{}, refuse("it holds more than one JSON value")
	}
	if len(a.Args) == 0 || !slices.Contains(batchVerbs, a.Args[0]) {
		return planned{}, refuse("its args do not begin with one of " + strings.Join(batchVerbs, ", "))
	}
	if _, err := Parse(a.Args); err != nil {
		if ce, ok := errors.AsType[*exits.Error](err); ok {
			return planned{}, refuse(ce.Message)
		}
		return planned{}, refuse(err.Error())
	}
	return planned{line: n, args: a.Args, body: a.Body}, nil
}
