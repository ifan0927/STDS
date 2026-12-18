package server_test

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"sync"
	"time"

	platformapp "stds/backend/internal/platform/application"
	"stds/backend/internal/platform/application/usecase"
	"stds/backend/internal/platform/domain"
)

// memUsers is an in-memory application.UserStore for the HTTP tests. The
// server runs on passTx here, so it has no transactions; the application
// tests check that every write happens inside one. ListUsers filters by
// status and pages, ordered by email.
type memUsers struct {
	mu     sync.Mutex
	users  map[string]platformapp.UserRecord
	nextID int
}

func newMemUsers(users ...platformapp.UserRecord) *memUsers {
	m := &memUsers{users: map[string]platformapp.UserRecord{}}
	for _, u := range users {
		m.users[u.ID] = u
	}
	return m
}

func (m *memUsers) ListUsers(_ context.Context, f platformapp.UserFilter) (platformapp.UserPage, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var matches []platformapp.UserRecord
	for _, u := range m.users {
		if f.Status == "" || domain.DeriveUserStatus(u.Active, u.LoggedIn) == f.Status {
			matches = append(matches, u)
		}
	}
	slices.SortFunc(matches, func(a, b platformapp.UserRecord) int {
		return cmp.Or(cmp.Compare(a.Email, b.Email), cmp.Compare(a.ID, b.ID))
	})
	start := min((f.Page-1)*f.PageSize, len(matches))
	end := min(start+f.PageSize, len(matches))
	return platformapp.UserPage{Users: matches[start:end], Total: len(matches)}, nil
}

func (m *memUsers) UserByID(_ context.Context, id string) (platformapp.UserRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.users[id]
	if !ok {
		return platformapp.UserRecord{}, domain.New(domain.ErrUserNotFound)
	}
	return u, nil
}

func (m *memUsers) LockUserByID(ctx context.Context, id string) (platformapp.UserRecord, error) {
	return m.UserByID(ctx, id)
}

func (m *memUsers) CreateUser(_ context.Context, d domain.UserDetails, now time.Time) (platformapp.UserRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.emailTaken(d.Email, "") {
		return platformapp.UserRecord{}, domain.AtField(domain.ErrUserEmailTaken, "email")
	}
	m.nextID++
	u := platformapp.UserRecord{
		ID: fmt.Sprintf("10000000-0000-4000-8000-%012d", m.nextID), Email: d.Email, DisplayName: d.DisplayName,
		Active: true, CreatedAt: now, UpdatedAt: now,
	}
	m.users[u.ID] = u
	return u, nil
}

func (m *memUsers) UpdateUserDetails(_ context.Context, id string, d domain.UserDetails, now time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.emailTaken(d.Email, id) {
		return domain.AtField(domain.ErrUserEmailTaken, "email")
	}
	u := m.users[id]
	u.Email, u.DisplayName, u.UpdatedAt = d.Email, d.DisplayName, now
	m.users[id] = u
	return nil
}

func (m *memUsers) emailTaken(email, exceptID string) bool {
	for _, u := range m.users {
		if u.Email == email && u.ID != exceptID {
			return true
		}
	}
	return false
}

func (m *memUsers) DeactivateUser(_ context.Context, id string, now time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	u := m.users[id]
	u.Active, u.UpdatedAt = false, now
	m.users[id] = u
	return nil
}

func (m *memUsers) ReplaceUserRoles(_ context.Context, id string, roles []usecase.Role, _ time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	u := m.users[id]
	u.Roles = slices.Clone(roles)
	m.users[id] = u
	return nil
}

func (m *memUsers) RevokeUserSessions(context.Context, string, time.Time) error { return nil }
