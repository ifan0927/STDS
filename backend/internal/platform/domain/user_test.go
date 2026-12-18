package domain_test

import (
	"slices"
	"strings"
	"testing"

	"stds/backend/internal/platform/domain"
)

var allowedDomains = []string{"estate.tw", "Other.TW"}

func TestDeriveUserStatus(t *testing.T) {
	tests := []struct {
		name             string
		active, loggedIn bool
		want             domain.UserStatus
	}{
		{"pre-created, never logged in", true, false, domain.UserPending},
		{"logged in", true, true, domain.UserActive},
		{"deactivated after logging in", false, true, domain.UserInactive},
		{"deactivated before the first login", false, false, domain.UserInactive},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := domain.DeriveUserStatus(tt.active, tt.loggedIn); got != tt.want {
				t.Errorf("DeriveUserStatus(%v, %v) = %q, want %q", tt.active, tt.loggedIn, got, tt.want)
			}
		})
	}
}

// fieldErr is an expected field error: its code and field.
type fieldErr struct {
	code  domain.Code
	field string
}

// fieldErrs returns the field errors in err, in order.
func fieldErrs(err error) []fieldErr {
	var out []fieldErr
	for _, e := range domain.AsErrors(err) {
		out = append(out, fieldErr{e.Code, e.Field})
	}
	return out
}

func TestValidateNewUser(t *testing.T) {
	long := strings.Repeat("名", domain.DisplayNameMaxLength)
	tests := []struct {
		name    string
		in      domain.UserDetails
		want    domain.UserDetails
		wantErr []fieldErr
	}{
		{"valid", domain.UserDetails{Email: "amy@estate.tw", DisplayName: "Amy"},
			domain.UserDetails{Email: "amy@estate.tw", DisplayName: "Amy"}, nil},
		{"normalized", domain.UserDetails{Email: "  Amy@Other.tw ", DisplayName: "　王小明 "},
			domain.UserDetails{Email: "amy@other.tw", DisplayName: "王小明"}, nil},
		{"name of exactly 100 characters", domain.UserDetails{Email: "a@estate.tw", DisplayName: long},
			domain.UserDetails{Email: "a@estate.tw", DisplayName: long}, nil},
		{"name of 101 characters", domain.UserDetails{Email: "a@estate.tw", DisplayName: long + "名"},
			domain.UserDetails{}, []fieldErr{{domain.ErrUserNameTooLong, "displayName"}}},
		{"name of spaces only", domain.UserDetails{Email: "a@estate.tw", DisplayName: " \t "},
			domain.UserDetails{}, []fieldErr{{domain.ErrUserNameRequired, "displayName"}}},
		{"NUL in the name", domain.UserDetails{Email: "a@estate.tw", DisplayName: "A\x00B"},
			domain.UserDetails{}, []fieldErr{{domain.ErrUserNameInvalid, "displayName"}}},
		{"tab inside the name", domain.UserDetails{Email: "a@estate.tw", DisplayName: "A\tB"},
			domain.UserDetails{}, []fieldErr{{domain.ErrUserNameInvalid, "displayName"}}},
		{"C1 control character in the name", domain.UserDetails{Email: "a@estate.tw", DisplayName: "A\u0085B"},
			domain.UserDetails{}, []fieldErr{{domain.ErrUserNameInvalid, "displayName"}}},
		{"both missing", domain.UserDetails{Email: " ", DisplayName: ""}, domain.UserDetails{},
			[]fieldErr{{domain.ErrUserEmailRequired, "email"}, {domain.ErrUserNameRequired, "displayName"}}},
		{"no at sign", domain.UserDetails{Email: "estate.tw", DisplayName: "A"},
			domain.UserDetails{}, []fieldErr{{domain.ErrUserEmailInvalid, "email"}}},
		{"no local part", domain.UserDetails{Email: "@estate.tw", DisplayName: "A"},
			domain.UserDetails{}, []fieldErr{{domain.ErrUserEmailInvalid, "email"}}},
		{"no domain", domain.UserDetails{Email: "a@", DisplayName: "A"},
			domain.UserDetails{}, []fieldErr{{domain.ErrUserEmailInvalid, "email"}}},
		{"two at signs", domain.UserDetails{Email: "a@b@estate.tw", DisplayName: "A"},
			domain.UserDetails{}, []fieldErr{{domain.ErrUserEmailInvalid, "email"}}},
		{"space inside", domain.UserDetails{Email: "a b@estate.tw", DisplayName: "A"},
			domain.UserDetails{}, []fieldErr{{domain.ErrUserEmailInvalid, "email"}}},
		{"NUL inside", domain.UserDetails{Email: "a\x00b@estate.tw", DisplayName: "A"},
			domain.UserDetails{}, []fieldErr{{domain.ErrUserEmailInvalid, "email"}}},
		{"domain not allowed", domain.UserDetails{Email: "a@gmail.com", DisplayName: "A"},
			domain.UserDetails{}, []fieldErr{{domain.ErrUserEmailDomainNotAllowed, "email"}}},
		{"suffix of an allowed domain", domain.UserDetails{Email: "a@notestate.tw", DisplayName: "A"},
			domain.UserDetails{}, []fieldErr{{domain.ErrUserEmailDomainNotAllowed, "email"}}},
		{"subdomain of an allowed domain", domain.UserDetails{Email: "a@mail.estate.tw", DisplayName: "A"},
			domain.UserDetails{}, []fieldErr{{domain.ErrUserEmailDomainNotAllowed, "email"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := domain.ValidateNewUser(tt.in, allowedDomains)
			if got != tt.want || !slices.Equal(fieldErrs(err), tt.wantErr) {
				t.Errorf("ValidateNewUser() = %+v, %v; want %+v, %v", got, err, tt.want, tt.wantErr)
			}
		})
	}
}

func TestValidateUserUpdate(t *testing.T) {
	current := domain.UserDetails{Email: "amy@estate.tw", DisplayName: "Amy"}
	tests := []struct {
		name    string
		status  domain.UserStatus
		next    domain.UserDetails
		want    domain.UserDetails
		wantErr []fieldErr
	}{
		{"rename an active person", domain.UserActive, domain.UserDetails{Email: "amy@estate.tw", DisplayName: " Amy Lin "},
			domain.UserDetails{Email: "amy@estate.tw", DisplayName: "Amy Lin"}, nil},
		{"rename an inactive person", domain.UserInactive, domain.UserDetails{Email: "amy@estate.tw", DisplayName: "Amy Lin"},
			domain.UserDetails{Email: "amy@estate.tw", DisplayName: "Amy Lin"}, nil},
		{"same email in other case", domain.UserActive, domain.UserDetails{Email: "AMY@estate.tw", DisplayName: "Amy"},
			domain.UserDetails{Email: "amy@estate.tw", DisplayName: "Amy"}, nil},
		{"change the email while pending", domain.UserPending, domain.UserDetails{Email: "amy.lin@other.tw", DisplayName: "Amy"},
			domain.UserDetails{Email: "amy.lin@other.tw", DisplayName: "Amy"}, nil},
		{"change the email after the first login", domain.UserActive, domain.UserDetails{Email: "amy.lin@estate.tw", DisplayName: "Amy"},
			domain.UserDetails{}, []fieldErr{{domain.ErrUserEmailLocked, "email"}}},
		{"change the email of an inactive person", domain.UserInactive, domain.UserDetails{Email: "amy.lin@estate.tw", DisplayName: "Amy"},
			domain.UserDetails{}, []fieldErr{{domain.ErrUserEmailLocked, "email"}}},
		{"pending, email outside the allowed domains", domain.UserPending, domain.UserDetails{Email: "amy@gmail.com", DisplayName: "Amy"},
			domain.UserDetails{}, []fieldErr{{domain.ErrUserEmailDomainNotAllowed, "email"}}},
		{"pending, both fields invalid", domain.UserPending, domain.UserDetails{Email: "amy", DisplayName: " "},
			domain.UserDetails{}, []fieldErr{{domain.ErrUserEmailInvalid, "email"}, {domain.ErrUserNameRequired, "displayName"}}},
		{"empty name", domain.UserActive, domain.UserDetails{Email: "amy@estate.tw", DisplayName: ""},
			domain.UserDetails{}, []fieldErr{{domain.ErrUserNameRequired, "displayName"}}},
		{"control character in the name", domain.UserActive, domain.UserDetails{Email: "amy@estate.tw", DisplayName: "Amy\x7f"},
			domain.UserDetails{}, []fieldErr{{domain.ErrUserNameInvalid, "displayName"}}},
		{"pending, control character in the email", domain.UserPending, domain.UserDetails{Email: "amy\x01@estate.tw", DisplayName: "Amy"},
			domain.UserDetails{}, []fieldErr{{domain.ErrUserEmailInvalid, "email"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := domain.ValidateUserUpdate(tt.status, current, tt.next, allowedDomains)
			if got != tt.want || !slices.Equal(fieldErrs(err), tt.wantErr) {
				t.Errorf("ValidateUserUpdate() = %+v, %v; want %+v, %v", got, err, tt.want, tt.wantErr)
			}
		})
	}
}

func TestCheckDeactivation(t *testing.T) {
	tests := []struct {
		name    string
		target  domain.UserTarget
		wantErr []fieldErr
	}{
		{"active person", domain.UserTarget{Status: domain.UserActive}, nil},
		{"pending person", domain.UserTarget{Status: domain.UserPending}, nil},
		{"yourself", domain.UserTarget{Status: domain.UserActive, Self: true}, []fieldErr{{domain.ErrUserSelfDeactivation, ""}}},
		{"already inactive", domain.UserTarget{Status: domain.UserInactive}, []fieldErr{{domain.ErrUserAlreadyInactive, ""}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := domain.CheckDeactivation(tt.target); !slices.Equal(fieldErrs(err), tt.wantErr) {
				t.Errorf("CheckDeactivation(%+v) = %v, want %v", tt.target, err, tt.wantErr)
			}
		})
	}
}

func TestValidateRoleAssignment(t *testing.T) {
	assignable := []string{"admin", "scrivener_staff", "leasing_staff"}
	active := domain.UserTarget{Status: domain.UserActive}
	self := domain.UserTarget{Status: domain.UserActive, Self: true}
	tests := []struct {
		name          string
		target        domain.UserTarget
		current, next []string
		want          []string
		wantErr       []fieldErr
	}{
		{"add roles, sorted and deduplicated", active, nil, []string{"leasing_staff", "admin", "leasing_staff"},
			[]string{"admin", "leasing_staff"}, nil},
		{"remove every role", active, []string{"admin", "leasing_staff"}, []string{}, []string{}, nil},
		{"pending person", domain.UserTarget{Status: domain.UserPending}, nil, []string{"scrivener_staff"},
			[]string{"scrivener_staff"}, nil},
		{"remove admin from another person", active, []string{"admin"}, []string{"leasing_staff"},
			[]string{"leasing_staff"}, nil},
		{"yourself, keeping admin", self, []string{"admin"}, []string{"admin", "scrivener_staff"},
			[]string{"admin", "scrivener_staff"}, nil},
		{"yourself, removing admin", self, []string{"admin", "leasing_staff"}, []string{"leasing_staff"},
			nil, []fieldErr{{domain.ErrUserSelfAdminRemoval, "roles"}}},
		{"yourself, removing every role", self, []string{"admin"}, []string{},
			nil, []fieldErr{{domain.ErrUserSelfAdminRemoval, "roles"}}},
		{"unknown roles", active, nil, []string{"admin", "owner", "Admin"},
			nil, []fieldErr{{domain.ErrRoleUnknown, "roles[1]"}, {domain.ErrRoleUnknown, "roles[2]"}}},
		{"inactive person", domain.UserTarget{Status: domain.UserInactive}, nil, []string{"admin"},
			nil, []fieldErr{{domain.ErrUserInactiveRoles, ""}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := domain.ValidateRoleAssignment(tt.target, tt.current, tt.next, assignable)
			if !slices.Equal(got, tt.want) || !slices.Equal(fieldErrs(err), tt.wantErr) {
				t.Errorf("ValidateRoleAssignment() = %#v, %v; want %#v, %v", got, err, tt.want, tt.wantErr)
			}
		})
	}
}

func TestAvailableUserCommands(t *testing.T) {
	const (
		update      = domain.UserCommandUpdate
		changeEmail = domain.UserCommandChangeEmail
		deactivate  = domain.UserCommandDeactivate
		assignRoles = domain.UserCommandAssignRoles
	)
	tests := []struct {
		name   string
		target domain.UserTarget
		want   []domain.UserCommand
	}{
		{"pending", domain.UserTarget{Status: domain.UserPending}, []domain.UserCommand{update, changeEmail, deactivate, assignRoles}},
		{"active", domain.UserTarget{Status: domain.UserActive}, []domain.UserCommand{update, deactivate, assignRoles}},
		{"inactive", domain.UserTarget{Status: domain.UserInactive}, []domain.UserCommand{update}},
		{"yourself", domain.UserTarget{Status: domain.UserActive, Self: true}, []domain.UserCommand{update, assignRoles}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := domain.AvailableUserCommands(tt.target); !slices.Equal(got, tt.want) {
				t.Errorf("AvailableUserCommands(%+v) = %v, want %v", tt.target, got, tt.want)
			}
		})
	}
}

func TestIsActiveAdmin(t *testing.T) {
	tests := []struct {
		name   string
		status domain.UserStatus
		roles  []string
		want   bool
	}{
		{"active administrator", domain.UserActive, []string{"admin", "leasing_staff"}, true},
		{"active, not an administrator", domain.UserActive, []string{"leasing_staff"}, false},
		{"pending administrator", domain.UserPending, []string{"admin"}, false},
		{"inactive administrator", domain.UserInactive, []string{"admin"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := domain.IsActiveAdmin(tt.status, tt.roles); got != tt.want {
				t.Errorf("IsActiveAdmin(%s, %v) = %v, want %v", tt.status, tt.roles, got, tt.want)
			}
		})
	}
}

func TestCheckAdminsRemain(t *testing.T) {
	tests := []struct {
		remaining int
		wantErr   []fieldErr
	}{
		{2, nil},
		{1, nil},
		{0, []fieldErr{{domain.ErrLastAdmin, ""}}},
	}
	for _, tt := range tests {
		if err := domain.CheckAdminsRemain(tt.remaining); !slices.Equal(fieldErrs(err), tt.wantErr) {
			t.Errorf("CheckAdminsRemain(%d) = %v, want %v", tt.remaining, err, tt.wantErr)
		}
	}
}
