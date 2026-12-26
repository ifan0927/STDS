//go:build integration

package server_test

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"stds/backend/internal/apigen"
	"stds/backend/internal/leasing/domain"
)

const propertyInUseReason = "這個物業還有房間，不能刪除"

func wantPropertyInUse(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	p := decodeProblem(t, rec)
	if rec.Code != 409 || p.Status != 409 || p.Code != "leasing.property_in_use" || p.Title != propertyInUseReason {
		t.Errorf("DELETE = %d %s, want 409 leasing.property_in_use with %q", rec.Code, rec.Body, propertyInUseReason)
	}
}

func TestLEASE_015_DeletePropertyWithRoom(t *testing.T) {
	for _, status := range []string{"managed", "ended"} {
		for _, room := range []string{"rentable", "inactive"} {
			t.Run(status+"/"+room, func(t *testing.T) {
				tx, s := propertyWithContact(t, status)
				ctx := t.Context()
				if _, err := tx.Exec(ctx, `INSERT INTO leasing_room(property_id, number, type, status)
					VALUES ($1, '101', 'suite', $2)`, pendingID, room); err != nil {
					t.Fatal(err)
				}
				req, rec := s.send(deleteProperty(asAdmin, pendingID))
				wantPropertyInUse(t, rec)
				loadContract(t).validate(t, req, rec)
				var count int
				err := tx.QueryRow(ctx, `SELECT count(*) FROM leasing_property p JOIN leasing_room r ON r.property_id = p.id
					WHERE p.id = $1 AND p.status = $2 AND r.status = $3`, pendingID, status, room).Scan(&count)
				if err != nil || count != 1 {
					t.Errorf("remaining property and room = %d, %v, want both unchanged", count, err)
				}
			})
		}
	}
}

func TestLEASE_015_DeletePropertyAfterLastRoom(t *testing.T) {
	tx, s := roomTestServer(t)
	addRooms(t, tx, pendingID, "101", "102")
	addRooms(t, tx, activeID, "101")
	ctx := t.Context()
	for _, number := range []string{"101", "102"} {
		tag, err := tx.Exec(ctx, "DELETE FROM leasing_room WHERE property_id = $1 AND number = $2", pendingID, number)
		if err != nil || tag.RowsAffected() != 1 {
			t.Fatalf("remove room %s = %v, %v", number, tag, err)
		}
		_, rec := s.send(deleteProperty(asAdmin, pendingID))
		if number == "101" {
			wantPropertyInUse(t, rec)
		} else if rec.Code != 204 {
			t.Fatalf("DELETE after last room = %d %s, want 204", rec.Code, rec.Body)
		}
	}
	_, missing := s.send(deleteProperty(asAdmin, pendingID))
	checkRefusal(t, missing, 404, domain.ErrPropertyNotFound, false)
}

func TestLEASE_015_ConcurrentPropertyDeleteAndRoomCreate(t *testing.T) {
	for _, first := range []string{"delete", "create"} {
		t.Run(first+" first", func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
			defer cancel()
			pool := openDB(t)
			id := managedRoomProperty(t, pool)
			remove := deleteProperty(asAdmin, id)
			create := createRoom(asStaff, id, id, "101", "suite")
			want := 0
			if first == "delete" {
				rec := runBlockedPropertyRequest(t, ctx, pool, remove, create, 204, "")
				wantRoomError(t, rec, 422, apigen.FieldError{
					Field: "propertyId", Code: "leasing.room_property_unknown", Message: "找不到這個物業，請重新選擇",
				})
			} else {
				rec := runBlockedPropertyRequest(t, ctx, pool, create, remove, 201, "")
				wantPropertyInUse(t, rec)
				want = 1
			}
			var properties, rooms int
			err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM leasing_property WHERE id = $1),
				(SELECT count(*) FROM leasing_room WHERE property_id = $1)`, id).Scan(&properties, &rooms)
			if err != nil || properties != want || rooms != want {
				t.Errorf("committed properties = %d, rooms = %d, %v, want %d of each", properties, rooms, err, want)
			}
		})
	}
}

// Trace only the request connection. In particular, a DELETE rejected by
// the foreign key must not count as a room check.
type propertyRoomTrace struct{ statements []string }

func (tr *propertyRoomTrace) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	sql := strings.Join(strings.Fields(strings.ToLower(data.SQL)), " ")
	if strings.Contains(sql, "leasing_property") || strings.Contains(sql, "leasing_room") {
		tr.statements = append(tr.statements, sql)
	}
	return ctx
}

func (*propertyRoomTrace) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func tracePropertyRooms(t *testing.T) (contractServer, *propertyRoomTrace) {
	t.Helper()
	pool := openDB(t)
	cfg := pool.Config().ConnConfig
	trace := &propertyRoomTrace{}
	cfg.Tracer = trace
	conn, err := pgx.ConnectConfig(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close(context.Background()) })
	tx, err := conn.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback(context.Background()) })
	if _, err := tx.Exec(t.Context(), "INSERT INTO leasing_party(id, category, name) VALUES ($1, 'person', '王明')", adminID); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(t.Context(), `INSERT INTO leasing_property(id, name, address, landlord_id)
		VALUES ($1, '河岸', '一號', $3), ($2, '公園', '二號', $3)`, activeID, pendingID, adminID); err != nil {
		t.Fatal(err)
	}
	addRooms(t, tx, pendingID, "101")
	trace.statements = nil
	return facilityServer(t, pool, tx), trace
}

func TestLEASE_015_DeletePropertyCheckOrder(t *testing.T) {
	s, trace := tracePropertyRooms(t)
	for _, tc := range []struct {
		name, id string
		status   int
		steps    []string
	}{
		{"missing", unknownID, 404, []string{"lock"}},
		{"in use", pendingID, 409, []string{"lock", "check rooms"}},
		{"empty", activeID, 204, []string{"lock", "check rooms", "delete"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			trace.statements = nil
			_, rec := s.send(deleteProperty(asAdmin, tc.id))
			var got []string
			for _, sql := range trace.statements {
				switch {
				case strings.Contains(sql, "delete from leasing_property "):
					got = append(got, "delete")
				case lockPropertyID.MatchString(sql):
					got = append(got, "lock")
				case strings.Contains(sql, "leasing_room"):
					got = append(got, "check rooms")
				}
			}
			if rec.Code != tc.status || !slices.Equal(got, tc.steps) {
				t.Errorf("DELETE = %d, steps %q, want %d %q, SQL %q", rec.Code, got, tc.status, tc.steps, trace.statements)
			}
		})
	}
}

func TestLEASE_015_ListPropertiesChecksRoomsInQuery(t *testing.T) {
	s, trace := tracePropertyRooms(t)
	_, rec := s.send(contractRequest{method: "GET", path: "/properties", actor: asAdmin})
	var page apigen.PropertyList
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &page) != nil || len(page.Items) != 2 {
		t.Fatalf("list = %d %s, want two properties", rec.Code, rec.Body)
	}
	// CountProperties may run separately, but only the list query may read rooms.
	var roomQueries []string
	for _, sql := range trace.statements {
		if strings.Contains(sql, "leasing_room") {
			roomQueries = append(roomQueries, sql)
		}
	}
	if len(roomQueries) != 1 || !strings.Contains(roomQueries[0], "from leasing_property ") ||
		!strings.Contains(roomQueries[0], "limit ") {
		t.Errorf("want one paginated property query reading rooms, got %q", trace.statements)
	}
}
