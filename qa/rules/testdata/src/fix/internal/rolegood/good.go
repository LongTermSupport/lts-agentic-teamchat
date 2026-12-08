// Package rolegood names roles by constants and uses other literals freely.
package rolegood

const roleWorker = "worker"

func ByConstant(role string) bool {
	return role == roleWorker
}

func OtherLiteral(kind string) bool {
	return kind == "reviewer"
}

// A literal that is only assigned or passed is no comparison.
func Assigned() string {
	role := "coordinator"
	return role
}
