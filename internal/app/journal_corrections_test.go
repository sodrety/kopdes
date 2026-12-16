package app_test

import (
	"encoding/json"
	"github.com/xuri/excelize/v2"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
)

func TestJournalCorrections(t *testing.T) { exerciseJournalCorrections(t, newTestFixture(t)) }

func exerciseJournalCorrections(t *testing.T, f testFixture) {
	seedUser(t, f.db, "j-admin", "journal-admin@coop.test", "password", "admin")
	seedUser(t, f.db, "j-creator", "creator@coop.test", "password", "bendahara")
	admin := f.login(t, "journal-admin@coop.test", "password")
	chair := f.login(t, "ketua-i@coop.test", "password")
	creator := f.login(t, "creator@coop.test", "password")
	if _, err := f.db.Exec(`INSERT INTO coa_accounts(id,code,name,account_type,subtype,normal_balance,is_group,active) VALUES
 ('j-bank','J-BANK','Test bank','asset','bank','D',FALSE,TRUE),
 ('j-ar','J-AR','Test receivable','asset','receivable','D',FALSE,TRUE),
 ('j-rev','J-REV','Test revenue','revenue','income','C',FALSE,TRUE)`); err != nil {
		t.Fatal(err)
	}
	call := func(token, path, body string) *httptest.ResponseRecorder {
		method := "POST"
		if strings.HasPrefix(path, "/admin/") {
			method = "GET"
		} else {
			path = "/api/admin/journals" + path
		}
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		f.server.ServeHTTP(w, r)
		return w
	}
	check := func(token, path, body string, status int) string {
		t.Helper()
		w := call(token, path, body)
		if w.Code != status {
			t.Fatalf("%s got %d expected %d %.350s", path, w.Code, status, w.Body.String())
		}
		return w.Body.String()
	}
	lookup := func(q string) string {
		t.Helper()
		var id string
		if err := f.db.QueryRow(q).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	balance := func(want int) {
		t.Helper()
		file, err := excelize.OpenReader(strings.NewReader(check(chair, "/admin/journals?view=ledger&account=J-BANK&date_from=2026-05-01&date_to=2026-05-31&export=xlsx", "", 200)))
		if err != nil {
			t.Fatal(err)
		}
		defer file.Close()
		value, err := file.GetCellValue(file.GetSheetName(0), "D3")
		if err != nil || value != strconv.Itoa(want) {
			t.Fatalf("ledger export ending balance %q want %d: %v", value, want, err)
		}
		var cash, ledger, total int
		if err := f.db.QueryRow(`SELECT COALESCE(SUM(CASE WHEN direction='cash_in' THEN amount ELSE -amount END),0) FROM manual_cash_transactions`).Scan(&cash); err != nil {
			t.Fatal(err)
		}
		if err := f.db.QueryRow(`SELECT SUM(CASE WHEN coa_code='J-BANK' THEN CASE WHEN side='debit' THEN amount ELSE -amount END ELSE 0 END), SUM(CASE WHEN side='debit' THEN amount ELSE -amount END) FROM financial_journal_lines`).Scan(&ledger, &total); err != nil {
			t.Fatal(err)
		}
		if cash != want || ledger != want || total != 0 {
			t.Fatalf("want %d, cash=%d ledger=%d difference=%d", want, cash, ledger, total)
		}
	}
	body := `{"transaction_date":"2026-05-01","description":"Original","note":"Saved note","reference_no":"JC-001","lines":[{"coa_code":"J-BANK","debit":1000},{"coa_code":"J-REV","credit":1000}],"reason":"Correction"}`
	draft := func(body string) string {
		var row struct{ ID string }
		if err := json.Unmarshal([]byte(check(creator, "", body, 201)), &row); err != nil {
			t.Fatal(err)
		}
		return "/drafts/" + row.ID
	}
	d := draft(body)
	if !strings.Contains(check(chair, "/admin/journals", "", 200), `id="journal-entry-form">`) {
		t.Fatal("new journal form should start collapsed")
	}
	if !strings.Contains(check(chair, "/admin/journals?draft="+strings.TrimPrefix(d, "/drafts/"), "", 200), `id="journal-entry-form" open>`) {
		t.Fatal("draft editor should start expanded")
	}
	check(admin, "/admin/journals", "", 403)
	check(admin, d, body, 403)
	check(admin, d+"/cancel", "", 403)
	check(creator, d, body, 403)
	check(chair, d, body, 201)
	check(chair, d+"/cancel", "", 201)
	check(chair, d+"/approve", "", 404)
	post := draft(body)
	check(chair, post+"/approve", "", 201)
	id := lookup("SELECT id FROM financial_journal_entries WHERE reference_no='JC-001'")
	balance(1000)
	editor := check(chair, "/admin/journals?edit="+id, "", 200)
	if !strings.Contains(editor, `id="journal-entry-form" open>`) || !strings.Contains(editor, "/"+id+"/edit") {
		t.Fatal("missing edit form")
	}
	check(admin, "/admin/journals?edit="+id, "", 403)
	check(admin, "/"+id+"/edit", body, 403)
	check(admin, "/"+id+"/delete", body, 403)
	check(creator, "/"+id+"/delete", body, 403)
	check(creator, "/"+id+"/reverse", `{"reason":"bypass"}`, 409)
	edit := strings.ReplaceAll(body, "1000", "750")
	check(chair, "/"+id+"/edit", strings.Replace(edit, "750", "700", 1), 400)
	check(chair, "/"+id+"/edit", strings.Replace(edit, "J-REV", "BAD-COA", 1), 201)
	pending := func() string {
		return "/corrections/" + lookup("SELECT id FROM journal_corrections WHERE status='pending'")
	}
	p := pending()
	check(chair, p+"/approve", "", 400)
	balance(1000)
	check(chair, p+"/cancel", "", 201)
	check(chair, "/"+id+"/edit", edit, 201)
	check(chair, "/"+id+"/delete", body, 409)
	p = pending()
	if !strings.Contains(check(chair, "/admin/journals", "", 200), p+"/approve") {
		t.Fatal("missing approval")
	}
	check(admin, p+"/approve", "", 403)
	check(admin, p+"/cancel", "", 403)
	balance(1000)
	var wg sync.WaitGroup
	var codes [2]int
	for i := range codes {
		wg.Add(1)
		go func(i int) { defer wg.Done(); codes[i] = call(chair, p+"/approve", "").Code }(i)
	}
	wg.Wait()
	if codes != [2]int{201, 409} && codes != [2]int{409, 201} {
		t.Fatalf("concurrent approval %v", codes)
	}
	balance(750)
	check(chair, "/"+id+"/edit", edit, 409)
	replacement := lookup("SELECT replacement_id FROM journal_corrections WHERE status='approved'")
	reversal := lookup("SELECT reversal_id FROM journal_corrections WHERE status='approved'")
	check(chair, "/"+reversal+"/delete", body, 409)
	check(chair, "/"+replacement+"/delete", body, 201)
	check(chair, "/"+replacement+"/reverse", body, 409)
	balance(750)
	check(chair, pending()+"/approve", "", 201)
	balance(0)
	assertDeleted := func(id string) {
		t.Helper()
		var n int
		if err := f.db.QueryRow(`SELECT
 (SELECT COUNT(*) FROM financial_journal_entries WHERE id=$1 OR reversal_of=$1)+
 (SELECT COUNT(*) FROM financial_journal_lines WHERE journal_id=$1)+
 (SELECT COUNT(*) FROM manual_cash_transactions WHERE id IN (SELECT transaction_id FROM journal_deletions WHERE journal_id=$1))+
 (SELECT COUNT(*) FROM manual_cash_transaction_drafts WHERE posted_journal_id=$1)`, id).Scan(&n); err != nil || n != 0 {
			t.Fatalf("remaining rows %d: %v", n, err)
		}
		var snapshot string
		if err := f.db.QueryRow(`SELECT snapshot FROM journal_deletions WHERE journal_id=$1`, id).Scan(&snapshot); err != nil || !json.Valid([]byte(snapshot)) {
			t.Fatalf("missing deletion snapshot: %v", err)
		}
	}
	assertDeleted(replacement)
	check(chair, "/admin/journals", "", 200)
	check(chair, "/admin/journals?view=trial_balance", "", 200)
	check(chair, "/admin/journals?view=ledger&account=J-BANK", "", 200)
	check(chair, "/admin/journals?view=journal&export=xlsx&date_from=2026-05-01&date_to=2026-05-31", "", 200)
	noncash := strings.ReplaceAll(strings.Replace(body, "JC-001", "JC-002", 1), "J-BANK", "J-AR")
	check(chair, draft(noncash)+"/approve", "", 201)
	id = lookup("SELECT id FROM financial_journal_entries WHERE reference_no='JC-002'")
	if !strings.Contains(check(chair, "/admin/journals?edit="+id, "", 200), "Saved note") {
		t.Fatal("missing non-cash note")
	}
	check(chair, "/"+id+"/delete", body, 201)
	check(chair, pending()+"/approve", "", 201)
	balance(0)
	assertDeleted(id)
	if lookup("SELECT COUNT(*) FROM manual_cash_transactions") != "2" {
		t.Fatal("unexpected cash movement")
	}

	outgoing := strings.NewReplacer("JC-001", "JC-003", "J-BANK", "J-REV", "J-REV", "J-BANK").Replace(body)
	check(chair, draft(outgoing)+"/approve", "", 201)
	balance(-1000)
	id = lookup("SELECT id FROM financial_journal_entries WHERE reference_no='JC-003'")
	check(chair, "/"+id+"/delete", body, 201)
	check(chair, pending()+"/approve", "", 201)
	balance(0)
	assertDeleted(id)
	check(chair, draft(strings.Replace(body, "JC-001", "JC-005", 1))+"/approve", "", 201)
	id = lookup("SELECT id FROM financial_journal_entries WHERE reference_no='JC-005'")
	if _, err := f.db.Exec(`DELETE FROM manual_cash_transactions WHERE id=(SELECT transaction_id FROM financial_journal_entries WHERE id=$1)`, id); err == nil {
		t.Fatal("unguarded cash deletion")
	}
	check(chair, "/"+id+"/reverse", `{"reason":"Reverse in original period","date":"2026-05-01"}`, 200)
	if lookup("SELECT COUNT(*) FROM financial_journal_entries WHERE reference_no='JC-005' OR reversal_of=(SELECT id FROM financial_journal_entries WHERE reference_no='JC-005')") != "2" {
		t.Fatal("reverse must retain original and add a reversal")
	}
	balance(0)
	check(chair, draft(strings.Replace(body, "JC-001", "JC-004", 1))+"/approve", "", 201)
	id = lookup("SELECT id FROM financial_journal_entries WHERE reference_no='JC-004'")
	if _, err := f.db.Exec(`UPDATE manual_cash_transaction_drafts SET entry_type='cash' WHERE posted_journal_id=$1`, id); err != nil {
		t.Fatal(err)
	}
	check(chair, "/"+id+"/edit", body, 409)
	check(chair, "/"+id+"/delete", body, 409)

	// JC-005 is a reversed manual journal and JC-004 came from a cash voucher.
	for _, tc := range []struct {
		kind              string
		manual, automatic bool
	}{
		{"", true, true}, {"manual", true, false}, {"automatic", false, true},
	} {
		path := "/admin/journals?view=journal&date_from=2026-05-01&date_to=2026-05-31&journal_type=" + tc.kind
		html := check(chair, path, "", 200)
		if tc.kind != "" && !strings.Contains(html, `value="`+tc.kind+`" selected`) {
			t.Fatalf("selection lost for %s", tc.kind)
		}
		if strings.Contains(html, "JC-005") != tc.manual || strings.Contains(html, "JC-004") != tc.automatic {
			t.Fatalf("wrong page entries for %q", tc.kind)
		}
		book, err := excelize.OpenReader(strings.NewReader(check(chair, path+"&export=xlsx", "", 200)))
		if err != nil {
			t.Fatal(err)
		}
		refs, err := book.GetCols("Jurnal Umum")
		book.Close()
		if err != nil || len(refs) < 2 {
			t.Fatalf("missing journal references: %v", err)
		}
		values := strings.Join(refs[1], " ")
		if strings.Contains(values, "JC-005") != tc.manual || strings.Contains(values, "JC-004") != tc.automatic {
			t.Fatalf("wrong export for %q: %s", tc.kind, values)
		}
	}
}
