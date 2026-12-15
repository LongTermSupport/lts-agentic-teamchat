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

func snapshot(captured time.Time) string {
	return `{"captured_at":"` + captured.UTC().Format(time.RFC3339) + `","windows":[` +
		`{"window":"5h","percent":42,"resets_at":"2026-12-15T12:00:00Z"},` +
		`{"window":"weekly","percent":7,"resets_at":"2026-12-20T00:00:00Z"}]}`
}

func reporter(src report.Source) report.Reporter {
	return report.Reporter{Source: src, Now: func() time.Time { return now }, MaxAge: report.DefaultMaxAge}
}

func TestDefaultMaxAgeIsD6(t *testing.T) {
	if report.DefaultMaxAge != 15*time.Minute {
		t.Fatalf("D6 is 15 minutes, got %s", report.DefaultMaxAge)
	}
}

func TestAFreshSnapshotIsProjected(t *testing.T) {
	captured := now.Add(-5 * time.Minute)
	res := reporter(fakeSource{data: []byte(snapshot(captured))}).Report()
	a := res.Answer
	if a.Reason != "" || len(a.Windows) != 2 || a.ReadMs != captured.UnixMilli() {
		t.Fatalf("answer %+v note %q", a, res.Note)
	}
	if a.Windows[0].Window != "5h" || a.Windows[0].Percent != 42 || a.Windows[1].Window != "weekly" {
		t.Fatalf("windows %+v", a.Windows)
	}
	if problem := proto.TokensObjectProblem(a.Encode()); problem != "" {
		t.Fatalf("the projection is not a valid answer: %s", problem)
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
		"a float percent":    {fakeSource{data: []byte(`{"captured_at":"2026-12-15T09:59:00Z","windows":[{"window":"5h","percent":4.5,"resets_at":"2026-12-15T12:00:00Z"}]}`)}, proto.TokensInvalid},
		"no windows":         {fakeSource{data: []byte(`{"captured_at":"2026-12-15T09:59:00Z","windows":[]}`)}, proto.TokensInvalid},
		"percent over":       {fakeSource{data: []byte(`{"captured_at":"2026-12-15T09:59:00Z","windows":[{"window":"5h","percent":101,"resets_at":"2026-12-15T12:00:00Z"}]}`)}, proto.TokensInvalid},
		"window name":        {fakeSource{data: []byte(`{"captured_at":"2026-12-15T09:59:00Z","windows":[{"window":"monthly","percent":1,"resets_at":"2026-12-15T12:00:00Z"}]}`)}, proto.TokensInvalid},
		"repeated window":    {fakeSource{data: []byte(`{"captured_at":"2026-12-15T09:59:00Z","windows":[{"window":"5h","percent":1,"resets_at":"2026-12-15T12:00:00Z"},{"window":"5h","percent":1,"resets_at":"2026-12-15T12:00:00Z"}]}`)}, proto.TokensInvalid},
		"reset not UTC":      {fakeSource{data: []byte(`{"captured_at":"2026-12-15T09:59:00Z","windows":[{"window":"5h","percent":1,"resets_at":"2026-12-15T12:00:00+01:00"}]}`)}, proto.TokensInvalid},
		"captured_at absent": {fakeSource{data: []byte(`{"windows":[{"window":"5h","percent":1,"resets_at":"2026-12-15T12:00:00Z"}]}`)}, proto.TokensInvalid},
		"captured_at local":  {fakeSource{data: []byte(`{"captured_at":"2026-12-15T10:59:00+01:00","windows":[]}`)}, proto.TokensInvalid},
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
	cases := map[string]string{
		"extra value":   `{"captured_at":"2026-12-15T09:59:00Z","session":"` + secret + `","windows":[{"window":"5h","percent":1,"resets_at":"2026-12-15T12:00:00Z"}]}`,
		"extra path":    `{"captured_at":"2026-12-15T09:59:00Z","file":"` + path + `","windows":[{"window":"5h","percent":1,"resets_at":"2026-12-15T12:00:00Z"}]}`,
		"extra in win":  `{"captured_at":"2026-12-15T09:59:00Z","windows":[{"window":"5h","percent":1,"resets_at":"2026-12-15T12:00:00Z","note":"` + secret + `"}]}`,
		"secret name":   `{"captured_at":"2026-12-15T09:59:00Z","` + secret + `":1,"windows":[{"window":"5h","percent":1,"resets_at":"2026-12-15T12:00:00Z"}]}`,
		"secret window": `{"captured_at":"2026-12-15T09:59:00Z","windows":[{"window":"` + secret + `","percent":1,"resets_at":"2026-12-15T12:00:00Z"}]}`,
	}
	for name, data := range cases {
		res := reporter(fakeSource{data: []byte(data)}).Report()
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
	res := reporter(fakeSource{data: []byte(cases["extra in win"])}).Report()
	if !strings.Contains(res.Note, `unknown field "note"`) {
		t.Errorf("the refusal names the field: %q", res.Note)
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
