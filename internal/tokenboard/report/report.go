// Package report is the seat's side of the token board (Plan 00017 Phase 2): it reads the
// per-seat usage snapshot ccy places in the seat, through a Source, and projects it by allow-list
// into the closed answer of proto.TokensAnswer. The answer holds windows, the instant they were
// captured and a reason, and nothing else: an unknown field of the snapshot refuses the whole
// snapshot by the field's name, never copies it. The seam, snapshot.go, is the one file that reads
// raw bytes (the project_token_board_leak rule exempts it, and only for that clause); nothing here
// reads another file, the environment of a credential, or a process.
//
// The snapshot's shape is an assumption until ccy confirms it (Plan 00017, ccy issue 182): a JSON
// object with `captured_at` (a UTC instant) and `windows`, a list of `window` (5h or weekly),
// `percent` (an integer, 0 to 100) and `resets_at` (a UTC instant), integers only.
package report

import (
	"errors"
	"regexp"
	"strconv"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/tokenboard/leakcheck"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// DefaultMaxAge is D6's staleness threshold: a snapshot captured longer ago is reported stale.
const DefaultMaxAge = 15 * time.Minute

// maxSkew is how far ahead of the seat's clock a captured_at may be before the snapshot is
// refused as invalid.
const maxSkew = time.Minute

var (
	snapshotFields = []string{"captured_at", "windows"}
	windowFields   = []string{"window", "percent", "resets_at"}
	plainName      = regexp.MustCompile(`^[A-Za-z0-9_.:-]{1,24}$`)
)

// Reporter builds the seat's answer. Now is the clock (a fake in a test); MaxAge is the staleness
// threshold, DefaultMaxAge when zero.
type Reporter struct {
	Source Source
	Now    func() time.Time
	MaxAge time.Duration
}

// Result is the answer to send and the one line for the seat's log: a fixed sentence naming what
// was wrong, never a value, a path or an error's own text.
type Result struct {
	Answer proto.TokensAnswer
	Note   string
}

// Report reads the snapshot once and builds the answer: the windows when it is whole and fresh,
// else a reason (no-source, unreadable, invalid, stale) and no windows. Nothing is guessed.
func (r Reporter) Report() Result {
	now := time.Now()
	if r.Now != nil {
		now = r.Now()
	}
	maxAge := r.MaxAge
	if maxAge <= 0 {
		maxAge = DefaultMaxAge
	}
	if r.Source == nil {
		return reasoned(proto.TokensNoSource, now, "no usage snapshot is placed")
	}
	data, err := r.Source.Read()
	switch {
	case errors.Is(err, ErrNoSource):
		return reasoned(proto.TokensNoSource, now, "no usage snapshot is placed")
	case errors.Is(err, ErrTooLarge):
		return reasoned(proto.TokensInvalid, now, "the usage snapshot is over the size cap")
	case err != nil:
		return reasoned(proto.TokensUnreadable, now, "the usage snapshot cannot be read")
	}
	captured, windows, problem := project(data)
	if problem != "" {
		return reasoned(proto.TokensInvalid, now, problem)
	}
	if captured.After(now.Add(maxSkew)) {
		return reasoned(proto.TokensInvalid, now, "captured_at is in the future")
	}
	if age := now.Sub(captured); age > maxAge {
		return Result{
			Answer: proto.TokensAnswer{Reason: proto.TokensStale, ReadMs: captured.UnixMilli()},
			Note:   "the usage snapshot is stale: captured " + age.Round(time.Second).String() + " ago, over " + maxAge.String(),
		}
	}
	return Result{Answer: proto.TokensAnswer{Windows: windows, ReadMs: captured.UnixMilli()}}
}

func reasoned(reason string, now time.Time, note string) Result {
	return Result{Answer: proto.TokensAnswer{Reason: reason, ReadMs: now.UnixMilli()}, Note: note}
}

// project is the allow-list projection of the snapshot's bytes: the instant it was captured and
// its windows, or the one problem, named. Anything outside the allow-list refuses the snapshot.
func project(data []byte) (time.Time, []proto.TokensWindow, string) {
	doc, err := proto.Parse(data)
	if err != nil {
		var syntax *proto.SyntaxError
		if errors.As(err, &syntax) {
			return time.Time{}, nil, "the usage snapshot is not strict JSON: " + syntax.Error()
		}
		return time.Time{}, nil, "the usage snapshot is not strict JSON"
	}
	if doc.Kind() != proto.KindObject {
		return time.Time{}, nil, "the usage snapshot is not an object"
	}
	if problem := unknownField(doc, snapshotFields); problem != "" {
		return time.Time{}, nil, problem
	}
	capturedRaw, ok := doc.Get("captured_at")
	if !ok || capturedRaw.Kind() != proto.KindString {
		return time.Time{}, nil, "captured_at is missing or not a string"
	}
	captured, err := time.Parse(time.RFC3339, capturedRaw.Str())
	if err != nil || !endsInZ(capturedRaw.Str()) {
		return time.Time{}, nil, "captured_at is not a UTC instant (RFC 3339 ending in Z)"
	}
	rawWindows, ok := doc.Get("windows")
	if !ok || rawWindows.Kind() != proto.KindArray {
		return time.Time{}, nil, "windows is missing or not an array"
	}
	kept := make([]proto.Value, 0, len(rawWindows.Items()))
	for _, w := range rawWindows.Items() {
		if w.Kind() != proto.KindObject {
			return time.Time{}, nil, "a window is not an object"
		}
		if problem := unknownField(w, windowFields); problem != "" {
			return time.Time{}, nil, problem
		}
		kept = append(kept, copyAllowed(w, windowFields))
	}
	answer, problem := proto.ParseTokensObject(proto.Obj(
		proto.M("v", proto.Int(proto.WireMajor)), proto.M("windows", proto.Arr(kept...)), proto.M("read_ms", proto.Int(captured.UnixMilli()))))
	if problem != "" {
		return time.Time{}, nil, problem
	}
	if len(answer.Windows) == 0 {
		return time.Time{}, nil, "the usage snapshot holds no windows"
	}
	return captured.UTC(), answer.Windows, ""
}

// copyAllowed is v's members that are in allowed, in v's order.
func copyAllowed(v proto.Value, allowed []string) proto.Value {
	var members []proto.Member
	for _, m := range v.Members() {
		for _, a := range allowed {
			if m.Key == a {
				members = append(members, m)
			}
		}
	}
	return proto.Obj(members...)
}

func endsInZ(s string) bool { return len(s) > 0 && s[len(s)-1] == 'Z' }

// unknownField is the refusal naming the first member of obj outside allowed. The name is quoted
// only when it is short, plain and not shaped like a credential.
func unknownField(obj proto.Value, allowed []string) string {
	for _, m := range obj.Members() {
		known := false
		for _, a := range allowed {
			known = known || m.Key == a
		}
		if !known {
			return "unknown field " + quoted(m.Key)
		}
	}
	return ""
}

func quoted(s string) string {
	if _, leak := leakcheck.Leak(s); leak || !plainName.MatchString(s) {
		return "(withheld)"
	}
	return strconv.Quote(s)
}
