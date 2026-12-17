package domain_test

import (
	"testing"
	"time"

	"stds/backend/internal/platform/domain"
)

func TestCheckLogin(t *testing.T) {
	allowed := []string{"estate.tw", "Other.TW"}
	tests := []struct {
		name   string
		claims domain.LoginClaims
		want   *domain.Code
	}{
		{"allowed", domain.LoginClaims{Email: "a@estate.tw", EmailVerified: true, HostedDomain: "estate.tw"}, nil},
		{"second domain, mixed case", domain.LoginClaims{Email: "B@OTHER.tw", EmailVerified: true, HostedDomain: "other.tw"}, nil},
		{"unverified email", domain.LoginClaims{Email: "a@estate.tw", HostedDomain: "estate.tw"}, &domain.ErrLoginEmailUnverified},
		{"consumer account", domain.LoginClaims{Email: "a@gmail.com", EmailVerified: true}, &domain.ErrLoginDomainNotAllowed},
		{"allowed email, no hosted domain", domain.LoginClaims{Email: "a@estate.tw", EmailVerified: true}, &domain.ErrLoginDomainNotAllowed},
		{"hosted domain mismatch", domain.LoginClaims{Email: "a@estate.tw", EmailVerified: true, HostedDomain: "evil.tw"}, &domain.ErrLoginDomainNotAllowed},
		{"email domain mismatch", domain.LoginClaims{Email: "a@evil.tw", EmailVerified: true, HostedDomain: "estate.tw"}, &domain.ErrLoginDomainNotAllowed},
		{"suffix trick", domain.LoginClaims{Email: "a@notestate.tw", EmailVerified: true, HostedDomain: "estate.tw"}, &domain.ErrLoginDomainNotAllowed},
		{"no at sign", domain.LoginClaims{Email: "estate.tw", EmailVerified: true, HostedDomain: "estate.tw"}, &domain.ErrLoginDomainNotAllowed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := domain.CheckLogin(tt.claims, allowed)
			if tt.want == nil {
				if err != nil {
					t.Fatalf("CheckLogin() = %v, want nil", err)
				}
				return
			}
			errs := domain.AsErrors(err)
			if len(errs) != 1 || errs[0].Code != *tt.want {
				t.Fatalf("CheckLogin() = %v, want %s", err, tt.want.ID())
			}
		})
	}
}

func TestIsBootstrapAdminEmail(t *testing.T) {
	list := []string{"boss@estate.tw"}
	if !domain.IsBootstrapAdminEmail(" Boss@Estate.tw", list) {
		t.Error("listed email: want true")
	}
	if domain.IsBootstrapAdminEmail("staff@estate.tw", list) {
		t.Error("unlisted email: want false")
	}
	if domain.IsBootstrapAdminEmail("", []string{""}) {
		t.Error("empty email: want false")
	}
}

func TestEvaluateSession(t *testing.T) {
	login := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	fresh := domain.NewSessionTimes(login)

	tests := []struct {
		name string
		s    domain.SessionTimes
		now  time.Time
		want domain.SessionStatus
	}{
		{"just created", fresh, login, domain.SessionValid},
		{"verified 14m ago", fresh, login.Add(14 * time.Minute), domain.SessionValid},
		{"verified 15m ago", fresh, login.Add(15 * time.Minute), domain.SessionNeedsVerification},
		{"idle 59m", fresh, login.Add(59 * time.Minute), domain.SessionNeedsVerification},
		{"idle 60m", fresh, login.Add(time.Hour), domain.SessionEnded},
		{"active but past 8h", withLastSeen(fresh, login.Add(8*time.Hour-time.Minute), login.Add(8*time.Hour-time.Minute)), login.Add(8 * time.Hour), domain.SessionEnded},
		{"active within 8h", withLastSeen(fresh, login.Add(7*time.Hour), login.Add(7*time.Hour)), login.Add(7*time.Hour + time.Minute), domain.SessionValid},
		{"revoked", revoked(fresh), login, domain.SessionEnded},
		{"expiry beyond 8h, active, at 8h", withExpiry(withLastSeen(fresh, login.Add(8*time.Hour-time.Minute), login.Add(8*time.Hour-time.Minute)), login.Add(24*time.Hour)), login.Add(8 * time.Hour), domain.SessionEnded},
		{"expiry beyond 8h, active, before 8h", withExpiry(withLastSeen(fresh, login.Add(7*time.Hour), login.Add(7*time.Hour)), login.Add(24*time.Hour)), login.Add(7*time.Hour + time.Minute), domain.SessionValid},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := domain.EvaluateSession(tt.s, tt.now); got != tt.want {
				t.Errorf("EvaluateSession() = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestMayContinueUnverified(t *testing.T) {
	login := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	s := domain.NewSessionTimes(login)
	if !domain.MayContinueUnverified(s, login.Add(59*time.Minute)) {
		t.Error("59m since the last check: want true")
	}
	if domain.MayContinueUnverified(s, login.Add(time.Hour)) {
		t.Error("60m since the last check: want false")
	}
}

func withLastSeen(s domain.SessionTimes, seen, verified time.Time) domain.SessionTimes {
	s.LastSeenAt, s.VerifiedAt = seen, verified
	return s
}

func withExpiry(s domain.SessionTimes, expires time.Time) domain.SessionTimes {
	s.ExpiresAt = expires
	return s
}

func revoked(s domain.SessionTimes) domain.SessionTimes {
	s.Revoked = true
	return s
}
