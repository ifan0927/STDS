package domain

import (
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// People management rules: what an administrator may do to a person.
var (
	ErrUserNotFound              = Define("platform.user_not_found", KindNotFound, "找不到此人員")
	ErrUserEmailRequired         = Define("platform.user_email_required", KindInvalid, "請輸入 email")
	ErrUserEmailInvalid          = Define("platform.user_email_invalid", KindInvalid, "email 格式不正確")
	ErrUserEmailDomainNotAllowed = Define("platform.user_email_domain_not_allowed", KindInvalid, "email 必須屬於公司網域，否則此人無法登入")
	ErrUserEmailTaken            = Define("platform.user_email_taken", KindConflict, "此 email 已由其他人員使用")
	ErrUserEmailLocked           = Define("platform.user_email_locked", KindConflict, "此人員已登入過或已停用，不能修改 email")
	ErrUserNameRequired          = Define("platform.user_name_required", KindInvalid, "請輸入顯示名稱")
	ErrUserNameTooLong           = Define("platform.user_name_too_long", KindInvalid, "顯示名稱最多 100 個字")
	ErrUserNameInvalid           = Define("platform.user_name_invalid", KindInvalid, "顯示名稱含有無法使用的字元")
	ErrUserSelfDeactivation      = Define("platform.user_self_deactivation", KindInvalid, "不能停用自己的帳號")
	ErrUserAlreadyInactive       = Define("platform.user_already_inactive", KindConflict, "此人員已停用")
	ErrUserInactiveRoles         = Define("platform.user_inactive_roles", KindConflict, "已停用的人員不能指派角色")
	ErrRoleUnknown               = Define("platform.role_unknown", KindInvalid, "沒有這個角色")
	ErrUserSelfAdminRemoval      = Define("platform.user_self_admin_removal", KindInvalid, "不能移除自己的管理員角色")
	ErrLastAdmin                 = Define("platform.last_admin", KindConflict, "系統至少需要一位有效的管理員")
)

// Input field names used in field errors.
const (
	fieldEmail       = "email"
	fieldDisplayName = "displayName"
	fieldRoles       = "roles"
)

// DisplayNameMaxLength is the longest display name, in characters.
const DisplayNameMaxLength = 100

// AdminRole is the administrator role. It must equal usecase.RoleAdmin; a
// test in the application package checks that.
const AdminRole = "admin"

// UserStatus is where a person stands, derived from stored facts.
type UserStatus string

const (
	UserPending  UserStatus = "pending"  // pre-created by an administrator, never logged in
	UserActive   UserStatus = "active"   // has logged in and is not deactivated
	UserInactive UserStatus = "inactive" // deactivated; cannot log in
)

// DeriveUserStatus returns the status of a person. Deactivation wins over
// never having logged in.
func DeriveUserStatus(active, loggedIn bool) UserStatus {
	switch {
	case !active:
		return UserInactive
	case !loggedIn:
		return UserPending
	default:
		return UserActive
	}
}

// UserTarget is the person a command acts on, as seen by the acting
// administrator.
type UserTarget struct {
	Status UserStatus
	Self   bool // the target is the acting administrator
}

// UserDetails are the details an administrator enters for a person.
type UserDetails struct {
	Email       string
	DisplayName string
}

// ValidateNewUser checks a person an administrator pre-creates and returns
// the details normalized. The email's domain must be one of
// allowedDomains, or the person could never log in. Every failing field is
// reported at once.
func ValidateNewUser(in UserDetails, allowedDomains []string) (UserDetails, error) {
	var errs Errors
	email, err := checkEmail(in.Email, allowedDomains)
	if err != nil {
		errs = append(errs, err)
	}
	name, err := checkDisplayName(in.DisplayName)
	if err != nil {
		errs = append(errs, err)
	}
	if len(errs) > 0 {
		return UserDetails{}, errs
	}
	return UserDetails{Email: email, DisplayName: name}, nil
}

// ValidateUserUpdate checks an administrator's edit of a person whose
// stored details are current, and returns the details normalized. The
// display name may change at any time; the email only while the person is
// pending, because after the first login it follows the Google account.
// An unchanged email is not checked again.
func ValidateUserUpdate(status UserStatus, current, next UserDetails, allowedDomains []string) (UserDetails, error) {
	var errs Errors
	email := NormalizeEmail(next.Email)
	if email != current.Email {
		if !emailChangeable(status) {
			return UserDetails{}, AtField(ErrUserEmailLocked, fieldEmail)
		}
		var err *Error
		if email, err = checkEmail(email, allowedDomains); err != nil {
			errs = append(errs, err)
		}
	}
	name, err := checkDisplayName(next.DisplayName)
	if err != nil {
		errs = append(errs, err)
	}
	if len(errs) > 0 {
		return UserDetails{}, errs
	}
	return UserDetails{Email: email, DisplayName: name}, nil
}

// CheckDeactivation allows deactivating anyone but yourself who is not
// already inactive. Deactivating an active administrator must also pass
// CheckAdminsRemain.
func CheckDeactivation(t UserTarget) error {
	switch {
	case t.Self:
		return New(ErrUserSelfDeactivation)
	case t.Status == UserInactive:
		return New(ErrUserAlreadyInactive)
	}
	return nil
}

// ValidateRoleAssignment checks that next may replace the target's current
// roles and returns it sorted and without duplicates. Every role must be in
// assignable; an empty set removes all roles. An inactive person's roles
// cannot be changed, and administrators cannot remove AdminRole from
// themselves. Removing AdminRole from an active administrator must also
// pass CheckAdminsRemain.
func ValidateRoleAssignment(t UserTarget, current, next, assignable []string) ([]string, error) {
	if !rolesAssignable(t.Status) {
		return nil, New(ErrUserInactiveRoles)
	}
	var errs Errors
	for i, role := range next {
		if !slices.Contains(assignable, role) {
			errs = append(errs, AtField(ErrRoleUnknown, fieldRoles+"["+strconv.Itoa(i)+"]"))
		}
	}
	if len(errs) > 0 {
		return nil, errs
	}
	if t.Self && slices.Contains(current, AdminRole) && !slices.Contains(next, AdminRole) {
		return nil, AtField(ErrUserSelfAdminRemoval, fieldRoles)
	}
	roles := slices.Clone(next)
	slices.Sort(roles)
	return slices.Compact(roles), nil
}

// IsActiveAdmin reports whether a person with status and roles counts as
// an active administrator. A pending administrator does not count: they
// may never log in.
func IsActiveAdmin(status UserStatus, roles []string) bool {
	return status == UserActive && slices.Contains(roles, AdminRole)
}

// CheckAdminsRemain allows a change that takes someone out of the active
// administrators (removing their admin role or deactivating them) only if
// remaining, the number of active administrators after the change, is at
// least one. Without one, nobody could manage people any more. The self
// rules above are not enough: two administrators could each remove the
// other at the same time.
func CheckAdminsRemain(remaining int) error {
	if remaining < 1 {
		return New(ErrLastAdmin)
	}
	return nil
}

// UserCommand is something an administrator can do to a person.
type UserCommand string

const (
	UserCommandUpdate      UserCommand = "update"       // change the display name
	UserCommandChangeEmail UserCommand = "change_email" // change the email
	UserCommandDeactivate  UserCommand = "deactivate"
	UserCommandAssignRoles UserCommand = "assign_roles"
)

// AvailableUserCommands lists the commands the rules above allow on t, in
// the order of the UserCommand constants. Assigning roles to yourself is
// available, limited by ValidateRoleAssignment.
func AvailableUserCommands(t UserTarget) []UserCommand {
	out := []UserCommand{UserCommandUpdate}
	if emailChangeable(t.Status) {
		out = append(out, UserCommandChangeEmail)
	}
	if CheckDeactivation(t) == nil {
		out = append(out, UserCommandDeactivate)
	}
	if rolesAssignable(t.Status) {
		out = append(out, UserCommandAssignRoles)
	}
	return out
}

// HasControlCharacter reports whether s contains a control character
// (Unicode category Cc, which includes NUL). None belongs in a name, an
// email, or a search, and PostgreSQL cannot store or compare text with NUL.
func HasControlCharacter(s string) bool {
	return strings.ContainsFunc(s, unicode.IsControl)
}

func emailChangeable(s UserStatus) bool { return s == UserPending }

func rolesAssignable(s UserStatus) bool { return s != UserInactive }

// checkEmail normalizes email and checks that it is a single address in
// one of allowedDomains.
func checkEmail(email string, allowedDomains []string) (string, *Error) {
	email = NormalizeEmail(email)
	if email == "" {
		return "", AtField(ErrUserEmailRequired, fieldEmail)
	}
	local, host, ok := strings.Cut(email, "@")
	if !ok || local == "" || host == "" || strings.Contains(host, "@") ||
		strings.ContainsFunc(email, unicode.IsSpace) || HasControlCharacter(email) {
		return "", AtField(ErrUserEmailInvalid, fieldEmail)
	}
	if !inAllowedDomain(email, allowedDomains) {
		return "", AtField(ErrUserEmailDomainNotAllowed, fieldEmail)
	}
	return email, nil
}

// checkDisplayName trims name and checks that it is not empty, has no
// control characters, and is at most DisplayNameMaxLength characters.
func checkDisplayName(name string) (string, *Error) {
	name = strings.TrimSpace(name)
	switch {
	case name == "":
		return "", AtField(ErrUserNameRequired, fieldDisplayName)
	case HasControlCharacter(name):
		return "", AtField(ErrUserNameInvalid, fieldDisplayName)
	case utf8.RuneCountInString(name) > DisplayNameMaxLength:
		return "", AtField(ErrUserNameTooLong, fieldDisplayName)
	}
	return name, nil
}
