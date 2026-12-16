package app_test

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"
)

func TestExcelLoanDisbursementDates(t *testing.T) {
	fixture := newTestFixture(t)
	manager := fixture.login(t, "admin@coop.test", "password")
	super := establishSuperAdmin(t, fixture)
	_, admin := provisionAdminOfficer(t, fixture, super, manager)
	member := fixture.createMember(t, manager, `{"member_no":"DATE-001","full_name":"Dated Loans","join_date":"2026-01-01","status":"active","email":"dates@coop.test","password":"member-password"}`)
	fixture.recordSaving(t, manager, member.ID, "deposit", 1000000, "DATE-SAVING", "Capacity")
	preview := func(rows [][]any, errors int) string {
		t.Helper()
		rec := adminLoanMultipartRequest(fixture, admin, voucherWorkbook(t, fixture, admin, rows))
		var batch struct {
			ID         string
			ErrorCount int `json:"error_count"`
			Rows       []struct {
				Date string `json:"disbursement_date"`
			}
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &batch); err != nil || rec.Code != http.StatusOK || batch.ErrorCount != errors || len(batch.Rows) != len(rows) {
			t.Fatal(rec.Body.String())
		}
		if errors == 0 && (batch.Rows[0].Date != "2026-06-12" || batch.Rows[1].Date != "2026-06-15") {
			t.Fatal(rec.Body.String())
		}
		return batch.ID
	}
	preview([][]any{
		{member.MemberNo, "Voucher", 50000, 1, "Invalid date", 0, "", "2026-02-30"},
		{member.MemberNo, "Pembelian Barang/Paylater", 100000, 1, "Early due", "", "2026-06-01", "2026-06-12"},
		{member.MemberNo, "Reguler", 200000, 6, "Needs approval", "", "", "2026-06-12"},
	}, 3)
	id := preview([][]any{
		{member.MemberNo, "Pembelian Barang/Paylater", 100000, 1, "Paylater", "", "", "2026-06-12"},
		{member.MemberNo, "Voucher", 50000, 1, "Voucher", 0, "2026-07-22", time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)},
	}, 0)
	commitVoucherBatch(t, fixture, admin, id)
	var count int
	err := fixture.db.QueryRow(`SELECT COUNT(*) FROM loan_requests r
 JOIN loans l ON l.loan_request_id=r.id
 JOIN financial_journal_entries e ON e.transaction_id=l.id
 WHERE r.batch_id=$1 AND r.disbursement_date=l.start_date AND e.transaction_date=l.start_date
 AND ((l.loan_type='goods_purchase_paylater' AND l.start_date='2026-06-12' AND l.next_due_date='2026-07-20')
 OR (l.loan_type='voucher' AND l.start_date='2026-06-15' AND l.next_due_date='2026-07-22'))`, id).Scan(&count)
	if err != nil || count != 2 {
		t.Fatalf("dated loans and journals: %d, %v", count, err)
	}
}
