// Package rolebranchgood names proto's role constants only where they are written, not branched on.
package rolebranchgood

import "fix/proto"

// Member is a roster-like value, written with a role.
type Member struct{ Role string }

func Written() Member { return Member{Role: proto.RoleWorker} }

func Returned() string { return proto.RoleCoordinator }

func Passed() string { return keep(proto.RoleWorker) }

func keep(s string) string { return s }

// A comparison of two variables, or against a literal that is no role, is no branch on a constant.
func Other(a, b string) bool { return a == b || a == "reviewer" }
