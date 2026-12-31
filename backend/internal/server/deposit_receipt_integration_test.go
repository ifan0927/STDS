//go:build integration

package server_test

import (
	"log/slog"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"stds/backend/internal/apigen"
	leasing "stds/backend/internal/leasing/infrastructure/postgres"
	"stds/backend/internal/platform/application/usecase"
	"stds/backend/internal/platform/infrastructure/postgres"
	"stds/backend/internal/server"
)

func receiptFixture(t *testing.T) (pgx.Tx, contractServer, leaseTerms) {
	t.Helper()
	// 00:01 on January 2 in Taipei, still January 1 in UTC.
	return receiptFixtureAt(t, func() time.Time { return time.Date(2026, 1, 1, 16, 1, 0, 0, time.UTC) })
}

func receiptFixtureAt(t *testing.T, now func() time.Time) (pgx.Tx, contractServer, leaseTerms) {
	t.Helper()
	tx, _, in := leaseFixture(t)
	in.StartDate = "2026-01-07"
	// The header actors must exist for the receipt's handled_by foreign key.
	people := contractPeople()
	for _, user := range people {
		if !user.LoggedIn || !user.Active {
			continue
		}
		if _, err := tx.Exec(t.Context(), `INSERT INTO platform_user(id, email, display_name, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $4)`, user.ID, user.Email, user.DisplayName, user.CreatedAt); err != nil {
			t.Fatal(err)
		}
	}
	h, err := server.New(server.Config{
		Logger: slog.New(slog.DiscardHandler), Authenticate: authenticateFromHeader,
		IdentityNumbers: testIdentityProtector(t),
		Deps:            usecase.NewDeps(postgres.TxRunner{Pool: tx}, postgres.AuditWriter{}, postgres.IdempotencyStore{}, now),
		Users:           newMemUsers(people...), Facilities: leasing.FacilityStore{}, Parties: leasing.PartyStore{},
		Properties: leasing.PropertyStore{}, Rooms: leasing.RoomStore{}, Leases: leasing.LeaseStore{},
	})
	if err != nil {
		t.Fatal(err)
	}
	return tx, contractServer{handler: h}, in
}

func receiptDeposit(amount int, method, date string) map[string]any {
	deposit := map[string]any{"amount": amount}
	if method != "" {
		deposit["receipt"] = map[string]string{"method": method, "receivedDate": date}
	}
	return deposit
}

func TestLEASE_035_DepositReceiptErrors(t *testing.T) {
	c := loadContract(t)
	for _, tc := range []struct {
		name   string
		amount int
		date   string
		want   apigen.FieldError
	}{
		{"LEASE-035 receipt on zero deposit", 0, "2026-01-01", apigen.FieldError{
			Code: "leasing.deposit_receipt_not_expected", Message: "押金為 0，不能記錄收款", Field: "deposit.receipt"}},
		{"LEASE-035 future receipt", 9300, "2026-01-03", apigen.FieldError{
			Code: "leasing.receipt_date_in_future", Message: "收款日期不可晚於今天", Field: "deposit.receipt.receivedDate"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tx, s, in := receiptFixture(t)
			deposit := receiptDeposit(tc.amount, "transfer", tc.date)
			req, rec := s.send(in.requestWithDeposit(asStaff, "alone", deposit))
			c.validate(t, req, rec)
			wantRoomError(t, rec, 422, tc.want)

			in.TenantID, in.EndDate = unknownID, "2026-01-06"
			req, rec = s.send(in.requestWithDeposit(asStaff, "combined", deposit))
			c.validate(t, req, rec)
			tenant := apigen.FieldError{Field: "tenantId", Code: "leasing.lease_tenant_unknown", Message: "找不到此客戶，請重新選擇"}
			end := apigen.FieldError{Field: "endDate", Code: "leasing.lease_end_before_start", Message: "到期日不可早於起租日"}
			p := decodeProblem(t, rec)
			if rec.Code != 422 || p.Errors == nil || len(*p.Errors) != 3 || !slices.Contains(*p.Errors, tc.want) ||
				!slices.Contains(*p.Errors, tenant) || !slices.Contains(*p.Errors, end) {
				t.Errorf("want receipt, tenant and end date errors together, got %d %s", rec.Code, rec.Body)
			}
			checkLeaseCounts(t, tx, in.RoomID, 0, 0)
		})
	}
}

type storedReceipt struct {
	ID, Kind                        string
	Amount                          int
	Method, ReceivedDate, HandledBy string
}

func checkStoredReceipts(t *testing.T, tx pgx.Tx, leaseID string, want ...storedReceipt) {
	t.Helper()
	// Include receipts on rent charges to catch a receipt linked to the wrong charge.
	rows, err := tx.Query(t.Context(), `SELECT r.id, c.kind, r.amount, r.method, r.received_date::text, r.handled_by
		FROM leasing_receipt r JOIN leasing_charge c ON c.id = r.charge_id WHERE c.lease_id = $1`, leaseID)
	if err != nil {
		t.Fatal(err)
	}
	got, err := pgx.CollectRows(rows, pgx.RowToStructByPos[storedReceipt])
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("stored receipts = %+v, %v, want %+v", got, err, want)
	}
}

func TestLEASE_035_DepositReceiptsAndReplay(t *testing.T) {
	c := loadContract(t)
	for _, tc := range []struct {
		name, actor, handlerID string
		amount                 int
		receipt                depositReceipt
	}{
		{"LEASE-035 transfer Taipei today", asStaff, activeID, 9300,
			depositReceipt{Amount: 9300, Method: "transfer", ReceivedDate: "2026-01-02", HandlerName: "員工"}},
		{"LEASE-035 cash yesterday", asAdmin, adminID, 7600,
			depositReceipt{Amount: 7600, Method: "cash", ReceivedDate: "2026-01-01", HandlerName: "管理員"}},
		{"LEASE-035 unpaid", asStaff, "", 9300, depositReceipt{}},
		{"LEASE-035 no deposit", asStaff, "", 0, depositReceipt{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tx, s, in := receiptFixture(t)
			want := tc.receipt
			deposit := leaseDeposit{Amount: tc.amount, DueDate: in.StartDate}
			var charges []leaseDeposit
			if tc.amount > 0 {
				charges = append(charges, deposit)
			}
			request := in.requestWithDeposit(tc.actor, in.RoomID, receiptDeposit(tc.amount, want.Method, want.ReceivedDate))
			var first string
			for attempt := range 2 {
				req, rec := s.send(request)
				c.validate(t, req, rec)
				if rec.Code != 201 {
					t.Fatalf("create = %d %s, want 201", rec.Code, rec.Body)
				}
				if attempt == 0 {
					first = rec.Body.String()
				} else if rec.Body.String() != first {
					t.Errorf("replay = %s, want %s", rec.Body, first)
				}
				id, receiptID := checkReceiptResponse(t, rec.Body.Bytes(), deposit, want)
				checkLeaseCounts(t, tx, in.RoomID, 1, 3+len(charges))
				checkStoredDeposits(t, tx, id, charges...)
				if want.Method == "" {
					checkStoredReceipts(t, tx, id)
				} else {
					checkStoredReceipts(t, tx, id, storedReceipt{receiptID, "deposit", tc.amount, want.Method, want.ReceivedDate, tc.handlerID})
				}
			}
		})
	}
}

func TestLEASE_035_DepositReceiptFailureRollsBack(t *testing.T) {
	tx, s, in := receiptFixture(t)
	ctx := t.Context()
	before := leaseAuditStart(t, tx)
	if _, err := tx.Exec(ctx, `ALTER TABLE leasing_receipt ADD CONSTRAINT reject_receipt CHECK (false) NOT VALID`); err != nil {
		t.Fatal(err)
	}
	request := in.requestWithDeposit(asStaff, in.RoomID, receiptDeposit(9300, "cash", "2026-01-01"))
	c := loadContract(t)
	req, rec := s.send(request)
	c.validate(t, req, rec)
	if rec.Code != 500 || decodeProblem(t, rec).Code != "platform.internal" {
		t.Fatalf("receipt insert failure = %d %s, want internal error", rec.Code, rec.Body)
	}
	checkLeaseCounts(t, tx, in.RoomID, 0, 0)
	var audits int
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM platform_audit_log WHERE id > $1", before).Scan(&audits); err != nil || audits != 0 {
		t.Errorf("audits = %d, %v, want none", audits, err)
	}
	// The same request must work once only the receipt constraint is removed.
	if _, err := tx.Exec(ctx, "ALTER TABLE leasing_receipt DROP CONSTRAINT reject_receipt"); err != nil {
		t.Fatal(err)
	}
	req, rec = s.send(request)
	c.validate(t, req, rec)
	if rec.Code != 201 {
		t.Fatalf("retry = %d %s, want 201", rec.Code, rec.Body)
	}
	id, receiptID := checkReceiptResponse(t, rec.Body.Bytes(), leaseDeposit{9300, in.StartDate}, depositReceipt{
		Amount: 9300, Method: "cash", ReceivedDate: "2026-01-01", HandlerName: "員工",
	})
	checkStoredReceipts(t, tx, id, storedReceipt{receiptID, "deposit", 9300, "cash", "2026-01-01", activeID})
}
