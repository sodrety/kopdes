package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

type loanRemovalInput struct {
	Reason string `json:"reason" form:"removal_reason"`
}

type loanRemovalEvent struct {
	ID          string `json:"id"`
	LoanID      string `json:"loan_id"`
	MemberID    string `json:"member_id"`
	EventType   string `json:"event_type"`
	Amount      int64  `json:"amount"`
	RecordDate  string `json:"record_date"`
	ReferenceNo string `json:"reference_no"`
	Note        string `json:"note"`
	RecordedBy  string `json:"recorded_by"`
	CreatedAt   string `json:"created_at"`
	SourceKey   string `json:"source_key"`
}

type loanRemovalInstallment struct {
	Installment LoanInstallment `json:"installment"`
	CreatedAt   string          `json:"created_at"`
	UpdatedAt   string          `json:"updated_at"`
}

type loanRemovalSnapshot struct {
	Loan             Loan                     `json:"loan"`
	InterestRateBPS  int                      `json:"interest_rate_bps"`
	TotalInterest    int64                    `json:"total_interest"`
	Installments     []loanRemovalInstallment `json:"installments"`
	Repayments       []LoanRepayment          `json:"repayments"`
	HistoricalEvents []loanRemovalEvent       `json:"historical_events"`
}

type loanRemovalJournalHistory struct {
	TransactionType   string `json:"transaction_type"`
	SourceJournalID   string `json:"source_journal_id,omitempty"`
	ReversalJournalID string `json:"reversal_journal_id,omitempty"`
	Action            string `json:"action"`
}

type loanRemovalAudit struct {
	RemovedAt string
	RemovedBy string
	Reason    string
	Journals  []loanRemovalJournalHistory
}

var (
	errSuperAdminLoanOnly    = errors.New("only a super admin can remove loans")
	errInvalidLoanRemoval    = errors.New("invalid loan removal")
	errLoanRemovalNotFound   = errors.New("loan removal target not found")
	errLoanRemovalConflict   = errors.New("loan cannot be removed in its current state")
	errLoanRemovalSuspension = errors.New("loan with suspension history cannot be removed")
	errLoanRemovalRefinance  = errors.New("loan connected to a refinance cannot be removed")
	errLoanRemovalJournal    = errors.New("loan journal cannot be safely removed")
)

func (s *Server) removeLoanBySuperAdmin(c *gin.Context) {
	lang := languageFromRequest(c)
	user, ok := currentUser(c)
	if !ok {
		respondError(c, http.StatusUnauthorized, "UNAUTHORIZED", translate(lang, "error_authentication_required"))
		return
	}
	if !isSuperAdmin(user) {
		respondError(c, http.StatusForbidden, "FORBIDDEN", translate(lang, "error_super_admin_loan_only"))
		return
	}
	var req loanRemovalInput
	if err := c.ShouldBind(&req); err != nil {
		respondError(c, http.StatusBadRequest, "VALIDATION_ERROR", translate(lang, "error_invalid_loan_removal"))
		return
	}
	reason := strings.TrimSpace(req.Reason)
	if !validRepaymentCorrectionReason(reason) {
		respondError(c, http.StatusBadRequest, "VALIDATION_ERROR", translate(lang, "error_invalid_loan_removal"))
		return
	}
	if err := s.removeLoanByID(user, c.Param("id"), reason); err != nil {
		s.respondLoanRemovalError(c, err)
		return
	}
	if isHTMXRequest(c) {
		if trigger, err := json.Marshal(gin.H{"kopdes:toast": gin.H{"type": "success", "message": translate(lang, "toast_loan_removed"), "persist": true}}); err == nil {
			c.Header("HX-Trigger", string(trigger))
		}
	}
	respondOKOrHXRedirect(c, "/admin/loans", gin.H{"status": "removed"})
}

func (s *Server) respondLoanRemovalError(c *gin.Context, err error) {
	lang := languageFromRequest(c)
	switch {
	case errors.Is(err, errSuperAdminLoanOnly):
		respondError(c, http.StatusForbidden, "FORBIDDEN", translate(lang, "error_super_admin_loan_only"))
	case errors.Is(err, errInvalidLoanRemoval):
		respondError(c, http.StatusBadRequest, "VALIDATION_ERROR", translate(lang, "error_invalid_loan_removal"))
	case errors.Is(err, errLoanRemovalNotFound):
		respondError(c, http.StatusNotFound, "NOT_FOUND", translate(lang, "error_loan_removal_not_found"))
	case errors.Is(err, errLoanRemovalSuspension):
		respondError(c, http.StatusConflict, "BUSINESS_RULE_VIOLATION", translate(lang, "error_loan_removal_suspension"))
	case errors.Is(err, errLoanRemovalRefinance):
		respondError(c, http.StatusConflict, "BUSINESS_RULE_VIOLATION", translate(lang, "error_loan_removal_refinance"))
	case errors.Is(err, errLoanRemovalConflict):
		respondError(c, http.StatusConflict, "BUSINESS_RULE_VIOLATION", translate(lang, "error_loan_removal_conflict"))
	case errors.Is(err, errLoanRemovalJournal), errors.Is(err, errInvalidJournalReversal), errors.Is(err, errJournalNotPosted), errors.Is(err, errJournalAlreadyReversed), errors.Is(err, errRepaymentJournalAlreadyReversed):
		respondError(c, http.StatusConflict, "BUSINESS_RULE_VIOLATION", translate(lang, "error_loan_removal_journal"))
	default:
		respondError(c, http.StatusInternalServerError, "INTERNAL_SERVER_ERROR", translate(lang, "error.Internal server error"))
	}
}

func (s *Server) removeLoanByID(actor User, loanID, reason string) error {
	reason = strings.TrimSpace(reason)
	if !isSuperAdmin(actor) {
		return errSuperAdminLoanOnly
	}
	if strings.TrimSpace(loanID) == "" || !validRepaymentCorrectionReason(reason) {
		return errInvalidLoanRemoval
	}

	s.financialMu.Lock()
	defer s.financialMu.Unlock()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if err := s.removeLoanSourceTx(tx, actor, loanID, reason, ""); err != nil {
		return err
	}
	return tx.Commit()
}

// A nonempty deletedJournal identifies a hard deletion in this same transaction.
func (s *Server) removeLoanSourceTx(tx *sql.Tx, actor User, loanID, reason, deletedJournal string) error {
	if !isSuperAdmin(actor) || !validRepaymentCorrectionReason(reason) {
		return errJournalUnavailable
	}
	loan, err := loanForRemovalUpdateTx(tx, s.db, loanID)
	if errors.Is(err, sql.ErrNoRows) {
		return errLoanRemovalNotFound
	}
	if err != nil {
		return err
	}
	var alreadyRemoved bool
	if err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM loan_removals WHERE id=$1)`, loan.ID).Scan(&alreadyRemoved); err != nil {
		return err
	}
	if alreadyRemoved || loan.Status == "cancelled" || (loan.Status != "active" && loan.Status != "paid" && loan.Status != "adjustment_due") {
		return errLoanRemovalConflict
	}
	var suspensionCount int
	if err := tx.QueryRow(`SELECT (SELECT COUNT(*) FROM loan_suspensions WHERE loan_id=$1)+(SELECT COUNT(*) FROM loan_repayment_events WHERE loan_id=$1 AND event_type='suspension')`, loan.ID).Scan(&suspensionCount); err != nil {
		return err
	}
	if suspensionCount > 0 {
		return errLoanRemovalSuspension
	}
	var loanPayoffAmount int64
	if err := tx.QueryRow(`SELECT COALESCE(loan_payoff_amount,0) FROM loan_requests WHERE id=$1`+rowLockClause(s.db), loan.LoanRequestID).Scan(&loanPayoffAmount); err != nil {
		return err
	}
	var refinanceLinked bool
	if loanPayoffAmount > 0 {
		refinanceLinked = true
	} else if err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM loan_repayments WHERE loan_id=$1 AND UPPER(reference_no) LIKE 'PELUNASAN-%')`, loan.ID).Scan(&refinanceLinked); err != nil {
		return err
	}
	if refinanceLinked {
		return errLoanRemovalRefinance
	}

	snapshot := loanRemovalSnapshot{Loan: loan}
	if err := tx.QueryRow(`SELECT interest_rate_bps,total_interest FROM loans WHERE id=$1`, loan.ID).Scan(&snapshot.InterestRateBPS, &snapshot.TotalInterest); err != nil {
		return err
	}
	snapshot.Installments, err = loanInstallmentsForRemovalTx(tx, s.db, loan.ID)
	if err != nil {
		return err
	}
	snapshot.Repayments, err = loanRepaymentsForRemovalTx(tx, s.db, loan.ID)
	if err != nil {
		return err
	}
	snapshot.HistoricalEvents, err = loanRemovalEventsForRemovalTx(tx, s.db, loan.ID)
	if err != nil {
		return err
	}
	snapshotJSON, err := json.Marshal(snapshot)
	if err != nil {
		return err
	}

	journalHistory := make([]loanRemovalJournalHistory, 0, len(snapshot.Repayments)+1)
	for _, repayment := range snapshot.Repayments {
		journalID, journalStatus, err := activeRepaymentJournalForRemovalTx(tx, s.db, repayment.ID)
		if err != nil {
			return err
		}
		auditID := newID()
		history := loanRemovalJournalHistory{TransactionType: "repayment", SourceJournalID: journalID, Action: "deleted"}
		if deletedJournal == "" {
			if err := s.syncRepaymentJournalTx(tx, auditID, actor.ID, reason, repayment, loan.LoanType, true); err != nil {
				return err
			}
			history = loanRemovalJournalHistory{TransactionType: "repayment", SourceJournalID: journalID, Action: "no_journal"}
			if journalID != "" {
				switch journalStatus {
				case "pending_mapping":
					history.Action = "removed_pending"
					if err := recordFinancialTransactionAuditTx(tx, repayment.ID, "repayment", actor.ID, "unposted_journal_removed", journalID, "", ""); err != nil {
						return err
					}
				case "posted":
					history.Action = "reversed"
					err = tx.QueryRow(`SELECT id FROM financial_journal_entries WHERE reversal_of=$1 ORDER BY created_at DESC,id DESC LIMIT 1`, journalID).Scan(&history.ReversalJournalID)
					if err != nil {
						return err
					}
				default:
					return errLoanRemovalJournal
				}
			}
		} else if journalID == "" {
			return errLoanRemovalJournal
		}
		journalHistory = append(journalHistory, history)
		if _, err := tx.Exec(`DELETE FROM loan_repayments WHERE id=$1 AND loan_id=$2`, repayment.ID, loan.ID); err != nil {
			return err
		}
		if err := insertRepaymentCorrectionAudit(tx, auditID, repayment.ID, repayment, nil, "removed", reason, actor.ID); err != nil {
			return err
		}
	}
	loanJournalHistory := loanRemovalJournalHistory{TransactionType: "loan", SourceJournalID: deletedJournal, Action: "deleted"}
	if deletedJournal == "" {
		loanJournalHistory, err = s.removeLoanDisbursementJournalTx(tx, loan, actor.ID, reason)
	}
	if err != nil {
		return err
	}
	journalHistory = append(journalHistory, loanJournalHistory)
	journalJSON, err := json.Marshal(journalHistory)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM loan_installments WHERE loan_id=$1`, loan.ID); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM loan_repayment_events WHERE loan_id=$1`, loan.ID); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE loans SET start_date='',remaining_balance=0,status='cancelled',next_due_date='',final_due_date='',updated_at=CURRENT_TIMESTAMP WHERE id=$1`, loan.ID); err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT INTO loan_removals(id,member_id,removed_by,removal_reason,source_snapshot,journal_history) VALUES($1,$2,$3,$4,$5,$6)`, loan.ID, loan.MemberID, actor.ID, reason, string(snapshotJSON), string(journalJSON)); err != nil {
		return err
	}
	if err := recordFinancialTransactionAuditTx(tx, loan.ID, "loan", actor.ID, "removed", "false", "true", ""); err != nil {
		return err
	}
	if err := recordFinancialTransactionAuditTx(tx, loan.ID, "loan", actor.ID, "removal_reason", "", reason, ""); err != nil {
		return err
	}
	return nil
}

func loanForRemovalUpdateTx(tx *sql.Tx, db *sql.DB, loanID string) (Loan, error) {
	var loan Loan
	err := tx.QueryRow(`SELECT id,loan_request_id,member_id,loan_type,legacy_terms,source,COALESCE(coa_code,''),approved_amount,(duration_months+(SELECT COUNT(*) FROM loan_suspensions sx WHERE sx.loan_id=loans.id)),monthly_installment,remaining_balance,start_date,admin_fee_policy,monthly_admin_fee,total_admin_fee,total_obligation,next_due_date,final_due_date,status,approved_by,CAST(approved_at AS TEXT),CAST(created_at AS TEXT),CAST(updated_at AS TEXT) FROM loans WHERE id=$1`+rowLockClause(db), loanID).
		Scan(&loan.ID, &loan.LoanRequestID, &loan.MemberID, &loan.LoanType, &loan.LegacyTerms, &loan.Source, &loan.COACode, &loan.ApprovedAmount, &loan.DurationMonths, &loan.MonthlyInstallment, &loan.RemainingBalance, &loan.StartDate, &loan.AdminFeePolicy, &loan.MonthlyAdminFee, &loan.TotalAdminFee, &loan.TotalObligation, &loan.NextDueDate, &loan.FinalDueDate, &loan.Status, &loan.ApprovedBy, &loan.ApprovedAt, &loan.CreatedAt, &loan.UpdatedAt)
	loan.IsOverdue = loanOverdue(loan.NextDueDate, loan.RemainingBalance)
	return loan, err
}

func loanInstallmentsForRemovalTx(tx *sql.Tx, db *sql.DB, loanID string) ([]loanRemovalInstallment, error) {
	rows, err := tx.Query(`SELECT id,loan_id,installment_no,due_date,scheduled_amount,paid_amount,CAST(created_at AS TEXT),CAST(updated_at AS TEXT) FROM loan_installments WHERE loan_id=$1 ORDER BY installment_no`+rowLockClause(db), loanID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]loanRemovalInstallment, 0)
	for rows.Next() {
		var item loanRemovalInstallment
		if err := rows.Scan(&item.Installment.ID, &item.Installment.LoanID, &item.Installment.InstallmentNo, &item.Installment.DueDate, &item.Installment.ScheduledAmount, &item.Installment.PaidAmount, &item.CreatedAt, &item.UpdatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func loanRepaymentsForRemovalTx(tx *sql.Tx, db *sql.DB, loanID string) ([]LoanRepayment, error) {
	rows, err := tx.Query(`SELECT id,loan_id,member_id,amount,source,COALESCE(coa_code,''),record_date,reference_no,note,recorded_by,CAST(created_at AS TEXT) FROM loan_repayments WHERE loan_id=$1 ORDER BY record_date,created_at,id`+rowLockClause(db), loanID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]LoanRepayment, 0)
	for rows.Next() {
		var item LoanRepayment
		if err := rows.Scan(&item.ID, &item.LoanID, &item.MemberID, &item.Amount, &item.Source, &item.COACode, &item.RecordDate, &item.ReferenceNo, &item.Note, &item.RecordedBy, &item.CreatedAt); err != nil {
			return nil, err
		}
		item.Type = "repayment"
		items = append(items, item)
	}
	return items, rows.Err()
}

func loanRemovalEventsForRemovalTx(tx *sql.Tx, db *sql.DB, loanID string) ([]loanRemovalEvent, error) {
	rows, err := tx.Query(`SELECT id,loan_id,member_id,event_type,amount,record_date,reference_no,note,recorded_by,CAST(created_at AS TEXT),source_key FROM loan_repayment_events WHERE loan_id=$1 ORDER BY record_date,created_at,id`+rowLockClause(db), loanID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]loanRemovalEvent, 0)
	for rows.Next() {
		var item loanRemovalEvent
		if err := rows.Scan(&item.ID, &item.LoanID, &item.MemberID, &item.EventType, &item.Amount, &item.RecordDate, &item.ReferenceNo, &item.Note, &item.RecordedBy, &item.CreatedAt, &item.SourceKey); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func activeRepaymentJournalForRemovalTx(tx *sql.Tx, db *sql.DB, repaymentID string) (string, string, error) {
	var activeCount int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM financial_journal_entries e WHERE e.transaction_id=$1 AND e.transaction_type='repayment' AND e.reversal_of IS NULL AND NOT EXISTS(SELECT 1 FROM financial_journal_entries r WHERE r.reversal_of=e.id)`, repaymentID).Scan(&activeCount); err != nil {
		return "", "", err
	}
	if activeCount > 1 {
		return "", "", errLoanRemovalJournal
	}
	var journalID, status string
	err := tx.QueryRow(`SELECT id,status FROM financial_journal_entries WHERE transaction_id=$1 AND transaction_type='repayment' AND reversal_of IS NULL AND NOT EXISTS(SELECT 1 FROM financial_journal_entries r WHERE r.reversal_of=financial_journal_entries.id) ORDER BY created_at DESC,id DESC LIMIT 1`+rowLockClause(db), repaymentID).Scan(&journalID, &status)
	if errors.Is(err, sql.ErrNoRows) {
		var anyJournal bool
		if err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM financial_journal_entries WHERE transaction_id=$1 AND transaction_type='repayment')`, repaymentID).Scan(&anyJournal); err != nil {
			return "", "", err
		}
		if anyJournal {
			return "", "", errRepaymentJournalAlreadyReversed
		}
		return "", "", nil
	}
	return journalID, status, err
}

func (s *Server) removeLoanDisbursementJournalTx(tx *sql.Tx, loan Loan, actorID, reason string) (loanRemovalJournalHistory, error) {
	var count int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM financial_journal_entries WHERE transaction_id=$1 AND transaction_type='loan' AND reversal_of IS NULL`, loan.ID).Scan(&count); err != nil {
		return loanRemovalJournalHistory{}, err
	}
	if count != 1 {
		return loanRemovalJournalHistory{}, errLoanRemovalJournal
	}
	var entry FinancialJournalEntryView
	err := tx.QueryRow(`SELECT id,reference_no,transaction_type,transaction_date,description,category,loan_type,status,recorded_by FROM financial_journal_entries WHERE transaction_id=$1 AND transaction_type='loan' AND reversal_of IS NULL`+rowLockClause(s.db), loan.ID).
		Scan(&entry.ID, &entry.ReferenceNo, &entry.TransactionType, &entry.Date, &entry.Description, &entry.Category, &entry.LoanType, &entry.Status, &entry.RecordedBy)
	if err != nil {
		return loanRemovalJournalHistory{}, err
	}
	var hasReversal bool
	if err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM financial_journal_entries WHERE reversal_of=$1)`, entry.ID).Scan(&hasReversal); err != nil {
		return loanRemovalJournalHistory{}, err
	}
	if hasReversal {
		return loanRemovalJournalHistory{}, errLoanRemovalJournal
	}
	var history loanRemovalJournalHistory
	history.TransactionType = "loan"
	history.SourceJournalID = entry.ID
	switch entry.Status {
	case "pending_mapping":
		if _, err := tx.Exec(`DELETE FROM financial_journal_lines WHERE journal_id=$1`, entry.ID); err != nil {
			return loanRemovalJournalHistory{}, err
		}
		if _, err := tx.Exec(`DELETE FROM financial_journal_entries WHERE id=$1 AND status='pending_mapping'`, entry.ID); err != nil {
			return loanRemovalJournalHistory{}, err
		}
		if err := recordFinancialTransactionAuditTx(tx, loan.ID, "loan", actorID, "unposted_journal_removed", entry.ID, "", ""); err != nil {
			return loanRemovalJournalHistory{}, err
		}
		history.Action = "removed_pending"
	case "posted":
		if err := s.reverseFinancialJournalWithinTx(tx, entry.ID, actorID, time.Now().In(jakartaLocation).Format("2006-01-02"), reason); err != nil {
			if errors.Is(err, errInvalidJournalReversal) || errors.Is(err, errJournalNotPosted) || errors.Is(err, errJournalAlreadyReversed) {
				return loanRemovalJournalHistory{}, errLoanRemovalJournal
			}
			return loanRemovalJournalHistory{}, err
		}
		if err := tx.QueryRow(`SELECT id FROM financial_journal_entries WHERE reversal_of=$1 ORDER BY created_at DESC,id DESC LIMIT 1`, entry.ID).Scan(&history.ReversalJournalID); err != nil {
			return loanRemovalJournalHistory{}, err
		}
		history.Action = "reversed"
	default:
		return loanRemovalJournalHistory{}, errLoanRemovalJournal
	}
	return history, nil
}

func (s *Server) loanRemovalForID(id string) (*loanRemovalAudit, error) {
	var audit loanRemovalAudit
	var history string
	err := s.db.QueryRow(`SELECT CAST(r.removed_at AS TEXT),COALESCE(NULLIF(u.full_name,''),u.email,''),r.removal_reason,r.journal_history FROM loan_removals r JOIN users u ON u.id=r.removed_by WHERE r.id=$1`, id).
		Scan(&audit.RemovedAt, &audit.RemovedBy, &audit.Reason, &history)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(history), &audit.Journals); err != nil {
		return nil, err
	}
	return &audit, nil
}
