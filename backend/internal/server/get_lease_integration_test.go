//go:build integration

package server_test

import (
	"bytes"
	"encoding/json"
	"slices"
	"testing"

	"stds/backend/internal/apigen"
)

func createForDetails(t *testing.T, s contractServer, in leaseTerms, deposit map[string]any) apigen.Lease {
	t.Helper()
	req, rec := s.send(in.requestWithDeposit(asStaff, in.RoomID, deposit))
	loadContract(t).validate(t, req, rec)
	var lease apigen.Lease
	if rec.Code != 201 || json.Unmarshal(rec.Body.Bytes(), &lease) != nil {
		t.Fatalf("create = %d %s", rec.Code, rec.Body)
	}
	if lease.RoomId.String() != in.RoomID || lease.TenantId.String() != in.TenantID {
		t.Fatalf("wrong room or tenant in POST: %s", rec.Body)
	}
	return lease
}

func readDetails(t *testing.T, s contractServer, id string) (apigen.LeaseDetails, []byte) {
	t.Helper()
	req, rec := s.send(getLease(asAdmin, id))
	loadContract(t).validate(t, req, rec)
	var details apigen.LeaseDetails
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &details) != nil || details.Id.String() != id {
		t.Fatalf("get = %d %s", rec.Code, rec.Body)
	}
	return details, rec.Body.Bytes()
}

func TestLEASE_031_ViewLeaseAfterManagementEnds(t *testing.T) {
	tx, s, in := leaseFixture(t)
	lease := createForDetails(t, s, in, receiptDeposit(0, "", ""))
	if _, err := tx.Exec(t.Context(), "UPDATE leasing_property SET status='ended' WHERE id=$1", pendingID); err != nil {
		t.Fatal(err)
	}
	before := leaseAuditStart(t, tx)
	got, body := readDetails(t, s, lease.Id.String())
	if got.Room.Id != lease.RoomId || got.Room.Number != "101" || got.Room.PropertyId.String() != pendingID || got.Room.PropertyDisplayName != "大明" ||
		got.StartDate != lease.StartDate || got.EndDate != lease.EndDate || got.Cycle != lease.Cycle || got.MonthlyRent != lease.MonthlyRent || got.BillingHalfMonths != lease.BillingHalfMonths ||
		!slices.Equal(got.AllowedActions, []string{voidLeaseAction, adjustRentAction}) ||
		!slices.Equal(got.BlockedActions, []apigen.BlockedAction{{Action: renewAction, Reason: renewalEnded.Message}}) {
		t.Errorf("wrong lease terms or room: %s", body)
	}
	_, rec := s.send(getLease(asStaff, unknownID))
	p := decodeProblem(t, rec)
	if rec.Code != 404 || p.Code != "leasing.lease_not_found" || p.Title != "找不到此租約" {
		t.Errorf("missing lease = %d %s", rec.Code, rec.Body)
	}
	if leaseAuditStart(t, tx) != before {
		t.Error("viewing a lease wrote an audit record")
	}
}

func TestLEASE_034_ViewLeaseMaskedTenant(t *testing.T) {
	tx, s, in := leaseFixture(t)
	lease := createForDetails(t, s, in, receiptDeposit(0, "", ""))
	if _, err := tx.Exec(t.Context(), "INSERT INTO leasing_party_phone(party_id,position,number) VALUES ($1,2,'02-1234')", in.TenantID); err != nil {
		t.Fatal(err)
	}
	got, body := readDetails(t, s, lease.Id.String())
	tenant := got.Tenant
	if tenant.Id != lease.TenantId || tenant.Name != "王明" || tenant.IdentityType != "passport" || tenant.IdentityDisplay != "TES***********04" ||
		!slices.Equal(tenant.Phones, []string{"9", "02-1234"}) || bytes.Contains(body, []byte(tenantPassport(in.TenantID))) || bytes.Contains(body, []byte("identityNumber")) {
		t.Error("wrong tenant details or unmasked identity")
	}
}

func TestLEASE_032_ViewLeaseOriginalPricing(t *testing.T) {
	tx, s, in := leaseFixture(t)
	in.Cycle, in.BillingHalfMonths = "semiannual", 11
	lease := createForDetails(t, s, in, receiptDeposit(0, "", ""))
	tag, err := tx.Exec(t.Context(), `UPDATE leasing_room_rent SET monthly_rent=7000,billing_half_months=12
 WHERE room_id=$1 AND cycle='semiannual'`, in.RoomID)
	if err != nil || tag.RowsAffected() != 1 {
		t.Fatalf("change room pricing: %v %v", tag, err)
	}
	got, _ := readDetails(t, s, lease.Id.String())
	t.Run("LEASE-021 full installment even for a shorter term", func(t *testing.T) {
		if got.MonthlyRent != 5800 || got.BillingHalfMonths != 11 || got.AmountDue != 31900 {
			t.Errorf("rent %d, half months %d, due %d", got.MonthlyRent, got.BillingHalfMonths, got.AmountDue)
		}
	})
}

func sameRentCharge(current apigen.CurrentRentCharge, created apigen.RentCharge) bool {
	return apigen.RentCharge(current) == created
}

func TestLEASE_033_ViewLeaseStoredCharges(t *testing.T) {
	tx, s, in := leaseFixture(t)
	lease := createForDetails(t, s, in, receiptDeposit(9300, "", ""))
	// ADR 0040 protects charges from updates. Seed a divergent amount only
	// inside this rolled-back fixture and restore the trigger before the GET.
	if _, err := tx.Exec(t.Context(), "ALTER TABLE leasing_charge DISABLE TRIGGER leasing_charge_no_update"); err != nil {
		t.Fatal(err)
	}
	tag, err := tx.Exec(t.Context(), `UPDATE leasing_charge SET amount=1234 WHERE lease_id=$1 AND period_start_date='2026-02-01'`, lease.Id.String())
	if err != nil || tag.RowsAffected() != 1 {
		t.Fatalf("edit charge: %v %v", tag, err)
	}
	if _, err := tx.Exec(t.Context(), "ALTER TABLE leasing_charge ENABLE TRIGGER leasing_charge_no_update"); err != nil {
		t.Fatal(err)
	}
	got, _ := readDetails(t, s, lease.Id.String())
	if len(lease.RentCharges) != 3 {
		t.Fatalf("created %d charges", len(lease.RentCharges))
	}
	lease.RentCharges[1].AmountDue = 1234
	if !slices.EqualFunc(got.RentCharges, lease.RentCharges, sameRentCharge) || got.RentTotalAmount != 5800+1234+11*193 {
		t.Errorf("charges %+v, total %d", got.RentCharges, got.RentTotalAmount)
	}
}

func TestLEASE_033_ViewLeaseChargesByPeriodStart(t *testing.T) {
	tx, s, in := leaseFixture(t)
	id := insertLeaseRow(t, tx, insertLease, in.RoomID, in.TenantID, "2026-05-01", "2026-07-31", "monthly", 5800, 2)
	// All charges share a due date so only the period start distinguishes them.
	insertLeaseRow(t, tx, insertCharge, id, "rent", "2026-07-01", "2026-07-31", 5800)
	insertLeaseRow(t, tx, insertCharge, id, "rent", "2026-05-01", "2026-05-31", 5800)
	insertLeaseRow(t, tx, insertCharge, id, "rent", "2026-06-01", "2026-06-30", 5800)

	got, _ := readDetails(t, s, id)
	var starts []string
	for _, charge := range got.RentCharges {
		starts = append(starts, charge.StartDate.String())
	}
	want := []string{"2026-05-01", "2026-06-01", "2026-07-01"}
	if !slices.Equal(starts, want) {
		t.Errorf("period starts = %v, want %v", starts, want)
	}
}

func TestLEASE_032_ViewLeaseTwentyYears(t *testing.T) {
	_, s, in := leaseFixture(t)
	in.EndDate = "2045-12-31"
	lease := createForDetails(t, s, in, receiptDeposit(0, "", ""))
	got, _ := readDetails(t, s, lease.Id.String())
	if len(got.RentCharges) != 240 || !slices.EqualFunc(got.RentCharges, lease.RentCharges, sameRentCharge) || got.RentTotalAmount != 240*5800 {
		t.Errorf("got %d periods totaling %d", len(got.RentCharges), got.RentTotalAmount)
	}
}

func TestLEASE_035_ViewLeaseDeposit(t *testing.T) {
	for _, tc := range []struct {
		name    string
		amount  int
		receipt depositReceipt
	}{
		{"LEASE-035 zero", 0, depositReceipt{}},
		{"LEASE-035 unpaid", 9300, depositReceipt{}},
		{"LEASE-035 received", 9300, depositReceipt{Amount: 9300, Method: "transfer", ReceivedDate: "2026-01-02", HandlerName: "員工"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tx, s, in := receiptFixture(t)
			lease := createForDetails(t, s, in, receiptDeposit(tc.amount, tc.receipt.Method, tc.receipt.ReceivedDate))
			check := func() {
				_, body := readDetails(t, s, lease.Id.String())
				_, id := checkReceiptResponse(t, body, leaseDeposit{tc.amount, in.StartDate}, tc.receipt)
				if tc.receipt.Amount > 0 && id != lease.Deposit.Receipts[0].Id.String() {
					t.Error("receipt ID changed")
				}
			}
			check()
			if tc.receipt.Amount > 0 {
				tag, err := tx.Exec(t.Context(), "UPDATE platform_user SET is_active=false WHERE id=$1", activeID)
				if err != nil || tag.RowsAffected() != 1 {
					t.Fatalf("disable handler: %v %v", tag, err)
				}
				check()
			}
		})
	}
}

func TestLEASE_037_ViewLeaseTaipeiDate(t *testing.T) {
	for _, tc := range []struct {
		name, start, end string
		status           apigen.LeaseDetailsStatus
		days             int
	}{
		{"LEASE-037 before start date", "2026-01-03", "2026-01-31", "upcoming", 29},
		{"LEASE-037 on start date", "2026-01-02", "2026-01-31", "active", 29},
		{"LEASE-037 on end date", "2025-12-01", "2026-01-02", "active", 0},
		{"LEASE-037 after end date", "2025-12-01", "2026-01-01", "expired", -1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, s, in := receiptFixture(t)
			in.StartDate, in.EndDate = tc.start, tc.end
			lease := createForDetails(t, s, in, receiptDeposit(0, "", ""))
			got, _ := readDetails(t, s, lease.Id.String())
			if got.Status != tc.status || got.DaysToEnd != tc.days {
				t.Errorf("got %s %d, want %s %d", got.Status, got.DaysToEnd, tc.status, tc.days)
			}
		})
	}
}

func TestLEASE_031_OtherLeasesInSameRoom(t *testing.T) {
	tx, s, in := receiptFixture(t)
	newTenant := func(name string) string {
		t.Helper()
		id := insertLeaseRow(t, tx, "INSERT INTO leasing_party(category, name) VALUES ('person', $1) RETURNING id", name)
		setTenantDetails(t, tx, id)
		return id
	}
	add := func(room, tenant, start, end string) string {
		t.Helper()
		id := insertLeaseRow(t, tx, insertLease, room, tenant, start, end, "monthly", 5800, 2)
		insertLeaseRow(t, tx, insertCharge, id, "rent", start, end, 5800)
		return id
	}

	// Insert out of order. Taipei is already January 2 while UTC is still January 1.
	future := add(in.RoomID, newTenant("林青"), "2026-01-03", "2026-01-31")
	current := add(in.RoomID, in.TenantID, "2026-01-02", "2026-01-02")
	past := add(in.RoomID, newTenant("李華"), "2025-12-01", "2026-01-01")
	alone := add(addRoom(t, tx, pendingID, "102"), in.TenantID, "2026-01-01", "2026-01-31")

	got, body := readDetails(t, s, alone)
	if got.OtherLeases == nil || len(got.OtherLeases) != 0 {
		t.Errorf("expected an empty array for room 102: %s", body)
	}

	type summary struct {
		id, tenant, start, end string
		status                 apigen.LeaseDetailsStatus
	}
	expired := summary{past, "李華", "2025-12-01", "2026-01-01", "expired"}
	active := summary{current, "王明", "2026-01-02", "2026-01-02", "active"}
	upcoming := summary{future, "林青", "2026-01-03", "2026-01-31", "upcoming"}
	for _, tc := range []struct {
		name   string
		main   summary
		others []summary
	}{
		{"LEASE-037 other leases when viewing expired", expired, []summary{active, upcoming}},
		{"LEASE-037 other leases when viewing active", active, []summary{expired, upcoming}},
		{"LEASE-037 other leases when viewing upcoming", upcoming, []summary{expired, active}},
	} {
		details, _ := readDetails(t, s, tc.main.id)
		if len(details.OtherLeases) != len(tc.others) {
			t.Fatalf("lease %s: got other leases %+v", tc.main.id, details.OtherLeases)
		}
		t.Run(tc.name, func(t *testing.T) {
			if details.Status != tc.main.status {
				t.Errorf("main status = %s, want %s", details.Status, tc.main.status)
			}
			for i, other := range details.OtherLeases {
				got := summary{other.Id.String(), other.TenantName, other.StartDate.String(), other.EndDate.String(), other.Status}
				if got != tc.others[i] {
					t.Errorf("otherLeases[%d] = %+v, want %+v", i, got, tc.others[i])
				}
			}
		})
	}
}
