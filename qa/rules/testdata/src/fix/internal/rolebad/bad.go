// Package rolebad compares roles by their literals.
package rolebad

func Equal(role string) bool {
	return role == "coordinator" // want `role named by a literal \(project_role_literal\)`
}

func NotEqual(role string) bool {
	return "worker" != role // want `role named by a literal \(project_role_literal\)`
}

func Switch(role string) int {
	switch role {
	case "probe": // want `role named by a literal \(project_role_literal\)`
		return 1
	}
	return 0
}
