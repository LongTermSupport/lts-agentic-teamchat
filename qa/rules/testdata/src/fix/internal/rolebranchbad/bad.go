// Package rolebranchbad branches on, and defaults to, proto's role constants.
package rolebranchbad

import "fix/proto"

func Equal(role string) bool {
	return role == proto.RoleWorker // want `a role branched on or defaulted by proto's role constant \(project_role_branch\)`
}

func NotEqual(role string) bool {
	return proto.RoleCoordinator != role // want `a role branched on or defaulted by proto's role constant \(project_role_branch\)`
}

func Switch(role string) int {
	switch role {
	case proto.RoleCoordinator: // want `a role branched on or defaulted by proto's role constant \(project_role_branch\)`
		return 1
	case proto.RoleWorker: // want `a role branched on or defaulted by proto's role constant \(project_role_branch\)`
		return 2
	}
	return 0
}

func Default(isCoordinator bool) string {
	role := proto.RoleWorker // want `a role branched on or defaulted by proto's role constant \(project_role_branch\)`
	if isCoordinator {
		role = proto.RoleCoordinator // want `a role branched on or defaulted by proto's role constant \(project_role_branch\)`
	}
	return role
}
