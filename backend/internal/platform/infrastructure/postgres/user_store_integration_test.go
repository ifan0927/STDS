//go:build integration

package postgres_test

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"stds/backend/internal/platform/application"
	"stds/backend/internal/platform/application/usecase"
	"stds/backend/internal/platform/domain"
	"stds/backend/internal/platform/infrastructure/postgres"
)

// newUserStore returns the store as the port the use cases see.
func newUserStore(t *testing.T) application.UserStore {
	t.Helper()
	return postgres.UserStore{Pool: openPool(t)}
}

// createUser pre-creates a person and fails the test on error.
func createUser(t *testing.T, s application.UserStore, email, name string, now time.Time) application.UserRecord {
	t.Helper()
	u, err := s.CreateUser(context.Background(), domain.UserDetails{Email: email, DisplayName: name}, now)
	if err != nil {
		t.Fatalf("CreateUser(%s) = %v", email, err)
	}
	return u
}

func TestCreateAndLoadUser(t *testing.T) {
	s := newUserStore(t)
	ctx, now := context.Background(), time.Now().UTC().Truncate(time.Microsecond)
	email := uniqueID("create") + "@estate.tw"

	created := createUser(t, s, email, "王小明", now)
	want := application.UserRecord{ID: created.ID, Email: email, DisplayName: "王小明", Active: true, CreatedAt: now, UpdatedAt: now}
	if created.ID == "" || !sameRecord(created, want) {
		t.Errorf("CreateUser() = %+v, want %+v", created, want)
	}
	if got, err := s.UserByID(ctx, created.ID); err != nil || !sameRecord(got, want) {
		t.Errorf("UserByID() = %+v, %v; want %+v", got, err, want)
	}

	_, err := s.CreateUser(ctx, domain.UserDetails{Email: email, DisplayName: "Someone else"}, now)
	if !isFieldCode(err, domain.ErrUserEmailTaken, "email") {
		t.Errorf("CreateUser() with a taken email = %v, want platform.user_email_taken at email", err)
	}
}

func TestLoadUnknownUser(t *testing.T) {
	s := newUserStore(t)
	ctx := context.Background()
	for _, id := range []string{"00000000-0000-0000-0000-000000000000", "not-a-uuid"} {
		if _, err := s.UserByID(ctx, id); !isCode(err, domain.ErrUserNotFound) {
			t.Errorf("UserByID(%q) = %v, want platform.user_not_found", id, err)
		}
		if _, err := s.LockUserByID(ctx, id); !isCode(err, domain.ErrUserNotFound) {
			t.Errorf("LockUserByID(%q) = %v, want platform.user_not_found", id, err)
		}
	}
}

// LockUserByID holds the row lock until the transaction ends.
func TestLockUserByID(t *testing.T) {
	pool := openPool(t)
	s := postgres.UserStore{Pool: pool}
	ctx, now := context.Background(), time.Now().UTC()
	u := createUser(t, s, uniqueID("lock")+"@estate.tw", "Lock", now)

	tryLock := func() error {
		_, err := pool.Exec(ctx, `SELECT 1 FROM platform_user WHERE id = $1 FOR UPDATE NOWAIT`, u.ID)
		return err
	}
	err := postgres.TxRunner{Pool: pool}.InTx(ctx, func(ctx context.Context) error {
		if _, err := s.LockUserByID(ctx, u.ID); err != nil {
			return err
		}
		var pgErr *pgconn.PgError
		if err := tryLock(); !errors.As(err, &pgErr) || pgErr.Code != "55P03" {
			t.Errorf("locking the row from another connection = %v, want lock_not_available", err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := tryLock(); err != nil {
		t.Errorf("locking the row after the transaction = %v, want nil", err)
	}
}

// A LockUserByID that waits for the lock returns the roles the previous
// holder committed, not the roles from before the wait.
func TestLockUserByIDReadsRolesAfterWaiting(t *testing.T) {
	pool := openPool(t)
	s, tx := postgres.UserStore{Pool: pool}, postgres.TxRunner{Pool: pool}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	now := time.Now().UTC()
	u := createUser(t, s, uniqueID("lock-wait")+"@estate.tw", "Lock Wait", now)
	if err := s.ReplaceUserRoles(ctx, u.ID, []usecase.Role{usecase.RoleAdmin}, now); err != nil {
		t.Fatal(err)
	}
	backendPID := func(ctx context.Context) (pid int32, err error) {
		err = postgres.Conn(ctx, pool).QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&pid)
		return pid, err
	}

	type result struct {
		roles []usecase.Role
		err   error
	}
	waiterPID, waited := make(chan int32, 1), make(chan result, 1)
	// The waiter: its own transaction, started while the holder below has
	// the lock. It reports its backend PID before it calls LockUserByID.
	wait := func() {
		var got application.UserRecord
		err := tx.InTx(ctx, func(ctxB context.Context) error {
			pid, err := backendPID(ctxB)
			if err != nil {
				return err
			}
			waiterPID <- pid
			got, err = s.LockUserByID(ctxB, u.ID)
			return err
		})
		waited <- result{got.Roles, err}
	}

	// The holder locks the person, replaces admin with leasing_staff, and
	// commits only once the waiter is blocked on its lock.
	err := tx.InTx(ctx, func(ctxA context.Context) error {
		if _, err := s.LockUserByID(ctxA, u.ID); err != nil {
			return err
		}
		if err := s.ReplaceUserRoles(ctxA, u.ID, []usecase.Role{usecase.RoleLeasingStaff}, now); err != nil {
			return err
		}
		holder, err := backendPID(ctxA)
		if err != nil {
			return err
		}
		go wait()
		var waiter int32
		select {
		case waiter = <-waiterPID:
		case r := <-waited:
			return fmt.Errorf("waiter failed before locking: %v", r.err)
		}
		for {
			var blocked bool
			err := pool.QueryRow(ctx, `SELECT $1::int = ANY(pg_blocking_pids($2::int))`, holder, waiter).Scan(&blocked)
			if err != nil || blocked {
				return err
			}
			select {
			case r := <-waited:
				return fmt.Errorf("LockUserByID returned %v, %v while another transaction held the lock", r.roles, r.err)
			case <-time.After(10 * time.Millisecond):
			}
		}
	})
	if err != nil {
		t.Fatal(err)
	}

	r := <-waited // the waiter's queries end by ctx's deadline at the latest
	if want := []usecase.Role{usecase.RoleLeasingStaff}; r.err != nil || !slices.Equal(r.roles, want) {
		t.Errorf("LockUserByID() after waiting = %v, %v; want %v", r.roles, r.err, want)
	}
}

// repeatableRead begins REPEATABLE READ transactions. Every statement in
// one sees the same snapshot, so what tests running in parallel commit
// meanwhile does not show in it.
type repeatableRead struct{ pool *pgxpool.Pool }

func (r repeatableRead) Begin(ctx context.Context) (pgx.Tx, error) {
	return r.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead})
}

// CountActiveAdmins counts the people who have logged in, are not
// deactivated, and hold the admin role. Other tests share the database, so
// this one works in a single snapshot, compares the count with the count
// before its own changes, and rolls them back.
func TestCountActiveAdmins(t *testing.T) {
	auth := newAuthStore(t)
	s := postgres.UserStore{Pool: auth.Pool}
	now := time.Now().UTC()
	errRollBack := errors.New("roll back")

	err := postgres.TxRunner{Pool: repeatableRead{auth.Pool}}.InTx(context.Background(), func(ctx context.Context) error {
		base, err := s.CountActiveAdmins(ctx)
		if err != nil {
			return err
		}
		admin, err := s.CreateUser(ctx, domain.UserDetails{Email: uniqueID("count-admin") + "@estate.tw", DisplayName: "Admin"}, now)
		if err != nil {
			return err
		}
		staff, err := s.CreateUser(ctx, domain.UserDetails{Email: uniqueID("count-staff") + "@estate.tw", DisplayName: "Staff"}, now)
		if err != nil {
			return err
		}
		steps := []struct {
			name   string
			change func() error
			want   int
		}{
			{"a pending administrator", func() error {
				return s.ReplaceUserRoles(ctx, admin.ID, []usecase.Role{usecase.RoleAdmin}, now)
			}, base},
			{"the administrator logs in", func() error {
				_, _, err := auth.UpsertLoginUser(ctx, application.Identity{Subject: "sub-" + admin.Email, Email: admin.Email}, now)
				return err
			}, base + 1},
			{"an active person without the admin role", func() error {
				if _, _, err := auth.UpsertLoginUser(ctx, application.Identity{Subject: "sub-" + staff.Email, Email: staff.Email}, now); err != nil {
					return err
				}
				return s.ReplaceUserRoles(ctx, staff.ID, []usecase.Role{usecase.RoleLeasingStaff}, now)
			}, base + 1},
			{"the administrator is deactivated", func() error { return s.DeactivateUser(ctx, admin.ID, now) }, base},
		}
		for _, step := range steps {
			if err := step.change(); err != nil {
				return fmt.Errorf("%s: %w", step.name, err)
			}
			if got, err := s.CountActiveAdmins(ctx); err != nil || got != step.want {
				t.Errorf("after %s: CountActiveAdmins() = %d, %v; want %d", step.name, got, err, step.want)
			}
		}
		return errRollBack
	})
	if !errors.Is(err, errRollBack) {
		t.Fatal(err)
	}
}

// The administrators lock lasts until the end of a transaction, so it is
// refused outside one.
func TestLockAdminsNeedsATransaction(t *testing.T) {
	s := newUserStore(t)
	if err := s.LockAdmins(context.Background()); err == nil {
		t.Error("LockAdmins() outside a transaction succeeded")
	}
	err := postgres.TxRunner{Pool: openPool(t)}.InTx(context.Background(), s.LockAdmins)
	if err != nil {
		t.Errorf("LockAdmins() in a transaction = %v", err)
	}
}

func TestUpdateAndDeactivateUser(t *testing.T) {
	s := newUserStore(t)
	ctx, now := context.Background(), time.Now().UTC().Truncate(time.Microsecond)
	u := createUser(t, s, uniqueID("update")+"@estate.tw", "Before", now)
	other := createUser(t, s, uniqueID("taken")+"@estate.tw", "Other", now)

	later := now.Add(time.Minute)
	newEmail := uniqueID("renamed") + "@estate.tw"
	if err := s.UpdateUserDetails(ctx, u.ID, domain.UserDetails{Email: newEmail, DisplayName: "After"}, later); err != nil {
		t.Fatal(err)
	}
	got, err := s.UserByID(ctx, u.ID)
	want := application.UserRecord{ID: u.ID, Email: newEmail, DisplayName: "After", Active: true, CreatedAt: now, UpdatedAt: later}
	if err != nil || !sameRecord(got, want) {
		t.Errorf("after UpdateUserDetails = %+v, %v; want %+v", got, err, want)
	}

	err = s.UpdateUserDetails(ctx, u.ID, domain.UserDetails{Email: other.Email, DisplayName: "After"}, later)
	if !isFieldCode(err, domain.ErrUserEmailTaken, "email") {
		t.Errorf("UpdateUserDetails() to a taken email = %v, want platform.user_email_taken at email", err)
	}

	latest := later.Add(time.Minute)
	if err := s.DeactivateUser(ctx, u.ID, latest); err != nil {
		t.Fatal(err)
	}
	want.Active, want.UpdatedAt = false, latest
	if got, err := s.UserByID(ctx, u.ID); err != nil || !sameRecord(got, want) {
		t.Errorf("after DeactivateUser = %+v, %v; want %+v", got, err, want)
	}
	if got, _ := s.UserByID(ctx, other.ID); !got.Active {
		t.Error("DeactivateUser deactivated another user")
	}
}

func TestReplaceUserRoles(t *testing.T) {
	pool := openPool(t)
	s := postgres.UserStore{Pool: pool}
	ctx, now := context.Background(), time.Now().UTC().Truncate(time.Microsecond)
	u := createUser(t, s, uniqueID("roles")+"@estate.tw", "Roles", now)
	bystander := createUser(t, s, uniqueID("roles-bystander")+"@estate.tw", "Bystander", now)
	if err := s.ReplaceUserRoles(ctx, bystander.ID, []usecase.Role{usecase.RoleAdmin}, now); err != nil {
		t.Fatal(err)
	}

	replace := func(at time.Time, roles ...usecase.Role) []usecase.Role {
		t.Helper()
		if err := s.ReplaceUserRoles(ctx, u.ID, roles, at); err != nil {
			t.Fatal(err)
		}
		got, err := s.UserByID(ctx, u.ID)
		if err != nil {
			t.Fatal(err)
		}
		return got.Roles
	}
	grantedAt := func(role usecase.Role) time.Time {
		t.Helper()
		var at time.Time
		if err := pool.QueryRow(ctx, `SELECT granted_at FROM platform_user_role WHERE user_id = $1 AND role = $2`, u.ID, role).Scan(&at); err != nil {
			t.Fatal(err)
		}
		return at
	}

	if got := replace(now, usecase.RoleLeasingStaff, usecase.RoleAdmin); !slices.Equal(got, []usecase.Role{usecase.RoleAdmin, usecase.RoleLeasingStaff}) {
		t.Errorf("roles after adding two = %v", got)
	}
	later := now.Add(time.Minute)
	if got := replace(later, usecase.RoleAdmin, usecase.RoleScrivenerStaff); !slices.Equal(got, []usecase.Role{usecase.RoleAdmin, usecase.RoleScrivenerStaff}) {
		t.Errorf("roles after swapping one = %v", got)
	}
	if at := grantedAt(usecase.RoleAdmin); !at.Equal(now) {
		t.Errorf("kept role granted at %v, want the original %v", at, now)
	}
	if at := grantedAt(usecase.RoleScrivenerStaff); !at.Equal(later) {
		t.Errorf("new role granted at %v, want %v", at, later)
	}
	if got := replace(later, usecase.RoleAdmin); !slices.Equal(got, []usecase.Role{usecase.RoleAdmin}) {
		t.Errorf("roles after removing one = %v", got)
	}
	if got := replace(later); len(got) != 0 {
		t.Errorf("roles after replacing with none = %v, want none", got)
	}
	if got, _ := s.UserByID(ctx, bystander.ID); !slices.Equal(got.Roles, []usecase.Role{usecase.RoleAdmin}) {
		t.Errorf("bystander's roles = %v, want unchanged [admin]", got.Roles)
	}
}

func TestUserStoreRevokesOnlyThatUsersSessions(t *testing.T) {
	auth := newAuthStore(t)
	s := postgres.UserStore{Pool: auth.Pool}
	ctx, now := context.Background(), time.Now().UTC()
	u := createUser(t, s, uniqueID("revoke")+"@estate.tw", "Revoke", now)
	other := createUser(t, s, uniqueID("revoke-bystander")+"@estate.tw", "Bystander", now)
	own := [][]byte{newHash(t), newHash(t)}
	bystander := newHash(t)
	for _, sess := range []struct {
		hash   []byte
		userID string
	}{{own[0], u.ID}, {own[1], u.ID}, {bystander, other.ID}} {
		if err := auth.CreateSession(ctx, sess.hash, application.Session{UserID: sess.userID, Provider: application.SessionProviderGoogle, Times: domain.NewSessionTimes(now)}); err != nil {
			t.Fatal(err)
		}
	}

	if err := s.RevokeUserSessions(ctx, u.ID, now); err != nil {
		t.Fatal(err)
	}
	revoked := func(hash []byte) bool {
		t.Helper()
		sess, _, ok, err := auth.SessionByTokenHash(ctx, hash)
		if err != nil || !ok {
			t.Fatalf("SessionByTokenHash() ok=%v err=%v", ok, err)
		}
		return sess.Times.Revoked
	}
	if !revoked(own[0]) || !revoked(own[1]) {
		t.Error("RevokeUserSessions left one of the user's sessions active")
	}
	if revoked(bystander) {
		t.Error("RevokeUserSessions revoked another user's session")
	}
}

// listFixture is three people whose emails, display names, and creation
// times each sort in a different order, and one of each status. Every
// email and name contains the fixture's token, so a search for the token
// finds exactly them among the users other tests leave behind.
type listFixture struct {
	token                     string
	pending, active, inactive application.UserRecord
}

func newListFixture(t *testing.T, s application.UserStore, auth postgres.AuthStore) listFixture {
	t.Helper()
	ctx, base := context.Background(), time.Now().UTC().Truncate(time.Microsecond)
	f := listFixture{token: uniqueID("people")}
	// Email order: pending, active, inactive. Name order: active, inactive,
	// pending. Creation order: inactive, pending, active.
	f.pending = createUser(t, s, f.token+"-a@estate.tw", f.token+" Carol", base.Add(time.Minute))
	f.active = createUser(t, s, f.token+"-b@estate.tw", f.token+" Alice", base.Add(2*time.Minute))
	f.inactive = createUser(t, s, f.token+"-c@estate.tw", f.token+" Bob", base)

	login := application.Identity{Subject: "sub-" + f.active.Email, Email: f.active.Email, Name: f.active.DisplayName}
	if _, _, err := auth.UpsertLoginUser(ctx, login, base); err != nil {
		t.Fatal(err)
	}
	// Never logged in, then deactivated: inactive wins over pending.
	if err := s.DeactivateUser(ctx, f.inactive.ID, base); err != nil {
		t.Fatal(err)
	}
	return f
}

// list returns the IDs on one page and the total, failing the test on error.
func list(t *testing.T, s application.UserStore, f application.UserFilter) ([]string, int) {
	t.Helper()
	if f.Sort.Key == "" {
		f.Sort.Key = application.UserSortEmail
	}
	if f.Page == 0 {
		f.Page, f.PageSize = 1, 50
	}
	page, err := s.ListUsers(context.Background(), f)
	if err != nil {
		t.Fatalf("ListUsers(%+v) = %v", f, err)
	}
	ids := make([]string, len(page.Users))
	for i, u := range page.Users {
		ids[i] = u.ID
		if f.Status != "" && domain.DeriveUserStatus(u.Active, u.LoggedIn) != f.Status {
			t.Errorf("ListUsers(status %s) returned %+v", f.Status, u)
		}
	}
	return ids, page.Total
}

func TestListUsersSearchAndStatus(t *testing.T) {
	auth := newAuthStore(t)
	s := postgres.UserStore{Pool: auth.Pool}
	fx := newListFixture(t, s, auth)
	all := []string{fx.pending.ID, fx.active.ID, fx.inactive.ID}

	tests := []struct {
		name   string
		filter application.UserFilter
		want   []string
	}{
		{"token", application.UserFilter{Query: fx.token}, all},
		{"token in upper case", application.UserFilter{Query: strings.ToUpper(fx.token)}, all},
		{"part of a name, other case", application.UserFilter{Query: fx.token + " ALI"}, []string{fx.active.ID}},
		{"part of an email", application.UserFilter{Query: fx.token + "-c@"}, []string{fx.inactive.ID}},
		{"pending", application.UserFilter{Query: fx.token, Status: domain.UserPending}, []string{fx.pending.ID}},
		{"active", application.UserFilter{Query: fx.token, Status: domain.UserActive}, []string{fx.active.ID}},
		{"inactive", application.UserFilter{Query: fx.token, Status: domain.UserInactive}, []string{fx.inactive.ID}},
		{"no match", application.UserFilter{Query: fx.token + "-z"}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ids, total := list(t, s, tt.filter)
			if !slices.Equal(ids, tt.want) || total != len(tt.want) {
				t.Errorf("ListUsers() = %v (total %d), want %v (total %d)", ids, total, tt.want, len(tt.want))
			}
		})
	}

	// Without a query, the list includes everyone of the status.
	newest := application.UserSort{Key: application.UserSortCreatedAt, Descending: true}
	ids, total := list(t, s, application.UserFilter{Status: domain.UserPending, Sort: newest, Page: 1, PageSize: 1000})
	if !slices.Contains(ids, fx.pending.ID) || slices.Contains(ids, fx.active.ID) || total < 1 {
		t.Errorf("pending people without a query = %v (total %d), want the pending person and not the active one", ids, total)
	}
}

// The search takes LIKE's wildcards and escape character literally.
func TestListUsersSearchEscapesWildcards(t *testing.T) {
	s := newUserStore(t)
	now := time.Now().UTC()
	token := uniqueID("escape")
	names := []string{`%a`, `xa`, `_b`, `yb`, `\c`, `c`}
	ids := map[string]string{}
	for i, n := range names {
		ids[n] = createUser(t, s, token+"-"+string(rune('a'+i))+"@estate.tw", token+n, now).ID
	}
	for _, tt := range []struct{ query, want string }{
		{token + `%`, `%a`},
		{token + `_`, `_b`},
		{token + `\`, `\c`},
	} {
		got, total := list(t, s, application.UserFilter{Query: tt.query})
		if !slices.Equal(got, []string{ids[tt.want]}) || total != 1 {
			t.Errorf("ListUsers(%q) = %v (total %d), want only %q (%s)", tt.query, got, total, tt.want, ids[tt.want])
		}
	}
}

func TestListUsersSortAndPages(t *testing.T) {
	auth := newAuthStore(t)
	s := postgres.UserStore{Pool: auth.Pool}
	fx := newListFixture(t, s, auth)
	p, a, i := fx.pending.ID, fx.active.ID, fx.inactive.ID

	sorts := []struct {
		sort application.UserSort
		want []string
	}{
		{application.UserSort{Key: application.UserSortEmail}, []string{p, a, i}},
		{application.UserSort{Key: application.UserSortEmail, Descending: true}, []string{i, a, p}},
		{application.UserSort{Key: application.UserSortDisplayName}, []string{a, i, p}},
		{application.UserSort{Key: application.UserSortDisplayName, Descending: true}, []string{p, i, a}},
		{application.UserSort{Key: application.UserSortCreatedAt}, []string{i, p, a}},
		{application.UserSort{Key: application.UserSortCreatedAt, Descending: true}, []string{a, p, i}},
	}
	for _, tt := range sorts {
		if got, _ := list(t, s, application.UserFilter{Query: fx.token, Sort: tt.sort}); !slices.Equal(got, tt.want) {
			t.Errorf("sort %+v = %v, want %v", tt.sort, got, tt.want)
		}
	}

	pages := []struct {
		page int
		want []string
	}{{1, []string{p, a}}, {2, []string{i}}, {3, nil}, {math.MaxInt, nil}}
	for _, tt := range pages {
		got, total := list(t, s, application.UserFilter{Query: fx.token, Page: tt.page, PageSize: 2})
		if !slices.Equal(got, tt.want) || total != 3 {
			t.Errorf("page %d = %v (total %d), want %v (total 3)", tt.page, got, total, tt.want)
		}
	}
}

// People who tie in the sort column come in ID order, whichever direction.
func TestListUsersBreaksTiesByID(t *testing.T) {
	s := newUserStore(t)
	now := time.Now().UTC()
	token := uniqueID("tie")
	var want []string
	for _, suffix := range []string{"-a", "-b", "-c"} {
		want = append(want, createUser(t, s, token+suffix+"@estate.tw", token+" Same", now).ID)
	}
	slices.Sort(want) // canonical UUID text sorts like the UUID
	for _, sort := range []application.UserSort{
		{Key: application.UserSortDisplayName}, {Key: application.UserSortDisplayName, Descending: true},
		{Key: application.UserSortCreatedAt}, {Key: application.UserSortCreatedAt, Descending: true},
	} {
		if got, _ := list(t, s, application.UserFilter{Query: token, Sort: sort}); !slices.Equal(got, want) {
			t.Errorf("tied people sorted by %+v = %v, want ID order %v", sort, got, want)
		}
	}
}

// sameRecord compares records, with times compared as instants.
func sameRecord(got, want application.UserRecord) bool {
	return got.ID == want.ID && got.Email == want.Email && got.DisplayName == want.DisplayName &&
		got.Active == want.Active && got.LoggedIn == want.LoggedIn && slices.Equal(got.Roles, want.Roles) &&
		got.CreatedAt.Equal(want.CreatedAt) && got.UpdatedAt.Equal(want.UpdatedAt)
}

func isFieldCode(err error, code domain.Code, field string) bool {
	errs := domain.AsErrors(err)
	return len(errs) == 1 && errs[0].Code == code && errs[0].Field == field
}
