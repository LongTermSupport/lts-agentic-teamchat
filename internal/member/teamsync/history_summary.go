package teamsync

import (
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/records"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/team"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// withSummary is a liaison's read of the reports room given with its summary (Plan 00004 Task
// 3.1): the fact that ends the items, before the window record of a window read. A read of any
// other room is given as it is.
func (t *Team) withSummary(q team.HistoryQuery, out []records.Record) []records.Record {
	switch q.Room {
	case proto.PurposeReports:
		if q.Shape {
			return out
		}
	default:
		return out
	}
	text := t.summaryText(reportFacts(out))
	f := records.Fact{Team: t.cfg.Team, Fact: records.FactSummary, Text: &text}
	if n := len(out); n > 0 {
		if _, ok := out[n-1].(records.Window); ok {
			return append(out[:n-1:n-1], f, out[n-1])
		}
	}
	return append(out, f)
}

// reportFacts are the reports a read gave, as the summary takes them.
func reportFacts(out []records.Record) []proto.ReportFact {
	var facts []proto.ReportFact
	for _, r := range out {
		h, ok := r.(records.History)
		if !ok {
			continue
		}
		if p, ok := h.Item.(records.Peer); ok {
			facts = append(facts, proto.ReportFact{Sender: p.From, Body: p.Text, Ms: p.SentMS})
		}
	}
	return facts
}

// summaryText is the summary of the thread index as it stands and the reports given, at the
// clock's now.
func (t *Team) summaryText(reports []proto.ReportFact) string {
	q := t.qget()
	if !q.ready() || q.idx == nil {
		s := proto.BuildSummary(nil, reports, t.cfg.Clock.WallMS())
		s.QuestionsUnknown = true
		return s.Text()
	}
	return proto.BuildSummary(q.idx.Questions(), reports, t.cfg.Clock.WallMS()).Text()
}
