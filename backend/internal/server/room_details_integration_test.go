//go:build integration

package server_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func addRoom(t *testing.T, tx pgx.Tx, propertyID, number string) string {
	t.Helper()
	var id string
	if err := tx.QueryRow(t.Context(), `INSERT INTO leasing_room(property_id, number, type)
		VALUES ($1, $2, 'suite') RETURNING id`, propertyID, number).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// trySQL runs query in a savepoint of tx and wants SQLSTATE code, or
// success when code is empty.
func trySQL(t *testing.T, tx pgx.Tx, name, code, query string, args ...any) {
	t.Helper()
	ctx := t.Context()
	t.Run(name, func(t *testing.T) {
		savepoint, err := tx.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = savepoint.Rollback(ctx) }()
		_, err = savepoint.Exec(ctx, query, args...)
		var pgErr *pgconn.PgError
		switch {
		case code == "" && err != nil:
			t.Errorf("got %v, want success", err)
		case code != "" && (!errors.As(err, &pgErr) || pgErr.Code != code):
			t.Errorf("got %v, want SQLSTATE %s", err, code)
		}
	})
}

func TestRoomRentConstraints(t *testing.T) {
	ctx := t.Context()
	tx, _ := roomTestServer(t)
	room, other := addRoom(t, tx, pendingID, "101"), addRoom(t, tx, pendingID, "102")
	const insert = `INSERT INTO leasing_room_rent(room_id, cycle, monthly_rent, billing_half_months, source_system, legacy_id)
		VALUES ($1, $2, $3, $4, 'sample', '1')`
	if _, err := tx.Exec(ctx, insert, other, "annual", 9000, 24); err != nil {
		t.Fatal(err)
	}
	try := func(name, code string, args ...any) {
		t.Helper()
		trySQL(t, tx, name, code, insert, args...)
	}

	// room has no rents yet, so each cycle may be stored once; other already
	// has an annual rent.
	for _, c := range []struct {
		cycle      string
		halfMonths int // 12, 6, 3 and 1 months
	}{{"annual", 24}, {"semiannual", 12}, {"quarterly", 6}, {"monthly", 2}} {
		try(c.cycle+" longest", "", room, c.cycle, 8000, c.halfMonths)
		try(c.cycle+" half a month", "", room, c.cycle, 8000, 1)
		try(c.cycle+" too long", "23514", room, c.cycle, 8000, c.halfMonths+1)
		try(c.cycle+" zero months", "23514", room, c.cycle, 8000, 0)
		try(c.cycle+" negative months", "23514", room, c.cycle, 8000, -1)
	}
	try("smallest rent", "", room, "monthly", 1, 2)
	try("zero rent", "23514", room, "monthly", 0, 2)
	try("negative rent", "23514", room, "monthly", -2, 2)
	try("odd rent for whole months", "", room, "annual", 8001, 24)
	try("even rent for 11.5 months", "", room, "annual", 8000, 23)
	try("odd rent for half a month", "23514", room, "monthly", 8001, 1)
	try("odd rent for 11.5 months", "23514", room, "annual", 8001, 23)
	try("second rent of a cycle", "23505", other, "annual", 8000, 24)
	try("unknown cycle", "23514", room, "weekly", 8000, 2)
	try("missing cycle", "23502", room, nil, 8000, 2)
	try("missing rent", "23502", room, "monthly", nil, 2)
	try("missing months", "23502", room, "monthly", 8000, nil)
	try("missing room", "23502", nil, "monthly", 8000, 2)
	try("unknown room", "23503", unknownID, "monthly", 8000, 2)
}

func TestRoomNoteConstraints(t *testing.T) {
	ctx := t.Context()
	tx, _ := roomTestServer(t)
	room := addRoom(t, tx, pendingID, "101")
	var empty bool
	if err := tx.QueryRow(ctx, "SELECT notes IS NULL FROM leasing_room WHERE id = $1", room).Scan(&empty); err != nil || !empty {
		t.Fatalf("new room note is NULL = %t, %v", empty, err)
	}
	const update = "UPDATE leasing_room SET notes = $2 WHERE id = $1"
	trySQL(t, tx, "longest", "", update, room, strings.Repeat("註", 2000))
	trySQL(t, tx, "empty", "23514", update, room, "")
	trySQL(t, tx, "too long", "23514", update, room, strings.Repeat("註", 2001))
}

func TestRoomFacilityConstraints(t *testing.T) {
	ctx := t.Context()
	tx, _ := roomTestServer(t)
	room := addRoom(t, tx, pendingID, "101")
	if _, err := tx.Exec(ctx, `INSERT INTO leasing_facility(id, category, name) VALUES ($1, 'room', 'Club冷氣')`, activeID); err != nil {
		t.Fatal(err)
	}
	const insert = `INSERT INTO leasing_room_facility(room_id, facility_id, source_system, legacy_id)
		VALUES ($1, $2, 'sample', $3)`
	if _, err := tx.Exec(ctx, insert, room, activeID, "1"); err != nil {
		t.Fatal(err)
	}
	trySQL(t, tx, "duplicate pair", "23505", insert, room, activeID, "2")
	trySQL(t, tx, "unknown room", "23503", insert, unknownID, activeID, "3")
	trySQL(t, tx, "unknown facility", "23503", insert, room, unknownID, "4")
	trySQL(t, tx, "facility in use", "23503", "DELETE FROM leasing_facility WHERE id = $1", activeID)
}

func TestDeletingRoomDeletesRentsAndFacilities(t *testing.T) {
	ctx := t.Context()
	tx, _ := roomTestServer(t)
	gone, kept := addRoom(t, tx, pendingID, "101"), addRoom(t, tx, pendingID, "102")
	if _, err := tx.Exec(ctx, `INSERT INTO leasing_facility(id, category, name)
		VALUES ($1, 'room', 'Club冷氣'), ($2, 'room', 'Club書桌')`, activeID, adminID); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO leasing_room_rent(room_id, cycle, monthly_rent, billing_half_months)
		VALUES ($1, 'annual', 8000, 24), ($1, 'monthly', 8000, 2), ($2, 'monthly', 9000, 2)`, gone, kept); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO leasing_room_facility(room_id, facility_id)
		VALUES ($1, $3), ($1, $4), ($2, $3)`, gone, kept, activeID, adminID); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "DELETE FROM leasing_room WHERE id = $1", gone); err != nil {
		t.Fatal(err)
	}
	for _, room := range []struct {
		id   string
		want int
	}{{gone, 0}, {kept, 1}} {
		var rents, facilities int
		err := tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM leasing_room_rent WHERE room_id = $1),
			(SELECT count(*) FROM leasing_room_facility WHERE room_id = $1)`, room.id).Scan(&rents, &facilities)
		if err != nil || rents != room.want || facilities != room.want {
			t.Errorf("room %s: %d rents, %d facilities, %v, want %d of each", room.id, rents, facilities, err, room.want)
		}
	}
}
