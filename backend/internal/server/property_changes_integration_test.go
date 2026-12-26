//go:build integration

package server_test

import (
	"encoding/json"
	"net/http/httptest"
	"reflect"
	"slices"
	"testing"

	"stds/backend/internal/apigen"
	"stds/backend/internal/leasing/domain"
)

func propertyResponse(t *testing.T, s contractServer, r contractRequest, status int) apigen.Property {
	t.Helper()
	req, rec := s.send(r)
	var got apigen.Property
	if rec.Code != status || json.Unmarshal(rec.Body.Bytes(), &got) != nil {
		t.Fatalf("%s %s = %d %s, want %d with property", r.method, r.path, rec.Code, rec.Body, status)
	}
	loadContract(t).validate(t, req, rec)
	return got
}

func checkPropertyReads(t *testing.T, s contractServer, actor string, want apigen.Property) {
	t.Helper()
	got := propertyResponse(t, s, viewProperty(actor, want.Id.String()), 200)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("view = %+v, want %+v", got, want)
	}
	_, rec := s.send(contractRequest{method: "GET", path: "/properties", actor: actor})
	var page apigen.PropertyList
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &page) != nil || len(page.Items) != 1 ||
		page.Items[0].Id != want.Id || page.Items[0].Status != want.Status ||
		!slices.Equal(page.Items[0].AllowedActions, want.AllowedActions) {
		t.Errorf("list = %d %s, want %s with %v", rec.Code, rec.Body, want.Status, want.AllowedActions)
	}
}

func TestLEASE_013_PropertyChangesOnlyStatusAndAudit(t *testing.T) {
	for _, actor := range []struct{ header, id string }{{asStaff, activeID}, {asAdmin, adminID}} {
		for _, tc := range []struct {
			verb, before string
			after        apigen.PropertyStatus
			next         string
		}{
			{"end", "managed", "ended", "leasing.property.restore"},
			{"restore", "ended", "managed", "leasing.property.end"},
		} {
			t.Run(tc.verb+"/"+actor.header, func(t *testing.T) {
				ctx := t.Context()
				tx, s := propertyFacilityServer(t)
				addPropertyPhone(t, tx, inactiveID)
				_, err := tx.Exec(ctx, `INSERT INTO leasing_property
					(id, name, short_name, address, landlord_id, contact_id, facility_notes, notes, status, source_system, legacy_id)
					VALUES ($1, '河岸大樓', '河岸', '一號', $2, $3, ' 泳池 ', '二樓', $4, 'sample', '11')`,
					pendingID, adminID, inactiveID, tc.before)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := tx.Exec(ctx, `INSERT INTO leasing_property_facility(property_id, facility_id, source_system, legacy_id)
					VALUES ($1, $2, 'sample', '12')`, pendingID, activeID); err != nil {
					t.Fatal(err)
				}
				want := propertyResponse(t, s, viewProperty(actor.header, pendingID), 200)
				want.Status = tc.after
				want.AllowedActions = []string{"leasing.property.update", tc.next}
				if tc.after == "managed" {
					want.AllowedActions = append(want.AllowedActions, "leasing.room.create")
					want.BlockedActions = []apigen.BlockedAction{}
				} else {
					want.BlockedActions = []apigen.BlockedAction{{Action: "leasing.room.create", Reason: propertyEnded.Message}}
				}
				if actor.header == asAdmin {
					want.AllowedActions = append(want.AllowedActions, "leasing.property.delete")
				}
				var before int64
				if err := tx.QueryRow(ctx, "SELECT coalesce(max(id), 0) FROM platform_audit_log").Scan(&before); err != nil {
					t.Fatal(err)
				}
				got := propertyResponse(t, s, propertyCommand(actor.header, pendingID, tc.verb), 200)
				if !reflect.DeepEqual(got, want) {
					t.Errorf("%s = %+v, want %+v", tc.verb, got, want)
				}
				checkPropertyReads(t, s, actor.header, want)
				var preserved bool
				err = tx.QueryRow(ctx, `SELECT p.source_system = 'sample' AND p.legacy_id = '11'
					AND f.source_system = 'sample' AND f.legacy_id = '12'
					FROM leasing_property p JOIN leasing_property_facility f ON p.id = f.property_id
					WHERE p.id = $1 AND f.facility_id = $2`, pendingID, activeID).Scan(&preserved)
				if err != nil || !preserved {
					t.Errorf("source fields preserved = %t, %v", preserved, err)
				}
				var total, matching int
				err = tx.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE actor_id = $1 AND action = $2
					AND target_type = 'property' AND target_id = $3) FROM platform_audit_log WHERE id > $4`,
					actor.id, "leasing.property."+tc.verb, pendingID, before).Scan(&total, &matching)
				if err != nil || total != 1 || matching != 1 {
					t.Errorf("audits = %d, matching = %d, %v, want one targeting only the property ID", total, matching, err)
				}
			})
		}
	}
}

func TestLEASE_013_UpdateAfterEnd(t *testing.T) {
	for _, actor := range []string{asStaff, asAdmin} {
		t.Run(actor, func(t *testing.T) {
			tx, s := propertyTestServer(t)
			addPropertyPhone(t, tx, adminID)
			created := propertyResponse(t, s, createProperty(actor, "manage", "河岸", "一號", adminID), 201)
			managed := []string{"leasing.property.update", "leasing.property.end", "leasing.room.create"}
			if actor == asAdmin {
				managed = append(managed, "leasing.property.delete")
			}
			if created.Status != "managed" || !slices.Equal(created.AllowedActions, managed) {
				t.Errorf("create = %+v, want managed with %v", created, managed)
			}
			id := created.Id.String()
			first := savedProperty(t, s, updateProperty(actor, id, "河岸", "二號", adminID))
			if first.Status != "managed" || !slices.Equal(first.AllowedActions, managed) {
				t.Errorf("update = %+v, want managed with %v", first, managed)
			}
			checkPropertyReads(t, s, actor, first)
			ended := propertyResponse(t, s, propertyCommand(actor, id, "end"), 200)
			if ended.Status != "ended" {
				t.Fatalf("end returned %s", ended.Status)
			}
			got := savedProperty(t, s, updateProperty(actor, id, "公園", "三號", adminID))
			want := []string{"leasing.property.update", "leasing.property.restore"}
			if actor == asAdmin {
				want = append(want, "leasing.property.delete")
			}
			if got.Id != created.Id || got.Name != "公園" || got.Address != "三號" || got.Status != "ended" ||
				!slices.Equal(got.AllowedActions, want) {
				t.Errorf("update after end = %+v, want changed data, ended with %v", got, want)
			}
			checkPropertyReads(t, s, actor, got)
		})
	}
}

func wantPropertyStateError(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	p := decodeProblem(t, rec)
	if rec.Code != 409 || p.Status != 409 || p.Code != "leasing.property_state" || p.Title != "物業目前的狀態不允許此操作" {
		t.Fatalf("got %d %s, want 409 leasing.property_state with the state conflict message", rec.Code, rec.Body)
	}
	var body map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body["operationRefused"] != nil {
		t.Errorf("non-idempotent error must omit operationRefused: %s", rec.Body)
	}
}

func TestLEASE_013_PropertyCommandErrors(t *testing.T) {
	for _, tc := range []struct{ verb, status string }{{"end", "ended"}, {"restore", "managed"}} {
		t.Run(tc.verb+"/conflict", func(t *testing.T) {
			tx, s := existingProperty(t)
			if _, err := tx.Exec(t.Context(), "UPDATE leasing_property SET status = $1 WHERE id = $2", tc.status, pendingID); err != nil {
				t.Fatal(err)
			}
			before := propertyResponse(t, s, viewProperty(asStaff, pendingID), 200)
			req, rec := s.send(propertyCommand(asStaff, pendingID, tc.verb))
			loadContract(t).validate(t, req, rec)
			wantPropertyStateError(t, rec)
			checkPropertyReads(t, s, asStaff, before)
		})
		t.Run(tc.verb+"/missing", func(t *testing.T) {
			_, s := existingProperty(t)
			req, rec := s.send(propertyCommand(asStaff, unknownID, tc.verb))
			loadContract(t).validate(t, req, rec)
			checkRefusal(t, rec, 404, domain.ErrPropertyNotFound, false)
		})
	}
}
