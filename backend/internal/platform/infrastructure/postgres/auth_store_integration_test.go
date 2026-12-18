//go:build integration

package postgres_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"stds/backend/internal/platform/application"
	"stds/backend/internal/platform/application/usecase"
	"stds/backend/internal/platform/domain"
	"stds/backend/internal/platform/infrastructure/postgres"
	"stds/backend/internal/platform/infrastructure/secretbox"
)

func newAuthStore(t *testing.T) postgres.AuthStore {
	t.Helper()
	box, err := secretbox.FromBase64(base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{3}, 32)))
	if err != nil {
		t.Fatal(err)
	}
	return postgres.AuthStore{Pool: openPool(t), Box: box}
}

func TestUpsertLoginUser(t *testing.T) {
	s := newAuthStore(t)
	ctx, now := context.Background(), time.Now().UTC()
	email := uniqueID("u") + "@estate.tw"

	first, err := s.UpsertLoginUser(ctx, application.Identity{Subject: "sub-" + email, Email: email, Name: "A"}, now)
	if err != nil || !first.Active || len(first.Roles) != 0 || first.Name != "A" {
		t.Fatalf("first login = %+v, %v; want active user without roles", first, err)
	}
	// Later logins keep the stored name: administrators manage it.
	again, err := s.UpsertLoginUser(ctx, application.Identity{Subject: "sub-" + email, Email: email, Name: "A2"}, now)
	if err != nil || again.ID != first.ID || again.Name != "A" {
		t.Fatalf("second login = %+v, %v; want same user keeping the name A", again, err)
	}

	// Another Google account with the same email must not take the user over.
	if _, err := s.UpsertLoginUser(ctx, application.Identity{Subject: "other-" + email, Email: email}, now); !isCode(err, domain.ErrLoginFailed) {
		t.Errorf("takeover attempt = %v, want platform.login_failed", err)
	}
}

func TestUpsertLoginUserClaimsPreCreatedUser(t *testing.T) {
	s := newAuthStore(t)
	ctx, now := context.Background(), time.Now().UTC()
	email := uniqueID("pre") + "@estate.tw"
	var id string
	if err := s.Pool.QueryRow(ctx, `INSERT INTO platform_user (email, created_at, updated_at) VALUES ($1, $2, $2) RETURNING id`, email, now).Scan(&id); err != nil {
		t.Fatal(err)
	}

	u, err := s.UpsertLoginUser(ctx, application.Identity{Subject: "sub-" + email, Email: email}, now)
	if err != nil || u.ID != id {
		t.Errorf("login = %+v, %v; want the pre-created user %s", u, err, id)
	}
}

// A pre-created person keeps the name the administrator gave at the first
// login and after it, including a later rename by an administrator.
func TestLoginKeepsTheAdministratorsName(t *testing.T) {
	s := newAuthStore(t)
	users := postgres.UserStore{Pool: s.Pool}
	ctx, now := context.Background(), time.Now().UTC()
	email := uniqueID("named") + "@estate.tw"
	pre, err := users.CreateUser(ctx, domain.UserDetails{Email: email, DisplayName: "王小明"}, now)
	if err != nil {
		t.Fatal(err)
	}
	login := application.Identity{Subject: "sub-" + email, Email: email, Name: "Google Name"}

	first, err := s.UpsertLoginUser(ctx, login, now)
	if err != nil || first.ID != pre.ID || first.Name != "王小明" {
		t.Fatalf("first login = %+v, %v; want the pre-created user %s keeping the name 王小明", first, err, pre.ID)
	}
	if err := users.UpdateUserDetails(ctx, pre.ID, domain.UserDetails{Email: email, DisplayName: "王大明"}, now); err != nil {
		t.Fatal(err)
	}
	later, err := s.UpsertLoginUser(ctx, login, now)
	if err != nil || later.ID != pre.ID || later.Name != "王大明" {
		t.Errorf("later login = %+v, %v; want the renamed user keeping the name 王大明", later, err)
	}
}

// A linked user's email follows the Google account.
func TestLoginSyncsTheEmailOfALinkedUser(t *testing.T) {
	s := newAuthStore(t)
	ctx, now := context.Background(), time.Now().UTC()
	email := uniqueID("sync") + "@estate.tw"
	first, err := s.UpsertLoginUser(ctx, application.Identity{Subject: "sub-" + email, Email: email, Name: "A"}, now)
	if err != nil {
		t.Fatal(err)
	}
	changed := uniqueID("synced") + "@estate.tw"
	again, err := s.UpsertLoginUser(ctx, application.Identity{Subject: "sub-" + email, Email: changed, Name: "A"}, now)
	if err != nil || again.ID != first.ID || again.Email != changed {
		t.Errorf("login with a changed email = %+v, %v; want user %s with email %s", again, err, first.ID, changed)
	}
}

func TestRolesTokensAndSessions(t *testing.T) {
	s := newAuthStore(t)
	ctx, now := context.Background(), time.Now().UTC()
	email := uniqueID("r") + "@estate.tw"
	u, err := s.UpsertLoginUser(ctx, application.Identity{Subject: "sub-" + email, Email: email}, now)
	if err != nil {
		t.Fatal(err)
	}

	for range 2 { // granting twice is a no-op
		if err := s.GrantRole(ctx, u.ID, usecase.RoleAdmin, now); err != nil {
			t.Fatal(err)
		}
	}

	if tok, _ := s.RefreshToken(ctx, u.ID); tok != "" {
		t.Errorf("token before save = %q, want empty", tok)
	}
	if err := s.SaveRefreshToken(ctx, u.ID, "rt-secret", now); err != nil {
		t.Fatal(err)
	}
	var stored []byte
	if err := s.Pool.QueryRow(ctx, `SELECT refresh_token_encrypted FROM platform_google_token WHERE user_id = $1`, u.ID).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if len(stored) == 0 || bytes.Contains(stored, []byte("rt-secret")) {
		t.Errorf("stored token = %q, want non-empty ciphertext without the plaintext", stored)
	}
	if tok, err := s.RefreshToken(ctx, u.ID); err != nil || tok != "rt-secret" {
		t.Errorf("RefreshToken() = %q, %v", tok, err)
	}

	otherEmail := uniqueID("bystander") + "@estate.tw"
	other, err := s.UpsertLoginUser(ctx, application.Identity{Subject: "sub-" + otherEmail, Email: otherEmail}, now)
	if err != nil {
		t.Fatal(err)
	}
	own := [][]byte{newHash(t), newHash(t)} // two browsers
	bystander := newHash(t)
	for _, sess := range []struct {
		hash   []byte
		userID string
	}{{own[0], u.ID}, {own[1], u.ID}, {bystander, other.ID}} {
		if err := s.CreateSession(ctx, sess.hash, application.Session{UserID: sess.userID, Provider: application.SessionProviderGoogle, Times: domain.NewSessionTimes(now)}); err != nil {
			t.Fatal(err)
		}
	}
	sess, su, ok, err := s.SessionByTokenHash(ctx, own[0])
	if err != nil || !ok || su.ID != u.ID || len(su.Roles) != 1 || sess.Times.Revoked {
		t.Fatalf("SessionByTokenHash() = %+v %+v %v %v", sess, su, ok, err)
	}
	if err := s.RevokeUserSessions(ctx, u.ID, now); err != nil {
		t.Fatal(err)
	}
	revoked := func(hash []byte) bool {
		t.Helper()
		sess, _, ok, err := s.SessionByTokenHash(ctx, hash)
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

// newHash returns a random 32-byte session token hash.
func newHash(t *testing.T) []byte {
	t.Helper()
	h := make([]byte, 32)
	if _, err := rand.Read(h); err != nil {
		t.Fatal(err)
	}
	return h
}

func TestTouchSession(t *testing.T) {
	s := newAuthStore(t)
	ctx, now := context.Background(), time.Now().UTC().Truncate(time.Microsecond)
	email := uniqueID("touch") + "@estate.tw"
	u, err := s.UpsertLoginUser(ctx, application.Identity{Subject: "sub-" + email, Email: email}, now)
	if err != nil {
		t.Fatal(err)
	}
	hash := newHash(t)
	if err := s.CreateSession(ctx, hash, application.Session{UserID: u.ID, Provider: application.SessionProviderGoogle, Times: domain.NewSessionTimes(now)}); err != nil {
		t.Fatal(err)
	}
	sess, _, _, err := s.SessionByTokenHash(ctx, hash)
	if err != nil {
		t.Fatal(err)
	}
	touch := func(seen, verified time.Time) bool {
		t.Helper()
		ok, err := s.TouchSession(ctx, sess.ID, seen, verified)
		if err != nil {
			t.Fatal(err)
		}
		return ok
	}

	newer := now.Add(10 * time.Minute)
	if !touch(newer, newer) {
		t.Fatal("TouchSession() on a live session = false")
	}
	// A slower request that started earlier must not move the times back.
	if !touch(now.Add(5*time.Minute), now) {
		t.Fatal("TouchSession() from an older request = false, want true")
	}
	got, _, _, _ := s.SessionByTokenHash(ctx, hash)
	if !got.Times.LastSeenAt.Equal(newer) || !got.Times.VerifiedAt.Equal(newer) {
		t.Errorf("times after an older touch = %v / %v, want both %v", got.Times.LastSeenAt, got.Times.VerifiedAt, newer)
	}

	if touch(now.Add(domain.SessionMaxAge), now.Add(domain.SessionMaxAge)) {
		t.Error("TouchSession() at expiry = true, want false")
	}
	if err := s.RevokeSession(ctx, sess.ID, newer); err != nil {
		t.Fatal(err)
	}
	if touch(newer.Add(time.Minute), newer.Add(time.Minute)) {
		t.Error("TouchSession() after revocation = true, want false")
	}
}

// The database refuses sessions that would outlive the 8-hour maximum.
func TestSessionMaxAgeIsEnforcedByDatabase(t *testing.T) {
	s := newAuthStore(t)
	ctx, now := context.Background(), time.Now().UTC()
	email := uniqueID("maxage") + "@estate.tw"
	u, err := s.UpsertLoginUser(ctx, application.Identity{Subject: "sub-" + email, Email: email}, now)
	if err != nil {
		t.Fatal(err)
	}
	times := domain.NewSessionTimes(now)
	if err := s.CreateSession(ctx, newHash(t), application.Session{UserID: u.ID, Provider: application.SessionProviderGoogle, Times: times}); err != nil {
		t.Fatalf("8-hour session refused: %v", err)
	}
	times.ExpiresAt = now.Add(domain.SessionMaxAge + time.Second)
	err = s.CreateSession(ctx, newHash(t), application.Session{UserID: u.ID, Provider: application.SessionProviderGoogle, Times: times})
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23514" || pgErr.ConstraintName != "platform_session_max_age" {
		t.Errorf("CreateSession() beyond 8 hours = %v, want check violation of platform_session_max_age", err)
	}
}

func isCode(err error, code domain.Code) bool {
	errs := domain.AsErrors(err)
	return len(errs) == 1 && errs[0].Code == code
}
