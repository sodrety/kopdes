package app

import (
	"database/sql"
	"encoding/json"
	"errors"
)

var errJournalUnavailable = errors.New("journal unavailable")

// The caller holds the pending request and posted journal locks. Keep the
// evidence outside the ledger so no report needs a special exclusion filter.
func deleteGeneralJournalTx(tx *sql.Tx, journalID, requestID, actor string) error {
	return deleteCashJournalTx(tx, journalID, requestID, actor, "journal")
}
func deleteCashJournalTx(tx *sql.Tx, journalID, requestID, actor, origin string) error {
	eligibility := correctableJournal
	if origin == "cash" {
		eligibility = `e.transaction_type='manual' AND e.status='posted' AND e.reversal_of IS NULL AND NOT (` + generalJournalOrigin + `)`
	}
	var transactionID string
	if err := tx.QueryRow(`SELECT e.transaction_id FROM financial_journal_entries e WHERE e.id=$1 AND `+eligibility+`
 AND NOT EXISTS(SELECT 1 FROM financial_journal_entries other WHERE other.transaction_type='manual' AND other.transaction_id=e.transaction_id AND other.id<>e.id)
 AND NOT EXISTS(SELECT 1 FROM manual_cash_transaction_drafts d WHERE d.transaction_id=e.transaction_id AND d.entry_type<>$2)`, journalID, origin).Scan(&transactionID); err != nil {
		return err
	}
	if err := journalDeleteOne(tx, `UPDATE journal_corrections SET status='approved',decided_by=$1,decided_at=CURRENT_TIMESTAMP WHERE id=$2 AND journal_id=$3 AND action='delete' AND status='pending'`, actor, requestID, journalID); err != nil {
		return err
	}
	snapshot := map[string][]map[string]any{}
	for _, part := range []struct {
		name, query string
		args        []any
	}{
		{"entry", `SELECT * FROM financial_journal_entries WHERE id=$1`, []any{journalID}},
		{"lines", `SELECT * FROM financial_journal_lines WHERE journal_id=$1`, []any{journalID}},
		{"cash", `SELECT * FROM manual_cash_transactions WHERE id=$1`, []any{transactionID}},
		{"draft", `SELECT * FROM manual_cash_transaction_drafts WHERE entry_type=$3 AND (posted_journal_id=$1 OR transaction_id=$2)`, []any{journalID, transactionID, origin}},
		{"corrections", `SELECT * FROM journal_corrections WHERE journal_id=$1 OR replacement_id=$1`, []any{journalID}},
	} {
		records, err := journalSnapshotRows(tx, part.query, part.args...)
		if err != nil {
			return err
		}
		snapshot[part.name] = records
	}
	raw, err := json.Marshal(snapshot)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT INTO journal_deletions(journal_id,transaction_id,request_id,approved_by,snapshot) VALUES($1,$2,$3,$4,$5)`, journalID, transactionID, requestID, actor, string(raw)); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM manual_cash_transaction_drafts WHERE entry_type=$3 AND (posted_journal_id=$1 OR transaction_id=$2)`, journalID, transactionID, origin); err != nil {
		return err
	}
	if len(snapshot["cash"]) > 0 {
		if err := journalDeleteOne(tx, `DELETE FROM manual_cash_transactions WHERE id=$1`, transactionID); err != nil {
			return err
		}
	}
	for _, statement := range []string{
		`UPDATE journal_corrections SET replacement_id=NULL WHERE replacement_id=$1`,
		`DELETE FROM journal_corrections WHERE journal_id=$1`,
		`DELETE FROM financial_journal_lines WHERE journal_id=$1`,
	} {
		if _, err := tx.Exec(statement, journalID); err != nil {
			return err
		}
	}
	return journalDeleteOne(tx, `DELETE FROM financial_journal_entries WHERE id=$1 AND transaction_type='manual' AND reversal_of IS NULL`, journalID)
}

func journalDeleteOne(tx *sql.Tx, query string, args ...any) error {
	result, err := tx.Exec(query, args...)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count != 1 {
		return sql.ErrNoRows
	}
	return nil
}

func journalSnapshotRows(tx *sql.Tx, query string, args ...any) ([]map[string]any, error) {
	rows, err := tx.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	var records []map[string]any
	for rows.Next() {
		values := make([]any, len(columns))
		dest := make([]any, len(columns))
		for i := range values {
			dest[i] = &values[i]
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		record := make(map[string]any, len(columns))
		for i, key := range columns {
			record[key] = values[i]
		}
		records = append(records, record)
	}
	return records, rows.Err()
}
