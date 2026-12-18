package app_test

import (
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
)

func TestGeneratedJournalDeletion(t *testing.T) { exerciseGeneratedDeletion(t, newTestFixture(t)) }

func exerciseGeneratedDeletion(t *testing.T, f testFixture) {
	super := establishSuperAdmin(t, f)
	chair := f.login(t, "ketua-i@coop.test", "password")
	manager := f.login(t, "admin@coop.test", "password")
	for _, m := range [][2]string{{"loan", "cash_bank"}, {"loan", "loan_receivable"}, {"loan", "admin_fee_income"}, {"repayment", "cash_bank"}, {"repayment", "loan_receivable"}, {"savings", "cash_bank"}, {"savings", "savings_liability"}} {
		if _, err := f.db.Exec(`INSERT INTO accounting_mappings(id,mapping_key,transaction_type,component,coa_code,active) VALUES($1,$1,$2,$3,'BANK',TRUE)`, m[0]+m[1], m[0], m[1]); err != nil {
			t.Fatal(err)
		}
	}
	member := f.createMember(t, manager, `{"member_no":"GEN-01","full_name":"Journal Member","join_date":"2026-01-01","status":"active","email":"gen@coop.test","password":"member-password"}`)
	get := func(q string, id string) string {
		t.Helper()
		var v string
		if err := f.db.QueryRow(q, id).Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	journal := func(source string) string {
		return get("SELECT id FROM financial_journal_entries WHERE transaction_id=$1 AND status='posted'", source)
	}
	post := func(token, path, body string, status int) {
		t.Helper()
		w := adminLoanJSONRequest(f, "POST", "/api/admin/journals/"+path, token, body)
		if w.Code != status {
			t.Fatalf("%s: expected %d got %d %.300s", path, status, w.Code, w.Body.String())
		}
	}
	request := func(id string) string {
		t.Helper()
		w := adminLoanJSONRequest(f, "GET", "/admin/journals?delete_generated="+id, super, "")
		match := regexp.MustCompile(`name="digest" value="([0-9a-f]+)"`).FindStringSubmatch(w.Body.String())
		if w.Code != 200 || len(match) != 2 || !strings.Contains(w.Body.String(), "journal-delete-preview") {
			t.Fatalf("preview %d %.300s", w.Code, w.Body.String())
		}
		body := `{"confirm":true,"digest":"` + match[1] + `"}`
		post(manager, id+"/delete-generated", body, 403)
		post(chair, id+"/delete-generated", body, 403)
		post(super, id+"/delete-generated", strings.Replace(body, "true", "false", 1), 400)
		if !strings.Contains(w.Body.String(), `name="confirm" value="true"`) {
			t.Fatal("missing permanent delete control")
		}
		return body
	}
	removed := func(id string) {
		t.Helper()
		if get("SELECT COUNT(*) FROM journal_corrections WHERE journal_id=$1", id) != "0" || get("SELECT COUNT(*) FROM financial_journal_entries WHERE id=$1 OR reversal_of=$1", id) != "0" || get("SELECT COUNT(*) FROM financial_journal_lines WHERE journal_id=$1", id) != "0" || get("SELECT COUNT(*) FROM journal_deletions WHERE journal_id=$1", id) != "1" {
			t.Fatal("missing audit or journal still present")
		}
	}
	if _, err := f.db.Exec(`INSERT INTO coa_accounts(id,code,name,account_type,normal_balance,is_group,active) VALUES ('gen-rev','GEN-REV','Revenue','revenue','C',FALSE,TRUE)`); err != nil {
		t.Fatal(err)
	}
	cash := adminLoanJSONRequest(f, "POST", "/api/admin/transactions", chair, `{"transaction_date":"2026-05-01","description":"Cash voucher","reference_no":"GEN-CASH","lines":[{"coa_code":"BANK","debit":1000},{"coa_code":"GEN-REV","credit":1000}]}`)
	if cash.Code != 201 {
		t.Fatal(cash.Body.String())
	}
	draft := get("SELECT id FROM manual_cash_transaction_drafts WHERE entry_type='cash' AND recorded_by=$1", "ketua-i-user-id")
	approved := adminLoanJSONRequest(f, "POST", "/api/admin/transactions/drafts/"+draft+"/approve", chair, "")
	if approved.Code != 201 {
		t.Fatal(approved.Body.String())
	}
	cashID := get("SELECT transaction_id FROM manual_cash_transaction_drafts WHERE id=$1", draft)
	cashEntry := journal(cashID)
	post(super, cashEntry+"/delete-generated", request(cashEntry), 201)
	removed(cashEntry)
	if get("SELECT COUNT(*) FROM manual_cash_transactions WHERE id=$1", cashID) != "0" {
		t.Fatal("cash row remains")
	}
	deposit := f.recordSavingInCategoryAtDate(t, manager, member.ID, "sukarela", 100000, "2026-05-01", "GEN-DEP", "Test")
	entry := journal(deposit)
	req := request(entry)
	post(super, entry+"/delete-generated", req, 201)
	removed(entry)
	if get("SELECT COUNT(*) FROM saving_records WHERE id=$1", deposit) != "0" {
		t.Fatal("deposit remains")
	}
	token := f.login(t, "gen@coop.test", "member-password")
	loan := f.approveLoanRequest(t, manager, f.createLoanRequest(t, token, 900000, 9), 900000, 9)
	loanEntry := journal(loan.ID)
	for _, viewer := range []struct {
		token   string
		canEdit bool
	}{{super, true}, {chair, false}} {
		r := httptest.NewRequest("GET", "/admin/journals?journal_type=automatic", nil)
		r.AddCookie(f.setLanguage(t, "id", "/admin/journals"))
		r.Header.Set("Authorization", "Bearer "+viewer.token)
		w := httptest.NewRecorder()
		f.server.ServeHTTP(w, r)
		if w.Code != 200 || !strings.Contains(w.Body.String(), loanEntry+"/print") || strings.Contains(w.Body.String(), `edit_generated=`+loanEntry+`">Ubah jurnal</a>`) != viewer.canEdit {
			t.Fatalf("generated loan edit link visibility incorrect for canEdit=%v, HTTP %d", viewer.canEdit, w.Code)
		}
	}
	edit := func(id, fields string, want int) {
		t.Helper()
		w := adminLoanJSONRequest(f, "GET", "/admin/journals?edit_generated="+id, super, "")
		match := regexp.MustCompile(`name="digest" value="([0-9a-f]+)"`).FindStringSubmatch(w.Body.String())
		if w.Code != 200 || len(match) != 2 || !strings.Contains(w.Body.String(), id+"/edit-generated") {
			t.Fatalf("missing edit form %d", w.Code)
		}
		body := `{"digest":"` + match[1] + `","description":"Updated entry","reason":"Fix posting"` + fields + `}`
		post(chair, id+"/edit-generated", body, 403)
		post(super, id+"/edit-generated", body, want)
		if want == 200 {
			post(super, id+"/edit-generated", body, 409)
		}
	}
	edit(loanEntry, `,"amount":1`, 400)
	edit(loanEntry, "", 200)
	if get("SELECT description FROM financial_journal_entries WHERE id=$1", loanEntry) != "Updated entry" {
		t.Fatal("description missing")
	}
	stale := request(loanEntry)
	payment := f.recordRepayment(t, manager, loan.ID, 100000)
	post(super, loanEntry+"/delete-generated", stale, 409)
	payEntry := journal(payment.ID)
	post(super, payEntry+"/delete-generated", request(payEntry), 201)
	removed(payEntry)
	if get("SELECT COUNT(*) FROM loans WHERE id=$1 AND remaining_balance=total_obligation", loan.ID) != "1" {
		t.Fatal("loan not restored")
	}
	payment = f.recordRepayment(t, manager, loan.ID, 100000)
	payEntry = journal(payment.ID)
	req = request(loanEntry)
	review := adminLoanJSONRequest(f, "GET", "/admin/journals?delete_generated="+loanEntry, super, "")
	if !strings.Contains(review.Body.String(), loanEntry+"/delete-generated") || !strings.Contains(review.Body.String(), "RPY-TEST") {
		t.Fatal("missing repayment in deletion preview")
	}
	// Force the last archive insert to fail after source removal. All rows must return.
	if _, err := f.db.Exec(`INSERT INTO journal_deletions(journal_id,transaction_id,request_id,approved_by,snapshot) SELECT $1,$2,'collision',id,'{}' FROM users WHERE role='super_admin'`, loanEntry, loan.ID); err != nil {
		t.Fatal(err)
	}
	post(super, loanEntry+"/delete-generated", req, 409)
	if journal(payment.ID) != payEntry || get("SELECT status FROM loans WHERE id=$1", loan.ID) != "active" || get("SELECT COUNT(*) FROM loan_repayments WHERE loan_id=$1", loan.ID) != "1" {
		t.Fatal("failed deletion changed source records")
	}
	if _, err := f.db.Exec("DELETE FROM journal_deletions WHERE request_id='collision'"); err != nil {
		t.Fatal(err)
	}
	post(super, loanEntry+"/delete-generated", req, 201)
	post(super, loanEntry+"/delete-generated", req, 409)
	removed(loanEntry)
	removed(payEntry)
	if get("SELECT status FROM loans WHERE id=$1", loan.ID) != "cancelled" || get("SELECT COUNT(*) FROM loan_repayments WHERE loan_id=$1", loan.ID) != "0" || get("SELECT COUNT(*) FROM loan_installments WHERE loan_id=$1", loan.ID) != "0" {
		t.Fatal("loan cleanup failed")
	}

	dep := f.recordSavingInCategoryAtDate(t, manager, member.ID, "sukarela", 100000, "2026-05-01", "EDIT-DEP", "Test")
	edit(journal(dep), `,"amount":75000,"record_date":"2026-06-01","reference_no":"FIXED","note":"Edited"`, 200)
	if get("SELECT amount FROM saving_records WHERE id=$1", dep) != "75000" || get("SELECT SUM(CASE WHEN l.side='debit' THEN l.amount ELSE -l.amount END) FROM financial_journal_entries e JOIN financial_journal_lines l ON e.id=l.journal_id WHERE e.transaction_id=$1 AND e.transaction_date='2026-05-01' AND l.component='cash_bank'", dep) != "0" {
		t.Fatal("deposit correction period mismatch")
	}
	next := f.approveLoanRequest(t, manager, f.createLoanRequest(t, token, 900000, 9), 900000, 9)
	pay := f.recordRepayment(t, manager, next.ID, 100000)
	edit(journal(pay.ID), `,"amount":85000,"record_date":"2026-06-16","reference_no":"PAY-EDIT"`, 200)
	if get("SELECT total_obligation-remaining_balance FROM loans WHERE id=$1", next.ID) != "85000" || get("SELECT SUM(paid_amount) FROM loan_installments WHERE loan_id=$1", next.ID) != "85000" {
		t.Fatal("repayment schedule not updated")
	}
}
