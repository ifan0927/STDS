//go:build integration

package server_test

import (
	"encoding/json"
	"testing"

	"stds/backend/internal/apigen"
)

func TestLEASE_005_InvalidUpdateKeepsParty(t *testing.T) {
	tx, s := partyTestServer(t)
	body := `{"category":"company","name":"三和","phones":["9","02-123#4","1"]}`
	_, rec := s.send(createParty(asStaff, "invalid-update", body))
	var item apigen.Party
	if rec.Code != 201 || json.Unmarshal(rec.Body.Bytes(), &item) != nil {
		t.Fatalf("create = %d %s, want 201", rec.Code, rec.Body)
	}
	id := item.Id.String()
	for _, tc := range []struct {
		field, body string
	}{
		{"phones[1]", `{"category":"person","name":"王明","phones":["7","2x"]}`},
		{"name", `{"category":"person","name":" 　 ","phones":[]}`},
	} {
		t.Run(tc.field, func(t *testing.T) {
			_, rec := s.send(updateParty(asAdmin, id, tc.body))
			if rec.Code != 422 {
				t.Fatalf("update = %d %s, want 422", rec.Code, rec.Body)
			}
			p := decodeProblem(t, rec)
			if p.Errors == nil || len(*p.Errors) != 1 || (*p.Errors)[0].Field != tc.field {
				t.Errorf("got %s, want an error on %s", rec.Body, tc.field)
			}
			_, rec = s.send(viewParty(asStaff, id))
			checkParty(t, rec, asStaff, id, "company", "三和", "9", "02-123#4", "1")

			var total, creates int
			err := tx.QueryRow(t.Context(), `SELECT count(*), count(*) FILTER (WHERE action = 'leasing.party.create')
				FROM platform_audit_log WHERE target_id = $1`, id).Scan(&total, &creates)
			if err != nil || total != 1 || creates != 1 {
				t.Errorf("audits = %d, creates = %d, %v, want only the creation audit", total, creates, err)
			}
		})
	}
}
