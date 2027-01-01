package engine

import (
	"context"
	"errors"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/markup"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

const (
	msgMarkupRefused exits.Template = "the text holds {}, which cannot be expanded: {}; nothing was sent"
	msgPlainQuestion exits.Template = "the text names {} plainly, which its reader cannot click: write [[{}]], or put it in backticks if it is no question; nothing was sent"
	msgPlainUnheld   exits.Template = "the text names {} plainly, which its reader cannot click: write it in backticks ({}) if it is no question, or ask the coordinator to send the link; nothing was sent"
	msgHeadlineRef   exits.Template = "the headline names {}, and a headline holds no link: leave it out, or put it in backticks if it is no question; nothing was sent"

	reasonNoQuestion  = "there is no such question"
	reasonNotPosted   = "the question is not posted yet"
	reasonEmptyThread = "its thread holds no post yet, and a link to the question's root would not open the thread"
	reasonNoForge     = "issue links wait for the forge lookup (issue 75)"
)

// threadLinks resolves the markup's references for one team: a question to the link of the newest
// post in its thread, never its root (issue 506); an issue to nothing yet, which refuses the
// token, because a link nobody checked must not reach a human.
type threadLinks struct {
	st sendTeam
	x  *proto.QuestionIndex
}

func (l threadLinks) Question(n int) (string, error) {
	q, ok := l.x.Question(int64(n))
	switch {
	case !ok:
		return "", errors.New(reasonNoQuestion)
	case q.EventID == "" || l.st.roster.Rooms.Questions == "":
		return "", errors.New(reasonNotPosted)
	}
	target := threadTarget(q)
	if target == q.EventID {
		return "", errors.New(reasonEmptyThread)
	}
	return matrixLink(l.st.roster.Rooms.Questions, target, paths.ServerName(l.st.id)), nil
}

func (threadLinks) Issue(string, int) (string, error) {
	return "", errors.New(reasonNoForge)
}

// expandForHumans is text expanded when any addressee in to is a human, and as written when it
// is for agents alone: agent-to-agent text is never rewritten.
func (e *Engine) expandForHumans(ctx context.Context, st sendTeam, to []string, text string) (string, error) {
	for _, id := range to {
		if st.roster.IsHuman(id) {
			return e.expandMarkup(ctx, st, text)
		}
	}
	return text, nil
}

// expandOptional is the note of a verb that may carry none: no note is the empty string, and a
// given one is expanded as expandMarkup does.
func (e *Engine) expandOptional(ctx context.Context, st sendTeam, text *string) (string, error) {
	if text == nil {
		return "", nil
	}
	return e.expandMarkup(ctx, st, *text)
}

// expandAnswer is expandMarkup for a reply in questions. A text that only names questions is
// the answer to a top-level post (issue 159), which teamchat writes as links itself, so it is
// left as written.
func (e *Engine) expandAnswer(ctx context.Context, st sendTeam, text string) (string, error) {
	if _, naming := questionNames(text); naming {
		return text, nil
	}
	return e.expandMarkup(ctx, st, text)
}

// checkHeadline refuses a headline that names a question, by a token or by a plain number whose
// token would resolve: a headline is too short for a link.
func (e *Engine) checkHeadline(ctx context.Context, st sendTeam, headline string) error {
	if markup.HasTokens(headline) {
		return exits.New(exits.CodeBody, &st.id, msgHeadlineRef, exits.Said("a [[...]] token"))
	}
	bare := markup.BareQuestions(headline)
	if len(bare) == 0 {
		return nil
	}
	view, err := indexView(ctx, st)
	if err != nil {
		return err
	}
	links := threadLinks{st: st, x: view.Index}
	for _, n := range bare {
		if _, err := links.Question(n); err == nil {
			return exits.New(exits.CodeBody, &st.id, msgHeadlineRef, exits.Name(proto.QuestionName(n)))
		}
	}
	return nil
}

// readsQuestions is whether this member can tell which plain numbers name a question: the team has
// a questions room, and this member is the coordinator or the liaison, who alone hold it.
func readsQuestions(st sendTeam) bool {
	if st.roster.Rooms.Questions == "" {
		return false
	}
	if c, ok := st.roster.Coordinator(); ok && c == st.self {
		return true
	}
	l, ok := st.roster.Liaison()
	return ok && l == st.self
}

// expandMarkup is text with its markup tokens expanded, for a send a human reads. A text with no
// token and no plain question number is returned as written, without reading the question index.
// A token that cannot be resolved, and a plain number of a question whose token would resolve,
// refuse the whole send, naming it, before anything is composed. A seat that does not hold the
// index cannot tell which numbers name a question, so where the team has a questions room it is
// refused any plain number.
func (e *Engine) expandMarkup(ctx context.Context, st sendTeam, text string) (string, error) {
	var bare []int
	if st.roster.Rooms.Questions != "" {
		bare = markup.BareQuestions(text)
	}
	if len(bare) > 0 && !readsQuestions(st) {
		name := proto.QuestionName(bare[0])
		return "", exits.New(exits.CodeBody, &st.id, msgPlainUnheld, exits.Name(name), exits.Said("`"+name+"`"))
	}
	if len(bare) == 0 && !markup.HasTokens(text) {
		return text, nil
	}
	view, err := indexView(ctx, st)
	if err != nil {
		return "", err
	}
	links := threadLinks{st: st, x: view.Index}
	for _, n := range bare {
		if _, err := links.Question(n); err == nil {
			name := exits.Name(proto.QuestionName(n))
			return "", exits.New(exits.CodeBody, &st.id, msgPlainQuestion, name, name)
		}
	}
	out, err := markup.Expand(text, links)
	var te *markup.TokenError
	if errors.As(err, &te) {
		return "", exits.New(exits.CodeBody, &st.id, msgMarkupRefused, exits.Said(te.Token), exits.Said(te.Reason))
	}
	return out, err
}
