//go:build integration

package server_test

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"reflect"
	"slices"
	"testing"
	"time"

	"stds/backend/internal/apigen"
)

func concurrentWithPropertyEnd(t *testing.T, update bool) (*httptest.ResponseRecorder, apigen.Property) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	pool := openDB(t)
	var landlord, id string
	if err := pool.QueryRow(ctx, "INSERT INTO leasing_party(category, name) VALUES ('person', '王明') RETURNING id").Scan(&landlord); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := pool.Exec(t.Context(), "DELETE FROM leasing_property WHERE landlord_id = $1", landlord); err != nil {
			t.Error(err)
		}
		if _, err := pool.Exec(t.Context(), "DELETE FROM leasing_party WHERE id = $1", landlord); err != nil {
			t.Error(err)
		}
	}()
	addPropertyPhone(t, pool, landlord)
	if err := pool.QueryRow(ctx, `INSERT INTO leasing_property(name, address, landlord_id)
		VALUES ('河岸大樓', '一號', $1) RETURNING id`, landlord).Scan(&id); err != nil {
		t.Fatal(err)
	}
	second := propertyCommand(asAdmin, id, "end")
	if update {
		second = updateProperty(asAdmin, id, "公園大樓", "二號", landlord)
	}
	rec := runBlockedPropertyRequest(t, ctx, pool, propertyCommand(asStaff, id, "end"), second, 200, "")
	s := facilityServer(t, pool, pool)
	stored := propertyResponse(t, s, viewProperty(asStaff, id), 200)
	if stored.Id.String() != id || stored.Status != "ended" {
		t.Fatalf("want committed end of %s, got %+v", id, stored)
	}
	return rec, stored
}

func TestLEASE_013_ConcurrentPropertyEnds(t *testing.T) {
	rec, _ := concurrentWithPropertyEnd(t, false)
	wantPropertyStateError(t, rec)
}

func TestLEASE_013_UpdateWaitsForPropertyEnd(t *testing.T) {
	rec, stored := concurrentWithPropertyEnd(t, true)
	stored = propertyWithDelete(stored)
	var got apigen.Property
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &got) != nil || got.Name != "公園大樓" ||
		got.Address != "二號" || got.Status != "ended" || !slices.Equal(got.AllowedActions, []string{"leasing.property.update", "leasing.property.restore", "leasing.property.delete"}) ||
		!reflect.DeepEqual(got, stored) {
		t.Errorf("update = %d %s, want both changes in response and storage, stored = %+v", rec.Code, rec.Body, stored)
	}
}
