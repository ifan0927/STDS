//go:build integration

package server_test

import "testing"

func TestLEASE_027_BusinessIDReplay(t *testing.T) {
	tx, s := partyTestServer(t)
	const raw = "００００１２７４"
	r := createParty(asStaff, "company", identityBody("company", "business_id", raw))
	first := identityResult(t, s, r, 201)
	if first.Display != "00001274" {
		t.Fatal("expected a complete business ID in the response")
	}
	var result string
	err := tx.QueryRow(t.Context(), `SELECT result::text FROM platform_idempotency_key
		WHERE actor_id=$1 AND key=$2 AND action='leasing.party.create'`, activeID, r.idempotencyKey).Scan(&result)
	if err != nil {
		t.Fatal(err)
	}
	rejectIdentityLeaks(t, result, raw, first.Display)
	identityResult(t, s, updateParty(asStaff, first.ID, identityBody("company", "business_id", "00001237")), 200)
	r.body = identityBody("company", "business_id", first.Display)
	if identityResult(t, s, r, 201) != first {
		t.Error("replay did not return the original business ID")
	}
}
