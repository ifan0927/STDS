//go:build integration && testlogin

package server_test

import (
	"context"
	"testing"
	"time"

	platformapp "stds/backend/internal/platform/application"
	"stds/backend/internal/platform/application/usecase"
	"stds/backend/internal/platform/domain"
	"stds/backend/internal/platform/infrastructure/postgres"
)

// Expired results go, others stay, a second run changes nothing, and a
// purged key runs its use case again. The clock is days behind: tests
// running in parallel on this database keep their keys, and an operation
// that read the real time would delete the ones that must stay.
func TestPurgeIdempotencyKeysOnPostgres(t *testing.T) {
	pool := openDB(t)
	ctx := context.Background()
	purgeAt := time.Now().UTC().Truncate(time.Microsecond).Add(-72 * time.Hour)
	var now time.Time
	keys := postgres.IdempotencyStore{}
	deps := usecase.NewDeps(postgres.TxRunner{Pool: pool}, postgres.AuditWriter{Pool: pool}, keys, func() time.Time { return now })
	service := platformapp.NewService(deps, []string{"estate.tw"}, postgres.UserStore{Pool: pool})
	jobs := platformapp.NewJobs(deps, keys)
	actor := usecase.Actor{UserID: uniqueEmail("purge"), Roles: []usecase.Role{usecase.RoleAdmin}}
	create := func(key, email string) error {
		_, err := service.CreateUser.ExecuteIdempotent(ctx, actor, key, platformapp.NewUser{Email: email, DisplayName: "清除測試"})
		return err
	}
	saved := func(key string) bool {
		return countRows(t, pool, `SELECT count(*) FROM platform_idempotency_key WHERE actor_id = $1 AND key = $2`, actor.UserID, key) == 1
	}

	kept := map[string]bool{"expired": false, "exactly 24h": true, "recent": true}
	for key, age := range map[string]time.Duration{
		"expired": 24*time.Hour + time.Microsecond, "exactly 24h": 24 * time.Hour, "recent": time.Hour,
	} {
		now = purgeAt.Add(-age)
		if err := create(key, uniqueEmail("purge")); err != nil {
			t.Fatal(err)
		}
	}

	now = purgeAt
	if err := create("expired", uniqueEmail("purge")); !isCode(err, domain.ErrIdempotencyKeyReused) {
		t.Fatalf("other input under a saved key = %v, want %s", err, domain.ErrIdempotencyKeyReused.ID())
	}
	for run := 1; run <= 2; run++ {
		n, err := jobs.PurgeIdempotencyKeys.Execute(ctx, struct{}{})
		if err != nil || (run == 1) != (n > 0) {
			t.Errorf("run %d deleted %d, %v; want some the first time only", run, n, err)
		}
		for key, want := range kept {
			if got := saved(key); got != want {
				t.Errorf("after run %d: %q saved = %v, want %v", run, key, got, want)
			}
		}
	}
	if err := create("expired", uniqueEmail("purge")); err != nil || !saved("expired") {
		t.Errorf("purged key used again = %v, want it to run and be saved", err)
	}
}

func isCode(err error, code domain.Code) bool {
	errs := domain.AsErrors(err)
	return len(errs) == 1 && errs[0].Code == code
}
