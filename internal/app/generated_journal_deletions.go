package app

import (
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/gin-gonic/gin"
)

type deletionImpact struct {
	Journal, Kind, Source, Reference, Date, Description, Member string
	Amount                                                      int64
	Installments, Events                                        int
	Repayments                                                  []LoanRepayment
	Related                                                     []string
	Digest                                                      string
	Blocked                                                     string
}

type generatedDeletionRequest struct {
	Reason  string `json:"reason" form:"reason"`
	Digest  string `json:"digest" form:"digest"`
	Confirm bool   `json:"confirm" form:"confirm"`
}

type deletionBlock string

func (b deletionBlock) Error() string { return string(b) }

const deletionConflict deletionBlock = "journal_delete_changed"
const deletionUnsupported deletionBlock = "journal_delete_blocked"

// Rebuild the same plan for preview, submission and approval. The fingerprint
// includes actual source rows and journal lines, not just their counts.
func (s *Server) deletionPlan(tx *sql.Tx, id, requestID string) (deletionImpact, error) {
	p := deletionImpact{Journal: id}
	lock := rowLockClause(s.db)
	err := tx.QueryRow(`SELECT e.transaction_type,e.transaction_id,e.reference_no,e.transaction_date,e.description,e.amount FROM financial_journal_entries e
 WHERE e.id=$1 AND e.status='posted' AND e.reversal_of IS NULL AND NOT (`+generalJournalOrigin+`)`+lock, id).Scan(&p.Kind, &p.Source, &p.Reference, &p.Date, &p.Description, &p.Amount)
	if err != nil {
		return p, err
	}
	hash := sha256.New()
	encoder := json.NewEncoder(hash)
	capture := func(query string, arg string) (int, error) {
		rows, err := journalSnapshotRows(tx, query+lock, arg)
		if err != nil {
			return 0, err
		}
		return len(rows), encoder.Encode(rows)
	}
	checkEntry := func(journal string) error {
		var conflict bool
		if err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM financial_journal_entries r WHERE r.reversal_of=$1)
 OR EXISTS(SELECT 1 FROM journal_corrections WHERE journal_id=$1 AND status='pending' AND id<>$2)
 OR EXISTS(SELECT 1 FROM financial_journal_entries e JOIN financial_journal_entries other ON other.transaction_id=e.transaction_id AND other.transaction_type=e.transaction_type
 WHERE e.id=$1 AND other.id<>e.id AND other.reversal_of IS NULL AND NOT EXISTS(SELECT 1 FROM financial_journal_entries rev WHERE rev.reversal_of=other.id))`, journal, requestID).Scan(&conflict); err != nil {
			return err
		}
		if conflict {
			return deletionConflict
		}
		if n, err := capture(`SELECT * FROM financial_journal_entries WHERE id=$1 AND status='posted' AND reversal_of IS NULL`, journal); err != nil {
			return err
		} else if n != 1 {
			return deletionUnsupported
		}
		if n, err := capture(`SELECT * FROM financial_journal_lines WHERE journal_id=$1 ORDER BY id`, journal); err != nil {
			return err
		} else if n < 2 {
			return deletionUnsupported
		}
		return nil
	}
	if err := checkEntry(id); err != nil {
		return p, err
	}
	var memberID string
	switch p.Kind {
	case "manual":
		if n, err := capture(`SELECT * FROM manual_cash_transactions WHERE id=$1`, p.Source); err != nil {
			return p, err
		} else if n != 1 {
			return p, deletionUnsupported
		}
		if n, err := capture(`SELECT * FROM manual_cash_transaction_drafts WHERE transaction_id=$1 AND entry_type='cash' AND status='approved'`, p.Source); err != nil {
			return p, err
		} else if n != 1 {
			return p, deletionUnsupported
		}
	case "savings":
		var category string
		if err := tx.QueryRow(`SELECT member_id,category FROM saving_records WHERE id=$1 AND type='deposit' AND amount=$2`+lock, p.Source, p.Amount).Scan(&memberID, &category); err != nil {
			return p, err
		}
		if _, err := capture(`SELECT * FROM saving_records WHERE id=$1`, p.Source); err != nil {
			return p, err
		}
		// Serialize with withdrawal reservations before computing the available balance.
		if err := tx.QueryRow(`SELECT member_no || ' — ' || full_name FROM members WHERE id=$1`+lock, memberID).Scan(&p.Member); err != nil {
			return p, err
		}
		var linked bool
		if err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM withdrawal_requests WHERE saving_record_id=$1)`, p.Source).Scan(&linked); err != nil {
			return p, err
		}
		if linked {
			return p, deletionUnsupported
		}
		var available int64
		if err := tx.QueryRow(`SELECT COALESCE(SUM(CASE WHEN type='deposit' THEN amount ELSE -amount END),0)-
 (SELECT COALESCE(SUM(amount),0) FROM withdrawal_reservations WHERE member_id=$1 AND status='active' AND $2='sukarela')
 FROM saving_records WHERE member_id=$1 AND category=$2 AND id<>$3`, memberID, category, p.Source).Scan(&available); err != nil {
			return p, err
		}
		if available < 0 {
			return p, deletionBlock("journal_delete_overdraw")
		}
	case "loan", "repayment":
		loanID := p.Source
		if p.Kind == "repayment" {
			before, loan, err := repaymentAndLoanForUpdate(tx, s.db, p.Source)
			if err != nil {
				return p, err
			}
			if before.MemberID != loan.MemberID || before.Amount != p.Amount {
				return p, deletionUnsupported
			}
			if strings.HasPrefix(strings.ToUpper(before.ReferenceNo), "PELUNASAN-") {
				return p, deletionBlock("error_loan_removal_refinance")
			}
			loanID = loan.ID
		}
		if err := tx.QueryRow(`SELECT member_id FROM loans WHERE id=$1 AND status IN ('active','paid','adjustment_due')`+lock, loanID).Scan(&memberID); err != nil {
			return p, err
		}
		if _, err := capture(`SELECT * FROM loans WHERE id=$1`, loanID); err != nil {
			return p, err
		}
		var suspended, refinanced bool
		if err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM loan_suspensions WHERE loan_id=$1) OR EXISTS(SELECT 1 FROM loan_repayment_events WHERE loan_id=$1 AND event_type='suspension'),
 EXISTS(SELECT 1 FROM loan_requests r JOIN loans l ON l.loan_request_id=r.id WHERE l.id=$1 AND r.loan_payoff_amount>0)
 OR EXISTS(SELECT 1 FROM loan_repayments WHERE loan_id=$1 AND UPPER(reference_no) LIKE 'PELUNASAN-%')`, loanID).Scan(&suspended, &refinanced); err != nil {
			return p, err
		}
		if suspended {
			return p, deletionBlock("error_loan_removal_suspension")
		}
		if refinanced {
			return p, deletionBlock("error_loan_removal_refinance")
		}
		p.Installments, err = capture(`SELECT * FROM loan_installments WHERE loan_id=$1 ORDER BY id`, loanID)
		if err != nil {
			return p, err
		}
		p.Events, err = capture(`SELECT * FROM loan_repayment_events WHERE loan_id=$1 ORDER BY id`, loanID)
		if err != nil {
			return p, err
		}
		if _, err := capture(`SELECT * FROM loan_repayments WHERE loan_id=$1 ORDER BY id`, loanID); err != nil {
			return p, err
		}
		if p.Kind == "loan" {
			p.Repayments, err = loanRepaymentsForRemovalTx(tx, s.db, loanID)
			if err != nil {
				return p, err
			}
			for _, r := range p.Repayments {
				child, status, err := activeRepaymentJournalForRemovalTx(tx, s.db, r.ID)
				if err != nil || status != "posted" || r.MemberID != memberID {
					return p, deletionUnsupported
				}
				if err := checkEntry(child); err != nil {
					return p, err
				}
				p.Related = append(p.Related, child)
			}
		} else if p.Installments == 0 {
			return p, deletionUnsupported
		}
	default:
		return p, deletionUnsupported
	}
	if memberID != "" && p.Member == "" {
		if err := tx.QueryRow(`SELECT member_no || ' — ' || full_name FROM members WHERE id=$1`+lock, memberID).Scan(&p.Member); err != nil {
			return p, err
		}
	}
	p.Digest = fmt.Sprintf("%x", hash.Sum(nil))
	return p, nil
}

func (s *Server) previewGeneratedDeletion(id string) (deletionImpact, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return deletionImpact{}, err
	}
	defer tx.Rollback()
	p, err := s.deletionPlan(tx, id, "")
	var block deletionBlock
	if errors.As(err, &block) {
		p.Blocked = string(block)
		return p, nil
	}
	return p, err
}

func (s *Server) requestGeneratedDeletion(c *gin.Context) {
	actor, _ := currentUser(c)
	if !isSuperAdmin(actor) {
		respondError(c, 403, "FORBIDDEN", translate(languageFromRequest(c), "journal_delete_super"))
		return
	}
	var input generatedDeletionRequest
	if err := c.ShouldBind(&input); err != nil || !input.Confirm || input.Digest == "" {
		respondError(c, 400, "VALIDATION_ERROR", translate(languageFromRequest(c), "journal_delete_warning"))
		return
	}
	reason := strings.TrimSpace(input.Reason)
	if reason == "" {
		reason = translate(languageFromRequest(c), "journal_delete_audit")
	}
	if !validRepaymentCorrectionReason(reason) {
		respondError(c, 400, "VALIDATION_ERROR", translate(languageFromRequest(c), "error_invalid_journal_reversal"))
		return
	}
	s.journalMutation(c, func(tx *sql.Tx, _ string) error {
		id := c.Param("id")
		p, err := s.deletionPlan(tx, id, "")
		if err != nil {
			return err
		}
		if input.Digest != p.Digest {
			return deletionConflict
		}
		requestID := newID()
		switch p.Kind {
		case "manual":
			// The cash immutability trigger requires a matching correction inside
			// this transaction. It is archived and removed before commit.
			if _, err := tx.Exec(`INSERT INTO journal_corrections(id,journal_id,action,reason,payload,requested_by) VALUES($1,$2,'delete',$3,'{}',$4)`, requestID, id, reason, actor.ID); err != nil {
				return err
			}
			return deleteCashJournalTx(tx, id, requestID, actor.ID, "cash")
		case "loan":
			err = s.removeLoanSourceTx(tx, actor, p.Source, reason, id)
		case "repayment":
			err = s.removeRepaymentSourceTx(tx, actor, p.Source, reason, id)
		case "savings":
			err = s.removeSavingSourceTx(tx, actor, p.Source, reason, "", id)
		default:
			return deletionUnsupported
		}
		if err != nil {
			return err
		}
		for _, journal := range append(p.Related, id) {
			snapshot := map[string][]map[string]any{}
			for key, query := range map[string]string{
				"entry":       `SELECT * FROM financial_journal_entries WHERE id=$1`,
				"lines":       `SELECT * FROM financial_journal_lines WHERE journal_id=$1`,
				"corrections": `SELECT * FROM journal_corrections WHERE journal_id=$1`,
			} {
				snapshot[key], err = journalSnapshotRows(tx, query, journal)
				if err != nil {
					return err
				}
			}
			raw, err := json.Marshal(gin.H{"records": snapshot, "reason": reason, "impact": p.Journal})
			if err != nil {
				return err
			}
			auditID := requestID
			if journal != id {
				auditID += ":" + journal
			}
			if err := journalDeleteOne(tx, `INSERT INTO journal_deletions(journal_id,transaction_id,request_id,approved_by,snapshot) SELECT id,transaction_id,$2,$3,$4 FROM financial_journal_entries WHERE id=$1`, journal, auditID, actor.ID, string(raw)); err != nil {
				return err
			}
			if _, err := tx.Exec(`DELETE FROM journal_corrections WHERE journal_id=$1 AND status<>'pending'`, journal); err != nil {
				return err
			}
			if _, err := tx.Exec(`DELETE FROM financial_journal_lines WHERE journal_id=$1`, journal); err != nil {
				return err
			}
			if err := journalDeleteOne(tx, `DELETE FROM financial_journal_entries WHERE id=$1 AND reversal_of IS NULL`, journal); err != nil {
				return err
			}
		}
		return nil
	})
}
