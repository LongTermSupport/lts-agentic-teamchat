package report_test

import (
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/tokenboard/leakcheck"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/tokenboard/report"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

var now = time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)

func writeFile(t *testing.T, name, data string) {
	t.Helper()
	if err := os.WriteFile(name, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}

type fakeSource struct {
	data []byte
	err  error
}

func (f fakeSource) Read() ([]byte, error) { return f.data, f.err }

// win is one window of the snapshot file as ccy writes it: the file's names, 5h and 7d.
func win(name, percent, reset string) string {
	return `{"window":"` + name + `","percent":` + percent + `,"reset":` + reset + `}`
}

const (
	resetFive = `"2026-12-15T12:00:00Z"`
	resetWeek = `"2026-12-20T00:00:00Z"`
)

// file is a snapshot file captured at t with the given windows and extra top-level members.
func file(captured time.Time, windows, extra string) string {
	return `{"captured_at":"` + captured.UTC().Format(time.RFC3339) + `","windows":[` + windows + `]` + extra + `}`
}

func snapshot(captured time.Time) string {
	return file(captured, win("5h", "42", resetFive)+","+win("7d", "7", resetWeek), "")
}

func reporter(src report.Source) report.Reporter {
	return report.Reporter{Source: src, Now: func() time.Time { return now }, MaxAge: report.DefaultMaxAge}
}

func answerOf(data string) report.Result {
	return reporter(fakeSource{data: []byte(data)}).Report()
}

func TestDefaultMaxAgeIsD6(t *testing.T) {
	if report.DefaultMaxAge != 15*time.Minute {
		t.Fatalf("D6 is 15 minutes, got %s", report.DefaultMaxAge)
	}
}

// The file's 7d is the bus's weekly, and the file's percent is carried as hundredths.
func TestAFreshSnapshotIsProjected(t *testing.T) {
	captured := now.Add(-5 * time.Minute)
	res := reporter(fakeSource{data: []byte(snapshot(captured))}).Report()
	a := res.Answer
	if a.Reason != "" || len(a.Windows) != 2 || a.ReadMs != captured.UnixMilli() {
		t.Fatalf("answer %+v note %q", a, res.Note)
	}
	if a.Windows[0].Window != proto.WindowFiveHour || a.Windows[0].Hundredths != 4200 ||
		a.Windows[1].Window != proto.WindowWeekly || a.Windows[1].Hundredths != 700 {
		t.Fatalf("windows %+v", a.Windows)
	}
	if !a.Windows[1].ResetsAt.Equal(time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("reset %s", a.Windows[1].ResetsAt)
	}
	if problem := proto.TokensObjectProblem(a.Encode()); problem != "" {
		t.Fatalf("the projection is not a valid answer: %s", problem)
	}
}

func TestPercentIsANumberWithUpToTwoDecimals(t *testing.T) {
	good := map[string]int64{"25": 2500, "25.5": 2550, "25.55": 2555, "100": 10000, "100.0": 10000, "0": 0, "0.01": 1, "99.99": 9999}
	for text, want := range good {
		res := answerOf(file(now.Add(-time.Minute), win("5h", text, resetFive), ""))
		if res.Answer.Reason != "" || len(res.Answer.Windows) != 1 || res.Answer.Windows[0].Hundredths != want {
			t.Errorf("percent %s: answer %+v note %q, want %d hundredths", text, res.Answer, res.Note, want)
		}
	}
	for _, text := range []string{"100.01", "-0.01", "-1", "101", "25.555", "2.5e1", "2E1", "01", `"25"`, "true", "[]", "{}", ".5", "5."} {
		res := answerOf(file(now.Add(-time.Minute), win("5h", text, resetFive), ""))
		if res.Answer.Reason != proto.TokensInvalid || len(res.Answer.Windows) != 0 || !strings.Contains(res.Note, "percent") && !strings.Contains(res.Note, "not a JSON document") {
			t.Errorf("percent %s: answer %+v note %q, want invalid naming percent or the broken document", text, res.Answer, res.Note)
		}
	}
}

// A null percent or reset is a window that is not read: it is left out, and when no window is read
// the answer is the closed reason unreadable.
func TestANullPercentOrResetIsAnUnreadWindow(t *testing.T) {
	cases := map[string]struct {
		windows string
		want    []string
		reason  string
	}{
		"null percent":        {win("5h", "null", resetFive) + "," + win("7d", "7", resetWeek), []string{proto.WindowWeekly}, ""},
		"null reset":          {win("5h", "42", resetFive) + "," + win("7d", "7", "null"), []string{proto.WindowFiveHour}, ""},
		"both null in one":    {win("5h", "null", "null") + "," + win("7d", "7", resetWeek), []string{proto.WindowWeekly}, ""},
		"all windows unread":  {win("5h", "null", "null") + "," + win("7d", "null", "null"), nil, proto.TokensUnreadable},
		"one window unread":   {win("7d", "null", resetWeek), nil, proto.TokensUnreadable},
		"percent without end": {win("5h", "5", "null"), nil, proto.TokensUnreadable},
	}
	for name, c := range cases {
		res := answerOf(file(now.Add(-time.Minute), c.windows, ""))
		var got []string
		for _, w := range res.Answer.Windows {
			got = append(got, w.Window)
		}
		if res.Answer.Reason != c.reason || strings.Join(got, ",") != strings.Join(c.want, ",") {
			t.Errorf("%s: answer %+v note %q", name, res.Answer, res.Note)
		}
		if problem := proto.TokensObjectProblem(res.Answer.Encode()); problem != "" {
			t.Errorf("%s: not a valid answer: %s", name, problem)
		}
	}
}

func TestStatusIsAClosedWord(t *testing.T) {
	ok := answerOf(file(now.Add(-time.Minute), win("5h", "1", resetFive), `,"status":"ok"`))
	if ok.Answer.Reason != "" || len(ok.Answer.Windows) != 1 {
		t.Fatalf("status ok: %+v %q", ok.Answer, ok.Note)
	}
	// Unavailable is a gap, whatever windows come with it, and goes on the bus as unreadable.
	for name, windows := range map[string]string{"with a window": win("5h", "1", resetFive), "with none": "", "all null": win("5h", "null", "null")} {
		res := answerOf(file(now.Add(-time.Minute), windows, `,"status":"unavailable"`))
		if res.Answer.Reason != proto.TokensUnreadable || len(res.Answer.Windows) != 0 || res.Note == "" {
			t.Errorf("unavailable %s: %+v note %q", name, res.Answer, res.Note)
		}
	}
	for _, status := range []string{`"degraded"`, `"OK"`, `""`, `null`, `1`, `true`} {
		res := answerOf(file(now.Add(-time.Minute), win("5h", "1", resetFive), `,"status":`+status))
		if res.Answer.Reason != proto.TokensInvalid || !strings.Contains(res.Note, "status") {
			t.Errorf("status %s: %+v note %q", status, res.Answer, res.Note)
		}
	}
}

// The reason is a bounded plain string, checked and never forwarded: neither the answer nor the
// note carries it.
func TestReasonIsValidatedAndNeverForwarded(t *testing.T) {
	plain := "the usage service did not answer"
	for _, status := range []string{"ok", "unavailable"} {
		res := answerOf(file(now.Add(-time.Minute), win("5h", "1", resetFive), `,"status":"`+status+`","reason":"`+plain+`"`))
		emitted := string(res.Answer.Encode().Compact()) + res.Note
		if strings.Contains(emitted, plain) || strings.Contains(emitted, "usage service") {
			t.Errorf("status %s: the reason reached %q", status, emitted)
		}
		if (status == "ok") != (res.Answer.Reason == "") {
			t.Errorf("status %s: answer %+v", status, res.Answer)
		}
	}
	if res := answerOf(file(now.Add(-time.Minute), win("5h", "1", resetFive), `,"reason":"`+strings.Repeat("x", 80)+`"`)); res.Answer.Reason != "" {
		t.Errorf("80 characters is within the bound: %+v %q", res.Answer, res.Note)
	}
	secret := "sk-" + "ant-oat01-" + strings.Repeat("a1B2", 8)
	bad := map[string]string{
		"over the bound":      `"` + strings.Repeat("x", 81) + `"`,
		"a credential shape":  `"` + secret + `"`,
		"a path":              `"/home/u/.` + `claude/` + `.credentials.json"`,
		"a control character": `"a\nb"`,
		"not a string":        `5`,
		"null":                `null`,
	}
	for name, reason := range bad {
		res := answerOf(file(now.Add(-time.Minute), win("5h", "1", resetFive), `,"reason":`+reason))
		if res.Answer.Reason != proto.TokensInvalid || len(res.Answer.Windows) != 0 || !strings.Contains(res.Note, "reason") {
			t.Errorf("%s: %+v note %q", name, res.Answer, res.Note)
		}
		if strings.Contains(string(res.Answer.Encode().Compact())+res.Note, secret) {
			t.Errorf("%s: the credential reached the answer or the note", name)
		}
	}
}

func TestWindowNamesAreTheFilesAndAnyOtherRefusesTheFile(t *testing.T) {
	two := func(a, b string) string { return win(a, "1", resetFive) + "," + win(b, "1", resetWeek) }
	cases := map[string]string{
		"weekly is the bus's name": win("weekly", "1", resetFive),
		"monthly":                  win("monthly", "1", resetFive),
		"a duplicate":              two("5h", "5h"),
		"a duplicate 7d":           two("7d", "7d"),
		"upper case":               win("5H", "1", resetFive),
		"a window without a name":  `{"percent":1,"reset":` + resetFive + `}`,
		"a name that is a number":  `{"window":5,"percent":1,"reset":` + resetFive + `}`,
	}
	for name, windows := range cases {
		res := answerOf(file(now.Add(-time.Minute), windows, ""))
		if res.Answer.Reason != proto.TokensInvalid || len(res.Answer.Windows) != 0 || res.Note == "" {
			t.Errorf("%s: %+v note %q", name, res.Answer, res.Note)
		}
	}
	if res := answerOf(file(now.Add(-time.Minute), win("weekly", "1", resetFive), "")); !strings.Contains(res.Note, `window "weekly"`) {
		t.Errorf("the refusal names the window: %q", res.Note)
	}
	if res := answerOf(file(now.Add(-time.Minute), two("5h", "5h"), "")); !strings.Contains(res.Note, `window "5h" is repeated`) {
		t.Errorf("the refusal names the repeat: %q", res.Note)
	}
}

func TestStaleIsByCapturedAtAgainstTheInjectedClock(t *testing.T) {
	edge := now.Add(-report.DefaultMaxAge)
	if a := reporter(fakeSource{data: []byte(snapshot(edge))}).Report().Answer; a.Reason != "" {
		t.Fatalf("exactly at the threshold is fresh: %+v", a)
	}
	old := now.Add(-report.DefaultMaxAge - time.Second)
	res := reporter(fakeSource{data: []byte(snapshot(old))}).Report()
	if res.Answer.Reason != proto.TokensStale || len(res.Answer.Windows) != 0 || res.Answer.ReadMs != old.UnixMilli() {
		t.Fatalf("answer %+v", res.Answer)
	}
	if !strings.Contains(res.Note, "stale") {
		t.Fatalf("note %q", res.Note)
	}
}

func TestACapturedAtInTheFutureIsInvalid(t *testing.T) {
	res := reporter(fakeSource{data: []byte(snapshot(now.Add(time.Hour)))}).Report()
	if res.Answer.Reason != proto.TokensInvalid || !strings.Contains(res.Note, "captured_at") {
		t.Fatalf("answer %+v note %q", res.Answer, res.Note)
	}
}

func TestNoSourceAndUnreadableAreDistinct(t *testing.T) {
	at := `"captured_at":"2026-12-15T09:59:00Z"`
	cases := map[string]struct {
		src  report.Source
		want string
	}{
		"nil source":         {nil, proto.TokensNoSource},
		"no such source":     {fakeSource{err: report.ErrNoSource}, proto.TokensNoSource},
		"wrapped no source":  {fakeSource{err: errors.Join(errors.New("x"), report.ErrNoSource)}, proto.TokensNoSource},
		"a failing read":     {fakeSource{err: errors.New("disk on fire")}, proto.TokensUnreadable},
		"too large":          {fakeSource{err: report.ErrTooLarge}, proto.TokensInvalid},
		"an empty snapshot":  {fakeSource{data: nil}, proto.TokensInvalid},
		"not JSON":           {fakeSource{data: []byte("<html>")}, proto.TokensInvalid},
		"a JSON array":       {fakeSource{data: []byte("[]")}, proto.TokensInvalid},
		"content after":      {fakeSource{data: []byte(`{` + at + `,"windows":[]} {}`)}, proto.TokensInvalid},
		"no windows":         {fakeSource{data: []byte(`{` + at + `,"windows":[]}`)}, proto.TokensInvalid},
		"windows null":       {fakeSource{data: []byte(`{` + at + `,"windows":null}`)}, proto.TokensInvalid},
		"windows absent":     {fakeSource{data: []byte(`{` + at + `}`)}, proto.TokensInvalid},
		"reset not UTC":      {fakeSource{data: []byte(`{` + at + `,"windows":[` + win("5h", "1", `"2026-12-15T12:00:00+01:00"`) + `]}`)}, proto.TokensInvalid},
		"reset not a string": {fakeSource{data: []byte(`{` + at + `,"windows":[` + win("5h", "1", `5`) + `]}`)}, proto.TokensInvalid},
		"reset absent":       {fakeSource{data: []byte(`{` + at + `,"windows":[{"window":"5h","percent":1}]}`)}, proto.TokensInvalid},
		"percent absent":     {fakeSource{data: []byte(`{` + at + `,"windows":[{"window":"5h","reset":` + resetFive + `}]}`)}, proto.TokensInvalid},
		"captured_at absent": {fakeSource{data: []byte(`{"windows":[` + win("5h", "1", resetFive) + `]}`)}, proto.TokensInvalid},
		"captured_at local":  {fakeSource{data: []byte(`{"captured_at":"2026-12-15T10:59:00+01:00","windows":[]}`)}, proto.TokensInvalid},
		"a repeated key":     {fakeSource{data: []byte(`{` + at + `,"captured_at":"2026-12-15T09:58:00Z","windows":[` + win("5h", "1", resetFive) + `]}`)}, proto.TokensInvalid},
		"a repeated window key": {
			fakeSource{data: []byte(`{` + at + `,"windows":[{"window":"5h","percent":1,"percent":2,"reset":` + resetFive + `}]}`)},
			proto.TokensInvalid,
		},
		"a key in another case": {fakeSource{data: []byte(`{` + at + `,"Windows":[` + win("5h", "1", resetFive) + `]}`)}, proto.TokensInvalid},
		"the old reset name":    {fakeSource{data: []byte(`{` + at + `,"windows":[{"window":"5h","percent":1,"resets_at":` + resetFive + `}]}`)}, proto.TokensInvalid},
	}
	for name, c := range cases {
		res := reporter(c.src).Report()
		if res.Answer.Reason != c.want || len(res.Answer.Windows) != 0 {
			t.Errorf("%s: answer %+v note %q, want reason %s", name, res.Answer, res.Note, c.want)
		}
		if res.Note == "" {
			t.Errorf("%s: no note for the stderr line", name)
		}
		if problem := proto.TokensObjectProblem(res.Answer.Encode()); problem != "" {
			t.Errorf("%s: answer is not valid: %s", name, problem)
		}
	}
}

// A snapshot with fields beyond the allow-list is refused by the field's name, and nothing of it,
// the credential-shaped value or the credential-shaped field name, reaches the answer or the note.
func TestExtraFieldsNeverReachTheAnswer(t *testing.T) {
	secret := "sk-" + "ant-oat01-" + strings.Repeat("a1B2", 8)
	path := "/home/u/." + "claude/" + "." + "credentials.json"
	at := `"captured_at":"2026-12-15T09:59:00Z"`
	ok := win("5h", "1", resetFive)
	cases := map[string]string{
		"extra value":   `{` + at + `,"session":"` + secret + `","windows":[` + ok + `]}`,
		"extra path":    `{` + at + `,"file":"` + path + `","windows":[` + ok + `]}`,
		"extra in win":  `{` + at + `,"windows":[{"window":"5h","percent":1,"reset":` + resetFive + `,"note":"` + secret + `"}]}`,
		"secret name":   `{` + at + `,"` + secret + `":1,"windows":[` + ok + `]}`,
		"secret window": `{` + at + `,"windows":[` + win(secret, "1", resetFive) + `]}`,
	}
	for name, data := range cases {
		res := answerOf(data)
		if res.Answer.Reason != proto.TokensInvalid {
			t.Errorf("%s: answer %+v", name, res.Answer)
		}
		emitted := string(res.Answer.Encode().Compact()) + res.Note
		for _, planted := range []string{secret, path, "credentials"} {
			if strings.Contains(emitted, planted) {
				t.Errorf("%s: %q reached %q", name, planted, emitted)
			}
		}
		if shape, found := leakcheck.ValueLeak(res.Answer.Encode()); found {
			t.Errorf("%s: leakcheck finds %s in the answer", name, shape)
		}
		if shape, found := leakcheck.Leak(res.Note); found {
			t.Errorf("%s: leakcheck finds %s in the note", name, shape)
		}
	}
	if res := answerOf(cases["extra in win"]); !strings.Contains(res.Note, `unknown field "note"`) {
		t.Errorf("the refusal names the field: %q", res.Note)
	}
	if res := answerOf(`{` + at + `,"windows":[` + ok + `],"status":"ok","extra":1}`); !strings.Contains(res.Note, `unknown field "extra"`) {
		t.Errorf("an unknown field beside status: %q", res.Note)
	}
}

func TestSourceFromEnv(t *testing.T) {
	for _, word := range []string{"TOKEN", "SECRET", "PASSWORD", "CREDENTIAL", "KEY", "AUTH", "BEARER", "COOKIE", "OAUTH"} {
		if strings.Contains(strings.ToUpper(report.SnapshotEnv), word) {
			t.Fatalf("the variable %s carries the credential word %s", report.SnapshotEnv, word)
		}
	}
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	if got := reporter(report.SourceFromEnv(env(nil))).Report().Answer.Reason; got != proto.TokensNoSource {
		t.Fatalf("an unset variable is no-source, got %q", got)
	}
	if got := reporter(report.SourceFromEnv(env(map[string]string{report.SnapshotEnv: ""}))).Report().Answer.Reason; got != proto.TokensNoSource {
		t.Fatalf("an empty variable is no-source, got %q", got)
	}
	dir := t.TempDir()
	file := dir + "/usage.json"
	writeFile(t, file, snapshot(now.Add(-time.Minute)))
	res := reporter(report.SourceFromEnv(env(map[string]string{report.SnapshotEnv: file}))).Report()
	if res.Answer.Reason != "" || len(res.Answer.Windows) != 2 {
		t.Fatalf("answer %+v note %q", res.Answer, res.Note)
	}
}

func TestFileSource(t *testing.T) {
	dir := t.TempDir()
	if _, err := (report.FileSource{Path: dir + "/absent.json"}).Read(); !errors.Is(err, report.ErrNoSource) {
		t.Fatalf("an absent file is ErrNoSource, got %v", err)
	}
	if _, err := (report.FileSource{Path: dir}).Read(); err == nil || errors.Is(err, report.ErrNoSource) {
		t.Fatalf("a directory is an unreadable source, got %v", err)
	}
	big := dir + "/big.json"
	writeFile(t, big, strings.Repeat("x", report.MaxSnapshotBytes+1))
	if _, err := (report.FileSource{Path: big}).Read(); !errors.Is(err, report.ErrTooLarge) {
		t.Fatalf("an oversized file is ErrTooLarge, got %v", err)
	}
}
