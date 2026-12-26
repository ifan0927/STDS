//go:build integration

package server_test

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

type roomFacilityTrace struct {
	locks []string
}

var facilityIDOrder = regexp.MustCompile(`\border by (?:\w+\.)?id(?: asc)? for update\b`)

func (tr *roomFacilityTrace) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	sql := strings.Join(strings.Fields(strings.ToLower(data.SQL)), " ")
	if strings.Contains(sql, "for update") {
		switch {
		case lockPropertyID.MatchString(sql):
			tr.locks = append(tr.locks, "property")
		case strings.Contains(sql, "from leasing_room "):
			tr.locks = append(tr.locks, "room")
		case strings.Contains(sql, "from leasing_facility "):
			if facilityIDOrder.MatchString(sql) {
				tr.locks = append(tr.locks, "facilities by ID")
			} else {
				tr.locks = append(tr.locks, sql)
			}
		}
	}
	return ctx
}

func (*roomFacilityTrace) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func TestLEASE_003_RoomFacilityLockOrder(t *testing.T) {
	ctx := t.Context()
	pool := openDB(t)
	property := managedRoomProperty(t, pool)
	trace := &roomFacilityTrace{}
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
	id := addRoom(t, tx, property, "101")
	if _, err := tx.Exec(ctx, `INSERT INTO leasing_facility(id, category, name)
		VALUES ($1, 'room', 'A書桌'), ($2, 'room', 'B衣櫥')`, activeID, adminID); err != nil {
		t.Fatal(err)
	}
	s := facilityServer(t, pool, tx)
	// Only PUT has an existing room to lock. Send both requests in descending ID order.
	for _, tc := range []struct {
		request contractRequest
		status  int
		want    []string
	}{
		{createRoom(asStaff, "locks", property, "102", "suite"), 201, []string{"property", "facilities by ID"}},
		{updateRoom(asStaff, id, "103"), 200, []string{"property", "room", "facilities by ID"}},
	} {
		t.Run("LEASE-003 "+tc.request.method, func(t *testing.T) {
			trace.locks = nil
			_, rec := s.send(withFacilities(t, tc.request, activeID, adminID))
			if rec.Code != tc.status || !slices.Equal(trace.locks, tc.want) {
				t.Errorf("%s = %d %s, locks %q, want %d and %q", tc.request.method, rec.Code, rec.Body, trace.locks, tc.status, tc.want)
			}
		})
	}
}
