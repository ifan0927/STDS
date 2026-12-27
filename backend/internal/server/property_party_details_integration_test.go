//go:build integration

package server_test

import (
	"strings"
	"testing"
)

func TestLEASE_028_PropertyReplayExcludesLandlordDetails(t *testing.T) {
	tx, s := partyTestServer(t)
	c := loadContract(t)
	details := map[string]string{
		"birthDate":         "2000-02-29",
		"registeredAddress": "戶籍測試路七號",
		"occupation":        "測試工程師",
		"emergencyContact":  "測試聯絡人 000-123",
	}
	landlord := createParty(asStaff, "landlord", partyWithDetails(t, "person", details))
	id := checkPartyDetails(t, c, s, landlord, 201, details)
	addPropertyPhone(t, tx, id)
	checkPartyDetails(t, c, s, viewParty(asStaff, id), 200, details)

	r := createProperty(asStaff, "property-replay", "河岸", "河岸路一號", id)
	_, rec := s.send(r)
	if rec.Code != 201 {
		t.Fatalf("create property = %d, want 201", rec.Code)
	}
	var result string
	err := tx.QueryRow(t.Context(), `SELECT result::text FROM platform_idempotency_key
		WHERE actor_id=$1 AND key=$2 AND action='leasing.property.create'`, activeID, r.idempotencyKey).Scan(&result)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result, id) {
		t.Fatal("stored property result is missing the landlord ID")
	}
	for field, value := range details {
		if strings.Contains(result, value) {
			t.Errorf("stored property result contains landlord %s", field)
		}
	}
}
