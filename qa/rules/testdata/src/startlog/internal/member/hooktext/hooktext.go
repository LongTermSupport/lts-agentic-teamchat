// Package hooktext stands for the lines a hook says to the session.
package hooktext

// Answer is a hook's answer.
type Answer struct{ Line []byte }

// Empty is no line at all.
func Empty() Answer { return Answer{} }

// Unread is a line saying a record did not read.
func Unread() string { return "unread" }
