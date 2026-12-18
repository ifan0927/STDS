package application_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"stds/backend/internal/platform/application"
	"stds/backend/internal/platform/application/usecase"
	"stds/backend/internal/platform/domain"
)

var (
	now     = time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)
	created = time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
)

// The people every test starts with. The administrator acts in the tests.
var (
	adminUser    = application.UserRecord{ID: "admin", Email: "admin@estate.tw", DisplayName: "Admin", Active: true, LoggedIn: true, Roles: []usecase.Role{usecase.RoleAdmin}, CreatedAt: created}
	pendingUser  = application.UserRecord{ID: "pending", Email: "pending@estate.tw", DisplayName: "Pending", Active: true, CreatedAt: created}
	activeUser   = application.UserRecord{ID: "active", Email: "active@estate.tw", DisplayName: "Active", Active: true, LoggedIn: true, Roles: []usecase.Role{usecase.RoleLeasingStaff}, CreatedAt: created}
	inactiveUser = application.UserRecord{ID: "inactive", Email: "inactive@estate.tw", DisplayName: "Inactive", LoggedIn: true, CreatedAt: created}
)

var (
	admin   = usecase.Actor{UserID: adminUser.ID, Roles: adminUser.Roles}
	noRoles = usecase.Actor{UserID: pendingUser.ID}
)

type env struct {
	db  *memStore
	app *application.Service
}

// newEnv returns the platform use cases on a database holding the people
// above. The test fails if any use case touched the database outside its
// transaction.
func newEnv(t *testing.T) *env {
	t.Helper()
	db := newMemStore()
	db.add(adminUser, pendingUser, activeUser, inactiveUser)
	t.Cleanup(func() {
		if m := db.misused(); len(m) > 0 {
			t.Errorf("database misused: %v", m)
		}
	})
	deps := usecase.NewDeps(db, db, db, func() time.Time { return now })
	return &env{db: db, app: application.NewService(deps, []string{"estate.tw"}, db)}
}

// wantCode fails unless err carries code, at field when field is not "".
func wantCode(t *testing.T, err error, code domain.Code, field string) {
	t.Helper()
	for _, e := range domain.AsErrors(err) {
		if e.Code == code && e.Field == field {
			return
		}
	}
	t.Errorf("error = %v, want %s at field %q", err, code.ID(), field)
}

// wantAudit fails unless the committed audit log is exactly one entry per
// action, each by the administrator on the person with targetID.
func wantAudit(t *testing.T, db *memStore, targetID string, actions ...usecase.Action) {
	t.Helper()
	var want []usecase.AuditEntry
	for _, a := range actions {
		want = append(want, usecase.AuditEntry{OccurredAt: now, ActorID: admin.UserID, Action: a, TargetType: "user", TargetID: targetID})
	}
	if got := db.committed().audit; !slices.Equal(got, want) {
		t.Errorf("audit = %+v, want %+v", got, want)
	}
}

func TestViewProfileLoadsEmailAndDisplayName(t *testing.T) {
	e := newEnv(t)
	p, err := e.app.ViewProfile.Execute(context.Background(), noRoles, struct{}{})
	if err != nil {
		t.Fatal(err)
	}
	if p.UserID != pendingUser.ID || p.Email != pendingUser.Email || p.DisplayName != pendingUser.DisplayName {
		t.Errorf("profile = %+v, want %s with its email and display name", p, pendingUser.ID)
	}
	if want := []usecase.Action{usecase.ActionProfileView}; !slices.Equal(p.AllowedActions, want) {
		t.Errorf("allowed actions = %v, want %v", p.AllowedActions, want)
	}
}

// The commands offered on a person follow the people management rules: who
// the person is (the actor or someone else) and their status.
func TestUserAllowedActions(t *testing.T) {
	all := []usecase.Action{usecase.ActionUserUpdate, usecase.ActionUserDeactivate, usecase.ActionUserAssignRoles}
	tests := []struct {
		name          string
		id            string
		want          []usecase.Action
		emailEditable bool
	}{
		{"someone else, pending", pendingUser.ID, all, true},
		{"someone else, active", activeUser.ID, all, false},
		{"someone else, inactive", inactiveUser.ID, []usecase.Action{usecase.ActionUserUpdate}, false},
		{"the actor", adminUser.ID, []usecase.Action{usecase.ActionUserUpdate, usecase.ActionUserAssignRoles}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v, err := newEnv(t).app.ViewUser.Execute(context.Background(), admin, tt.id)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(v.AllowedActions, tt.want) || v.EmailEditable != tt.emailEditable {
				t.Errorf("allowed actions = %v, email editable = %v; want %v, %v", v.AllowedActions, v.EmailEditable, tt.want, tt.emailEditable)
			}
		})
	}
}

// Commands the rules allow are offered only if the actor's roles allow
// their actions too.
func TestUserAllowedActionsFollowTheActorsRoles(t *testing.T) {
	staff := usecase.Actor{UserID: "staff", Roles: []usecase.Role{usecase.RoleLeasingStaff}}
	v := application.DescribeUser(staff, pendingUser)
	if len(v.AllowedActions) != 0 || v.EmailEditable {
		t.Errorf("staff sees allowed actions %v, email editable %v; want none", v.AllowedActions, v.EmailEditable)
	}
}

func TestViewUser(t *testing.T) {
	e := newEnv(t)
	v, err := e.app.ViewUser.Execute(context.Background(), admin, activeUser.ID)
	if err != nil {
		t.Fatal(err)
	}
	want := application.UserView{
		ID: activeUser.ID, Email: activeUser.Email, DisplayName: activeUser.DisplayName, Status: domain.UserActive,
		Roles: activeUser.Roles, CreatedAt: created,
		AllowedActions: []usecase.Action{usecase.ActionUserUpdate, usecase.ActionUserDeactivate, usecase.ActionUserAssignRoles},
	}
	if !equalViews(v, want) {
		t.Errorf("view = %+v, want %+v", v, want)
	}

	_, err = e.app.ViewUser.Execute(context.Background(), admin, "nobody")
	wantCode(t, err, domain.ErrUserNotFound, "")
}

func TestListUsers(t *testing.T) {
	e := newEnv(t)
	f := application.UserFilter{
		Query: "estate", Status: domain.UserActive, Page: 2, PageSize: 1,
		Sort: application.UserSort{Key: application.UserSortCreatedAt, Descending: true},
	}
	list, err := e.app.ListUsers.Execute(context.Background(), admin, f)
	if err != nil {
		t.Fatal(err)
	}
	if e.db.lastQuery != f {
		t.Errorf("store got filter %+v, want %+v", e.db.lastQuery, f)
	}
	// Active people by email: active@, admin@. Page 2 of size 1 is admin@.
	if list.Page != 2 || list.PageSize != 1 || list.Total != 2 || len(list.Users) != 1 {
		t.Fatalf("list = %+v, want page 2 of size 1 with one of 2 people", list)
	}
	view, err := e.app.ViewUser.Execute(context.Background(), admin, adminUser.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !equalViews(list.Users[0], view) {
		t.Errorf("list row = %+v, want what ViewUser shows, %+v", list.Users[0], view)
	}
}

// A search with a control character is refused before the store sees it:
// PostgreSQL would reject NUL with an internal error.
func TestListUsersRefusesControlCharacters(t *testing.T) {
	e := newEnv(t)
	f := application.UserFilter{Query: "a\x00", Page: 1, PageSize: 20, Sort: application.UserSort{Key: application.UserSortEmail}}
	_, err := e.app.ListUsers.Execute(context.Background(), admin, f)
	wantCode(t, err, domain.ErrInvalidRequest, "q")
	if e.db.lastQuery != (application.UserFilter{}) {
		t.Errorf("store got filter %+v, want no query", e.db.lastQuery)
	}
}

func TestCreateUser(t *testing.T) {
	e := newEnv(t)
	v, err := e.app.CreateUser.Execute(context.Background(), admin, application.NewUser{Email: " New@Estate.TW ", DisplayName: " 新人 "})
	if err != nil {
		t.Fatal(err)
	}
	want := application.UserView{
		ID: v.ID, Email: "new@estate.tw", DisplayName: "新人", Status: domain.UserPending, CreatedAt: now,
		AllowedActions: []usecase.Action{usecase.ActionUserUpdate, usecase.ActionUserDeactivate, usecase.ActionUserAssignRoles},
		EmailEditable:  true,
	}
	if !equalViews(v, want) {
		t.Errorf("created = %+v, want %+v", v, want)
	}
	if _, ok := e.db.committed().users[v.ID]; !ok {
		t.Errorf("person %s not stored", v.ID)
	}
	wantAudit(t, e.db, v.ID, usecase.ActionUserCreate)
}

func TestCreateUserRefusals(t *testing.T) {
	tests := []struct {
		name  string
		in    application.NewUser
		code  domain.Code
		field string
	}{
		{"email outside the allowed domains", application.NewUser{Email: "a@gmail.com", DisplayName: "A"}, domain.ErrUserEmailDomainNotAllowed, "email"},
		{"no display name", application.NewUser{Email: "a@estate.tw", DisplayName: " "}, domain.ErrUserNameRequired, "displayName"},
		{"email taken", application.NewUser{Email: activeUser.Email, DisplayName: "A"}, domain.ErrUserEmailTaken, "email"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv(t)
			_, err := e.app.CreateUser.Execute(context.Background(), admin, tt.in)
			wantCode(t, err, tt.code, tt.field)
			if got := e.db.committed(); len(got.users) != 4 || len(got.audit) != 0 {
				t.Errorf("after a refusal: %d people, audit %v; want the 4 people and no audit", len(got.users), got.audit)
			}
		})
	}
}

// A create sent again with the same Idempotency-Key returns the same person
// and adds nobody.
func TestCreateUserReplay(t *testing.T) {
	e := newEnv(t)
	in := application.NewUser{Email: "new@estate.tw", DisplayName: "新人"}
	first, err := e.app.CreateUser.ExecuteIdempotent(context.Background(), admin, "key-1", in)
	if err != nil {
		t.Fatal(err)
	}
	again, err := e.app.CreateUser.ExecuteIdempotent(context.Background(), admin, "key-1", in)
	if err != nil {
		t.Fatal(err)
	}
	if !equalViews(first, again) {
		t.Errorf("replay = %+v, want the first result %+v", again, first)
	}
	if n := len(e.db.committed().users); n != 5 {
		t.Errorf("%d people after a create and its replay, want 5", n)
	}
	wantAudit(t, e.db, first.ID, usecase.ActionUserCreate)

	_, err = e.app.CreateUser.ExecuteIdempotent(context.Background(), admin, "key-1", application.NewUser{Email: "other@estate.tw", DisplayName: "B"})
	wantCode(t, err, domain.ErrIdempotencyKeyReused, "")
}

func TestUpdateUser(t *testing.T) {
	e := newEnv(t)
	v, err := e.app.UpdateUser.Execute(context.Background(), admin, application.UserUpdate{
		ID: pendingUser.ID, Email: "renamed@estate.tw", DisplayName: "改名",
	})
	if err != nil {
		t.Fatal(err)
	}
	if v.ID != pendingUser.ID || v.Email != "renamed@estate.tw" || v.DisplayName != "改名" {
		t.Errorf("updated = %+v, want the new email and display name", v)
	}
	if stored := e.db.committed().users[pendingUser.ID]; stored.Email != v.Email || stored.DisplayName != v.DisplayName {
		t.Errorf("stored = %+v, want the new details", stored)
	}
	wantAudit(t, e.db, pendingUser.ID, usecase.ActionUserUpdate)
}

func TestUpdateUserRefusals(t *testing.T) {
	tests := []struct {
		name  string
		in    application.UserUpdate
		code  domain.Code
		field string
	}{
		{"email of someone who has logged in", application.UserUpdate{ID: activeUser.ID, Email: "x@estate.tw", DisplayName: "A"}, domain.ErrUserEmailLocked, "email"},
		{"email taken", application.UserUpdate{ID: pendingUser.ID, Email: activeUser.Email, DisplayName: "A"}, domain.ErrUserEmailTaken, "email"},
		{"no display name", application.UserUpdate{ID: activeUser.ID, Email: activeUser.Email, DisplayName: ""}, domain.ErrUserNameRequired, "displayName"},
		{"unknown person", application.UserUpdate{ID: "nobody", Email: "x@estate.tw", DisplayName: "A"}, domain.ErrUserNotFound, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv(t)
			before := e.db.committed().users
			_, err := e.app.UpdateUser.Execute(context.Background(), admin, tt.in)
			wantCode(t, err, tt.code, tt.field)
			after := e.db.committed()
			if !equalUsers(before, after.users) || len(after.audit) != 0 {
				t.Errorf("a refused update changed the people or wrote audit %v", after.audit)
			}
		})
	}
}

// Deactivating someone also ends their sessions, in the same transaction:
// when the audit entry cannot be written, they stay active and logged in.
func TestDeactivateUser(t *testing.T) {
	e := newEnv(t)
	e.db.openSessions(activeUser.ID, 2)
	e.db.openSessions(adminUser.ID, 1)
	v, err := e.app.DeactivateUser.Execute(context.Background(), admin, activeUser.ID)
	if err != nil {
		t.Fatal(err)
	}
	if v.Status != domain.UserInactive || !slices.Equal(v.AllowedActions, []usecase.Action{usecase.ActionUserUpdate}) {
		t.Errorf("deactivated = %+v, want inactive with only update allowed", v)
	}
	got := e.db.committed()
	if got.users[activeUser.ID].Active || got.sessions[activeUser.ID] != 0 {
		t.Errorf("stored active = %v with %d sessions, want inactive with none", got.users[activeUser.ID].Active, got.sessions[activeUser.ID])
	}
	if got.sessions[adminUser.ID] != 1 {
		t.Errorf("the administrator's sessions = %d, want 1 untouched", got.sessions[adminUser.ID])
	}
	wantAudit(t, e.db, activeUser.ID, usecase.ActionUserDeactivate)

	e = newEnv(t)
	e.db.openSessions(activeUser.ID, 2)
	e.db.auditErr = errors.New("audit log unavailable")
	if _, err := e.app.DeactivateUser.Execute(context.Background(), admin, activeUser.ID); err == nil {
		t.Fatal("deactivation succeeded without its audit entry")
	}
	if got := e.db.committed(); !got.users[activeUser.ID].Active || got.sessions[activeUser.ID] != 2 {
		t.Errorf("after a failed deactivation: active = %v with %d sessions, want active with 2", got.users[activeUser.ID].Active, got.sessions[activeUser.ID])
	}
}

func TestDeactivateUserRefusals(t *testing.T) {
	tests := []struct {
		name string
		id   string
		code domain.Code
	}{
		{"oneself", adminUser.ID, domain.ErrUserSelfDeactivation},
		{"already inactive", inactiveUser.ID, domain.ErrUserAlreadyInactive},
		{"unknown person", "nobody", domain.ErrUserNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv(t)
			e.db.openSessions(adminUser.ID, 1)
			before := e.db.committed().users
			_, err := e.app.DeactivateUser.Execute(context.Background(), admin, tt.id)
			wantCode(t, err, tt.code, "")
			after := e.db.committed()
			if !equalUsers(before, after.users) || after.sessions[adminUser.ID] != 1 || len(after.audit) != 0 {
				t.Errorf("a refused deactivation changed something: sessions %v, audit %v", after.sessions, after.audit)
			}
		})
	}
}

func TestAssignRoles(t *testing.T) {
	e := newEnv(t)
	v, err := e.app.AssignRoles.Execute(context.Background(), admin, application.RoleAssignment{
		ID: activeUser.ID, Roles: []usecase.Role{usecase.RoleScrivenerStaff, usecase.RoleAdmin, usecase.RoleAdmin},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []usecase.Role{usecase.RoleAdmin, usecase.RoleScrivenerStaff}
	if !slices.Equal(v.Roles, want) || !slices.Equal(e.db.committed().users[activeUser.ID].Roles, want) {
		t.Errorf("roles = %v, stored %v; want %v", v.Roles, e.db.committed().users[activeUser.ID].Roles, want)
	}
	wantAudit(t, e.db, activeUser.ID, usecase.ActionUserAssignRoles)
}

func TestAssignRolesRefusals(t *testing.T) {
	tests := []struct {
		name  string
		in    application.RoleAssignment
		code  domain.Code
		field string
	}{
		{"unknown role", application.RoleAssignment{ID: activeUser.ID, Roles: []usecase.Role{usecase.RoleAdmin, "boss"}}, domain.ErrRoleUnknown, "roles[1]"},
		{"inactive person", application.RoleAssignment{ID: inactiveUser.ID, Roles: []usecase.Role{usecase.RoleAdmin}}, domain.ErrUserInactiveRoles, ""},
		{"own admin role", application.RoleAssignment{ID: adminUser.ID, Roles: nil}, domain.ErrUserSelfAdminRemoval, "roles"},
		{"unknown person", application.RoleAssignment{ID: "nobody"}, domain.ErrUserNotFound, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv(t)
			before := e.db.committed().users
			_, err := e.app.AssignRoles.Execute(context.Background(), admin, tt.in)
			wantCode(t, err, tt.code, tt.field)
			after := e.db.committed()
			if !equalUsers(before, after.users) || len(after.audit) != 0 {
				t.Errorf("a refused role assignment changed the people or wrote audit %v", after.audit)
			}
		})
	}
}

// At least one active administrator always remains. The actor's roles are
// those read when the request started; here another administrator has
// since removed the actor's admin role, so otherAdmin is the last active
// administrator. A pending administrator does not count.
func TestLastActiveAdminIsKept(t *testing.T) {
	otherAdmin := application.UserRecord{ID: "other-admin", Email: "other@estate.tw", DisplayName: "Other", Active: true, LoggedIn: true, Roles: []usecase.Role{usecase.RoleAdmin}, CreatedAt: created}
	demotedActor, pendingAdmin := adminUser, pendingUser
	demotedActor.Roles = nil
	pendingAdmin.Roles = []usecase.Role{usecase.RoleAdmin}

	assign := func(id string, roles ...usecase.Role) func(*env) error {
		return func(e *env) error {
			_, err := e.app.AssignRoles.Execute(context.Background(), admin, application.RoleAssignment{ID: id, Roles: roles})
			return err
		}
	}
	deactivate := func(id string) func(*env) error {
		return func(e *env) error {
			_, err := e.app.DeactivateUser.Execute(context.Background(), admin, id)
			return err
		}
	}
	tests := []struct {
		name    string
		run     func(*env) error
		refused bool // with platform.last_admin
	}{
		{"remove the last active administrator's admin role", assign(otherAdmin.ID, usecase.RoleLeasingStaff), true},
		{"deactivate the last active administrator", deactivate(otherAdmin.ID), true},
		{"keep the last active administrator's admin role", assign(otherAdmin.ID, usecase.RoleAdmin, usecase.RoleLeasingStaff), false},
		{"remove a pending administrator's admin role", assign(pendingAdmin.ID), false},
		{"deactivate a pending administrator", deactivate(pendingAdmin.ID), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv(t)
			e.db.add(otherAdmin, demotedActor, pendingAdmin)
			before := e.db.committed().users
			err := tt.run(e)
			if !tt.refused {
				if err != nil {
					t.Errorf("error = %v, want none", err)
				}
				return
			}
			wantCode(t, err, domain.ErrLastAdmin, "")
			if after := e.db.committed(); !equalUsers(before, after.users) || len(after.audit) != 0 {
				t.Errorf("a refused change changed the people or wrote audit %v", after.audit)
			}

			// While the actor is still an administrator, they remain.
			e = newEnv(t)
			e.db.add(otherAdmin)
			if err := tt.run(e); err != nil {
				t.Errorf("with two active administrators: error = %v, want none", err)
			}
		})
	}
}

// Every role is listed, in the order of usecase.Roles, with a name.
func TestListRoles(t *testing.T) {
	roles, err := newEnv(t).app.ListRoles.Execute(context.Background(), admin, struct{}{})
	if err != nil {
		t.Fatal(err)
	}
	var codes []usecase.Role
	for _, r := range roles {
		codes = append(codes, r.Code)
		if r.Name == "" {
			t.Errorf("role %s has no display name", r.Code)
		}
	}
	if !slices.Equal(codes, usecase.Roles()) {
		t.Errorf("listed roles = %v, want %v", codes, usecase.Roles())
	}
}

func equalViews(a, b application.UserView) bool {
	return a.ID == b.ID && a.Email == b.Email && a.DisplayName == b.DisplayName && a.Status == b.Status &&
		slices.Equal(a.Roles, b.Roles) && a.CreatedAt.Equal(b.CreatedAt) &&
		slices.Equal(a.AllowedActions, b.AllowedActions) && a.EmailEditable == b.EmailEditable
}

func equalUsers(a, b map[string]application.UserRecord) bool {
	if len(a) != len(b) {
		return false
	}
	for id, u := range a {
		v, ok := b[id]
		if !ok || u.Email != v.Email || u.DisplayName != v.DisplayName || u.Active != v.Active || !slices.Equal(u.Roles, v.Roles) {
			return false
		}
	}
	return true
}
