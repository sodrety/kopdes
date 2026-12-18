package app

import (
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
)

type generatedEdit struct {
	ID, Kind, Source, Description, Date, Reference, Note, Digest string
	Amount                                                       int64
	Financial                                                    bool
}

type generatedEditInput struct {
	Description string `json:"description" form:"description"`
	Digest      string `json:"digest" form:"digest"`
	Amount      int64  `json:"amount" form:"amount"`
	Date        string `json:"record_date" form:"record_date"`
	Reference   string `json:"reference_no" form:"reference_no"`
	Note        string `json:"note" form:"note"`
	Reason      string `json:"reason" form:"reason"`
}

const activeGeneratedEntry = `e.status='posted' AND e.reversal_of IS NULL AND NOT (` + generalJournalOrigin + `)
 AND NOT EXISTS(SELECT 1 FROM financial_journal_entries r WHERE r.reversal_of=e.id)
 AND NOT EXISTS(SELECT 1 FROM journal_corrections c WHERE c.journal_id=e.id AND c.status='pending')`

func (s *Server) generatedEditTx(tx *sql.Tx, id string) (generatedEdit, error) {
	var e generatedEdit
	lock := rowLockClause(s.db)
	err := tx.QueryRow(`SELECT e.id,e.transaction_type,e.transaction_id,e.description,e.transaction_date,e.reference_no,e.amount FROM financial_journal_entries e WHERE e.id=$1 AND `+activeGeneratedEntry+lock, id).Scan(&e.ID, &e.Kind, &e.Source, &e.Description, &e.Date, &e.Reference, &e.Amount)
	if err != nil {
		return e, err
	}
	// A reversal may have committed while we waited for the original row lock.
	var active bool
	if err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM financial_journal_entries e WHERE e.id=$1 AND `+activeGeneratedEntry+`)`, id).Scan(&active); err != nil {
		return e, err
	}
	if !active {
		return e, sql.ErrNoRows
	}
	var sourceQuery string
	switch e.Kind {
	case "savings":
		sourceQuery = `SELECT note,reference_no FROM saving_records WHERE id=$1 AND type='deposit' AND amount=$2 AND record_date=$3 AND NOT EXISTS(SELECT 1 FROM withdrawal_requests WHERE saving_record_id=$1)`
	case "repayment":
		sourceQuery = `SELECT r.note,r.reference_no FROM loan_repayments r JOIN loans l ON r.loan_id=l.id WHERE r.id=$1 AND r.amount=$2 AND r.record_date=$3 AND r.member_id=l.member_id AND UPPER(r.reference_no) NOT LIKE 'PELUNASAN-%' AND l.status IN ('active','paid','adjustment_due') AND NOT EXISTS(SELECT 1 FROM loan_suspensions WHERE loan_id=l.id)`
	}
	if sourceQuery != "" {
		var ref string
		err = tx.QueryRow(sourceQuery+lock, e.Source, e.Amount, e.Date).Scan(&e.Note, &ref)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return e, err
		}
		if err == nil {
			e.Reference = ref
			var count int
			if err := tx.QueryRow(`SELECT COUNT(*) FROM financial_journal_entries e WHERE e.transaction_id=$1 AND e.transaction_type=$2 AND e.reversal_of IS NULL AND NOT EXISTS(SELECT 1 FROM financial_journal_entries r WHERE r.reversal_of=e.id)`, e.Source, e.Kind).Scan(&count); err != nil {
				return e, err
			}
			if count != 1 {
				return e, sql.ErrNoRows
			}
			if err := tx.QueryRow(`SELECT COUNT(*)=2 AND SUM(CASE WHEN side='debit' AND amount=$2 THEN 1 ELSE 0 END)=1 AND SUM(CASE WHEN side='credit' AND amount=$2 THEN 1 ELSE 0 END)=1 FROM financial_journal_lines WHERE journal_id=$1`, id, e.Amount).Scan(&e.Financial); err != nil {
				return e, err
			}
		}
	}
	raw, err := json.Marshal(e)
	if err != nil {
		return e, err
	}
	e.Digest = fmt.Sprintf("%x", sha256.Sum256(raw))
	return e, nil
}

func (s *Server) editGeneratedJournal(c *gin.Context) {
	actor, _ := currentUser(c)
	lang := languageFromRequest(c)
	if !isSuperAdmin(actor) {
		respondError(c, 403, "FORBIDDEN", translate(lang, "generated_edit_super"))
		return
	}
	var in generatedEditInput
	var err error
	if isBrowserFormRequest(c) && c.PostForm("amount") != "" {
		err = bindRequestWithRupiahAmount(c, &in, "amount")
	} else {
		err = c.ShouldBind(&in)
	}
	in.Description = strings.TrimSpace(in.Description)
	in.Reason = strings.TrimSpace(in.Reason)
	in.Reference = strings.TrimSpace(in.Reference)
	in.Note = strings.TrimSpace(in.Note)
	if err != nil || in.Description == "" || utf8.RuneCountInString(in.Description) > 500 || utf8.RuneCountInString(in.Reference) > 100 || utf8.RuneCountInString(in.Note) > 500 || !validRepaymentCorrectionReason(in.Reason) {
		respondError(c, 400, "VALIDATION_ERROR", translate(lang, "generated_edit_invalid"))
		return
	}
	s.financialMu.Lock()
	defer s.financialMu.Unlock()
	tx, err := s.db.Begin()
	if err == nil {
		defer tx.Rollback()
		err = s.applyGeneratedEditTx(tx, actor, c.Param("id"), in, lang)
		if err == nil {
			err = tx.Commit()
		}
	}
	switch {
	case err == nil:
		respondOKOrHXRedirect(c, "/admin/journals?view=journal&journal_type=automatic", gin.H{"status": "updated"})
	case errors.Is(err, sql.ErrNoRows):
		respondError(c, 409, "BUSINESS_RULE_VIOLATION", translate(lang, "journal_unavailable"))
	case errors.Is(err, errInvalidSavingCorrection), errors.Is(err, errInvalidRepaymentCorrection):
		respondError(c, 400, "VALIDATION_ERROR", translate(lang, "generated_edit_invalid"))
	case errors.Is(err, errInsufficientSukarelaBalance):
		respondError(c, 409, "BUSINESS_RULE_VIOLATION", translate(lang, "generated_edit_overdraw"))
	default:
		respondRepaymentCorrectionError(c, err)
	}
}

func (s *Server) applyGeneratedEditTx(tx *sql.Tx, actor User, id string, in generatedEditInput, lang string) error {
	e, err := s.generatedEditTx(tx, id)
	if err != nil {
		return err
	}
	if e.Digest != in.Digest {
		return sql.ErrNoRows
	}
	target := id
	if !e.Financial {
		if in.Amount != 0 || in.Date != "" || in.Reference != "" || in.Note != "" {
			return errInvalidSavingCorrection
		}
	} else {
		if in.Amount <= 0 || !validRepaymentCorrectionDate(in.Date) || strings.HasPrefix(strings.ToUpper(in.Reference), "PELUNASAN-") {
			return errInvalidSavingCorrection
		}
		if e.Amount != in.Amount || e.Date != in.Date || e.Reference != in.Reference || e.Note != in.Note {
			if e.Kind == "savings" {
				if in.Amount < e.Amount {
					var member, category string
					if err := tx.QueryRow(`SELECT m.id,s.category FROM members m JOIN saving_records s ON s.member_id=m.id WHERE s.id=$1`+rowLockClause(s.db), e.Source).Scan(&member, &category); err != nil {
						return err
					}
					var available int64
					if err := tx.QueryRow(`SELECT COALESCE(SUM(CASE WHEN type='deposit' THEN amount ELSE -amount END),0)-(SELECT COALESCE(SUM(amount),0) FROM withdrawal_reservations WHERE member_id=$1 AND status='active' AND $2='sukarela') FROM saving_records WHERE member_id=$1 AND category=$2`, member, category).Scan(&available); err != nil {
						return err
					}
					if available < e.Amount-in.Amount {
						return errInsufficientSukarelaBalance
					}
				}
				err = s.correctSavingTx(tx, actor, e.Source, savingCorrectionInput{Amount: in.Amount, RecordDate: in.Date, ReferenceNo: in.Reference, Note: in.Note, Reason: in.Reason}, lang)
			} else {
				err = s.correctRepaymentTx(tx, actor, e.Source, repaymentCorrectionInput{Amount: in.Amount, RecordDate: in.Date, ReferenceNo: in.Reference, Note: in.Note, Reason: in.Reason})
			}
			if err != nil {
				return err
			}
			if err := tx.QueryRow(`SELECT e.id FROM financial_journal_entries e WHERE e.transaction_id=$1 AND e.transaction_type=$2 AND `+activeGeneratedEntry, e.Source, e.Kind).Scan(&target); err != nil {
				return err
			}
			// Offset the original in its own period, even when the new date changes.
			if target != id {
				if err := journalDeleteOne(tx, `UPDATE financial_journal_entries SET transaction_date=$1 WHERE reversal_of=$2`, e.Date, id); err != nil {
					return err
				}
			}
		} else if in.Description == e.Description {
			return errInvalidSavingCorrection
		}
	}
	if in.Description == e.Description {
		if !e.Financial {
			return errInvalidSavingCorrection
		}
		return nil
	}
	if err := recordFinancialTransactionAuditTx(tx, target, e.Kind, actor.ID, "description", e.Description, in.Description, ""); err != nil {
		return err
	}
	if err := recordFinancialTransactionAuditTx(tx, target, e.Kind, actor.ID, "correction_reason", "", in.Reason, ""); err != nil {
		return err
	}
	return journalDeleteOne(tx, `UPDATE financial_journal_entries SET description=$1,correction_reason=$2 WHERE id=$3`, in.Description, in.Reason, target)
}
