// Package report is the seat's side of the token board (Plan 00017 Phase 2): it reads the
// per-seat usage snapshot ccy places in the seat, through a Source, and projects it by allow-list
// into the closed answer of proto.TokensAnswer. The answer holds windows, the instant they were
// captured and a reason, and nothing else: an unknown field of the snapshot refuses the whole
// snapshot by the field's name, never copies it. The seam, snapshot.go, is the one file that reads
// raw bytes (the project_token_board_leak rule exempts it, and only for that clause); nothing here
// reads another file, the environment of a credential, or a process.
//
// The snapshot file is the contract agreed with ccy (Plan 00017, Dependencies): a JSON object with
// exactly `captured_at` (a UTC instant) and `windows`, and optionally `status` and `reason`. A
// window is `window` (5h or 7d), `percent` (a JSON number from 0 to 100 with at most two decimals,
// or null) and `reset` (a UTC instant or null); a null percent or reset is a window that is not
// read. `status` is the closed word ok or unavailable, and `reason` a plain string of at most 80
// characters that is checked and never forwarded: a gap goes on the bus as the closed reason
// `unreadable`. The file's 7d is the bus's weekly. Anything else, a repeated key included, refuses
// the whole file by name.
package report

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/tokenboard/leakcheck"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// DefaultMaxAge is D6's staleness threshold: a snapshot captured longer ago is reported stale.
const DefaultMaxAge = 15 * time.Minute

// maxSkew is how far ahead of the seat's clock a captured_at may be before the snapshot is
// refused as invalid.
const maxSkew = time.Minute

// MaxReasonChars is the most characters the snapshot's reason may hold.
const MaxReasonChars = 80

// maxDepth is how deeply the snapshot may nest; the contract needs three levels.
const maxDepth = 6

// The snapshot file's names, closed.
const (
	fileFive     = "5h"
	fileWeek     = "7d"
	statusOK     = "ok"
	statusNoData = "unavailable"
)

var (
	snapshotFields = []string{"captured_at", "windows", "status", "reason"}
	windowFields   = []string{"window", "percent", "reset"}
	fileWindows    = []string{fileFive, fileWeek}
	plainName      = regexp.MustCompile(`^[A-Za-z0-9_.:-]{1,24}$`)
)

// busWindow is the bus's name for a window of the file.
func busWindow(file string) string {
	if file == fileWeek {
		return proto.WindowWeekly
	}
	return proto.WindowFiveHour
}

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
	snap, problem := project(data)
	if problem != "" {
		return reasoned(proto.TokensInvalid, now, problem)
	}
	if snap.captured.After(now.Add(maxSkew)) {
		return reasoned(proto.TokensInvalid, now, "captured_at is in the future")
	}
	if age := now.Sub(snap.captured); age > maxAge {
		return Result{
			Answer: proto.TokensAnswer{Reason: proto.TokensStale, ReadMs: snap.captured.UnixMilli()},
			Note:   "the usage snapshot is stale: captured " + age.Round(time.Second).String() + " ago, over " + maxAge.String(),
		}
	}
	switch {
	case snap.unavailable:
		return gap(snap.captured, "the usage snapshot says it is unavailable")
	case len(snap.windows) == 0:
		return gap(snap.captured, "no window of the usage snapshot is read")
	}
	answer := proto.TokensAnswer{Windows: snap.windows, ReadMs: snap.captured.UnixMilli()}
	if problem := proto.TokensObjectProblem(answer.Encode()); problem != "" {
		return reasoned(proto.TokensInvalid, now, problem)
	}
	return Result{Answer: answer}
}

func reasoned(reason string, now time.Time, note string) Result {
	return Result{Answer: proto.TokensAnswer{Reason: reason, ReadMs: now.UnixMilli()}, Note: note}
}

// gap is a snapshot read whole that holds no figure to give: the closed reason unreadable, stamped
// with the instant it was captured.
func gap(captured time.Time, note string) Result {
	return Result{Answer: proto.TokensAnswer{Reason: proto.TokensUnreadable, ReadMs: captured.UnixMilli()}, Note: note}
}

// snapshotDoc is the allow-listed projection of the file: when it was captured, whether it says
// the usage is unavailable, and the windows it reads, already under the bus's names.
type snapshotDoc struct {
	captured    time.Time
	unavailable bool
	windows     []proto.TokensWindow
}

// project reads the snapshot's bytes into the projection, or names the one problem. Anything
// outside the allow-list, a repeated key, a window of another name and a figure outside the contract
// refuse the whole snapshot.
func project(data []byte) (snapshotDoc, string) {
	if problem := strictJSON(data); problem != "" {
		return snapshotDoc{}, problem
	}
	top, problem := members(data, snapshotFields)
	if problem != "" {
		return snapshotDoc{}, problem
	}
	var doc snapshotDoc
	if doc.captured, problem = capturedAt(top["captured_at"]); problem != "" {
		return snapshotDoc{}, problem
	}
	if doc.unavailable, problem = statusOf(top); problem != "" {
		return snapshotDoc{}, problem
	}
	if raw, ok := top["reason"]; ok {
		if problem := checkReason(raw); problem != "" {
			return snapshotDoc{}, problem
		}
	}
	raw, ok := top["windows"]
	if !ok || !bytes.HasPrefix(raw, []byte("[")) {
		return snapshotDoc{}, "windows is missing or not an array"
	}
	var items []json.RawMessage
	if err := json.Unmarshal(raw, &items); err != nil {
		return snapshotDoc{}, "windows is not an array"
	}
	seen := map[string]bool{}
	for _, item := range items {
		w, name, read, problem := windowOf(item)
		if problem != "" {
			return snapshotDoc{}, problem
		}
		if seen[name] {
			return snapshotDoc{}, "window " + quoted(name) + " is repeated"
		}
		seen[name] = true
		if read {
			doc.windows = append(doc.windows, w)
		}
	}
	if len(items) == 0 && !doc.unavailable {
		return snapshotDoc{}, "the usage snapshot holds no windows"
	}
	return doc, ""
}

// strictJSON refuses a document that is not one JSON value, or that repeats a key of an object, or
// nests deeper than the contract: encoding/json alone takes the last of a repeated key silently.
func strictJSON(data []byte) string {
	dec := json.NewDecoder(bytes.NewReader(data))
	if problem := walk(dec, 0); problem != "" {
		return problem
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return "the usage snapshot has content after its document"
	}
	return ""
}

func walk(dec *json.Decoder, depth int) string {
	tok, err := dec.Token()
	if err != nil {
		return "the usage snapshot is not a JSON document"
	}
	delim, isDelim := tok.(json.Delim)
	if !isDelim {
		return ""
	}
	if depth >= maxDepth {
		return "the usage snapshot nests too deeply"
	}
	seen := map[string]bool{}
	for dec.More() {
		if delim == '{' {
			keyTok, err := dec.Token()
			key, isString := keyTok.(string)
			if err != nil || !isString {
				return "the usage snapshot is not a JSON document"
			}
			if seen[key] {
				return "repeated field " + quoted(key)
			}
			seen[key] = true
		}
		if problem := walk(dec, depth+1); problem != "" {
			return problem
		}
	}
	if _, err := dec.Token(); err != nil {
		return "the usage snapshot is not a JSON document"
	}
	return ""
}

// members is the object's members by exact key, or the one problem: not an object, or a key
// outside allowed, the first by name in key order.
func members(data []byte, allowed []string) (map[string]json.RawMessage, string) {
	if !bytes.HasPrefix(bytes.TrimSpace(data), []byte("{")) {
		return nil, "the usage snapshot is not an object"
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, "the usage snapshot is not an object"
	}
	for _, key := range slices.Sorted(maps.Keys(m)) {
		if !slices.Contains(allowed, key) {
			return nil, "unknown field " + quoted(key)
		}
	}
	return m, ""
}

// text is the JSON string a raw value holds; ok is false for any other kind, null included.
func text(raw json.RawMessage) (string, bool) {
	if !bytes.HasPrefix(raw, []byte(`"`)) {
		return "", false
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return "", false
	}
	return s, true
}

func capturedAt(raw json.RawMessage) (time.Time, string) {
	s, ok := text(raw)
	if !ok {
		return time.Time{}, "captured_at is missing or not a string"
	}
	at, err := time.Parse(time.RFC3339, s)
	if err != nil || !endsInZ(s) {
		return time.Time{}, "captured_at is not a UTC instant (RFC 3339 ending in Z)"
	}
	return at.UTC(), ""
}

// statusOf is whether the snapshot says the usage is unavailable; an absent status is ok.
func statusOf(top map[string]json.RawMessage) (bool, string) {
	raw, ok := top["status"]
	if !ok {
		return false, ""
	}
	switch s, isString := text(raw); {
	case isString && s == statusOK:
		return false, ""
	case isString && s == statusNoData:
		return true, ""
	}
	return false, "status is not " + statusOK + " or " + statusNoData
}

// checkReason holds the snapshot's reason to its bound and to the credential-shape check. The
// reason is never returned: nothing of it is forwarded.
func checkReason(raw json.RawMessage) string {
	const problem = "reason is not a plain string of at most 80 characters"
	s, ok := text(raw)
	if !ok || !utf8.ValidString(s) || utf8.RuneCountInString(s) > MaxReasonChars {
		return problem
	}
	if slices.ContainsFunc([]rune(s), unicode.IsControl) {
		return problem
	}
	if _, leak := leakcheck.Leak(s); leak {
		return problem
	}
	return ""
}

// windowOf is one window of the file as the bus's window: its name in the file, whether it is read
// (a null percent or reset is not), or the one problem.
func windowOf(item json.RawMessage) (proto.TokensWindow, string, bool, string) {
	m, problem := members(item, windowFields)
	if problem != "" {
		return proto.TokensWindow{}, "", false, problem
	}
	name, ok := text(m["window"])
	if !ok {
		return proto.TokensWindow{}, "", false, "a window needs a window name"
	}
	if !slices.Contains(fileWindows, name) {
		return proto.TokensWindow{}, "", false, "window " + quoted(name) + " is not one of 5h, 7d"
	}
	percent, havePercent, problem := percentOf(m["percent"])
	if problem != "" {
		return proto.TokensWindow{}, "", false, problem
	}
	reset, haveReset, problem := resetOf(m["reset"])
	if problem != "" {
		return proto.TokensWindow{}, "", false, problem
	}
	w := proto.TokensWindow{Window: busWindow(name), Hundredths: percent, ResetsAt: reset}
	return w, name, havePercent && haveReset, ""
}

// percentOf is a window's percent in hundredths; read is false for null.
func percentOf(raw json.RawMessage) (int64, bool, string) {
	const problem = "percent is not a number from 0 to 100 with at most two decimals, or null"
	t := string(bytes.TrimSpace(raw))
	switch t {
	case "":
		return 0, false, "a window needs percent, or null"
	case "null":
		return 0, false, ""
	}
	h, ok := proto.ParsePercent(t)
	if !ok {
		return 0, false, problem
	}
	return h, true, ""
}

// resetOf is a window's reset instant; read is false for null.
func resetOf(raw json.RawMessage) (time.Time, bool, string) {
	switch t := string(bytes.TrimSpace(raw)); t {
	case "":
		return time.Time{}, false, "a window needs reset, or null"
	case "null":
		return time.Time{}, false, ""
	}
	s, ok := text(raw)
	if !ok {
		return time.Time{}, false, "reset is not a UTC instant (RFC 3339 ending in Z), or null"
	}
	at, err := time.Parse(time.RFC3339, s)
	if err != nil || !endsInZ(s) {
		return time.Time{}, false, "reset is not a UTC instant (RFC 3339 ending in Z), or null"
	}
	return at.UTC(), true, ""
}

func endsInZ(s string) bool { return len(s) > 0 && s[len(s)-1] == 'Z' }

func quoted(s string) string {
	if _, leak := leakcheck.Leak(s); leak || !plainName.MatchString(s) {
		return "(withheld)"
	}
	return strconv.Quote(s)
}
