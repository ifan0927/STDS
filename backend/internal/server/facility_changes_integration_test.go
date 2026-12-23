//go:build integration

package server_test

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"stds/backend/internal/apigen"
)

func wantFacilityActions(t *testing.T, item apigen.Facility) {
	t.Helper()
	want := []string{"leasing.facility.deactivate", "leasing.facility.rename"}
	switch item.Status {
	case "active":
	case "inactive":
		want = []string{"leasing.facility.restore"}
	default:
		t.Fatalf("unknown status %q", item.Status)
	}
	got := slices.Clone(item.AllowedActions)
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("%s actions = %v, want %v", item.Status, got, want)
	}
}

func TestLEASE_002_FacilityChanges(t *testing.T) {
	ctx, pool := t.Context(), openDB(t)
	longest := strings.Repeat(facilityName, facilityMaxLength)
	for _, tc := range []struct {
		name, before, verb, input string
		code                      int
		wantName, wantStatus      string
	}{
		{"trim at limit", "active", "rename", "　 " + longest + " 　", 200, longest, "active"},
		{"same list duplicate", "active", "rename", "LAN", 409, "wifi", "active"},
		{"other item case only", "active", "rename", "lan", 409, "wifi", "active"},
		{"inactive duplicate", "active", "rename", "舊設備", 409, "wifi", "active"},
		{"padded duplicate", "active", "rename", "　LAN　", 409, "wifi", "active"},
		{"own case only", "active", "rename", "WiFi", 200, "WiFi", "active"},
		{"other list", "active", "rename", "共享", 200, "共享", "active"},
		{"full width letters", "active", "rename", "ＬＡＮ", 200, "ＬＡＮ", "active"},
		{"invisible characters", "active", "rename", "\tLAN\u200b", 200, "\tLAN\u200b", "active"},
		{"deactivate", "active", "deactivate", "", 200, "wifi", "inactive"},
		{"restore", "inactive", "restore", "", 200, "wifi", "active"},
		{"rename inactive", "inactive", "rename", "新版", 409, "wifi", "inactive"},
		{"deactivate inactive", "inactive", "deactivate", "", 409, "wifi", "inactive"},
		{"restore active", "active", "restore", "", 409, "wifi", "active"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tx, err := pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback(ctx) }()
			_, err = tx.Exec(ctx, `INSERT INTO leasing_facility (id, category, name, status) VALUES
				($1, 'room', 'wifi', $2), ($3, 'room', 'LAN', 'active'), ($4, 'public', '共享', 'active'),
				(gen_random_uuid(), 'room', '舊設備', 'inactive')`,
				pendingID, tc.before, adminID, inactiveID)
			if err != nil {
				t.Fatal(err)
			}
			s := facilityServer(t, pool, tx)
			req := changeFacility(pendingID, tc.verb, "")
			if tc.verb == "rename" {
				req = renameFacility(pendingID, tc.input)
			}
			_, rec := s.send(req)
			if rec.Code != tc.code {
				t.Fatalf("got %d %s, want %d", rec.Code, rec.Body, tc.code)
			}
			wantAudits := 0
			if tc.code == 200 {
				wantAudits = 1
				var item apigen.Facility
				if json.Unmarshal(rec.Body.Bytes(), &item) != nil || item.Id.String() != pendingID ||
					item.Name != tc.wantName || string(item.Status) != tc.wantStatus || item.Category != "room" {
					t.Fatalf("unexpected facility: %s", rec.Body)
				}
				wantFacilityActions(t, item)
			} else if tc.verb == "rename" && tc.before == "active" {
				wantDuplicateFacility(t, rec)
			} else if tc.verb != "rename" && decodeProblem(t, rec).Code != "leasing.facility_state" {
				t.Errorf("want leasing.facility_state, got %s", rec.Body)
			}
			var name, status string
			err = tx.QueryRow(ctx, "SELECT name, status FROM leasing_facility WHERE id = $1 AND category = 'room'", pendingID).Scan(&name, &status)
			if err != nil || name != tc.wantName || status != tc.wantStatus {
				t.Errorf("stored %q %s, %v, want %q %s", name, status, err, tc.wantName, tc.wantStatus)
			}
			var total, matched int
			err = tx.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE actor_id = $1 AND action = $2)
				FROM platform_audit_log WHERE target_type = 'facility' AND target_id = $3`, activeID, "leasing.facility."+tc.verb, pendingID).Scan(&total, &matched)
			if err != nil || total != wantAudits || matched != wantAudits {
				t.Errorf("audits = %d, matching = %d, %v, want %d", total, matched, err, wantAudits)
			}
		})
	}
}

func TestLEASE_002_FacilityListActions(t *testing.T) {
	ctx, pool := t.Context(), openDB(t)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `INSERT INTO leasing_facility (category, name, status) VALUES
		('room', 'wifi', 'active'), ('public', 'wifi', 'inactive')`); err != nil {
		t.Fatal(err)
	}
	s := facilityServer(t, pool, tx)
	_, rec := s.send(contractRequest{method: "GET", path: "/facilities?q=wifi", actor: asStaff})
	var page apigen.FacilityList
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &page) != nil || len(page.Items) != 2 ||
		page.Items[0].Status != "active" || page.Items[1].Status != "inactive" {
		t.Fatalf("want both states, got %d %s", rec.Code, rec.Body)
	}
	for _, item := range page.Items {
		wantFacilityActions(t, item)
	}
}

// A concurrent writer changes the state while the HTTP request waits.
// A single SELECT * FOR UPDATE can also return the new state, so inspect
// the blocked statement to enforce the ID-only lock in ADR 0018.
func TestLEASE_002_LockBeforeRead(t *testing.T) {
	pool := openDB(t)
	s := facilityServer(t, pool, pool)
	lockOnly := regexp.MustCompile(`(?is)\bselect\s+(?:\w+\.)?id\s+from\s+leasing_facility\b.*\bfor\s+update\b`)
	for _, tc := range []struct{ verb, before, after string }{
		{"rename", "active", "inactive"},
		{"deactivate", "active", "inactive"},
		{"restore", "inactive", "active"},
	} {
		t.Run(tc.verb, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
			defer cancel()
			var id string
			err := pool.QueryRow(ctx, `INSERT INTO leasing_facility (category, name, status)
				VALUES ('room', 'wifi', $1) RETURNING id`, tc.before).Scan(&id)
			if err != nil {
				t.Fatal(err)
			}
			defer func() {
				if _, err := pool.Exec(t.Context(), "DELETE FROM leasing_facility WHERE id = $1", id); err != nil {
					t.Error(err)
				}
			}()
			tx, err := pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			var requests sync.WaitGroup
			defer requests.Wait()
			defer func() { _ = tx.Rollback(t.Context()) }()
			if _, err := tx.Exec(ctx, "UPDATE leasing_facility SET status = $1 WHERE id = $2", tc.after, id); err != nil {
				t.Fatal(err)
			}
			req := changeFacility(id, tc.verb, "")
			if tc.verb == "rename" {
				req = renameFacility(id, "網路")
			}
			result := make(chan *httptest.ResponseRecorder, 1)
			requests.Go(func() {
				_, rec := s.send(req)
				result <- rec
			})
			for {
				var query string
				err := pool.QueryRow(ctx, `SELECT coalesce((SELECT query FROM pg_stat_activity
					WHERE $1::int = ANY(pg_blocking_pids(pid))), '')`, tx.Conn().PgConn().PID()).Scan(&query)
				if err != nil {
					t.Fatal(err)
				}
				if query != "" {
					if !lockOnly.MatchString(query) {
						t.Errorf("expected an ID-only row lock, got %s", query)
					}
					break
				}
				select {
				case rec := <-result:
					t.Fatalf("ended before lock release: %d %s", rec.Code, rec.Body)
				case <-time.After(10 * time.Millisecond):
				}
			}
			if err := tx.Commit(ctx); err != nil {
				t.Fatal(err)
			}
			if rec := <-result; rec.Code != 409 {
				t.Errorf("expected conflict after change to %s, got %d %s", tc.after, rec.Code, rec.Body)
			}
		})
	}
}

func TestLEASE_002_UnknownFacility(t *testing.T) {
	ctx, pool := t.Context(), openDB(t)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	s := facilityServer(t, pool, tx)
	for _, verb := range []string{"deactivate", "restore"} {
		t.Run(verb, func(t *testing.T) {
			_, rec := s.send(changeFacility(unknownID, verb, ""))
			if rec.Code != 404 || decodeProblem(t, rec).Code != "leasing.facility_not_found" {
				t.Errorf("got %d %s, want 404 leasing.facility_not_found", rec.Code, rec.Body)
			}
			var audits int
			err := tx.QueryRow(ctx, `SELECT count(*) FROM platform_audit_log
				WHERE target_type = 'facility' AND target_id = $1`, unknownID).Scan(&audits)
			if err != nil || audits != 0 {
				t.Errorf("audits = %d, %v, want 0", audits, err)
			}
		})
	}
}
