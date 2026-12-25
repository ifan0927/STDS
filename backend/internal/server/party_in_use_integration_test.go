//go:build integration

package server_test

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"stds/backend/internal/apigen"
)

const partyInUseReason = "這位客戶是物業的房東或聯絡人，不能刪除"

func wantPartyInUse(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	p := decodeProblem(t, rec)
	if rec.Code != 409 || p.Status != 409 || p.Code != "leasing.party_in_use" || p.Title != partyInUseReason {
		t.Fatalf("DELETE = %d %s, want 409 leasing.party_in_use with %q", rec.Code, rec.Body, partyInUseReason)
	}
	var body map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body["operationRefused"] != nil {
		t.Errorf("DELETE must omit operationRefused: %s", rec.Body)
	}
}

func propertyWithContact(t *testing.T, status string) (pgx.Tx, contractServer) {
	t.Helper()
	tx, s := propertyTestServer(t)
	addPropertyPhone(t, tx, adminID, inactiveID)
	if _, err := tx.Exec(t.Context(), `INSERT INTO leasing_property(id, name, address, landlord_id, contact_id, status)
		VALUES ($1, '河岸', '一號', $2, $3, $4)`, pendingID, adminID, inactiveID, status); err != nil {
		t.Fatal(err)
	}
	return tx, s
}

func TestLEASE_007_DeleteReferencedParty(t *testing.T) {
	for _, status := range []string{"managed", "ended"} {
		for role, id := range map[string]string{"landlord": adminID, "contact": inactiveID} {
			t.Run(status+"/"+role, func(t *testing.T) {
				_, s := propertyWithContact(t, status)
				req, rec := s.send(deleteParty(asAdmin, id))
				wantPartyInUse(t, rec)
				loadContract(t).validate(t, req, rec)
			})
		}
	}
}

func TestLEASE_007_DeletePartyAfterLastReference(t *testing.T) {
	for _, change := range []string{"delete property", "replace both parties"} {
		t.Run(change, func(t *testing.T) {
			tx, s := propertyWithContact(t, "ended")
			if change == "delete property" {
				_, rec := s.send(deleteProperty(asAdmin, pendingID))
				if rec.Code != 204 {
					t.Fatalf("delete property = %d %s", rec.Code, rec.Body)
				}
			} else {
				if _, err := tx.Exec(t.Context(), `INSERT INTO leasing_party(id, category, name)
					VALUES ($1, 'person', '李明'), ($2, 'person', '李華')`, pendingID, activeID); err != nil {
					t.Fatal(err)
				}
				addPropertyPhone(t, tx, pendingID, activeID)
				r := updateProperty(asStaff, pendingID, "河岸", "一號", pendingID)
				savedProperty(t, s, withPropertyContact(t, r, activeID))
			}
			for _, id := range []string{adminID, inactiveID} {
				_, rec := s.send(deleteParty(asAdmin, id))
				if rec.Code != 204 {
					t.Errorf("delete former party %s = %d %s, want 204", id, rec.Code, rec.Body)
				}
			}
		})
	}
}

func concurrentLandlord(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	ctx := t.Context()
	var id string
	if err := pool.QueryRow(ctx, "INSERT INTO leasing_party(category, name) VALUES ('person', '王明') RETURNING id").Scan(&id); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := pool.Exec(context.WithoutCancel(ctx), "DELETE FROM leasing_property WHERE landlord_id = $1", id); err != nil {
			t.Error(err)
		}
		if _, err := pool.Exec(context.WithoutCancel(ctx), "DELETE FROM leasing_party WHERE id = $1", id); err != nil {
			t.Error(err)
		}
	})
	addPropertyPhone(t, pool, id)
	return id
}

func TestLEASE_007_ConcurrentPartyDeleteAndLandlordAssignment(t *testing.T) {
	for _, first := range []string{"delete", "assign"} {
		t.Run(first, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
			defer cancel()
			pool := openDB(t)
			id := concurrentLandlord(t, pool)
			remove := deleteParty(asAdmin, id)
			assign := createProperty(asStaff, id, "河岸"+id, "一號", id)
			want := 0
			if first == "assign" {
				want = 1
				loser := runBlockedPropertyRequest(t, ctx, pool, assign, remove, 201, "")
				wantPartyInUse(t, loser)
			} else {
				loser := runBlockedPropertyRequest(t, ctx, pool, remove, assign, 204, "")
				wantPropertyError(t, loser, 422, apigen.FieldError{
					Field: "landlordId", Code: "leasing.property_party_unknown", Message: "找不到這位客戶，請重新選擇",
				})
			}
			var parties, properties int
			err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM leasing_party WHERE id = $1),
				(SELECT count(*) FROM leasing_property WHERE landlord_id = $1)`, id).Scan(&parties, &properties)
			if err != nil || parties != want || properties != want {
				t.Errorf("parties = %d, properties = %d, %v, want %d of each", parties, properties, err, want)
			}
		})
	}
}

func TestLEASE_007_PartyReferenceQueries(t *testing.T) {
	ctx := t.Context()
	pool := openDB(t)
	trace := &propertyUpdateTrace{}
	cfg := pool.Config().ConnConfig
	cfg.Tracer = trace
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(ctx) }()
	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	s := facilityServer(t, pool, tx)
	if _, err := tx.Exec(ctx, `INSERT INTO leasing_party(id, category, name)
		VALUES ($1, 'person', '李明'), ($2, 'person', '李華')`, adminID, inactiveID); err != nil {
		t.Fatal(err)
	}
	addPropertyPhone(t, tx, adminID)
	if _, err := tx.Exec(ctx, `INSERT INTO leasing_property(name, address, landlord_id)
		VALUES ('河岸', '一號', $1)`, adminID); err != nil {
		t.Fatal(err)
	}
	trace.statements = nil
	_, page := s.send(contractRequest{method: "GET", path: "/parties", actor: asAdmin})
	// The count query is separate. Only the list query should read properties.
	reads := 0
	for _, sql := range trace.statements {
		if strings.Contains(sql, "leasing_property") {
			reads++
			if !strings.Contains(sql, "from leasing_party ") || !strings.Contains(sql, "limit ") {
				t.Errorf("reference check outside the party list query: %s", sql)
			}
		}
	}
	if page.Code != 200 || reads != 1 {
		t.Errorf("list = %d, want one combined query, got %q", page.Code, trace.statements)
	}

	for _, id := range []string{adminID, inactiveID} {
		trace.statements = nil
		_, rec := s.send(deleteParty(asAdmin, id))
		lock, check, remove := -1, -1, -1
		for i, sql := range trace.statements {
			if strings.Contains(sql, "from leasing_party ") && strings.Contains(sql, "for update") {
				lock = i
			}
			if check < 0 && strings.Contains(sql, "leasing_property") {
				check = i
			}
			if strings.Contains(sql, "delete from leasing_party ") {
				remove = i
			}
		}
		if lock < 0 || check <= lock || (id == adminID && (rec.Code != 409 || remove >= 0)) ||
			(id == inactiveID && (rec.Code != 204 || remove <= check)) {
			t.Errorf("DELETE = %d, want lock, reference check, then delete only if unused, got %q", rec.Code, trace.statements)
		}
	}
}
