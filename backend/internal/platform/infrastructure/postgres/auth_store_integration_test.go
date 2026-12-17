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
	again, err := s.UpsertLoginUser(ctx, application.Identity{Subject: "sub-" + email, Email: email, Name: "A2"}, now)
	if err != nil || again.ID != first.ID || again.Name != "A2" {
		t.Fatalf("second login = %+v, %v; want same user with updated name", again, err)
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
	_ = s.Pool.QueryRow(ctx, `SELECT refresh_token_encrypted FROM platform_google_token WHERE user_id = $1`, u.ID).Scan(&stored)
	if bytes.Contains(stored, []byte("rt-secret")) {
		t.Error("refresh token stored in plaintext")
	}
	if tok, err := s.RefreshToken(ctx, u.ID); err != nil || tok != "rt-secret" {
		t.Errorf("RefreshToken() = %q, %v", tok, err)
	}

	hash := bytes.Repeat([]byte{byte(now.Nanosecond())}, 32)
	hash[0], hash[1] = byte(now.Second()), byte(now.Nanosecond()>>8)
	if err := s.CreateSession(ctx, hash, application.Session{UserID: u.ID, Provider: application.SessionProviderGoogle, Times: domain.NewSessionTimes(now)}); err != nil {
		t.Fatal(err)
	}
	sess, su, ok, err := s.SessionByTokenHash(ctx, hash)
	if err != nil || !ok || su.ID != u.ID || len(su.Roles) != 1 || sess.Times.Revoked {
		t.Fatalf("SessionByTokenHash() = %+v %+v %v %v", sess, su, ok, err)
	}
	if err := s.RevokeUserSessions(ctx, u.ID, now); err != nil {
		t.Fatal(err)
	}
	if sess, _, _, _ = s.SessionByTokenHash(ctx, hash); !sess.Times.Revoked {
		t.Error("session not revoked")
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
