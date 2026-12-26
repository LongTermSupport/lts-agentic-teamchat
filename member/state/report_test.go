package state

import (
	"errors"
	"strings"
	"testing"
	"unicode/utf8"
)

const reportApplied = `{"v":1,"run":"` + sampleRun + `","started_ms":1760000000000,"seat":"alpha/2","handle":"repo.2+site.podman",` +
	`"link":"running","why":null,"last_sync_ok_ms":1760000000000,"down":null,"pending":0,"delivery":"socket",` +
	`"desired":{"generation":3,"state":"applied","code":null},"store":"ok","needs_relaunch":false,"model_verdict":null}`

// TestReportCarriesTheModelVerdict holds Plan 00003 Task 3.3 unit 1: a report carries the keeper's
// model verdict as one optional key, null for a launch without a floor, and a report written
// before the key existed is read with it null, so a host updated first still reads a running
// session's report.
func TestReportCarriesTheModelVerdict(t *testing.T) {
	for _, word := range []string{VerdictOK, VerdictUnverified, VerdictBelow} {
		r, err := DecodeReport([]byte(edit(t, reportApplied, `"model_verdict":null`, `"model_verdict":"`+word+`"`)))
		if err != nil || r.ModelVerdict == nil || *r.ModelVerdict != word {
			t.Errorf("a report with model_verdict %q = %+v, %v", word, r, err)
		}
	}
	for name, doc := range map[string]string{
		"no model_verdict": strings.Replace(reportApplied, `,"model_verdict":null`, "", 1),
		"neither it nor down": strings.Replace(strings.Replace(reportApplied, `,"model_verdict":null`, "", 1),
			`"down":null,`, "", 1),
	} {
		r, err := DecodeReport([]byte(doc))
		if err != nil || r.ModelVerdict != nil || r.Down != nil {
			t.Errorf("a report with %s = %+v, %v", name, r, err)
		}
	}
	twice := strings.Replace(reportApplied, `"model_verdict":null`, `"model_verdict":null,"model_verdict":null`, 1)
	if _, err := DecodeReport([]byte(twice)); !errors.Is(err, ErrInvalid) {
		t.Errorf("a report with model_verdict twice was read: %v", err)
	}
	refusesAll(t, reportFile, reportApplied, DecodeReport, []refusal{
		{`"model_verdict":null`, `"model_verdict":"SECRET"`, CodeSchema},
		{`"model_verdict":null`, `"model_verdict":""`, CodeSchema},
		{`"model_verdict":null`, `"MODEL_VERDICT":null`, CodeSchema},
	})
}

func TestDecodeReport(t *testing.T) {
	refused := edit(t, reportApplied, `"state":"applied","code":null`, `"state":"refused","code":"missing"`)
	accepts(t, DecodeReport, reportApplied, refused,
		edit(t, reportApplied, `"last_sync_ok_ms":1760000000000`, `"last_sync_ok_ms":null`),
		edit(t, edit(t, reportApplied, `"alpha/2"`, `"alpha/lead"`), `repo.2+`, `repo.lead+`),
		edit(t, edit(t, reportApplied, `"store":"ok"`, `"store":"refused"`), `"delivery":"socket"`, `"delivery":"none"`),
		edit(t, reportApplied, `"why":null`, `"why":"launch-failed"`),
		edit(t, reportApplied, `"link":"running","why":null`, `"link":"failed","why":"crash-loop"`),
		edit(t, reportApplied, `"link":"running","why":null`, `"link":"failed","why":"config"`),
		// R60: a team the link has down names its cause; one never answered has no sync time.
		edit(t, edit(t, reportApplied, `"down":null`, `"down":"the homeserver did not answer (dial tcp: i/o timeout)"`),
			`"last_sync_ok_ms":1760000000000`, `"last_sync_ok_ms":null`),
		edit(t, reportApplied, `"down":null`, `"down":"`+strings.Repeat("d", MaxDown-2)+`"`))
	for _, code := range []string{CodeJSON, CodeSchema, CodeVersion, CodeSeat} {
		accepts(t, DecodeReport, edit(t, refused, `"missing"`, `"`+code+`"`))
	}
	r, err := DecodeReport([]byte(reportApplied))
	if err != nil || r.Seat.Team.String() != "alpha" || r.Seat.Seat != "2" {
		t.Fatalf("DecodeReport = %+v, %v", r, err)
	}
	// A keeper built before R60 writes no "down": the host reads it as null, so a host updated
	// before a running session's image still reads that session's report.
	legacy, err := DecodeReport([]byte(strings.Replace(reportApplied, `"down":null,`, "", 1)))
	if err != nil || legacy.Down != nil || legacy.LastSyncOKMS == nil {
		t.Fatalf("DecodeReport of a report without down = %+v, %v", legacy, err)
	}
	if _, err := DecodeReport([]byte(strings.Replace(reportApplied, `"down":null,`, `"down":null,"down":null,`, 1))); !errors.Is(err, ErrInvalid) {
		t.Errorf("a report with down twice was read: %v", err)
	}
	strictRefusals(t, reportFile, reportApplied, "pending", MaxReport, DecodeReport)
	refusesAll(t, reportFile, reportApplied, DecodeReport, []refusal{
		{`"started_ms":1760000000000`, `"started_ms":-1`, CodeSchema},
		{`"alpha/2"`, `"alpha"`, CodeSchema},
		{`"alpha/2"`, `"SECRET/2"`, CodeSchema},
		{`"alpha/2"`, `"admin/2"`, CodeSchema},
		{`"alpha/2"`, `"alpha/SECRET"`, CodeSchema},
		{`"alpha/2"`, `"alpha/2/3"`, CodeSchema},
		{`"repo.2+site.podman"`, `"SECRET"`, CodeSchema},
		{`"repo.2+site.podman"`, `"repo.3+site.podman"`, CodeSchema},
		{`"running"`, `"SECRET"`, CodeSchema},
		{`"last_sync_ok_ms":1760000000000`, `"last_sync_ok_ms":-424242`, CodeSchema},
		{`"pending":0`, `"pending":-1`, CodeSchema},
		{`"pending":0`, `"pending":2049`, CodeSchema},
		{`"socket"`, `"SECRET"`, CodeSchema},
		{`"generation":3`, `"generation":-1`, CodeSchema},
		{`"state":"applied"`, `"state":"SECRET"`, CodeSchema},
		{`"code":null`, `"code":"json"`, CodeSchema},
		{`"store":"ok"`, `"store":"SECRET"`, CodeSchema},
		{`"needs_relaunch":false`, `"needs_relaunch":null`, CodeSchema},
		{`"desired":{"generation":3,"state":"applied","code":null}`, `"desired":null`, CodeSchema},
		{`"down":null`, `"down":""`, CodeSchema},
		{`"down":null`, `"down":"` + strings.Repeat("d", MaxDown-1) + `"`, CodeSchema},
		// The bound is the written form's: one escaped character is six bytes there.
		{`"down":null`, `"down":"` + strings.Repeat("<", (MaxDown+5)/6) + `"`, CodeSchema},
		// A report without down is a pre-R60 keeper's and is read (above); another case is not.
		{`"down":null,`, `"DOWN":null,`, CodeSchema},
	})
	refusesAll(t, reportFile, refused, DecodeReport, []refusal{
		{`"code":"missing"`, `"code":null`, CodeSchema},
		{`"code":"missing"`, `"code":"SECRET"`, CodeSchema},
	})
}

// TestReportCap holds the largest report.json within its cap.
func TestReportCap(t *testing.T) {
	big := "9007199254740991"
	doc := edit(t, reportApplied, `"alpha/2"`, `"`+longTeam(0)+`/`+strings.Repeat("a", 12)+`"`)
	doc = edit(t, doc, `"repo.2+site.podman"`, `"`+strings.Repeat("r", 48)+"."+strings.Repeat("a", 12)+"+"+strings.Repeat("s", 63)+`.podman"`)
	doc = edit(t, doc, `"link":"running","why":null`, `"link":"restarting","why":"launch-failed"`)
	doc = edit(t, doc, `"generation":3`, `"generation":`+big)
	doc = edit(t, doc, `"pending":0`, `"pending":2048`)
	doc = edit(t, doc, `"state":"applied","code":null`, `"state":"refused","code":"version"`)
	doc = edit(t, doc, `"down":null`, `"down":"`+strings.Repeat("d", MaxDown-2)+`"`)
	if len(doc) > MaxReport/2 {
		t.Fatalf("the largest report.json is %d bytes", len(doc))
	}
	accepts(t, DecodeReport, doc)
}

// A report written before "down" and "model_verdict" existed is read up to MaxReport bytes, though
// the members the read adds make it longer: the cap it is read by grows with each, and a byte more
// than MaxReport is refused.
func TestALegacyReportIsReadUpToTheCapOfItsOwnWrittenSize(t *testing.T) {
	legacy := strings.Replace(strings.Replace(reportApplied, `,"model_verdict":null`, "", 1), `"down":null,`, "", 1)
	atCap := legacy + strings.Repeat(" ", MaxReport-len(legacy))
	if _, err := DecodeReport([]byte(atCap)); err != nil {
		t.Errorf("a legacy report of exactly %d bytes was refused: %v", MaxReport, err)
	}
	if _, err := DecodeReport([]byte(atCap + " ")); !errors.Is(err, ErrInvalid) {
		t.Errorf("a legacy report of %d bytes was read: %v", MaxReport+1, err)
	}
	oneKey := strings.Replace(reportApplied, `,"model_verdict":null`, "", 1)
	if _, err := DecodeReport([]byte(oneKey + strings.Repeat(" ", MaxReport-len(oneKey)))); err != nil {
		t.Errorf("a report of exactly %d bytes lacking model_verdict was refused: %v", MaxReport, err)
	}
}

// R60: a down cause is clipped to what report.json takes, by its written form, never inside a
// character; a short one is kept whole, and an empty one is the generic cause.
func TestClipDownKeepsTheWrittenFormWithinItsBound(t *testing.T) {
	if got := ClipDown("dial tcp: i/o timeout"); got != "dial tcp: i/o timeout" {
		t.Errorf("a short cause = %q", got)
	}
	if got := ClipDown(""); got != DownNoAnswer {
		t.Errorf("an empty cause = %q", got)
	}
	for _, long := range []string{strings.Repeat("a", 2*MaxDown), strings.Repeat("<", MaxDown), strings.Repeat("é", MaxDown)} {
		got := ClipDown(long)
		n, err := writtenSize(got)
		check(t, err)
		if n > MaxDown || !utf8.ValidString(got) || !strings.HasPrefix(long, got) || len(got) == 0 {
			t.Errorf("%.8q... clipped to %d written bytes: %.8q", long, n, got)
		}
	}
}

func TestSeatRef(t *testing.T) {
	ref := SeatRef{Team: teamID(t), Seat: "lead"}
	text, err := ref.MarshalText()
	check(t, err)
	var back SeatRef
	if back.UnmarshalText(text) != nil || back != ref || string(text) != "alpha/lead" {
		t.Fatalf("SeatRef round trip = %q, %+v", text, back)
	}
	for _, bad := range []SeatRef{{Team: teamID(t)}, {Team: teamID(t), Seat: "0"}, {Seat: "2"}} {
		if _, err := bad.MarshalText(); !errors.Is(err, errSeatRef) {
			t.Errorf("%+v encoded: %v", bad, err)
		}
	}
}

func TestReportRoundTrip(t *testing.T) {
	r, err := DecodeReport([]byte(reportApplied))
	check(t, err)
	roundTrips(t, r, MaxReport, DecodeReport)
}
