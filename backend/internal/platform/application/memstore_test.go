package application_test

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sync"
	"time"

	"stds/backend/internal/platform/application"
	"stds/backend/internal/platform/application/usecase"
	"stds/backend/internal/platform/domain"
)

// memStore is an in-memory database that behaves like PostgreSQL in the
// ways the people management use cases depend on:
//
//   - a write made in a transaction becomes visible outside only when the
//     transaction commits; an error or a panic discards it;
//   - every call, reads included, must come with the context of a
//     transaction that is still open, because use cases do all their work
//     inside one. Anything else fails and is recorded in misuse, so a body
//     using the wrong context cannot go unnoticed.
//
// It implements usecase.TxRunner, AuditWriter, IdempotencyStore, and
// application.UserStore. ListUsers filters by status and pages, ordered by
// email; matching the search text and the other sort keys is the
// PostgreSQL store's job and is tested there.
type memStore struct {
	mu        sync.Mutex
	state     memState // committed
	misuse    []string
	auditErr  error                  // returned by Write
	lastQuery application.UserFilter // the filter of the latest ListUsers
}

// memState is everything the database holds.
type memState struct {
	users    map[string]application.UserRecord // by ID
	sessions map[string]int                    // open sessions by user ID
	audit    []usecase.AuditEntry
	keys     map[string]usecase.IdempotencyRecord // by actor ID and key
	nextID   int
}

func newMemStore() *memStore {
	return &memStore{state: memState{
		users: map[string]application.UserRecord{}, sessions: map[string]int{}, keys: map[string]usecase.IdempotencyRecord{},
	}}
}

func (s memState) clone() memState {
	c := memState{
		users: map[string]application.UserRecord{}, sessions: maps.Clone(s.sessions),
		audit: slices.Clone(s.audit), keys: maps.Clone(s.keys), nextID: s.nextID,
	}
	for id, u := range s.users {
		u.Roles = slices.Clone(u.Roles)
		c.users[id] = u
	}
	return c
}

type memTx struct {
	state memState
	open  bool
}

type memTxKey struct{}

// InTx implements usecase.TxRunner. The transaction works on a copy of the
// database that replaces it on commit.
func (db *memStore) InTx(ctx context.Context, fn func(context.Context) error) (err error) {
	if _, nested := ctx.Value(memTxKey{}).(*memTx); nested {
		return errors.New("memStore: nested transactions are not supported")
	}
	db.mu.Lock()
	tx := &memTx{state: db.state.clone(), open: true}
	db.mu.Unlock()
	defer func() {
		p := recover()
		db.mu.Lock()
		tx.open = false
		if p == nil && err == nil {
			db.state = tx.state
		}
		db.mu.Unlock()
		if p != nil {
			panic(p)
		}
	}()
	return fn(context.WithValue(ctx, memTxKey{}, tx))
}

// tx locks the database and returns the open transaction in ctx; the
// caller must call db.mu.Unlock.
func (db *memStore) tx(ctx context.Context, what string) (*memState, error) {
	db.mu.Lock()
	tx, ok := ctx.Value(memTxKey{}).(*memTx)
	switch {
	case !ok:
		db.misuse = append(db.misuse, what+": no transaction in the context")
	case !tx.open:
		db.misuse = append(db.misuse, what+": the context's transaction has ended")
	default:
		return &tx.state, nil
	}
	return nil, errors.New("memStore: " + db.misuse[len(db.misuse)-1])
}

// ListUsers implements application.UserStore.
func (db *memStore) ListUsers(ctx context.Context, f application.UserFilter) (application.UserPage, error) {
	s, err := db.tx(ctx, "list users")
	defer db.mu.Unlock()
	if err != nil {
		return application.UserPage{}, err
	}
	db.lastQuery = f
	var matches []application.UserRecord
	for _, u := range s.users {
		if f.Status == "" || domain.DeriveUserStatus(u.Active, u.LoggedIn) == f.Status {
			matches = append(matches, u)
		}
	}
	slices.SortFunc(matches, func(a, b application.UserRecord) int {
		return cmp.Or(cmp.Compare(a.Email, b.Email), cmp.Compare(a.ID, b.ID))
	})
	start := min((f.Page-1)*f.PageSize, len(matches))
	end := min(start+f.PageSize, len(matches))
	return application.UserPage{Users: matches[start:end], Total: len(matches)}, nil
}

// UserByID implements application.UserStore.
func (db *memStore) UserByID(ctx context.Context, id string) (application.UserRecord, error) {
	s, err := db.tx(ctx, "load user")
	defer db.mu.Unlock()
	if err != nil {
		return application.UserRecord{}, err
	}
	u, ok := s.users[id]
	if !ok {
		return application.UserRecord{}, domain.New(domain.ErrUserNotFound)
	}
	return u, nil
}

// LockUserByID implements application.UserStore. Tests run one use case at
// a time, so there is nothing to wait for.
func (db *memStore) LockUserByID(ctx context.Context, id string) (application.UserRecord, error) {
	return db.UserByID(ctx, id)
}

// CreateUser implements application.UserStore.
func (db *memStore) CreateUser(ctx context.Context, d domain.UserDetails, now time.Time) (application.UserRecord, error) {
	s, err := db.tx(ctx, "create user")
	defer db.mu.Unlock()
	if err != nil {
		return application.UserRecord{}, err
	}
	if emailTaken(s, d.Email, "") {
		return application.UserRecord{}, domain.AtField(domain.ErrUserEmailTaken, "email")
	}
	s.nextID++
	u := application.UserRecord{
		ID: fmt.Sprintf("new-%d", s.nextID), Email: d.Email, DisplayName: d.DisplayName,
		Active: true, CreatedAt: now, UpdatedAt: now,
	}
	s.users[u.ID] = u
	return u, nil
}

// UpdateUserDetails implements application.UserStore.
func (db *memStore) UpdateUserDetails(ctx context.Context, id string, d domain.UserDetails, now time.Time) error {
	s, err := db.tx(ctx, "update user")
	defer db.mu.Unlock()
	if err != nil {
		return err
	}
	if emailTaken(s, d.Email, id) {
		return domain.AtField(domain.ErrUserEmailTaken, "email")
	}
	u := s.users[id]
	u.Email, u.DisplayName, u.UpdatedAt = d.Email, d.DisplayName, now
	s.users[id] = u
	return nil
}

func emailTaken(s *memState, email, exceptID string) bool {
	for _, u := range s.users {
		if u.Email == email && u.ID != exceptID {
			return true
		}
	}
	return false
}

// DeactivateUser implements application.UserStore.
func (db *memStore) DeactivateUser(ctx context.Context, id string, now time.Time) error {
	s, err := db.tx(ctx, "deactivate user")
	defer db.mu.Unlock()
	if err != nil {
		return err
	}
	u := s.users[id]
	u.Active, u.UpdatedAt = false, now
	s.users[id] = u
	return nil
}

// ReplaceUserRoles implements application.UserStore.
func (db *memStore) ReplaceUserRoles(ctx context.Context, id string, roles []usecase.Role, _ time.Time) error {
	s, err := db.tx(ctx, "replace roles")
	defer db.mu.Unlock()
	if err != nil {
		return err
	}
	u := s.users[id]
	u.Roles = slices.Clone(roles)
	s.users[id] = u
	return nil
}

// RevokeUserSessions implements application.UserStore.
func (db *memStore) RevokeUserSessions(ctx context.Context, id string, _ time.Time) error {
	s, err := db.tx(ctx, "revoke sessions")
	defer db.mu.Unlock()
	if err != nil {
		return err
	}
	s.sessions[id] = 0
	return nil
}

// Write implements usecase.AuditWriter.
func (db *memStore) Write(ctx context.Context, e usecase.AuditEntry) error {
	s, err := db.tx(ctx, "audit "+string(e.Action))
	defer db.mu.Unlock()
	if err != nil {
		return err
	}
	if db.auditErr != nil {
		return db.auditErr
	}
	s.audit = append(s.audit, e)
	return nil
}

// TryLock implements usecase.IdempotencyStore. Tests run one use case at
// a time, so the lock is always free.
func (db *memStore) TryLock(ctx context.Context, _, _ string) (bool, error) {
	_, err := db.tx(ctx, "lock idempotency key")
	defer db.mu.Unlock()
	return err == nil, err
}

// Find implements usecase.IdempotencyStore.
func (db *memStore) Find(ctx context.Context, actorID, key string) (usecase.IdempotencyRecord, bool, error) {
	s, err := db.tx(ctx, "find idempotency key")
	defer db.mu.Unlock()
	if err != nil {
		return usecase.IdempotencyRecord{}, false, err
	}
	rec, ok := s.keys[actorID+"/"+key]
	return rec, ok, nil
}

// Save implements usecase.IdempotencyStore.
func (db *memStore) Save(ctx context.Context, actorID, key string, rec usecase.IdempotencyRecord, _ time.Time) error {
	s, err := db.tx(ctx, "save idempotency key")
	defer db.mu.Unlock()
	if err != nil {
		return err
	}
	s.keys[actorID+"/"+key] = rec
	return nil
}

// add stores people directly, as committed data.
func (db *memStore) add(users ...application.UserRecord) {
	db.mu.Lock()
	defer db.mu.Unlock()
	for _, u := range users {
		db.state.users[u.ID] = u
	}
}

// openSessions gives a user n open sessions, as committed data.
func (db *memStore) openSessions(userID string, n int) {
	db.mu.Lock()
	defer db.mu.Unlock()
	db.state.sessions[userID] = n
}

// committed is what a reader outside any transaction sees.
func (db *memStore) committed() memState {
	db.mu.Lock()
	defer db.mu.Unlock()
	return db.state.clone()
}

// misused lists the calls made outside an open transaction.
func (db *memStore) misused() []string {
	db.mu.Lock()
	defer db.mu.Unlock()
	return slices.Clone(db.misuse)
}
