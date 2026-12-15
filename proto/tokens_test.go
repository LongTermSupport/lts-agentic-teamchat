package proto

import (
	"slices"
	"strings"
	"testing"
	"time"
)

const tokensGood = `{"v":1,"windows":[{"window":"5h","percent_hundredths":4200,"resets_at":"2026-12-15T10:00:00Z"},` +
	`{"window":"weekly","percent_hundredths":700,"resets_at":"2026-12-20T00:00:00Z"}],"read_ms":1765000000000}`

func tokensObj(t *testing.T, s string) Value {
	t.Helper()
	v, err := Parse([]byte(s))
	if err != nil {
		t.Fatalf("test object: %v", err)
	}
	return v
}

func TestTokensVerbRow(t *testing.T) {
	v, ok := Verbs[VerbTokens]
	if !ok || VerbTokens != "tokens" {
		t.Fatal("no tokens verb row")
	}
	if v.Ref != Forbidden || v.Relation != Forbidden || !v.ExpectsAnswer || v.External {
		t.Fatalf("row = %+v", v)
	}
	if !v.SentBy(SenderCoordinator) || v.SentBy(SenderWorker) || v.SentBy(SenderProbe) || v.SentBy(SenderHuman) {
		t.Fatal("tokens is the coordinator's ping alone")
	}
	if got, ok := PingDeadlineMs(1000, VerbTokens, DefaultLimits()); !ok || got != 1000+DefaultLimits().AckTimeoutS*1000 {
		t.Fatalf("deadline %d %v", got, ok)
	}
}

func TestTokensAnswerDecodesAndRoundTrips(t *testing.T) {
	a, problem := ParseTokensObject(tokensObj(t, tokensGood))
	if problem != "" {
		t.Fatalf("problem %q", problem)
	}
	if len(a.Windows) != 2 || a.Windows[0].Window != WindowFiveHour || a.Windows[0].Hundredths != 4200 ||
		!a.Windows[0].ResetsAt.Equal(time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)) ||
		a.Windows[1].Window != WindowWeekly || a.ReadMs != 1765000000000 || a.Reason != "" {
		t.Fatalf("answer = %+v", a)
	}
	if problem := TokensObjectProblem(a.Encode()); problem != "" {
		t.Fatalf("an encoded answer is refused: %s", problem)
	}
	again, problem := ParseTokensObject(a.Encode())
	if problem != "" || len(again.Windows) != 2 || again.ReadMs != a.ReadMs {
		t.Fatalf("round trip %+v %q", again, problem)
	}
}

func TestParsePercentCarriesTwoDecimalsAsReceived(t *testing.T) {
	cases := []struct {
		in   string
		want int64
		ok   bool
	}{
		{"25", 2500, true},
		{"25.5", 2550, true},
		{"25.55", 2555, true},
		{"100", 10000, true},
		{"100.00", 10000, true},
		{"0", 0, true},
		{"0.01", 1, true},
		{"100.01", 10001, false},
		{"-0.01", 1, false},
		{"-0", 0, false},
		{"25.555", 0, false},
		{"1e1", 0, false},
		{"1E1", 0, false},
		{"025", 0, false},
		{"", 0, false},
		{".5", 0, false},
		{"5.", 0, false},
		{"null", 0, false},
		{"+5", 0, false},
		{"101", 10100, false},
	}
	for _, c := range cases {
		got, ok := ParsePercent(c.in)
		if ok != c.ok || ok && got != c.want {
			t.Errorf("ParsePercent(%q) = %d, %v; want %d, %v", c.in, got, ok, c.want, c.ok)
		}
	}
	if _, err := Parse([]byte(`{"percent_hundredths":25.5}`)); err == nil {
		t.Error("the bus decoder refuses a decimal number: the figure travels as integer hundredths")
	}
	for h, want := range map[int64]string{0: "0", 5: "0.05", 50: "0.5", 2550: "25.5", 2555: "25.55", 10000: "100", -1: "-0.01"} {
		if got := FormatHundredths(h); got != want {
			t.Errorf("FormatHundredths(%d) = %q, want %q", h, got, want)
		}
	}
}

func TestTokensReasonAnswers(t *testing.T) {
	for _, reason := range TokensReasons {
		a := TokensAnswer{Reason: reason, ReadMs: 5}
		if problem := TokensObjectProblem(a.Encode()); problem != "" {
			t.Errorf("reason %s refused: %s", reason, problem)
		}
	}
	if !slices.Contains(TokensReasons, "no-source") {
		t.Fatal("no-source is a reason")
	}
}

func TestTokensObjectRefusalsAreNamed(t *testing.T) {
	win := func(w, p, r string) string {
		return `{"window":"` + w + `","percent_hundredths":` + p + `,"resets_at":"` + r + `"}`
	}
	obj := func(windows, extra string) string {
		return `{"v":1,"windows":[` + windows + `],"read_ms":5` + extra + `}`
	}
	ok5 := win("5h", "1", "2026-12-15T10:00:00Z")
	cases := map[string]struct{ in, want string }{
		"unknown field":        {obj(ok5, `,"extra":1`), `unknown field "extra"`},
		"unknown window field": {obj(`{"window":"5h","percent_hundredths":1,"resets_at":"2026-12-15T10:00:00Z","x":1}`, ``), `unknown field "x"`},
		"old percent field":    {obj(`{"window":"5h","percent":1,"resets_at":"2026-12-15T10:00:00Z"}`, ``), `unknown field "percent"`},
		"window name":          {obj(win("monthly", "1", "2026-12-15T10:00:00Z"), ``), `window "monthly"`},
		"duplicate window":     {obj(ok5+","+ok5, ``), `window "5h" is repeated`},
		"percent over":         {obj(win("5h", "10100", "2026-12-15T10:00:00Z"), ``), "percent 101 is"},
		"percent just over":    {obj(win("5h", "10001", "2026-12-15T10:00:00Z"), ``), "percent 100.01"},
		"percent just under":   {obj(win("5h", "-1", "2026-12-15T10:00:00Z"), ``), "percent -0.01"},
		"percent under":        {obj(win("5h", "-100", "2026-12-15T10:00:00Z"), ``), "percent -1 is"},
		"percent null":         {obj(win("5h", "null", "2026-12-15T10:00:00Z"), ``), "percent_hundredths"},
		"reset not an instant": {obj(win("5h", "1", "tomorrow"), ``), "resets_at"},
		"reset not UTC":        {obj(win("5h", "1", "2026-12-15T10:00:00+02:00"), ``), "resets_at"},
		"reset lowercase z":    {obj(win("5h", "1", "2026-12-15t10:00:00z"), ``), "resets_at"},
		"no read time":         {`{"v":1,"windows":[]}`, "read_ms"},
		"negative read time":   {`{"v":1,"windows":[],"read_ms":-1}`, "read_ms"},
		"reason unknown":       {`{"v":1,"windows":[],"read_ms":5,"reason":"because"}`, `reason "because"`},
		"reason with windows":  {obj(ok5, `,"reason":"stale"`), "reason and windows"},
		"neither":              {`{"v":1,"windows":[],"read_ms":5}`, "no windows and no reason"},
		"windows not array":    {`{"v":1,"windows":{},"read_ms":5}`, "windows"},
		"window not object":    {`{"v":1,"windows":[1],"read_ms":5}`, "window"},
		"percent not int":      {obj(`{"window":"5h","percent_hundredths":"1","resets_at":"2026-12-15T10:00:00Z"}`, ``), "percent_hundredths"},
		"a name field":         {obj(ok5, `,"name":"token-A"`), `unknown field "name"`},
		"windows absent":       {`{"v":1,"read_ms":5,"reason":"stale"}`, "windows"},
	}
	for name, c := range cases {
		got := TokensObjectProblem(tokensObj(t, c.in))
		if got == "" || !strings.Contains(got, c.want) {
			t.Errorf("%s: problem %q, want it to name %q", name, got, c.want)
		}
	}
	three := obj(ok5+","+win("weekly", "1", "2026-12-15T10:00:00Z")+","+win("5h", "1", "2026-12-15T10:00:00Z"), ``)
	if got := TokensObjectProblem(tokensObj(t, three)); !strings.Contains(got, "at most 2 windows") {
		t.Errorf("a third window: %q", got)
	}
	if got := TokensObjectProblem(Str("x")); got == "" {
		t.Error("a non-object")
	}
}

// A refused field name is a string the sender chose; one shaped like a credential is never echoed.
func TestTokensUnknownFieldNameIsNotEchoedWhenCredentialShaped(t *testing.T) {
	secret := "sk-ant-" + strings.Repeat("a1B2", 10)
	got := TokensObjectProblem(tokensObj(t, `{"v":1,"windows":[],"read_ms":5,"reason":"stale","`+secret+`":1}`))
	if got == "" || strings.Contains(got, secret) {
		t.Fatalf("problem %q", got)
	}
	if !strings.Contains(got, "unknown field") {
		t.Fatalf("problem %q does not say an unknown field", got)
	}
}

func TestTokensOversizedObjectIsRefused(t *testing.T) {
	big := `{"v":1,"windows":[],"read_ms":5,"reason":"stale","pad":"` + strings.Repeat("x", MaxTokensObject) + `"}`
	got := TokensObjectProblem(tokensObj(t, big))
	if !strings.Contains(got, "bytes") || !strings.Contains(got, "at most") {
		t.Fatalf("problem %q", got)
	}
	content := `{"body":"x","m.relates_to":` + tokensAnswerRel() + `,"teamchat.tokens":` + big + `}`
	if _, reason := DecodeContent(tokensObj(t, content), TokensKeys); reason != ReasonSize {
		t.Fatalf("reason %q, want size", reason)
	}
}

func tokensAnswerRel() string {
	return `{"rel_type":"m.thread","event_id":"` + replyEvent + `","is_falling_back":true,"m.in_reply_to":{"event_id":"` + replyEvent + `"}}`
}

func TestTokensContentDecode(t *testing.T) {
	content := `{"body":"tokens","m.relates_to":` + tokensAnswerRel() + `,"teamchat.tokens":` + tokensGood + `}`
	c, reason := DecodeContent(tokensObj(t, content), TokensKeys)
	if reason != "" || c.Key != KeyTokens || len(c.Tokens.Windows) != 2 {
		t.Fatalf("decode %q %+v", reason, c)
	}
	if _, reason := DecodeContent(tokensObj(t, content), MainKeys); reason != "" {
		t.Fatalf("the main room takes a tokens answer: %q", reason)
	}
	noRel := `{"body":"tokens","teamchat.tokens":` + tokensGood + `}`
	if _, reason := DecodeContent(tokensObj(t, noRel), TokensKeys); reason != ReasonSchema {
		t.Fatalf("an answer outside the answer form: %q", reason)
	}
	bad := `{"body":"tokens","m.relates_to":` + tokensAnswerRel() + `,"teamchat.tokens":{"v":1,"windows":[],"read_ms":5,"x":1}}`
	if _, reason := DecodeContent(tokensObj(t, bad), TokensKeys); reason != ReasonSchema {
		t.Fatalf("an unknown field: %q", reason)
	}
}

func TestJudgeTokensAnswer(t *testing.T) {
	r := testRoster(t)
	r.Members[probeID] = RosterMember{Role: RoleProbe}
	if err := JudgeTokensAnswer(r, coordID); err != nil {
		t.Errorf("coordinator: %v", err)
	}
	if err := JudgeTokensAnswer(r, workerID); err != nil {
		t.Errorf("worker: %v", err)
	}
	cases := map[string]struct{ sender, want string }{
		"stranger": {UserID("nobody.9+x.podman", testServer), "not a member"},
		"human":    {aliceID, "human"},
		"probe":    {probeID, "probe"},
		"parked":   {parkedID, "parked"},
		"admin":    {AdminID(testServer), "not a member"},
	}
	for name, c := range cases {
		err := JudgeTokensAnswer(r, c.sender)
		if err == nil || !strings.Contains(err.Error(), c.sender) || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want it to name the sender and %q", name, err, c.want)
		}
	}
}

func TestComposerTokensAnswer(t *testing.T) {
	answer := TokensAnswer{Reason: TokensNoSource, ReadMs: 5}
	out, err := composer(t, workerID).TokensAnswer(answer, replyEvent)
	if err != nil {
		t.Fatalf("compose: %v", err)
	}
	c, reason := DecodeContent(out.Content, TokensKeys)
	if reason != "" || c.Tokens.Reason != TokensNoSource || !c.Relation.IsAnswer() || c.Relation.Root != replyEvent {
		t.Fatalf("decode %q %+v", reason, c)
	}
	if out.Purpose != PurposeMain || out.DuplicateKey() != "" {
		t.Fatalf("outgoing %+v", out)
	}
	if _, err := composer(t, coordID).TokensAnswer(answer, replyEvent); err != nil {
		t.Errorf("a coordinator answers too: %v", err)
	}
	for name, c := range map[string]struct {
		self, answers string
		answer        TokensAnswer
		reason        string
	}{
		"a human":         {aliceID, replyEvent, answer, ReasonSender},
		"the probe":       {probeID, replyEvent, answer, ReasonTarget},
		"not an event":    {workerID, "nope", answer, ReasonTarget},
		"an empty answer": {workerID, replyEvent, TokensAnswer{ReadMs: 5}, ReasonSchema},
	} {
		_, err := composer(t, c.self).TokensAnswer(c.answer, c.answers)
		refusedWith(t, name, err, c.reason)
	}
}
