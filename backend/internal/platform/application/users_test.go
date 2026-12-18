package application_test

import (
	"testing"

	"stds/backend/internal/platform/application/usecase"
	"stds/backend/internal/platform/domain"
)

// The domain cannot import the role list, so it names the administrator
// role itself; the two must stay equal.
func TestDomainAdminRoleIsTheAdminRole(t *testing.T) {
	if domain.AdminRole != string(usecase.RoleAdmin) {
		t.Errorf("domain.AdminRole = %q, usecase.RoleAdmin = %q", domain.AdminRole, usecase.RoleAdmin)
	}
}
