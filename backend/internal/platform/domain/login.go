package domain

import (
	"slices"
	"strings"
	"time"
	"unicode"
)

// Login and session rules.
var (
	ErrLoginDomainNotAllowed = Define("platform.login_domain_not_allowed", KindForbidden, "此帳號不屬於公司網域，無法登入")
	ErrLoginEmailUnverified  = Define("platform.login_email_unverified", KindForbidden, "此 Google 帳號的 email 尚未驗證，無法登入")
	ErrLoginFailed           = Define("platform.login_failed", KindInvalid, "登入失敗，請重新登入")
	ErrUserInactive          = Define("platform.user_inactive", KindForbidden, "此帳號已停用")
)

// Session timing.
const (
	SessionMaxAge         = 8 * time.Hour    // from login, regardless of activity
	SessionIdleTimeout    = time.Hour        // since the last request
	SessionVerifyInterval = 15 * time.Minute // how often the Google account is re-checked
	SessionVerifyGrace    = time.Hour        // how long a session may go on while Google cannot be reached
)

// LoginClaims are the identity facts Google asserts about the person logging in.
type LoginClaims struct {
	Email         string
	EmailVerified bool
	HostedDomain  string // Workspace domain; empty for consumer Google accounts
}

// NormalizeEmail lower-cases and trims an email address.
func NormalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// CheckLogin allows only verified accounts whose Workspace domain and email
// domain are both in allowedDomains.
func CheckLogin(c LoginClaims, allowedDomains []string) error {
	if !c.EmailVerified {
		return New(ErrLoginEmailUnverified)
	}
	if !inAllowedDomain(c.Email, allowedDomains) || !containsFold(allowedDomains, c.HostedDomain) {
		return New(ErrLoginDomainNotAllowed)
	}
	return nil
}

// CheckLoginEmail refuses an email with a control character. The email
// comes from Google or the test login double, not through the rules for
// people, and becomes the person's email, which must not contain one.
func CheckLoginEmail(email string) error {
	if HasControlCharacter(email) {
		return New(ErrLoginFailed)
	}
	return nil
}

// CleanLoginName removes the control characters from the name Google or
// the test login double supplies. Unlike a name an administrator enters,
// it is not refused: that would lock the person out over their Google
// name. It is only the initial display name, so the other rules for names
// do not apply to it either (ADR 0018).
func CleanLoginName(name string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1 // drop it
		}
		return r
	}, name)
}

// inAllowedDomain reports whether the part of email after the first "@" is
// one of allowedDomains.
func inAllowedDomain(email string, allowedDomains []string) bool {
	_, host, ok := strings.Cut(NormalizeEmail(email), "@")
	return ok && containsFold(allowedDomains, host)
}

func containsFold(list []string, s string) bool {
	if s == "" {
		return false
	}
	return slices.ContainsFunc(list, func(v string) bool { return strings.EqualFold(strings.TrimSpace(v), s) })
}

// IsBootstrapAdminEmail reports whether email is listed in the bootstrap
// configuration. A listed person becomes the first administrator only if the
// bootstrap has never happened; the store records that it did, so it happens
// at most once.
func IsBootstrapAdminEmail(email string, bootstrapEmails []string) bool {
	return containsFold(bootstrapEmails, NormalizeEmail(email))
}

// SessionTimes are the timestamps that decide whether a session is usable.
type SessionTimes struct {
	CreatedAt  time.Time
	ExpiresAt  time.Time
	LastSeenAt time.Time
	VerifiedAt time.Time
	Revoked    bool
}

// NewSessionTimes returns the timestamps of a session created at now.
func NewSessionTimes(now time.Time) SessionTimes {
	return SessionTimes{CreatedAt: now, ExpiresAt: now.Add(SessionMaxAge), LastSeenAt: now, VerifiedAt: now}
}

// SessionStatus is the outcome of EvaluateSession.
type SessionStatus int

const (
	SessionValid             SessionStatus = iota + 1
	SessionNeedsVerification               // valid, but the Google account must be re-checked first
	SessionEnded                           // revoked, expired, or idle too long
)

// EvaluateSession decides whether a session may serve a request at now. A
// session ends SessionMaxAge after creation even if ExpiresAt is later.
func EvaluateSession(s SessionTimes, now time.Time) SessionStatus {
	switch {
	case s.Revoked, !now.Before(s.ExpiresAt), !now.Before(s.CreatedAt.Add(SessionMaxAge)),
		now.Sub(s.LastSeenAt) >= SessionIdleTimeout:
		return SessionEnded
	case now.Sub(s.VerifiedAt) >= SessionVerifyInterval:
		return SessionNeedsVerification
	default:
		return SessionValid
	}
}

// MayContinueUnverified reports whether a session whose Google account
// could not be re-checked (Google temporarily unavailable) may still serve
// requests: only within SessionVerifyGrace of the last successful check.
func MayContinueUnverified(s SessionTimes, now time.Time) bool {
	return now.Sub(s.VerifiedAt) < SessionVerifyGrace
}
