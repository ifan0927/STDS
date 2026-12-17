// Package catalog links every module so that cross-module checks and
// generated documents (error codes, permission matrix) see all of them.
// When a module gains a domain or application package, add it here.
package catalog

import (
	platformapp "stds/backend/internal/platform/application"
	"stds/backend/internal/platform/application/usecase"
	"stds/backend/internal/platform/domain"
)

// ErrorCodes returns every registered domain error code.
func ErrorCodes() []domain.Code {
	return domain.RegisteredCodes()
}

// UseCases builds every module's use cases with deps and returns their
// descriptors.
func UseCases(deps *usecase.Deps) []usecase.Descriptor {
	platformapp.NewService(deps)
	return usecase.Registered()
}
