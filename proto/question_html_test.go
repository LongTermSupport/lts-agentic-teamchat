package proto

import (
	"strings"
	"testing"
)

// TestAQuestionsSectionsStayOutOfWhatComesBefore: whatever a section ends with, the next
// section's line stands alone and the options are a list of their own, numbered from 1
// (issue 225). It holds for a question and for its retitle.
func TestAQuestionsSectionsStayOutOfWhatComesBefore(t *testing.T) {
	for name, section := range map[string]string{
		"numbered list": "\n1. one\n2. two\n3. three",
		"bullet list":   "\n- one\n- two",
		"quote":         "\n> quoted",
		"open fence":    "\n```\ncode",
		"table":         "\n| a | b |\n|---|---|\n| 1 | 2 |",
	} {
		t.Run(name, func(t *testing.T) {
			text := "Licence\nContext: a repository\nQuestion: which of these?" + section +
				"\nWhy a human: decision\nOptions:\n1. MIT\n2. CC-BY"
			c := composer(t, coordID)
			out := mustSend(t)(c.Question(QuestionPost{Text: text}))
			standsAlone(t, "question", at(t, out.Content, keyFormattedBody).Str())

			r := newQuestionRoom(t, 0)
			r.post(qid('a'), coordID, 9000, questionPost(1, text, `,"why":"decision"`))
			c.Questions = r.index
			original := Event{
				ID: qid('a'), Type: MessageType, Sender: coordID,
				Content: mustParse(t, questionPost(1, text, `,"why":"decision"`)),
			}
			out = mustSend(t)(c.Retitle(RetitlePost{N: 1, Headline: "Which licence", Original: original}))
			standsAlone(t, "retitle", at(t, out.Content, keyNewContent, keyFormattedBody).Str())
		})
	}
}

func standsAlone(t *testing.T, name, html string) {
	t.Helper()
	for _, want := range []string{"<p>Why a human: decision</p>", "<p>Options:</p><ol><li>MIT</li><li>CC-BY</li></ol>"} {
		if !strings.Contains(html, want) {
			t.Errorf("%s: %q does not hold %q", name, html, want)
		}
	}
}
