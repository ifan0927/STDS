//go:build integration

package server_test

import (
	"encoding/json"
	"testing"
)

func TestLEASE_032_RentPreviewReadOnly(t *testing.T) {
	ctx := t.Context()
	tx, s := roomTestServer(t)
	c := loadContract(t)
	inactive := addRoom(t, tx, pendingID, "101")
	ended := addRoom(t, tx, inactiveID, "102")
	if _, err := tx.Exec(ctx, "UPDATE leasing_room SET status = 'inactive' WHERE id = $1", inactive); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO leasing_room_rent(room_id, cycle, monthly_rent, billing_half_months)
		VALUES ($1, 'annual', 6000, 22), ($2, 'annual', 6500, 24)`, inactive, ended); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, id, actor string
		halves, total   int
	}{
		{"LEASE-032 inactive room", inactive, asStaff, 22, 55000},
		{"LEASE-032 ended property", ended, asAdmin, 24, 60000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req, rec := s.send(rentPreview(tc.actor, tc.id, "2026-01-01", "2026-12-31", "annual", 5000))
			c.validate(t, req, rec)
			var got struct {
				BillingHalfMonths, TotalAmount int
				AllowedActions                 []string
			}
			if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &got) != nil || got.BillingHalfMonths != tc.halves ||
				got.TotalAmount != tc.total || got.AllowedActions == nil || len(got.AllowedActions) != 0 {
				t.Errorf("got %d %s, want 200 with %d half-months, total %d and no actions", rec.Code, rec.Body, tc.halves, tc.total)
			}
		})
	}
	var prices, audits int
	err := tx.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM leasing_room_rent WHERE cycle = 'annual' AND
			((room_id = $1 AND monthly_rent = 6000 AND billing_half_months = 22) OR
			 (room_id = $2 AND monthly_rent = 6500 AND billing_half_months = 24))),
		(SELECT count(*) FROM platform_audit_log
		 WHERE action = 'leasing.lease.preview_rent_periods' OR target_id IN ($1::uuid::text, $2::uuid::text))`,
		inactive, ended).Scan(&prices, &audits)
	if err != nil || prices != 2 || audits != 0 {
		t.Errorf("original prices = %d, audits = %d, %v, want 2 and 0", prices, audits, err)
	}
}
