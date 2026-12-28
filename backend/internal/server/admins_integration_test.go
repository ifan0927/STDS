//go:build integration && testlogin

package server_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"stds/backend/internal/platform/application/usecase"
	"stds/backend/internal/platform/domain"
	"stds/backend/internal/platform/infrastructure/postgres"
	"stds/backend/internal/server"
)

// raceStore is the people store on PostgreSQL, changed in two ways for
// TestConcurrentRemovalsKeepAnAdmin:
//
//   - CountActiveAdmins counts only the test's administrators. Tests
//     running in parallel on the same database leave active administrators
//     behind, and the scenario needs the test's two to be the only ones.
//   - The first ReplaceUserRoles or DeactivateUser, which comes after the
//     administrators check, calls pause with its transaction before
//     writing.
type raceStore struct {
	postgres.UserStore
	admins []string // IDs
	pause  func(ctx context.Context)
	paused *atomic.Bool // set by the first write; later writes do not pause
}

func (s raceStore) CountActiveAdmins(ctx context.Context) (int, error) {
	var n int
	err := postgres.Conn(ctx, s.Pool).QueryRow(ctx, `
		SELECT count(*) FROM platform_user u
		JOIN platform_user_role r ON r.user_id = u.id AND r.role = 'admin'
		WHERE u.id = ANY($1::uuid[]) AND u.is_active AND u.google_subject IS NOT NULL`, s.admins).Scan(&n)
	return n, err
}

func (s raceStore) ReplaceUserRoles(ctx context.Context, id string, roles []usecase.Role, now time.Time) error {
	if s.paused.CompareAndSwap(false, true) {
		s.pause(ctx)
	}
	return s.UserStore.ReplaceUserRoles(ctx, id, roles, now)
}

func (s raceStore) DeactivateUser(ctx context.Context, id string, now time.Time) error {
	if s.paused.CompareAndSwap(false, true) {
		s.pause(ctx)
	}
	return s.UserStore.DeactivateUser(ctx, id, now)
}

// activeAdmin adds a person who has logged in and holds the admin role,
// and returns their ID.
func activeAdmin(t *testing.T, pool *pgxpool.Pool, prefix string) string {
	t.Helper()
	ctx, now, s := context.Background(), time.Now(), postgres.UserStore{Pool: pool}
	u, err := s.CreateUser(ctx, domain.UserDetails{Email: uniqueEmail(prefix), DisplayName: prefix}, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE platform_user SET google_subject = $2 WHERE id = $1`, u.ID, "sub-"+u.Email); err != nil {
		t.Fatal(err)
	}
	if err := s.ReplaceUserRoles(ctx, u.ID, []usecase.Role{usecase.RoleAdmin}, now); err != nil {
		t.Fatal(err)
	}
	return u.ID
}

// Two administrators who take each other out of the administrators at the
// same time cannot leave the system without one. Both requests pass the
// permission check, as the actors' roles were read when they started; the
// second change waits for the first and then finds that it would remove
// the last active administrator.
func TestConcurrentRemovalsKeepAnAdmin(t *testing.T) {
	tests := []struct {
		name         string
		method, path string // path takes the target's ID
		body         string
	}{
		{"remove each other's admin role", http.MethodPut, "/users/%s/roles", `{"roles":[]}`},
		{"deactivate each other", http.MethodPost, "/users/%s/deactivate", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pool := openDB(t)
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			a, b := activeAdmin(t, pool, "race-a"), activeAdmin(t, pool, "race-b")

			// The first change reports its backend and waits, holding its
			// locks, until release is closed.
			holder, release := make(chan int32, 1), make(chan struct{})
			releaseOnce := sync.OnceFunc(func() { close(release) })
			defer releaseOnce()
			store := raceStore{UserStore: postgres.UserStore{Pool: pool}, admins: []string{a, b}, paused: &atomic.Bool{},
				pause: func(ctx context.Context) {
					var pid int32
					_ = postgres.Conn(ctx, pool).QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&pid)
					holder <- pid
					select {
					case <-release:
					case <-ctx.Done():
					}
				}}
			h, err := server.New(server.Config{
				Logger:         slog.New(slog.NewTextHandler(io.Discard, nil)),
				Deps:           usecase.NewDeps(postgres.TxRunner{Pool: pool}, postgres.AuditWriter{Pool: pool}, postgres.IdempotencyStore{}, time.Now),
				AllowedDomains: []string{"estate.tw"},
				Facilities:     sampleFacilities{},
				Parties:        sampleParties{},
				Properties:     sampleProperties{},
				Rooms:          sampleRooms{},
				Leases:         sampleLeases{},
				Users:          store,
				Ready:          pool.Ping,
				Authenticate:   authenticateFromHeader,
			})
			if err != nil {
				t.Fatal(err)
			}
			// send runs actor's request on target in the background.
			send := func(actor, target string) <-chan *httptest.ResponseRecorder {
				done := make(chan *httptest.ResponseRecorder, 1)
				req := httptest.NewRequestWithContext(ctx, tt.method, "/api/v1"+strings.Replace(tt.path, "%s", target, 1), strings.NewReader(tt.body))
				req.Header.Set("Content-Type", "application/json")
				req.Header.Set(testActorHeader, actor+":admin")
				go func() { done <- serve(h, req) }()
				return done
			}

			first := send(a, b)
			var pid int32
			select {
			case pid = <-holder:
			case rec := <-first:
				t.Fatalf("the first change ended before writing: %d %s", rec.Code, rec.Body)
			}
			if pid == 0 {
				t.Fatal("the first change's backend is unknown")
			}
			second := send(b, a)
			// Release the first change only once the second waits for it.
			for {
				var blocked bool
				err := pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE $1::int = ANY(pg_blocking_pids(pid)))`, pid).Scan(&blocked)
				if err != nil {
					t.Fatal(err)
				}
				if blocked {
					break
				}
				select {
				case rec := <-second:
					t.Fatalf("the second change ended while the first held its locks: %d %s", rec.Code, rec.Body)
				case <-time.After(10 * time.Millisecond):
				}
			}
			releaseOnce()

			if rec := <-first; rec.Code != http.StatusOK {
				t.Errorf("first change = %d %s, want 200", rec.Code, rec.Body)
			}
			rec := <-second
			if rec.Code != http.StatusConflict || decodeProblem(t, rec).Code != domain.ErrLastAdmin.ID() {
				t.Errorf("second change = %d %s, want 409 %s", rec.Code, rec.Body, domain.ErrLastAdmin.ID())
			}
			if n, err := store.CountActiveAdmins(ctx); err != nil || n != 1 {
				t.Errorf("active administrators left = %d, %v; want 1", n, err)
			}
		})
	}
}
