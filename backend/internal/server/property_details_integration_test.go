//go:build integration

package server_test

import (
	"context"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"stds/backend/internal/apigen"
)

func TestPropertyDetailsStorage(t *testing.T) {
	facility := " \n床" + strings.Repeat("🏠", 1995) + "\n "
	note := "\n 房" + strings.Repeat("間", 1995) + " \n"
	for _, tc := range []struct {
		test    string
		input   *propertyDetails
		want    propertyDetails
		display string
	}{
		{"LEASE-009 omitted", nil, propertyDetails{}, "河岸"},
		{"LEASE-009 empty", &propertyDetails{}, propertyDetails{}, "河岸"},
		{"LEASE-009 own name", &propertyDetails{shortName: "河岸"}, propertyDetails{shortName: "河岸"}, "河岸"},
		{"LEASE-011 blanks", &propertyDetails{" 　 ", "   ", "\n\n"}, propertyDetails{}, "河岸"},
		{"LEASE-011 blanks reversed", &propertyDetails{" 　Park　 ", "\n\n", "   "}, propertyDetails{shortName: "Park"}, "Park"},
		{"LEASE-011 preserved", &propertyDetails{" 　Ri Ver　 ", facility, note}, propertyDetails{"Ri Ver", facility, note}, "Ri Ver"},
	} {
		t.Run(tc.test, func(t *testing.T) {
			tx, s := propertyTestServer(t)
			addPropertyPhone(t, tx, adminID)
			r := createProperty(asStaff, "storage", "河岸", "一號", adminID)
			if tc.input != nil {
				r = tc.input.withRequest(t, r)
			}
			req, rec := s.send(r)
			tc.want.checkResponse(t, rec)
			loadContract(t).validate(t, req, rec)
			var matches bool
			err := tx.QueryRow(t.Context(), `SELECT short_name IS NOT DISTINCT FROM nullif($1, '')
				AND facility_notes IS NOT DISTINCT FROM nullif($2, '')
				AND notes IS NOT DISTINCT FROM nullif($3, '')
				FROM leasing_property WHERE name = '河岸'`,
				tc.want.shortName, tc.want.facilityNote, tc.want.note).Scan(&matches)
			if err != nil || !matches {
				t.Errorf("stored values differ from expected response or missing values are not NULL: %v", err)
			}
			propertyList(t, s, "", 1, tc.display)
		})
	}
}

func propertyNameConflict(field string) apigen.FieldError {
	return apigen.FieldError{Field: field, Code: "leasing.property_name_taken", Message: "已有其他物業使用這個名稱或簡稱"}
}

func TestPropertyNameConflicts(t *testing.T) {
	for _, status := range []string{"managed", "ended"} {
		t.Run(status, func(t *testing.T) {
			tx, s := propertyTestServer(t)
			addPropertyPhone(t, tx, adminID, inactiveID)
			_, err := tx.Exec(t.Context(), `INSERT INTO leasing_property(name, short_name, address, landlord_id, status)
				VALUES ('River', 'Bank', '一號', $1, $2), ('Hill', 'Top', '二號', $1, $2)`, adminID, status)
			if err != nil {
				t.Fatal(err)
			}
			name, short := propertyNameConflict("name"), propertyNameConflict("shortName")
			for i, tc := range []struct {
				test, name, shortName string
				want                  []apigen.FieldError
			}{
				{"LEASE-008 name vs name", "rIVER", "新", []apigen.FieldError{name}},
				{"LEASE-008 name vs short name", "bANK", "新", []apigen.FieldError{name}},
				{"LEASE-009 short name vs short name", "新城", "bANK", []apigen.FieldError{short}},
				{"LEASE-009 short name vs name", "新城", "rIVER", []apigen.FieldError{short}},
				{"LEASE-009 both on one property", "rIVER", "bANK", []apigen.FieldError{name, short}},
				{"LEASE-009 both across properties", "bANK", "hILL", []apigen.FieldError{name, short}},
			} {
				t.Run(tc.test, func(t *testing.T) {
					r := createProperty(asAdmin, "conflict"+strconv.Itoa(i), " 　"+tc.name+"　 ", "三號", inactiveID)
					d := propertyDetails{shortName: " 　" + tc.shortName + "　 "}
					_, rec := s.send(d.withRequest(t, r))
					wantPropertyFieldErrors(t, rec, 409, tc.want...)
				})
			}
			r := createProperty(asAdmin, "distinct", "Ｂａｎｋ", "三號", inactiveID)
			d := propertyDetails{shortName: "Ｒｉｖｅｒ"}
			_, rec := s.send(d.withRequest(t, r))
			d.checkResponse(t, rec)
		})
	}
}

func TestLEASE_009_ConcurrentNameAndShortName(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	pool := openDB(t)
	s := facilityServer(t, pool, pool)
	var landlords []string
	defer func() {
		if _, err := pool.Exec(t.Context(), "DELETE FROM leasing_property WHERE landlord_id = ANY($1::uuid[])", landlords); err != nil {
			t.Error(err)
		}
		if _, err := pool.Exec(t.Context(), "DELETE FROM leasing_party WHERE id = ANY($1::uuid[])", landlords); err != nil {
			t.Error(err)
		}
	}()
	for range 2 {
		var id string
		if err := pool.QueryRow(ctx, "INSERT INTO leasing_party(category, name) VALUES ('person', '王明') RETURNING id").Scan(&id); err != nil {
			t.Fatal(err)
		}
		landlords = append(landlords, id)
		addPropertyPhone(t, pool, id)
	}
	shared := "河" + landlords[0][:8]
	first := createProperty(asStaff, landlords[0], shared, "一號", landlords[0])
	second := createProperty(asAdmin, landlords[1], "園"+landlords[1], "二號", landlords[1])
	second = propertyDetails{shortName: shared}.withRequest(t, second)

	// Allow reads but hold inserts. Without serialization both checks can see an empty table.
	lock, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	defer wg.Wait()
	defer func() { _ = lock.Rollback(t.Context()) }()
	if _, err := lock.Exec(ctx, "LOCK TABLE leasing_property IN SHARE MODE"); err != nil {
		t.Fatal(err)
	}
	type result struct {
		field string
		rec   *httptest.ResponseRecorder
	}
	results := make(chan result, 2)
	for field, r := range map[string]contractRequest{"name": first, "shortName": second} {
		wg.Go(func() {
			_, rec := s.send(r)
			results <- result{field, rec}
		})
	}
	// A request may be waiting for the other request instead of the table.
	for {
		var waiting int
		err := lock.QueryRow(ctx, `WITH RECURSIVE blocked(pid) AS (
			SELECT pg_backend_pid()
			UNION
			SELECT l.pid FROM pg_locks l
			JOIN blocked b ON b.pid = ANY(pg_blocking_pids(l.pid))
			WHERE NOT l.granted
		)
		SELECT count(*) FROM blocked WHERE pid <> pg_backend_pid()`).Scan(&waiting)
		if err != nil {
			t.Fatal(err)
		}
		if waiting == 2 {
			break
		}
		select {
		case early := <-results:
			t.Fatalf("%s finished before both requests were blocked: %d %s", early.field, early.rec.Code, early.rec.Body)
		case <-time.After(10 * time.Millisecond):
		}
	}
	if err := lock.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	winner, loser := <-results, <-results
	if loser.rec.Code == 201 {
		winner, loser = loser, winner
	}
	if winner.rec.Code != 201 {
		t.Fatalf("want one creation, got %d %s and %d %s", winner.rec.Code, winner.rec.Body, loser.rec.Code, loser.rec.Body)
	}
	wantPropertyError(t, loser.rec, 409, propertyNameConflict(loser.field))
	var count, matching int
	err = pool.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE name = $1 OR short_name = $1)
		FROM leasing_property WHERE landlord_id = ANY($2::uuid[])`, shared, landlords).Scan(&count, &matching)
	if err != nil || count != 1 || matching != 1 {
		t.Errorf("created %d rows, %d sharing %q, %v, want exactly one", count, matching, shared, err)
	}
}
