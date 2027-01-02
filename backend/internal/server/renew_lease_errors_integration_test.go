//go:build integration

package server_test

import (
	"testing"

	"stds/backend/internal/apigen"
)

func TestLEASE_048_ReceiptAfterRenewalPreview(t *testing.T) {
	tx, s, id := marchFixture(t, false)
	request := renewalPreview(asStaff, id, "2026-03-31", 6000)
	merge := readPreview(t, s, request)
	checkPreview(t, merge, []string{activeID}, nil, 0, 5800, periodDue("2026-03-01", "2026-03-31", 5800, 5800, false, true))
	insertLeaseRow(t, tx, insertPayment, activeID, 2123, adminID, false)
	unchanged := expectRentUnchanged(t, tx)
	stale := renewLease(asStaff, id, "2026-03-31", 6000, merge.PreviewToken)
	req, rec := s.send(stale)
	wantVoidProblem(t, rec, 409, outdatedRent)
	loadContract(t).validate(t, req, rec)
	wantLeaseRefused(t, rec.Body.Bytes())
	_, again := s.send(stale)
	if again.Code != 409 || decodeProblem(t, again).Code != "platform.idempotency_key_refused" {
		t.Errorf("retired key = %d %s", again.Code, again.Body)
	}
	unchanged()
	fresh := readPreview(t, s, request)
	if fresh.PreviewToken == merge.PreviewToken {
		t.Error("receipt did not change the renewal token")
	}
	checkPreview(t, fresh, nil, nil, 1, 5800, periodDue("2026-03-12", "2026-03-31", 5800, 3677, true, false))
	retry := renewLease(asStaff, id, "2026-03-31", 6000, fresh.PreviewToken)
	retry.idempotencyKey = "confirmed-" + id
	saveRent(t, s, retry)
	got, _ := readDetails(t, s, id)
	if len(got.Charges) != 2 || got.Charges[0].Id.String() != activeID ||
		got.Charges[0].ReceivedAmount != 2123 || got.Charges[1].AmountDue != 3677 {
		t.Errorf("expected paid charge and supplement, got %+v", got.Charges)
	}
}

func TestLEASE_048_RenewErrorOrder(t *testing.T) {
	tx, s, in := receiptFixture(t)
	in.Cycle, in.BillingHalfMonths = "semiannual", 11
	in.StartDate, in.EndDate = "2026-01-01", "2026-07-01"
	id := createForDetails(t, s, in, receiptDeposit(0, "", "")).Id.String()
	token := readPreview(t, s, renewalPreview(asStaff, id, "2026-12-31", 6000)).PreviewToken
	insertLeaseRow(t, tx, insertLease, in.RoomID, in.TenantID, "2026-12-31", "2027-02-28", "monthly", 5800, 2)
	overlap := overlapError
	overlap.Field = "endDate"
	for _, tc := range []struct {
		name, lease, end string
		rent, status     int
		want             apigen.FieldError
	}{
		{"LEASE-048 missing before invalid end", unknownID, in.EndDate, 5801, 404,
			apigen.FieldError{Code: "leasing.lease_not_found", Message: "找不到此租約"}},
		{"LEASE-048 same end before fractional", id, in.EndDate, 5801, 422,
			apigen.FieldError{Field: "endDate", Code: "leasing.renewal_end_not_later", Message: "新到期日須晚於目前的到期日"}},
		{"LEASE-048 too long before fractional and overlap", id, "2046-01-01", 5801, 422,
			apigen.FieldError{Field: "endDate", Code: "leasing.lease_too_long", Message: "租期最長 20 年"}},
		{"LEASE-048 fractional before overlap", id, "2026-12-31", 5801, 422,
			apigen.FieldError{Field: "monthlyRent", Code: "leasing.lease_due_not_whole", Message: "每期應繳必須是整數元，請調整月租金"}},
		{"LEASE-048 zero before overlap", id, "2027-01-01", 10, 422,
			apigen.FieldError{Field: "monthlyRent", Code: "leasing.lease_due_zero", Message: "月租金太低，有一期的應繳是 0 元，請調整月租金"}},
		{"LEASE-031 overlap before token", id, "2026-12-31", 6000, 409, overlap},
		{"LEASE-048 token last", id, "2026-12-30", 6000, 409, outdatedRent},
	} {
		t.Run(tc.name, func(t *testing.T) {
			request := renewLease(asStaff, tc.lease, tc.end, tc.rent, token)
			request.idempotencyKey = t.Name()
			defer expectRentUnchanged(t, tx)()
			req, rec := s.send(request)
			wantVoidProblem(t, rec, tc.status, tc.want)
			loadContract(t).validate(t, req, rec)
		})
	}
}

func TestLEASE_014_RenewAfterManagementEnds(t *testing.T) {
	tx, s, id, _ := adjustmentFixture(t)
	token := readPreview(t, s, renewalPreview(asStaff, id, "2026-03-31", 6000)).PreviewToken
	voided := addLease(t, tx, addRoom(t, tx, pendingID, "102"))
	addRentCharge(t, tx, voided)
	markLeaseVoided(t, tx, voided, activeID, "2026-01-02T01:00:00Z", "誤建")
	propertyResponse(t, s, propertyCommand(asAdmin, pendingID, "end"), 200)
	defer expectRentUnchanged(t, tx)()
	for _, tc := range []struct {
		name, lease, end string
		want             apigen.FieldError
	}{
		{"LEASE-048 voided before ended", voided, "2026-02-28", leaseAlreadyVoided},
		{"LEASE-014 ended before invalid end", id, "2026-02-28", renewalEnded},
		{"LEASE-014 ended before token", id, "2026-03-31", renewalEnded},
	} {
		t.Run(tc.name, func(t *testing.T) {
			request := renewLease(asStaff, tc.lease, tc.end, 6000, token)
			request.idempotencyKey = t.Name()
			req, rec := s.send(request)
			wantVoidProblem(t, rec, 409, tc.want)
			loadContract(t).validate(t, req, rec)
		})
	}
}

func TestLEASE_048_RenewRollback(t *testing.T) {
	tx, s, id := marchFixture(t, false)
	token := readPreview(t, s, renewalPreview(asStaff, id, "2026-04-30", 6000)).PreviewToken
	request := renewLease(asStaff, id, "2026-04-30", 6000, token)
	// Fail at audit time so the old marker, both new charges and both lease
	// terms must all roll back. The sequence survives the rollback.
	_, err := tx.Exec(t.Context(), `CREATE TEMP SEQUENCE renewal_attempt;
		CREATE FUNCTION pg_temp.reject_renewal_audit() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			IF NEW.action='leasing.lease.renew' AND EXISTS (
				SELECT FROM leasing_lease l JOIN leasing_lease_change ch ON ch.lease_id=l.id
				JOIN leasing_charge old_charge ON old_charge.superseded_by_change_id=ch.id
				WHERE l.id::text=NEW.target_id AND l.end_date='2026-04-30' AND l.monthly_rent=6000
				AND (SELECT count(*) FROM leasing_charge WHERE lease_id=l.id AND superseded_by_change_id IS NULL)=2
			) THEN
				PERFORM nextval('renewal_attempt');
				RAISE EXCEPTION 'reject renewal audit';
			END IF;
			RETURN NEW;
		END $$;
		CREATE TRIGGER reject_renewal_audit BEFORE INSERT ON platform_audit_log
		FOR EACH ROW EXECUTE FUNCTION pg_temp.reject_renewal_audit()`)
	if err != nil {
		t.Fatal(err)
	}
	defer expectRentUnchanged(t, tx)()
	_, rec := s.send(request)
	if rec.Code != 500 || decodeProblem(t, rec).Code != "platform.internal" {
		t.Errorf("renew = %d %s, want internal error", rec.Code, rec.Body)
	}
	var attempted, saved bool
	err = tx.QueryRow(t.Context(), `SELECT is_called, EXISTS(SELECT FROM platform_idempotency_key
		WHERE actor_id=$1 AND key=$2) FROM renewal_attempt`, activeID, request.idempotencyKey).Scan(&attempted, &saved)
	if err != nil || !attempted || saved {
		t.Errorf("reached audit = %t, key retained = %t, %v", attempted, saved, err)
	}
}
