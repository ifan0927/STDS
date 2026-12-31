//go:build integration

package server_test

import "testing"

func TestLEASE_042_AdjustChargeReplay(t *testing.T) {
	tx, s, lease, ids := adjustmentFixture(t)
	request := adjustCharge(asStaff, lease, ids[0], 5500)
	_, first := s.send(request)
	if first.Code != 200 {
		t.Fatalf("adjust = %d %s", first.Code, first.Body)
	}
	_, again := s.send(request)
	if again.Code != first.Code || again.Body.String() != first.Body.String() {
		t.Errorf("replay = %d %s, want %d %s", again.Code, again.Body, first.Code, first.Body)
	}
	var adjustments, audits int
	err := tx.QueryRow(t.Context(), `SELECT
		(SELECT count(*) FROM leasing_charge_adjustment WHERE charge_id=$1),
		(SELECT count(*) FROM platform_audit_log WHERE action='leasing.charge.adjust' AND target_id=$1::uuid::text)`,
		ids[0]).Scan(&adjustments, &audits)
	if err != nil || adjustments != 1 || audits != 1 {
		t.Errorf("adjustments = %d, audits = %d, %v, want one each", adjustments, audits, err)
	}
}
