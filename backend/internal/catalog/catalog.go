// Package catalog links every module so that cross-module checks and
// generated documents (error codes, permission matrix) see all of them.
// When a module gains a domain or application package, add it here.
package catalog

import (
	leasingapp "stds/backend/internal/leasing/application"
	platformapp "stds/backend/internal/platform/application"
	"stds/backend/internal/platform/application/usecase"
	"stds/backend/internal/platform/domain"
)

// ErrorCodes returns every registered domain error code.
func ErrorCodes() []domain.Code {
	return domain.RegisteredCodes()
}

// Operations builds every module's application services with deps and
// describes the use cases and exempt operations they contain. Every
// exported constructor of every application package must be called here;
// the tests in this package fail when an operation is built anywhere
// without showing up in the result.
func Operations(deps *usecase.Deps) usecase.Registry {
	leasingapp.NewService(deps, nil, nil, nil, nil, nil, nil)
	platformapp.NewService(deps, nil, nil)
	platformapp.NewAuth(deps, platformapp.AuthConfig{}, nil, nil)
	platformapp.NewJobs(deps, nil)
	return deps.Registered()
}
