//go:build integration

package server_test

import (
	"context"
	"testing"
	"time"

	"stds/backend/internal/apigen"
	"stds/backend/internal/leasing/domain"
)

// Compare the admin's update response with the leasing staff's subsequent read.
func propertyWithDelete(item apigen.Property) apigen.Property {
	item.AllowedActions = append(item.AllowedActions, "leasing.property.delete")
	return item
}

func TestLEASE_015_DeletePropertyAndSelections(t *testing.T) {
	for _, status := range []string{"managed", "ended"} {
		t.Run(status, func(t *testing.T) {
			ctx := t.Context()
			tx, s := propertyFacilityServer(t)
			addPropertyPhone(t, tx, inactiveID)
			if _, err := tx.Exec(ctx, `INSERT INTO leasing_property(id, name, address, landlord_id, contact_id, status)
				VALUES ($1, '河岸', '一號', $2, $3, $4)`, pendingID, adminID, inactiveID, status); err != nil {
				t.Fatal(err)
			}
			if _, err := tx.Exec(ctx, `INSERT INTO leasing_property_facility(property_id, facility_id)
				VALUES ($1, $2), ($1, $3)`, pendingID, activeID, inactiveID); err != nil {
				t.Fatal(err)
			}
			var before int64
			if err := tx.QueryRow(ctx, "SELECT coalesce(max(id), 0) FROM platform_audit_log").Scan(&before); err != nil {
				t.Fatal(err)
			}
			r := deleteProperty(asAdmin, pendingID)
			req, rec := s.send(r)
			if rec.Code != 204 {
				t.Fatalf("DELETE = %d %s, want 204", rec.Code, rec.Body)
			}
			wantEmptyDelete(t, rec.Body.Bytes())
			loadContract(t).validate(t, req, rec)
			var properties, selections, parties, facilities int
			err := tx.QueryRow(ctx, `SELECT
				(SELECT count(*) FROM leasing_property WHERE id = $1),
				(SELECT count(*) FROM leasing_property_facility WHERE property_id = $1),
				(SELECT count(*) FROM leasing_party WHERE (id, name) IN (($2, '三和置業'), ($3, '王明'))),
				(SELECT count(*) FROM leasing_facility WHERE (id, name) IN (($4, 'Club泳池'), ($3, 'Club大廳')))`,
				pendingID, adminID, inactiveID, activeID).Scan(&properties, &selections, &parties, &facilities)
			if err != nil || properties != 0 || selections != 0 || parties != 2 || facilities != 2 {
				t.Errorf("properties, selections, parties, facilities = %d %d %d %d, %v, want 0 0 2 2", properties, selections, parties, facilities, err)
			}
			_, again := s.send(r)
			checkRefusal(t, again, 404, domain.ErrPropertyNotFound, false)
			var total, matching int
			err = tx.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE actor_id = $1
				AND action = 'leasing.property.delete' AND target_type = 'property' AND target_id = $2)
				FROM platform_audit_log WHERE id > $3`, adminID, pendingID, before).Scan(&total, &matching)
			if err != nil || total != 1 || matching != 1 {
				t.Errorf("audits = %d, matching = %d, %v, want one targeting only the property ID", total, matching, err)
			}
		})
	}
}

func TestLEASE_015_DeleteMissingProperty(t *testing.T) {
	_, s := existingProperty(t)
	req, rec := s.send(deleteProperty(asAdmin, unknownID))
	checkRefusal(t, rec, 404, domain.ErrPropertyNotFound, false)
	loadContract(t).validate(t, req, rec)
}

func TestLEASE_015_ConcurrentPropertyDeletes(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	pool := openDB(t)
	landlord := concurrentLandlord(t, pool)
	var id string
	if err := pool.QueryRow(ctx, `INSERT INTO leasing_property(name, address, landlord_id)
		VALUES ('河岸', '一號', $1) RETURNING id`, landlord).Scan(&id); err != nil {
		t.Fatal(err)
	}
	loser := runBlockedPropertyRequest(t, ctx, pool, deleteProperty(asAdmin, id), deleteProperty(activeID+":admin", id), 204, "")
	checkRefusal(t, loser, 404, domain.ErrPropertyNotFound, false)
	var remaining, audits int
	err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM leasing_property WHERE id = $1),
		(SELECT count(*) FROM platform_audit_log WHERE target_id = $1::uuid::text AND action = 'leasing.property.delete')`,
		id).Scan(&remaining, &audits)
	if err != nil || remaining != 0 || audits != 1 {
		t.Errorf("remaining properties = %d, audits = %d, %v, want 0 and 1", remaining, audits, err)
	}
}
