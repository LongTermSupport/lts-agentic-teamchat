package markup

import (
	"slices"
	"testing"
)

func TestBareQuestionsAreThePlainNumbersOutsideCodeAndLinks(t *testing.T) {
	for text, want := range map[string][]int{
		"see Q54, and Q7.":                        {54, 7},
		"Q1,Q2 (Q3)":                              {1, 2, 3},
		"[[Q54]] and [[Q54|the Q54 one]]":         nil,
		"`Q54` and\n```\nQ55\n```\nQ56":           {56},
		"[Q54](https://x.example/Q55)":            nil,
		"at https://x.example/a?q=Q54 or <u Q55>": nil,
		"FAQ54 Q54x Q054 Q q54 repo#Q5 A_Q5":      nil,
	} {
		if got := BareQuestions(text); !slices.Equal(got, want) {
			t.Errorf("%q: %v, want %v", text, got, want)
		}
	}
}
