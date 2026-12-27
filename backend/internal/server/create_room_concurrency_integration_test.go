//go:build integration

package server_test

import (
	"context"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"stds/backend/internal/apigen"
)

// Both connections need to see the property before either request starts.
func managedRoomProperty(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	ctx := t.Context()
	var landlord, id string
	if err := pool.QueryRow(ctx, "INSERT INTO leasing_party(category, name) VALUES ('person', '王明') RETURNING id").Scan(&landlord); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx := context.Background()
		if id != "" {
			if _, err := pool.Exec(ctx, "DELETE FROM leasing_room WHERE property_id = $1", id); err != nil {
				t.Error(err)
			}
			if _, err := pool.Exec(ctx, "DELETE FROM leasing_property WHERE id = $1", id); err != nil {
				t.Error(err)
			}
		}
		if _, err := pool.Exec(ctx, "DELETE FROM leasing_party WHERE id = $1", landlord); err != nil {
			t.Error(err)
		}
	})
	addPropertyPhone(t, pool, landlord)
	if err := pool.QueryRow(ctx, `INSERT INTO leasing_property(name, address, landlord_id)
		VALUES ('河岸', '一號', $1) RETURNING id`, landlord).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestLEASE_017_ConcurrentRoomCreation(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	pool := openDB(t)
	id := managedRoomProperty(t, pool)
	first := createRoom(asStaff, "first-"+id, id, "101", "suite")
	second := createRoom(asAdmin, "second-"+id, id, "101", "suite")
	rec := runBlockedPropertyRequest(t, ctx, pool, first, second, 201, "")
	wantRoomError(t, rec, 409, numberTaken)
	var count int
	err := pool.QueryRow(ctx, "SELECT count(*) FROM leasing_room WHERE property_id = $1 AND number = '101'", id).Scan(&count)
	if err != nil || count != 1 {
		t.Errorf("created rooms = %d, %v, want one", count, err)
	}
}

func TestLEASE_014_ConcurrentRoomCreationAndPropertyEnd(t *testing.T) {
	for _, first := range []string{"end", "create"} {
		t.Run(first+" first", func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
			defer cancel()
			pool := openDB(t)
			id := managedRoomProperty(t, pool)
			create := createRoom(asStaff, id, id, "101", "suite")
			end := propertyCommand(asAdmin, id, "end")
			want := 0
			if first == "end" {
				rec := runBlockedPropertyRequest(t, ctx, pool, end, create, 200, "")
				wantRoomError(t, rec, 409, propertyEnded)
			} else {
				rec := runBlockedPropertyRequest(t, ctx, pool, create, end, 201, "")
				if rec.Code != 200 {
					t.Fatalf("end after creation = %d %s, want 200", rec.Code, rec.Body)
				}
				want = 1
			}
			var status string
			var count int
			err := pool.QueryRow(ctx, `SELECT status, (SELECT count(*) FROM leasing_room WHERE property_id = $1)
				FROM leasing_property WHERE id = $1`, id).Scan(&status, &count)
			if err != nil || status != "ended" || count != want {
				t.Errorf("stored status = %q, rooms = %d, %v, want ended and %d rooms", status, count, err, want)
			}
		})
	}
}

// The response alone cannot reveal premature reads or a duplicate caught
// only by the unique index. Trace statements within the request transaction.
type roomCreateTrace struct{ steps []string }

var lockPropertyID = regexp.MustCompile(`\bselect (?:\w+\.)?id from leasing_property\b.* for update\b`)

func (tr *roomCreateTrace) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	sql := strings.Join(strings.Fields(strings.ToLower(data.SQL)), " ")
	switch {
	case strings.Contains(sql, "advisory_") && !strings.Contains(sql, "platform_idempotency_key"):
		tr.steps = append(tr.steps, "extra advisory lock")
	case strings.Contains(sql, "insert into leasing_room"):
		tr.steps = append(tr.steps, "insert")
	case strings.Contains(sql, "from leasing_room") && strings.Contains(sql, "number") && strings.Contains(sql, "property_id"):
		tr.steps = append(tr.steps, "check number")
	case lockPropertyID.MatchString(sql):
		tr.steps = append(tr.steps, "lock")
	case strings.Contains(sql, "from leasing_property") && strings.Contains(sql, "status"):
		tr.steps = append(tr.steps, "status")
	case strings.Contains(sql, "leasing_room") || strings.Contains(sql, "leasing_property"):
		tr.steps = append(tr.steps, sql)
	}
	return ctx
}

func (*roomCreateTrace) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func TestLEASE_014_CreateRoomCheckOrder(t *testing.T) {
	ctx := t.Context()
	pool := openDB(t)
	id := managedRoomProperty(t, pool)
	trace := &roomCreateTrace{}
	cfg := pool.Config().ConnConfig
	cfg.Tracer = trace
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(ctx) }()
	s := facilityServer(t, pool, conn)
	c := loadContract(t)
	var attempt int
	check := func(t *testing.T, property, number string, status int, field apigen.FieldError, steps ...string) {
		t.Helper()
		attempt++
		trace.steps = nil
		req, rec := s.send(createRoom(asStaff, t.Name()+"-"+id+"-"+strconv.Itoa(attempt), property, number, "suite"))
		c.validate(t, req, rec)
		if status == 201 {
			if rec.Code != status {
				t.Fatalf("create = %d %s", rec.Code, rec.Body)
			}
			// The response may be read back after the insert.
			if i := slices.Index(trace.steps, "insert"); i >= 0 {
				trace.steps = trace.steps[:i+1]
			}
		} else {
			wantRoomError(t, rec, status, field)
		}
		if !slices.Equal(trace.steps, steps) {
			t.Errorf("got %q, want %q", trace.steps, steps)
		}
	}
	t.Run("LEASE-017 invalid number before property lock", func(t *testing.T) {
		check(t, unknownID, " 　 ", 422, apigen.FieldError{
			Field: "number", Code: "leasing.room_number_required", Message: "請輸入房號",
		})
		check(t, id, "A\x001", 422, apigen.FieldError{
			Field: "number", Code: "leasing.room_number_invalid", Message: "房號含有無法使用的字元",
		})
	})
	check(t, unknownID, "101", 422, apigen.FieldError{
		Field: "propertyId", Code: "leasing.room_property_unknown", Message: "找不到這個物業，請重新選擇",
	}, "lock")
	check(t, id, "101", 201, apigen.FieldError{}, "lock", "status", "check number", "insert")
	t.Run("LEASE-017 duplicate before insert", func(t *testing.T) {
		check(t, id, "101", 409, numberTaken, "lock", "status", "check number")
	})
	if _, err := pool.Exec(ctx, "UPDATE leasing_property SET status = 'ended' WHERE id = $1", id); err != nil {
		t.Fatal(err)
	}
	t.Run("ended before duplicate", func(t *testing.T) {
		check(t, id, "101", 409, propertyEnded, "lock", "status")
	})
}
