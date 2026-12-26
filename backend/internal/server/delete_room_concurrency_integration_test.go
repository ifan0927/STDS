//go:build integration

package server_test

import (
	"context"
	"net/http/httptest"
	"testing"
	"time"

	"stds/backend/internal/leasing/domain"
)

func concurrentRoomDeletion(t *testing.T, first, second string) *httptest.ResponseRecorder {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	pool := openDB(t)
	property := managedRoomProperty(t, pool)
	var id string
	if err := pool.QueryRow(ctx, `INSERT INTO leasing_room(property_id, number, type)
		VALUES ($1, '101', 'suite') RETURNING id`, property).Scan(&id); err != nil {
		t.Fatal(err)
	}
	a, b := deleteRoom(asAdmin, id), deleteRoom(activeID+":admin", id)
	status := 204
	if first == "update" {
		a = updateRoom(asStaff, id, "102")
		status = 200
	}
	if second == "update" {
		b = updateRoom(asStaff, id, "102")
	}
	// Commit only when PostgreSQL confirms that the second request is waiting.
	rec := runBlockedPropertyRequest(t, ctx, pool, a, b, status, "")
	var remaining, audits int
	err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM leasing_room WHERE id = $1),
		(SELECT count(*) FROM platform_audit_log WHERE target_id = $1::uuid::text AND action = 'leasing.room.delete')`,
		id).Scan(&remaining, &audits)
	if err != nil || remaining != 0 || audits != 1 {
		t.Errorf("remaining rooms = %d, delete audits = %d, %v, want 0 and 1", remaining, audits, err)
	}
	return rec
}

func TestLEASE_025_ConcurrentRoomDeletes(t *testing.T) {
	loser := concurrentRoomDeletion(t, "delete", "delete")
	checkRefusal(t, loser, 404, domain.ErrRoomNotFound, false)
}

func TestLEASE_025_ConcurrentRoomDeleteAndUpdate(t *testing.T) {
	t.Run("delete first", func(t *testing.T) {
		rec := concurrentRoomDeletion(t, "delete", "update")
		checkRefusal(t, rec, 404, domain.ErrRoomNotFound, false)
	})
	t.Run("update first", func(t *testing.T) {
		rec := concurrentRoomDeletion(t, "update", "delete")
		if rec.Code != 204 {
			t.Fatalf("DELETE after update = %d %s, want 204", rec.Code, rec.Body)
		}
		wantEmptyDelete(t, rec.Body.Bytes())
	})
}
