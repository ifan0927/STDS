//go:build integration

package server_test

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"stds/backend/internal/apigen"
)

func propertyTestServer(t *testing.T) (pgx.Tx, contractServer) {
	t.Helper()
	tx, s := partyTestServer(t)
	if _, err := tx.Exec(t.Context(), `INSERT INTO leasing_party(id, category, name)
		VALUES ($1, 'company', '三和置業'), ($2, 'person', '王明')`, adminID, inactiveID); err != nil {
		t.Fatal(err)
	}
	return tx, s
}

func TestPropertyConstraints(t *testing.T) {
	ctx := t.Context()
	tx, _ := propertyTestServer(t)
	if _, err := tx.Exec(ctx, `INSERT INTO leasing_property(name, short_name, address, landlord_id, contact_id)
		VALUES ('River', 'Park', '河岸路一號', $1, $2)`, adminID, inactiveID); err != nil {
		t.Fatal(err)
	}
	// A second property can use the first one's short name as its name.
	var defaults bool
	err := tx.QueryRow(ctx, `INSERT INTO leasing_property(name, address, landlord_id)
		VALUES ('Park', '河岸路二號', $1)
		RETURNING short_name IS NULL AND contact_id IS NULL AND notes IS NULL
			AND facility_notes IS NULL AND status = 'managed'`, adminID).Scan(&defaults)
	if err != nil || !defaults {
		t.Fatalf("optional fields and status defaults = %t, %v", defaults, err)
	}

	reject := func(name, query string, value any, code string) {
		t.Helper()
		t.Run(name, func(t *testing.T) {
			savepoint, err := tx.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = savepoint.Rollback(ctx) }()
			_, err = savepoint.Exec(ctx, query, value)
			var pgErr *pgconn.PgError
			if !errors.As(err, &pgErr) || pgErr.Code != code {
				t.Errorf("got %v, want SQLSTATE %s", err, code)
			}
		})
	}
	const (
		name     = "UPDATE leasing_property SET name = $1 WHERE name = 'Park'"
		short    = "UPDATE leasing_property SET short_name = $1 WHERE name = 'Park'"
		address  = "UPDATE leasing_property SET address = $1 WHERE name = 'Park'"
		landlord = "UPDATE leasing_property SET landlord_id = $1 WHERE name = 'Park'"
		contact  = "UPDATE leasing_property SET contact_id = $1 WHERE name = 'Park'"
		status   = "UPDATE leasing_property SET status = $1 WHERE name = 'Park'"
		remove   = "DELETE FROM leasing_party WHERE id = $1"
	)
	for _, tc := range []struct {
		field, query string
		limit        int
		trim         bool
	}{
		{"name", name, 50, true},
		{"short name", short, 10, true},
		{"address", address, 100, true},
		{"notes", "UPDATE leasing_property SET notes = $1 WHERE name = 'Park'", 2000, false},
		{"facility notes", "UPDATE leasing_property SET facility_notes = $1 WHERE name = 'Park'", 2000, false},
	} {
		reject(tc.field+" empty", tc.query, "", "23514")
		reject(tc.field+" too long", tc.query, strings.Repeat("字", tc.limit+1), "23514")
		if tc.trim {
			for _, value := range []string{" A", "A ", "　A", "A　", " 　 "} {
				reject(tc.field+" padded "+value, tc.query, value, "23514")
			}
		}
	}
	reject("missing name", name, nil, "23502")
	reject("duplicate name", name, "river", "23505")
	reject("duplicate short name", short, "pARK", "23505")
	reject("missing address", address, nil, "23502")
	reject("missing landlord", landlord, nil, "23502")
	reject("unknown landlord", landlord, unknownID, "23503")
	reject("unknown contact", contact, unknownID, "23503")
	reject("contact is landlord", contact, adminID, "23514")
	reject("delete landlord", remove, adminID, "23001")
	reject("delete contact", remove, inactiveID, "23001")
	reject("missing status", status, nil, "23502")
	reject("unknown status", status, "active", "23514")

	if _, err := tx.Exec(ctx, `INSERT INTO leasing_property(name, short_name, address, landlord_id, notes, facility_notes)
		VALUES (repeat('名', 50), repeat('簡', 10), repeat('址', 100), $1, repeat('註', 2000), repeat('設', 2000))`, adminID); err != nil {
		t.Fatalf("maximum lengths: %v", err)
	}
}

func propertyList(t *testing.T, s contractServer, query string, total int, names ...string) apigen.PropertyList {
	t.Helper()
	_, rec := s.send(contractRequest{method: "GET", path: "/properties" + query, actor: asStaff})
	var page apigen.PropertyList
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &page) != nil {
		t.Fatalf("%s: %d %s", query, rec.Code, rec.Body)
	}
	if page.Items == nil || page.Total != total || len(page.Items) != len(names) {
		t.Fatalf("%s: got %s, want total %d and names %v", query, rec.Body, total, names)
	}
	for i, item := range page.Items {
		want := []string{"leasing.property.update"}
		switch item.Status {
		case apigen.Managed:
			want = append(want, "leasing.property.end", "leasing.room.create")
		case apigen.Ended:
			want = append(want, "leasing.property.restore")
		}
		if item.DisplayName != names[i] || item.AllowedActions == nil || !slices.Equal(item.AllowedActions, want) {
			t.Fatalf("%s: item %d = %s, want %s with leasing.property.update", query, i, rec.Body, names[i])
		}
	}
	return page
}

func TestPropertyDisplayNameStrokeOrderAndPages(t *testing.T) {
	tx, s := propertyTestServer(t)
	if _, err := tx.Exec(t.Context(), `INSERT INTO leasing_property(id, name, short_name, address, landlord_id, contact_id, status)
		VALUES ($1, '林園', '大明', '中山路一號', $3, $4, 'managed'),
		       ($2, '大明', NULL, '中山路二號', $4, NULL, 'ended'),
		       (gen_random_uuid(), '江景', NULL, '河岸路一號', $3, NULL, 'managed'),
		       (gen_random_uuid(), '新城', '三和', '公園路一號', $3, $4, 'managed'),
		       (gen_random_uuid(), '王府', NULL, '公園路二號', $3, NULL, 'ended')`,
		activeID, pendingID, adminID, inactiveID); err != nil {
		t.Fatal(err)
	}
	page := propertyList(t, s, "", 5, "三和", "大明", "大明", "王府", "江景")
	if page.Page != 1 || page.PageSize != 20 {
		t.Errorf("unexpected defaults: %+v", page)
	}
	item := page.Items[2]
	if item.Id.String() != activeID || item.Address != "中山路一號" || item.Status != "managed" ||
		item.LandlordId.String() != adminID || item.LandlordName != "三和置業" {
		t.Errorf("unexpected property or landlord: %+v", item)
	}
	desc := propertyList(t, s, "?sort=-name", 5, "江景", "王府", "大明", "大明", "三和")
	for _, pair := range [][]apigen.PropertyListItem{page.Items[1:3], desc.Items[2:4]} {
		if pair[0].Id.String() != pendingID || pair[1].Id.String() != activeID {
			t.Errorf("tied display names out of ID order: %+v", pair)
		}
	}
	ended := propertyList(t, s, "?status=ended&sort=name", 2, "大明", "王府")
	if ended.Items[0].Status != "ended" || ended.Items[0].LandlordName != "王明" || ended.Items[0].LandlordId.String() != inactiveID {
		t.Errorf("unexpected ended property: %+v", ended.Items[0])
	}
	page = propertyList(t, s, "?status=managed&page=2&pageSize=2", 3, "江景")
	if page.Page != 2 || page.PageSize != 2 {
		t.Errorf("unexpected pagination: %+v", page)
	}
	propertyList(t, s, "?status=managed&page=3&pageSize=2", 3)
}

func TestUnknownPropertyStatus(t *testing.T) {
	tx, s := propertyTestServer(t)
	// Drop the constraint only in this rolled-back transaction to simulate
	// a database containing a status introduced by a newer server.
	if _, err := tx.Exec(t.Context(), "ALTER TABLE leasing_property DROP CONSTRAINT leasing_property_status_check"); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(t.Context(), `INSERT INTO leasing_property(name, address, landlord_id, status)
		VALUES ('三和', '公園路一號', $1, 'unknown')`, adminID); err != nil {
		t.Fatal(err)
	}
	_, rec := s.send(contractRequest{method: "GET", path: "/properties", actor: asStaff})
	if rec.Code != 500 || decodeProblem(t, rec).Code != "platform.internal" {
		t.Errorf("unknown status = %d %s, want 500 platform.internal", rec.Code, rec.Body)
	}
}

func TestPropertyPreservesTabsAndZeroWidthSpaces(t *testing.T) {
	tx, _ := propertyTestServer(t)
	for _, value := range []string{"\t河岸\u200b", "\u200b公園\t"} {
		var name, shortName, address string
		err := tx.QueryRow(t.Context(), `INSERT INTO leasing_property(name, short_name, address, landlord_id)
			VALUES ($1, $1, $1, $2) RETURNING name, short_name, address`, value, adminID).Scan(&name, &shortName, &address)
		if err != nil {
			t.Fatalf("insert %q: %v", value, err)
		}
		if name != value || shortName != value || address != value {
			t.Errorf("name = %q, short name = %q, address = %q, want %q for each", name, shortName, address, value)
		}
	}
}
