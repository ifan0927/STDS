package usecase

import "slices"

// Role is a job function assigned to people. Assignments live in the
// database; what each role may do is decided only by the matrix below.
type Role string

// Action names one use case permission: "<module>.<resource>.<verb>".
type Action string

// Roles. The business role list is not decided yet; admin is the bootstrap
// role for system administration.
const (
	RoleAdmin Role = "admin"
)

// Actions.
const (
	ActionProfileView Action = "platform.profile.view"
)

// matrix maps each action to the roles allowed to perform it.
// This file is a protected path: changes need the owner's review.
var matrix = map[Action][]Role{
	ActionProfileView: {RoleAdmin},
}

// Allowed reports whether any of roles may perform action.
func Allowed(roles []Role, action Action) bool {
	for _, r := range matrix[action] {
		if slices.Contains(roles, r) {
			return true
		}
	}
	return false
}

// AllowedActions lists the actions roles may perform, sorted.
func AllowedActions(roles []Role) []Action {
	var out []Action
	for a := range matrix {
		if Allowed(roles, a) {
			out = append(out, a)
		}
	}
	slices.Sort(out)
	return out
}

// Matrix returns a copy of the permission matrix for generated documents.
func Matrix() map[Action][]Role {
	out := make(map[Action][]Role, len(matrix))
	for a, rs := range matrix {
		out[a] = slices.Clone(rs)
	}
	return out
}
