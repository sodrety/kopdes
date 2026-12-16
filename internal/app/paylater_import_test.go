package app_test

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"
)

func TestPaylaterExcelWithPendingRequest(t *testing.T) {
	fixture := newTestFixture(t)
	manager := fixture.login(t, "admin@coop.test", "password")
	super := establishSuperAdmin(t, fixture)
	_, admin := provisionAdminOfficer(t, fixture, super, manager)
	member := fixture.createMember(t, manager, `{"member_no":"PL-001","full_name":"Paylater Borrower","join_date":"2026-01-01","status":"active","bank_name":"Bank Test","bank_account":"123","email":"pl@coop.test","password":"member-password"}`)
	fixture.recordSaving(t, manager, member.ID, "deposit", 200000, "PL-SAVING", "Capacity")
	pending := fixture.createLoanRequest(t, fixture.login(t, "pl@coop.test", "member-password"), 100000, 6)
	single := adminLoanJSONRequest(fixture, http.MethodPost, "/api/admin/loan-requests/on-behalf", admin, `{"member_no":"PL-001","loan_type":"goods_purchase_paylater","requested_amount":100000,"duration_months":1,"purpose":"Paylater","idempotency_key":"paylater-single","acknowledge_warnings":true}`)
	if single.Code != http.StatusConflict {
		t.Fatalf("individual request: %d %s", single.Code, single.Body.String())
	}
	due := time.Now().AddDate(0, 0, 45).Format("2006-01-02")
	preview := adminLoanMultipartRequest(fixture, admin, voucherWorkbook(t, fixture, admin, [][]any{{"PL-001", "Pembelian Barang/Paylater", 100000, 1, "Paylater", "", due}}))
	var batch struct {
		ID         string
		ErrorCount int `json:"error_count"`
	}
	if err := json.Unmarshal(preview.Body.Bytes(), &batch); err != nil || preview.Code != http.StatusOK || batch.ErrorCount != 0 || batch.ID == "" {
		t.Fatal(preview.Body.String())
	}
	commitVoucherBatch(t, fixture, admin, batch.ID)
	var count int
	err := fixture.db.QueryRow(`SELECT COUNT(*) FROM loan_requests r JOIN loans l ON l.loan_request_id=r.id
 JOIN loan_installments i ON i.loan_id=l.id WHERE r.batch_id=$1 AND r.auto_approved_import=TRUE
 AND r.status='approved' AND r.current_approval_stage IS NULL AND r.disbursement_date<>''
 AND l.status='active' AND l.loan_type='goods_purchase_paylater' AND l.total_obligation=105000
 AND i.due_date=$2 AND l.next_due_date=$2 AND l.final_due_date=$2
 AND NOT EXISTS(SELECT 1 FROM loan_request_approvals WHERE request_id=r.id)
 AND EXISTS(SELECT 1 FROM loan_requests WHERE id=$3 AND status='pending')`, batch.ID, due, pending).Scan(&count)
	if err != nil || count != 1 {
		t.Fatalf("expected immediate Paylater disbursement with due date %s and original request pending: count=%d err=%v", due, count, err)
	}
}
