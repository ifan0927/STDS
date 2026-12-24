//go:build integration

package server_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"stds/backend/internal/apigen"
)

func TestPartyConstraints(t *testing.T) {
	ctx, pool := t.Context(), openDB(t)
	const party = "INSERT INTO leasing_party(category, name) VALUES ($1, $2)"
	const phone = "INSERT INTO leasing_party_phone(party_id, position, number) VALUES ($1, $2, $3)"
	for _, tc := range []struct {
		name, sql string
		args      []any
		code      string
	}{
		{"missing category", party, []any{nil, "三和"}, "23502"},
		{"unknown category", party, []any{"other", "三和"}, "23514"},
		{"missing name", party, []any{"person", nil}, "23502"},
		{"empty name", party, []any{"person", ""}, "23514"},
		{"spaces", party, []any{"company", "   "}, "23514"},
		{"mixed spaces", party, []any{"person", " 　 "}, "23514"},
		{"leading ordinary space", party, []any{"person", " 王小明"}, "23514"},
		{"trailing full-width space", party, []any{"person", "王小明　"}, "23514"},
		{"long name", party, []any{"person", strings.Repeat("名", 51)}, "23514"},
		{"no owner", phone, []any{nil, 1, "123"}, "23502"},
		{"unknown owner", phone, []any{unknownID, 1, "123"}, "23503"},
		{"missing position", phone, []any{activeID, nil, "123"}, "23502"},
		{"position zero", phone, []any{activeID, 0, "123"}, "23514"},
		{"position six", phone, []any{activeID, 6, "123"}, "23514"},
		{"duplicate position", phone, []any{activeID, 1, "456"}, "23505"},
		{"missing number", phone, []any{activeID, 2, nil}, "23502"},
		{"empty number", phone, []any{activeID, 2, ""}, "23514"},
		{"long number", phone, []any{activeID, 2, strings.Repeat("9", 21)}, "23514"},
		{"letter", phone, []any{activeID, 2, "12x3"}, "23514"},
		{"space", phone, []any{activeID, 2, "12 3"}, "23514"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tx, err := pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback(ctx) }()
			if _, err := tx.Exec(ctx, "INSERT INTO leasing_party(id, category, name) VALUES ($1, 'person', $2)", activeID, strings.Repeat("名", 50)); err != nil {
				t.Fatal(err)
			}
			if _, err := tx.Exec(ctx, phone, activeID, 1, "02-1234-5678#1234567"); err != nil {
				t.Fatal(err)
			}
			_, err = tx.Exec(ctx, tc.sql, tc.args...)
			var pgErr *pgconn.PgError
			if !errors.As(err, &pgErr) || pgErr.Code != tc.code {
				t.Errorf("got %v, want SQLSTATE %s", err, tc.code)
			}
		})
	}
}

func partyTestServer(t *testing.T) (pgx.Tx, contractServer) {
	t.Helper()
	ctx, pool := t.Context(), openDB(t)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback(context.WithoutCancel(ctx)) })
	return tx, facilityServer(t, pool, tx)
}

func TestPartyPhonesCascade(t *testing.T) {
	ctx := t.Context()
	tx, _ := partyTestServer(t)
	if _, err := tx.Exec(ctx, `INSERT INTO leasing_party(id, category, name)
		VALUES ($1, 'person', '王小明'), ($2, 'person', '王小明')`, activeID, pendingID); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO leasing_party_phone(party_id, position, number)
		VALUES ($1, 1, '123'), ($1, 2, '123'), ($2, 1, '456')`, activeID, pendingID); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "DELETE FROM leasing_party WHERE id = $1", activeID); err != nil {
		t.Fatal(err)
	}
	var numbers []string
	if err := tx.QueryRow(ctx, "SELECT array_agg(number) FROM leasing_party_phone").Scan(&numbers); err != nil || !slices.Equal(numbers, []string{"456"}) {
		t.Errorf("remaining phones = %v, %v, want only 456", numbers, err)
	}
}

func partyList(t *testing.T, s contractServer, query string, total int, names ...string) apigen.PartyList {
	t.Helper()
	_, rec := s.send(contractRequest{method: "GET", path: "/parties" + query, actor: asStaff})
	var page apigen.PartyList
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &page) != nil {
		t.Fatalf("%s: %d %s", query, rec.Code, rec.Body)
	}
	if page.Items == nil || page.Total != total || len(page.Items) != len(names) {
		t.Fatalf("%s: got %s, want total %d and names %v", query, rec.Body, total, names)
	}
	for i, item := range page.Items {
		if item.Name != names[i] || item.Phones == nil || item.AllowedActions == nil || !slices.Equal(item.AllowedActions, []string{"leasing.party.update"}) {
			t.Fatalf("%s: item %d = %s, want %s with phones array and only leasing.party.update", query, i, rec.Body, names[i])
		}
	}
	return page
}

func TestPartyStrokeOrderAndPages(t *testing.T) {
	ctx := t.Context()
	tx, s := partyTestServer(t)
	if _, err := tx.Exec(ctx, `INSERT INTO leasing_party(category, name) VALUES
		('person', '江明哲'), ('company', '大明'), ('person', '李小華'), ('person', '何佳玲'),
		('person', '劉欣怡'), ('person', '王小明'), ('company', '三和'), ('person', '林子涵')`); err != nil {
		t.Fatal(err)
	}
	page := partyList(t, s, "", 8, "三和", "大明", "王小明", "江明哲", "何佳玲", "李小華", "林子涵", "劉欣怡")
	if page.Page != 1 || page.PageSize != 20 || page.Items[0].Category != "company" || len(page.Items[0].Phones) != 0 {
		t.Errorf("unexpected defaults or first party: %+v", page)
	}
	partyList(t, s, "?sort=-name", 8, "劉欣怡", "林子涵", "李小華", "何佳玲", "江明哲", "王小明", "大明", "三和")
	partyList(t, s, "?category=company&sort=name", 2, "三和", "大明")
	page = partyList(t, s, "?category=person&page=2&pageSize=2", 6, "何佳玲", "李小華")
	if page.Page != 2 || page.PageSize != 2 {
		t.Errorf("unexpected pagination: %+v", page)
	}
	partyList(t, s, "?page=5&pageSize=2", 8)

	if _, err := tx.Exec(ctx, `INSERT INTO leasing_party(id, category, name)
		VALUES ($1, 'company', '同名'), ($2, 'company', '同名')`, activeID, pendingID); err != nil {
		t.Fatal(err)
	}
	for _, sort := range []string{"name", "-name"} {
		ties := partyList(t, s, "?q=同名&sort="+sort, 2, "同名", "同名")
		if ties.Items[0].Id.String() != pendingID || ties.Items[1].Id.String() != activeID {
			t.Errorf("%s: tied names out of ID order: %v", sort, ties.Items)
		}
	}
}

func TestPartySearch(t *testing.T) {
	ctx := t.Context()
	tx, s := partyTestServer(t)
	if _, err := tx.Exec(ctx, `INSERT INTO leasing_party(id, category, name)
		VALUES ($1, 'person', '王小明'), ($2, 'company', '新AbC--公司')`, activeID, pendingID); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO leasing_party_phone(party_id, position, number) VALUES
		($1, 5, '0912-345-678'), ($1, 3, '03-765-4321'), ($1, 2, '02-2345-6789#42'),
		($1, 1, '0988-112-233'), ($1, 4, '0912345555'), ($2, 1, '04-123-4567')`, activeID, pendingID); err != nil {
		t.Fatal(err)
	}
	partyList(t, s, "?q=aBc", 1, "新AbC--公司")
	partyList(t, s, "?q=--", 1, "新AbC--公司")
	partyList(t, s, "?q=%25", 0)
	partyList(t, s, "?q=0912345678", 1, "王小明")
	partyList(t, s, "?q=12-34-55", 1, "王小明")
	partyList(t, s, "?q=9%234", 1, "王小明")
	partyList(t, s, "?category=company&q=12345", 1, "新AbC--公司")
	partyList(t, s, "?category=person&q=aBc", 0)
	partyList(t, s, "?q=12345&pageSize=1&page=2", 2, "新AbC--公司")
	page := partyList(t, s, "?q=912345", 1, "王小明")
	want := []string{"0988-112-233", "02-2345-6789#42", "03-765-4321", "0912345555", "0912-345-678"}
	item := page.Items[0]
	if item.Id.String() != activeID || item.Category != "person" || !slices.Equal(item.Phones, want) {
		t.Errorf("got %+v, want person %s with all phones %v", item, activeID, want)
	}
}
