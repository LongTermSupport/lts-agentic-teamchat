package proto

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
)

// restartContent is a restart request's event content with this typed object.
func restartContent(obj string) string {
	return `{"msgtype":"m.notice","body":"restart","m.mentions":{},"teamchat.restart":` + obj + `}`
}

// restartReceiptContent is a restart receipt's event content with this typed object.
func restartReceiptContent(obj string) string {
	return `{"msgtype":"m.notice","body":"restart receipt","m.mentions":{},"teamchat.restart_receipt":` + obj + `}`
}

func restartObj(fields string) string {
	return `{"v":1,"target":"` + workerID + `"` + fields + `}`
}

func restartReceiptObj(fields string) string {
	return `{"v":1,"of":"` + pingEvent + `"` + fields + `}`
}

func TestDecodeRestartRequest(t *testing.T) {
	for name, obj := range map[string]string{"plain": restartObj(``), "with kit": restartObj(`,"kit":1`)} {
		c := mustDecode(t, MetaKeys, restartContent(obj))
		if c.Key != KeyRestart || c.Restart.Target != workerID {
			t.Errorf("%s: %+v", name, c)
		}
	}
	if c := mustDecode(t, MetaKeys, restartContent(restartObj(`,"kit":1`))); c.Kit != 1 {
		t.Errorf("kit %d", c.Kit)
	}
}

func TestDecodeRestartRequestRefuses(t *testing.T) {
	cases := map[string]struct{ obj, want string }{
		"target absent":      {`{"v":1}`, ReasonSchema},
		"target not string":  {`{"v":1,"target":1}`, ReasonSchema},
		"target a list":      {`{"v":1,"target":["` + workerID + `"]}`, ReasonSchema},
		"two targets":        {`{"v":1,"target":"` + workerID + `","targets":["` + coordID + `"]}`, ReasonSchema},
		"target empty":       {`{"v":1,"target":""}`, ReasonSchema},
		"target a localpart": {`{"v":1,"target":"myrepo.2+desk.podman"}`, ReasonSchema},
		"target a human":     {`{"v":1,"target":"` + aliceID + `"}`, ReasonSchema},
		"target the admin":   {`{"v":1,"target":"` + adminID + `"}`, ReasonSchema},
		"target too long":    {`{"v":1,"target":"@` + strings.Repeat("a", 300) + `:x"}`, ReasonSchema},
		"command":            restartCase(`,"command":"systemctl start x"`),
		"path":               restartCase(`,"path":"/etc"`),
		"environment":        restartCase(`,"env":{"A":"b"}`),
		"unknown field":      restartCase(`,"later":true`),
		"kit zero":           restartCase(`,"kit":0`),
		"v two":              {`{"v":2,"target":"` + workerID + `"}`, ReasonVersion},
		"features":           {`{"v":1,"features":["x"],"target":"` + workerID + `"}`, ReasonVersion},
	}
	for name, tc := range cases {
		if _, reason := decode(t, MetaKeys, restartContent(tc.obj)); reason != tc.want {
			t.Errorf("%s: reason %q, want %q", name, reason, tc.want)
		}
	}
	rel := `{"msgtype":"m.notice","body":"x","m.relates_to":{"m.in_reply_to":{"event_id":"` + replyEvent + `"}},"teamchat.restart":` + restartObj(``) + `}`
	if _, reason := decode(t, MetaKeys, rel); reason != ReasonSchema {
		t.Errorf("a related request: %q", reason)
	}
	if _, reason := decode(t, slices.Concat(MainKeys, ReportKeys, QuestionKeys), restartContent(restartObj(``))); reason != ReasonSchema {
		t.Errorf("a request outside meta: %q", reason)
	}
}

func restartCase(extra string) struct{ obj, want string } {
	return struct{ obj, want string }{restartObj(extra), ReasonSchema}
}

func TestDecodeRestartReceipt(t *testing.T) {
	ok := map[string]struct{ fields, outcome, reason string }{
		"done":             {`,"outcome":"done"`, RestartDone, ""},
		"already running":  {`,"outcome":"already-running"`, RestartAlreadyRunning, ""},
		"refused":          {`,"outcome":"refused","reason":"not-declared"`, RestartRefused, "not-declared"},
		"refused with kit": {`,"outcome":"refused","reason":"rate-window","kit":1`, RestartRefused, "rate-window"},
	}
	for name, tc := range ok {
		c := mustDecode(t, MetaKeys, restartReceiptContent(restartReceiptObj(tc.fields)))
		r := c.RestartReceipt
		if c.Key != KeyRestartReceipt || r.Of != pingEvent || r.Outcome != tc.outcome || r.Reason != tc.reason {
			t.Errorf("%s: %+v", name, c)
		}
	}
	bad := map[string]string{
		"of absent":         `{"v":1,"outcome":"done"}`,
		"of not an event":   `{"v":1,"of":"$x","outcome":"done"}`,
		"outcome absent":    restartReceiptObj(``),
		"outcome unknown":   restartReceiptObj(`,"outcome":"started"`),
		"refused no reason": restartReceiptObj(`,"outcome":"refused"`),
		"done reason":       restartReceiptObj(`,"outcome":"done","reason":"x"`),
		"running reason":    restartReceiptObj(`,"outcome":"already-running","reason":"x"`),
		"reason empty":      restartReceiptObj(`,"outcome":"refused","reason":""`),
		"reason spaces":     restartReceiptObj(`,"outcome":"refused","reason":"not declared"`),
		"reason upper":      restartReceiptObj(`,"outcome":"refused","reason":"Rate"`),
		"reason too long":   restartReceiptObj(`,"outcome":"refused","reason":"` + strings.Repeat("a", MaxRestartReason+1) + `"`),
		"reason not string": restartReceiptObj(`,"outcome":"refused","reason":1`),
		"unknown field":     restartReceiptObj(`,"outcome":"done","at":1`),
		"kit zero":          restartReceiptObj(`,"outcome":"done","kit":0`),
	}
	for name, obj := range bad {
		if _, reason := decode(t, MetaKeys, restartReceiptContent(obj)); reason != ReasonSchema {
			t.Errorf("%s: reason %q", name, reason)
		}
	}
	if _, reason := decode(t, MetaKeys, restartReceiptContent(`{"v":2,"of":"`+pingEvent+`","outcome":"done"}`)); reason != ReasonVersion {
		t.Errorf("v two: %q", reason)
	}
}

// The composed content is what the decoder takes, quiet, and refused when the decoder would
// refuse it; neither owes a receipt.
func TestRestartContentRoundTrips(t *testing.T) {
	req, err := RestartRequestContent(RestartRequest{Target: workerID})
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	c := mustDecode(t, MetaKeys, string(req.Compact()))
	if c.Restart.Target != workerID || c.Kit != KitLevel || at(t, req, "msgtype").Str() != MsgNotice || len(at(t, req, keyMentions).Members()) != 0 {
		t.Errorf("request %s decodes as %+v", req.Compact(), c)
	}
	if ReceiptOwed(req) != true {
		t.Error("a request is not owed a receipt by the reports loop guard")
	}
	for name, r := range map[string]RestartReceipt{
		"done":    {Of: pingEvent, Outcome: RestartDone},
		"running": {Of: pingEvent, Outcome: RestartAlreadyRunning},
		"refused": {Of: pingEvent, Outcome: RestartRefused, Reason: "not-declared"},
	} {
		content, err := RestartReceiptContent(r)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		got := mustDecode(t, MetaKeys, string(content.Compact()))
		if got.RestartReceipt != r || got.Kit != KitLevel || len(at(t, content, keyMentions).Members()) != 0 {
			t.Errorf("%s: %s decodes as %+v", name, content.Compact(), got)
		}
	}
	for name, bad := range map[string]RestartRequest{"no target": {}, "a localpart": {Target: "myrepo.2+desk.podman"}, "a human": {Target: aliceID}} {
		if _, err := RestartRequestContent(bad); refusalOf(err) != ReasonSchema {
			t.Errorf("%s: %v", name, err)
		}
	}
	for name, bad := range map[string]RestartReceipt{
		"bad of":            {Of: "$x", Outcome: RestartDone},
		"refused no reason": {Of: pingEvent, Outcome: RestartRefused},
		"done reason":       {Of: pingEvent, Outcome: RestartDone, Reason: "x"},
		"unknown outcome":   {Of: pingEvent, Outcome: "started"},
	} {
		if _, err := RestartReceiptContent(bad); refusalOf(err) != ReasonSchema {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// The meta room's judge: a restart request is the coordinator's alone; a restart receipt is
// decoded for no roster sender (the host posts it from an identity that is not a member, which
// the receipt's reader checks itself on the content this package decodes).
func TestVerdictMetaRestart(t *testing.T) {
	req := restartContent(restartObj(`,"kit":1`))
	rcpt := restartReceiptContent(restartReceiptObj(`,"outcome":"done","kit":1`))
	checkVerdicts(t, map[string]verdictCase{
		"request by coordinator": {workerID, PurposeMeta, event(coordID, 0, req), Fault, "", ""},
		"request by worker":      {workerID, PurposeMeta, event(lxcWorkerID, 0, req), Drop, ReasonRole, ""},
		"request by human":       {workerID, PurposeMeta, event(aliceID, 0, req), Drop, ReasonRole, ""},
		"request by admin":       {workerID, PurposeMeta, event(adminID, 0, req), Drop, ReasonRole, ""},
		"request by probe":       {workerID, PurposeMeta, event(probeID, 0, req), Drop, ReasonRole, ""},
		"request by parked":      {workerID, PurposeMeta, event(parkedID, 0, req), Drop, ReasonSender, ""},
		"request by stranger":    {workerID, PurposeMeta, event(UserID("bob", testServer), 0, req), Drop, ReasonSender, ""},
		"request by self":        {coordID, PurposeMeta, event(coordID, 0, req), Ignore, IgnoreSelf, ""},
		"request malformed":      {workerID, PurposeMeta, event(coordID, 0, restartContent(`{"v":1}`)), Drop, ReasonSchema, ""},
		"request in main":        {workerID, PurposeMain, event(coordID, 0, req), Drop, ReasonSchema, ""},
		"request in reports":     {workerID, PurposeReports, event(coordID, 0, req), Fault, "", ""},
		"receipt by human":       {workerID, PurposeMeta, event(aliceID, 0, rcpt), Drop, ReasonRole, ""},
		"receipt by admin":       {workerID, PurposeMeta, event(adminID, 0, rcpt), Drop, ReasonRole, ""},
		"receipt by coordinator": {workerID, PurposeMeta, event(coordID, 0, rcpt), Drop, ReasonRole, ""},
		"receipt by worker":      {coordID, PurposeMeta, event(workerID, 0, rcpt), Drop, ReasonRole, ""},
		"receipt by stranger":    {workerID, PurposeMeta, event(UserID("bob", testServer), 0, rcpt), Drop, ReasonSender, ""},
		"receipt in main":        {workerID, PurposeMain, event(coordID, 0, rcpt), Drop, ReasonSchema, ""},
	})
	v := judge(t, workerID, PurposeMeta).Judge(mustParse(t, event(coordID, 0, req)))
	if v.Content.Key != KeyRestart || v.Content.Restart.Target != workerID {
		t.Errorf("the request on the fault = %+v", v.Content)
	}
	j := judge(t, workerID, PurposeMeta)
	if _, owes := j.Bounce(v); owes {
		t.Error("a restart request owes a bounce")
	}
}

// The wire forms are frozen: a change to either is a change to a fixture the owner sees.
func TestRestartFixtures(t *testing.T) {
	req, err := RestartRequestContent(RestartRequest{Target: workerID})
	if err != nil {
		t.Fatal(err)
	}
	pinCorpus(t, "restart/request.json", indented(t, json.RawMessage(req.Compact())))
	for name, r := range map[string]RestartReceipt{
		"done":            {Of: pingEvent, Outcome: RestartDone},
		"already-running": {Of: pingEvent, Outcome: RestartAlreadyRunning},
		"refused":         {Of: pingEvent, Outcome: RestartRefused, Reason: "not-declared"},
	} {
		content, err := RestartReceiptContent(r)
		if err != nil {
			t.Fatal(err)
		}
		pinCorpus(t, "restart/receipt-"+name+".json", indented(t, json.RawMessage(content.Compact())))
	}
}

// JudgeRestart is the one check a restart request passes, on send and again at the host: the
// sender is the verified, non-parked coordinator; the target is a roster member, not the
// sender, not a coordinator, not parked; every refusal is a name.
func TestJudgeRestart(t *testing.T) {
	parkedWorker := testRoster(t)
	parkedWorker.Members[workerID] = RosterMember{Role: RoleWorker, HumanText: true, Parked: true}
	parkedCoord := testRoster(t)
	parkedCoord.Members[coordID] = RosterMember{Role: RoleCoordinator, HumanText: true, Parked: true}
	second := testRoster(t)
	second.Members[workerID] = RosterMember{Role: RoleCoordinator, HumanText: true}
	other := UserID("myrepo.9+desk.podman", testServer)
	cases := map[string]struct {
		roster Roster
		sender string
		target string
		want   string
	}{
		"control: a worker":     {testRoster(t), coordID, workerID, ""},
		"control: an lxc seat":  {testRoster(t), coordID, lxcWorkerID, ""},
		"sender a worker":       {testRoster(t), workerID, lxcWorkerID, RestartSenderNotCoordinator},
		"sender a human":        {testRoster(t), aliceID, workerID, RestartSenderNotCoordinator},
		"sender the admin":      {testRoster(t), adminID, workerID, RestartSenderNotCoordinator},
		"sender a stranger":     {testRoster(t), other, workerID, RestartSenderNotCoordinator},
		"sender empty":          {testRoster(t), "", workerID, RestartSenderNotCoordinator},
		"sender a parked coord": {parkedCoord, coordID, workerID, RestartSenderParked},
		"target not a member":   {testRoster(t), coordID, other, RestartTargetNotMember},
		"target a human":        {testRoster(t), coordID, aliceID, RestartTargetMalformed},
		"target the admin":      {testRoster(t), coordID, adminID, RestartTargetMalformed},
		"target empty":          {testRoster(t), coordID, "", RestartTargetMalformed},
		"target a localpart":    {testRoster(t), coordID, "myrepo.2+desk.podman", RestartTargetMalformed},
		"target the sender":     {testRoster(t), coordID, coordID, RestartTargetIsSender},
		"target a coordinator":  {second, coordID, workerID, RestartTargetCoordinator},
		"target parked":         {parkedWorker, coordID, workerID, RestartTargetParked},
	}
	for name, tc := range cases {
		reason, ok := JudgeRestart(tc.roster, tc.sender, RestartRequest{Target: tc.target})
		if reason != tc.want || ok != (tc.want == "") {
			t.Errorf("%s: %q %v, want %q", name, reason, ok, tc.want)
		}
		if reason != "" && (len(reason) > MaxRestartReason || !restartReasonRe.MatchString(reason)) {
			t.Errorf("%s: reason %q is not a receipt's reason", name, reason)
		}
	}
}

// Composer.Restart composes the request for the meta room and judges it first by JudgeRestart: a
// refusal is `role` for a sender's and `target` for a target's, its detail the check's name.
func TestComposeRestart(t *testing.T) {
	req := RestartRequest{Target: workerID}
	out, err := composer(t, coordID).Restart(req)
	if err != nil {
		t.Fatalf("a coordinator's request is refused: %v", err)
	}
	want, err := RestartRequestContent(req)
	if err != nil {
		t.Fatal(err)
	}
	if out.Purpose != PurposeMeta || string(out.Content.Compact()) != string(want.Compact()) {
		t.Errorf("composed purpose %q content %s, want meta and %s", out.Purpose, out.Content.Compact(), want.Compact())
	}
	if out.Forge != nil || out.DuplicateKey() != "" {
		t.Errorf("a restart has no forge check and no duplicate window: %v %q", out.Forge, out.DuplicateKey())
	}
	if v := receive(t, out, coordID, adminID); v.Outcome != Fault || v.Content.Restart != req {
		t.Errorf("the meta room's reader does not decode the composed request: %+v", v)
	}
	refusals := map[string]struct {
		self, target, reason, detail string
	}{
		"a worker sends":        {workerID, lxcWorkerID, ReasonRole, RestartSenderNotCoordinator},
		"the target is self":    {coordID, coordID, ReasonTarget, RestartTargetIsSender},
		"the target is a human": {coordID, aliceID, ReasonTarget, RestartTargetMalformed},
	}
	for name, c := range refusals {
		_, err := composer(t, c.self).Restart(RestartRequest{Target: c.target})
		refusedWith(t, name, err, c.reason)
		if re, ok := errors.AsType[*RefusalError](err); !ok || re.Detail != c.detail {
			t.Errorf("%s: detail %v, want %q", name, err, c.detail)
		}
	}
}
