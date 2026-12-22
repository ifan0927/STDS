//go:build integration

package server_test

import (
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"stds/backend/internal/apigen"
	leasing "stds/backend/internal/leasing/infrastructure/postgres"
	"stds/backend/internal/platform/application/usecase"
	"stds/backend/internal/platform/infrastructure/postgres"
	"stds/backend/internal/server"
)

func TestFacilityList(t *testing.T) {
	ctx := t.Context()
	pool := openDB(t)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	handler, err := server.New(server.Config{
		Logger: slog.New(slog.DiscardHandler), Authenticate: authenticateFromHeader,
		Deps:  usecase.NewDeps(postgres.TxRunner{Pool: tx}, nopAudit{}, nil, time.Now),
		Users: newMemUsers(), Facilities: leasing.FacilityStore{Pool: pool},
	})
	if err != nil {
		t.Fatal(err)
	}
	s := contractServer{handler: handler}
	check := func(query string, total int, names string) {
		t.Helper()
		_, rec := s.send(contractRequest{method: "GET", path: "/facilities" + query, actor: asStaff})
		var page apigen.FacilityList
		if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil || rec.Code != 200 {
			t.Fatalf("%s: %d %s", query, rec.Code, rec.Body)
		}
		if query == "" && (page.Page != 1 || page.PageSize != 20) {
			t.Errorf("unexpected page defaults: %s", rec.Body)
		}
		var got []string
		for i, item := range page.Items {
			if item.AllowedActions == nil || len(item.AllowedActions) != 0 {
				t.Errorf("unexpected actions: %s", rec.Body)
			}
			if query == "" && (item.Status != "active" || (item.Category == "room") != (len(got) < 7)) {
				t.Errorf("unexpected initial category or status: %+v", item)
			}
			if i > 0 && item.Name == page.Items[i-1].Name && item.Id.String() <= page.Items[i-1].Id.String() {
				t.Errorf("tied names out of ID order: %s", rec.Body)
			}
			got = append(got, item.Name)
		}
		if page.Items == nil || page.Total != total || strings.Join(got, " ") != names {
			t.Errorf("%s: got %s, want total %d and names %q", query, rec.Body, total, names)
		}
	}
	check("", 22, "冷氣 床組 書桌 椅子 矮櫃 衣櫥 電視 傢俱設備 其他 冷氣機 有線電視 洗衣機 消防設備 監視設備 網路設備 自來水 鋁門窗 鐵捲門 門禁設備 開飲機")
	check("?page=2", 22, "電力照明 電梯")
	check("?q=冷氣&category=public", 1, "冷氣機")
	check("?q=電&sort=name", 4, "有線電視 電力照明 電梯 電視")
	check("?q=電&sort=-name&pageSize=2", 4, "電視 電梯")
	check("?page=3&pageSize=2&q=電", 4, "")
	check("?status=inactive", 0, "")

	if _, err := tx.Exec(ctx, `INSERT INTO leasing_facility (id, category, name) VALUES
		($1, 'room', 'WiFi'), ($2, 'public', 'WiFi')`, activeID, adminID); err != nil {
		t.Fatal(err)
	}
	check("?q=wifi&sort=name", 2, "WiFi WiFi")

	const insert = "INSERT INTO leasing_facility(category, name, status) VALUES ('public', '冷氣', 'inactive')"
	if _, err := tx.Exec(ctx, insert); err != nil {
		t.Fatal(err)
	}
	check("?status=inactive&category=public&q=冷", 1, "冷氣")
	check("?status=active&q=冷", 2, "冷氣 冷氣機")
	_, err = tx.Exec(ctx, insert)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23505" {
		t.Errorf("duplicate within a category: got %v, want unique violation", err)
	}
}
