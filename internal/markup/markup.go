// Package markup is the agent markup of issue 63: terse reference tokens an agent writes and
// teamchat validates and expands into full links before a human reads the text.
//
// A token is double square brackets so ordinary prose never matches by accident:
//
//	[[Q158]]            a question's thread, linked to its newest message
//	[[Q158|words]]      the same link under other words
//	[[#159]]            an issue in the team's declared forge repository
//	[[owner/repo#159]]  an issue in a named repository
//
// A bare Q158 or #159 is never rewritten (BareQuestions finds the first, for a caller that
// refuses it); code spans and fenced code blocks are never touched. A token that cannot be resolved refuses the whole text, naming the token, so
// a link nobody checked never reaches a human.
package markup

import (
	"fmt"
	"strconv"
	"strings"
)

// Resolver turns a reference into the URL a human opens. It is the only thing that knows the
// team, so a fake stands in for it in tests; a lookup that cannot reach its verdict returns an
// error, never a guess.
type Resolver interface {
	// Question is the link to the newest message of question n's thread.
	Question(n int) (string, error)
	// Issue is the URL of issue n in repo ("owner/repo"), or in the team's declared repository
	// when repo is empty.
	Issue(repo string, n int) (string, error)
}

// TokenError is a refusal naming the token that could not be expanded.
type TokenError struct {
	// Token is the token as the author wrote it, brackets included.
	Token string
	// Reason is why it could not be expanded.
	Reason string
}

func (e *TokenError) Error() string {
	return "markup: " + e.Token + ": " + e.Reason
}

// Expand returns text with every token outside code replaced by its link, or the first
// refusal and no text.
func Expand(text string, r Resolver) (string, error) {
	cache := map[string]string{}
	return walk(text, func(token, inner string) (string, error) {
		return expandToken(token, inner, r, cache)
	})
}

// HasTokens reports whether text holds a token outside code.
func HasTokens(text string) bool {
	found := false
	if _, err := walk(text, func(token, _ string) (string, error) {
		found = true
		return token, nil
	}); err != nil {
		return false
	}
	return found
}

// reference is a parsed token body.
type reference struct {
	question int
	repo     string
	issue    int
	label    string
}

func expandToken(token, inner string, r Resolver, cache map[string]string) (string, error) {
	ref, words, hasWords, err := parse(inner)
	if err != nil {
		return "", &TokenError{Token: token, Reason: err.Error()}
	}
	if hasWords && words == "" {
		return "", &TokenError{Token: token, Reason: "the words after | are empty"}
	}
	url, ok := cache[ref.label]
	if !ok {
		url, err = resolve(ref, r)
		if err != nil {
			return "", &TokenError{Token: token, Reason: err.Error()}
		}
		cache[ref.label] = url
	}
	text := ref.label
	if hasWords {
		text = words
	}
	return "[" + text + "](<" + url + ">)", nil
}

func resolve(ref reference, r Resolver) (string, error) {
	if ref.question > 0 {
		return r.Question(ref.question)
	}
	return r.Issue(ref.repo, ref.issue)
}

// parse reads a token body: the reference, then optionally | and the words.
func parse(inner string) (ref reference, words string, hasWords bool, err error) {
	body, words, hasWords := strings.Cut(inner, "|")
	if strings.ContainsAny(words, "[]<>`") {
		return reference{}, "", false, fmt.Errorf("the words may not hold a bracket, an angle bracket or a backtick")
	}
	switch {
	case isQuestionRef(body):
		n, err := number(body[1:])
		if err != nil {
			return reference{}, "", false, err
		}
		return reference{question: n, label: body}, words, hasWords, nil
	case strings.HasPrefix(body, "#"):
		n, err := number(body[1:])
		if err != nil {
			return reference{}, "", false, err
		}
		return reference{issue: n, label: body}, words, hasWords, nil
	}
	repo, num, ok := strings.Cut(body, "#")
	if !ok || !repoName(repo) {
		return reference{}, "", false, fmt.Errorf("not a Q number, #issue or owner/repo#issue")
	}
	n, err := number(num)
	if err != nil {
		return reference{}, "", false, err
	}
	return reference{repo: repo, issue: n, label: body}, words, hasWords, nil
}

// isQuestionRef is whether body is Q followed by digits only, so an owner whose name starts with
// Q (Quick-org/x#5) is read as a repository, not a question.
func isQuestionRef(body string) bool {
	if len(body) < 2 || body[0] != 'Q' {
		return false
	}
	for i := 1; i < len(body); i++ {
		if body[i] < '0' || body[i] > '9' {
			return false
		}
	}
	return true
}

// number is a positive decimal without a leading zero, at most nine digits.
func number(s string) (int, error) {
	if s == "" || len(s) > 9 || s[0] == '0' {
		return 0, fmt.Errorf("%q is not a positive number", s)
	}
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return 0, fmt.Errorf("%q is not a positive number", s)
		}
	}
	return strconv.Atoi(s)
}

// repoName is "owner/repo", each part of letters, digits, dot, dash and underscore.
func repoName(s string) bool {
	owner, repo, ok := strings.Cut(s, "/")
	return ok && namePart(owner) && namePart(repo)
}

func namePart(s string) bool {
	if s == "" {
		return false
	}
	for i := range len(s) {
		c := s[i]
		switch {
		case 'a' <= c && c <= 'z', 'A' <= c && c <= 'Z', '0' <= c && c <= '9', c == '.', c == '-', c == '_':
		default:
			return false
		}
	}
	return true
}
