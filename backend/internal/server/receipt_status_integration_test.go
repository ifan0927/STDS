//go:build integration

package server_test

import "testing"

func TestLEASE_044_ExpiredLeaseReceipt(t *testing.T) {
	tx, s, in := receiptFixture(t)
	in.StartDate, in.EndDate = "2025-12-01", "2025-12-31"
	lease := createForDetails(t, s, in, receiptDeposit(0, "", "")).Id.String()
	details, _ := readDetails(t, s, lease)
	if len(details.Charges) != 1 || details.DaysToEnd >= 0 {
		t.Fatalf("want one expired period, got %+v", details)
	}
	item := receiptItem{details.Charges[0].Id.String(), 5800}
	got, _ := postReceipts(t, s, createReceipts(lease, "expired", "cash", "2026-01-02", item), 1)
	checkStoredReceipts(t, tx, lease, storedReceipt{got[0].ID, "rent", 5800, "cash", "2026-01-02", activeID})
}

func TestLEASE_044_EndedManagementReceipt(t *testing.T) {
	tx, s, lease, ids := adjustmentFixture(t)
	propertyResponse(t, s, propertyCommand(asAdmin, pendingID, "end"), 200)
	request := createReceipts(lease, "ended", "transfer", "2026-01-02", receiptItem{ids[2], 9300})
	request.actor = asAdmin
	got, _ := postReceipts(t, s, request, 1)
	checkStoredReceipts(t, tx, lease, storedReceipt{got[0].ID, "deposit", 9300, "transfer", "2026-01-02", adminID})
}
