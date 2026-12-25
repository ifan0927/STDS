//go:build integration

package server_test

import (
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"stds/backend/internal/apigen"
)

type propertyFacility struct {
	ID, Name, Status string
}

func propertyFacilityServer(t *testing.T) (pgx.Tx, contractServer) {
	t.Helper()
	tx, s := propertyTestServer(t)
	addPropertyPhone(t, tx, adminID)
	if _, err := tx.Exec(t.Context(), `INSERT INTO leasing_facility(id, category, name) VALUES
		($1, 'public', 'Club泳池'), ($2, 'public', 'Club大廳'), ($3, 'public', 'Club車位'),
		($4, 'room', 'Club冷氣')`, activeID, inactiveID, adminID, pendingID); err != nil {
		t.Fatal(err)
	}
	return tx, s
}

func withFacilities(t *testing.T, r contractRequest, ids ...string) contractRequest {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal([]byte(r.body), &body); err != nil {
		t.Fatal(err)
	}
	body["facilityIds"] = append([]string{}, ids...)
	data, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	r.body = string(data)
	return r
}

func wantFacilities(t *testing.T, s contractServer, r contractRequest, want ...propertyFacility) string {
	t.Helper()
	req, rec := s.send(r)
	status := 200
	if r.method == "POST" {
		status = 201
	}
	var got struct {
		ID         string
		Facilities []propertyFacility
	}
	if rec.Code != status || json.Unmarshal(rec.Body.Bytes(), &got) != nil || got.ID == "" ||
		got.Facilities == nil || !slices.Equal(got.Facilities, want) {
		t.Fatalf("%s %s = %d %s, want %d with facilities %v", r.method, r.path, rec.Code, rec.Body, status, want)
	}
	loadContract(t).validate(t, req, rec)
	if r.method != "POST" && r.path != "/properties/"+got.ID {
		t.Fatalf("wrong property %s for %s", got.ID, r.path)
	}
	if r.method != "GET" {
		wantFacilities(t, s, viewProperty(r.actor, got.ID), want...)
	}
	return got.ID
}

func TestLEASE_003_PropertyFacilityReplacement(t *testing.T) {
	_, s := propertyFacilityServer(t)
	_, rec := s.send(contractRequest{method: "GET", path: "/facilities?category=public&q=Club&sort=name", actor: asStaff})
	var page struct{ Items []propertyFacility }
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &page) != nil || len(page.Items) != 3 {
		t.Fatalf("public facilities = %d %s", rec.Code, rec.Body)
	}
	first, second, third := page.Items[0], page.Items[1], page.Items[2]
	post := createProperty(asStaff, "club", "河岸", "一號", adminID)
	id := wantFacilities(t, s, withFacilities(t, post, third.ID, first.ID, third.ID), first, third)
	put := updateProperty(asStaff, id, "河岸", "一號", adminID)
	wantFacilities(t, s, withFacilities(t, put, second.ID, first.ID, first.ID), first, second)
	setFacilityState(t, s, first.ID, "deactivate")
	first.Status = "inactive"
	wantFacilities(t, s, viewProperty(asStaff, id), first, second)
	wantFacilities(t, s, withFacilities(t, put, third.ID, first.ID), first, third)

	req, list := s.send(contractRequest{method: "GET", path: "/properties", actor: asStaff})
	loadContract(t).validate(t, req, list)
	var rows struct{ Items []map[string]any }
	if list.Code != 200 || json.Unmarshal(list.Body.Bytes(), &rows) != nil || len(rows.Items) != 1 || rows.Items[0]["id"] != id {
		t.Fatalf("property list = %d %s", list.Code, list.Body)
	}
	for _, field := range []string{"facilities", "facilityIds"} {
		if _, found := rows.Items[0][field]; found {
			t.Errorf("list includes %s: %s", field, list.Body)
		}
	}
}

func TestLEASE_003_PropertyFacilityDefaults(t *testing.T) {
	for _, name := range []string{"omitted", "empty"} {
		t.Run(name, func(t *testing.T) {
			_, s := propertyFacilityServer(t)
			post := createProperty(asStaff, "defaults", "河岸", "一號", adminID)
			if name == "empty" {
				post = withFacilities(t, post)
			}
			id := wantFacilities(t, s, post)
			put := updateProperty(asStaff, id, "河岸", "一號", adminID)
			wantFacilities(t, s, withFacilities(t, put, activeID), propertyFacility{activeID, "Club泳池", "active"})
			if name == "empty" {
				put = withFacilities(t, put)
			}
			wantFacilities(t, s, put)
		})
	}
}

func setFacilityState(t *testing.T, s contractServer, id, verb string) {
	t.Helper()
	_, rec := s.send(changeFacility(id, verb, ""))
	if rec.Code != 200 {
		t.Fatalf("%s = %d %s", verb, rec.Code, rec.Body)
	}
}

func unavailableFacility(field string) apigen.FieldError {
	return apigen.FieldError{Field: field, Code: "leasing.property_facility_unavailable", Message: "這個設施不能選用，請重新選擇"}
}

func TestLEASE_003_UnavailablePropertyFacilities(t *testing.T) {
	for _, tc := range []struct {
		name   string
		ids    []string
		fields []string
	}{
		{"inactive", []string{inactiveID}, []string{"facilityIds[0]"}},
		{"missing", []string{unknownID}, []string{"facilityIds[0]"}},
		{"room", []string{pendingID}, []string{"facilityIds[0]"}},
		{"all errors at original indices", []string{activeID, inactiveID, activeID, unknownID, pendingID},
			[]string{"facilityIds[1]", "facilityIds[3]", "facilityIds[4]"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tx, s := propertyFacilityServer(t)
			setFacilityState(t, s, inactiveID, "deactivate")
			var id string
			if err := tx.QueryRow(t.Context(), `INSERT INTO leasing_property(name, address, landlord_id)
				VALUES ('河岸', '一號', $1) RETURNING id`, adminID).Scan(&id); err != nil {
				t.Fatal(err)
			}
			var want []apigen.FieldError
			for _, field := range tc.fields {
				want = append(want, unavailableFacility(field))
			}
			for _, r := range []contractRequest{
				createProperty(asStaff, "invalid", "新城", "二號", adminID),
				updateProperty(asStaff, id, "新城", "二號", adminID),
			} {
				t.Run(r.method, func(t *testing.T) {
					req, rec := s.send(withFacilities(t, r, tc.ids...))
					wantPropertyFieldErrors(t, rec, 422, want...)
					loadContract(t).validate(t, req, rec)
				})
			}
			propertyList(t, s, "", 1, "河岸")
			wantFacilities(t, s, viewProperty(asStaff, id))
		})
	}
}

func TestLEASE_003_InactivePropertyFacility(t *testing.T) {
	_, s := propertyFacilityServer(t)
	pool := propertyFacility{activeID, "Club泳池", "active"}
	post := createProperty(asStaff, "pool", "河岸", "一號", adminID)
	id := wantFacilities(t, s, withFacilities(t, post, pool.ID), pool)
	put := updateProperty(asStaff, id, "公園", "一號", adminID)
	selected := withFacilities(t, put, pool.ID)
	setFacilityState(t, s, pool.ID, "deactivate")
	pool.Status = "inactive"
	t.Run("retain after deactivation", func(t *testing.T) {
		wantFacilities(t, s, viewProperty(asStaff, id), pool)
		wantFacilities(t, s, selected, pool)
	})
	t.Run("another property does not qualify", func(t *testing.T) {
		other := createProperty(asStaff, "other", "新城", "二號", adminID)
		_, rec := s.send(withFacilities(t, other, pool.ID))
		wantPropertyError(t, rec, 422, unavailableFacility("facilityIds[0]"))
		otherID := wantFacilities(t, s, createProperty(asStaff, "empty", "新城", "二號", adminID))
		r := updateProperty(asStaff, otherID, "新城", "二號", adminID)
		_, rec = s.send(withFacilities(t, r, pool.ID))
		wantPropertyError(t, rec, 422, unavailableFacility("facilityIds[0]"))
		wantFacilities(t, s, viewProperty(asStaff, otherID))
	})
	t.Run("cannot add back after saving removal", func(t *testing.T) {
		wantFacilities(t, s, withFacilities(t, put))
		_, rec := s.send(selected)
		wantPropertyError(t, rec, 422, unavailableFacility("facilityIds[0]"))
		wantFacilities(t, s, viewProperty(asStaff, id))
	})
}

func TestLEASE_003_RestoredPropertyFacility(t *testing.T) {
	_, s := propertyFacilityServer(t)
	id := wantFacilities(t, s, createProperty(asStaff, "empty", "新城", "二號", adminID))
	put := withFacilities(t, updateProperty(asStaff, id, "新城", "二號", adminID), activeID)
	setFacilityState(t, s, activeID, "deactivate")
	_, rec := s.send(put)
	wantPropertyError(t, rec, 422, unavailableFacility("facilityIds[0]"))
	setFacilityState(t, s, activeID, "restore")
	pool := propertyFacility{activeID, "Club泳池", "active"}
	wantFacilities(t, s, put, pool)
	post := createProperty(asStaff, "restored", "河岸", "一號", adminID)
	wantFacilities(t, s, withFacilities(t, post, activeID), pool)
}

func TestLEASE_003_PropertyFacilityConstraints(t *testing.T) {
	ctx := t.Context()
	tx, _ := existingProperty(t)
	if _, err := tx.Exec(ctx, `INSERT INTO leasing_facility(id, category, name) VALUES ($1, 'public', 'Club泳池')`, activeID); err != nil {
		t.Fatal(err)
	}
	const insert = `INSERT INTO leasing_property_facility(property_id, facility_id, source_system, legacy_id)
		VALUES ($1, $2, 'sample', $3)`
	if _, err := tx.Exec(ctx, insert, pendingID, activeID, "1"); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, query, code string
		args              []any
	}{
		{"duplicate pair", insert, "23505", []any{pendingID, activeID, "2"}},
		{"facility in use", "DELETE FROM leasing_facility WHERE id = $1", "23503", []any{activeID}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sp, err := tx.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = sp.Rollback(ctx) }()
			_, err = sp.Exec(ctx, tc.query, tc.args...)
			var pgErr *pgconn.PgError
			if !errors.As(err, &pgErr) || pgErr.Code != tc.code {
				t.Errorf("got %v, want SQLSTATE %s", err, tc.code)
			}
		})
	}
	if _, err := tx.Exec(ctx, "DELETE FROM leasing_property WHERE id = $1", pendingID); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM leasing_property_facility WHERE property_id = $1", pendingID).Scan(&count); err != nil || count != 0 {
		t.Errorf("links after deleting property = %d, %v, want none", count, err)
	}
}

func TestLEASE_003_PropertyFacilityRollback(t *testing.T) {
	ctx := t.Context()
	tx, s := propertyFacilityServer(t)
	post := createProperty(asStaff, "initial", "河岸", "一號", adminID)
	pool := propertyFacility{activeID, "Club泳池", "active"}
	id := wantFacilities(t, s, withFacilities(t, post, pool.ID), pool)
	// Sequence increments survive rollback, so an unrelated HTTP 500 cannot pass the test.
	if _, err := tx.Exec(ctx, `
		CREATE TEMP SEQUENCE link_attempts;
		CREATE FUNCTION pg_temp.fail_link() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			PERFORM nextval('pg_temp.link_attempts');
			RAISE EXCEPTION 'forced link failure';
		END $$;
		CREATE TRIGGER fail_link AFTER INSERT OR UPDATE ON leasing_property_facility
		FOR EACH ROW EXECUTE FUNCTION pg_temp.fail_link()`); err != nil {
		t.Fatal(err)
	}
	var wantAttempts int
	for _, r := range []contractRequest{
		createProperty(asStaff, "failed", "新城", "二號", adminID),
		updateProperty(asStaff, id, "公園", "三號", adminID),
	} {
		t.Run(r.method, func(t *testing.T) {
			wantAttempts++
			_, rec := s.send(withFacilities(t, r, adminID, inactiveID))
			if rec.Code != 500 {
				t.Fatalf("write = %d %s, want 500", rec.Code, rec.Body)
			}
			var attempts, links int
			err := tx.QueryRow(ctx, `SELECT currval('pg_temp.link_attempts'), count(*) FROM leasing_property_facility`).Scan(&attempts, &links)
			if err != nil || attempts != wantAttempts || links != 1 {
				t.Errorf("attempts = %d, links = %d, %v, want %d attempts and only the original link", attempts, links, err, wantAttempts)
			}
			propertyList(t, s, "", 1, "河岸")
			wantFacilities(t, s, viewProperty(asStaff, id), pool)
		})
	}
}
